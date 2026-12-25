package library

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// ChaptersDir is the folder of a manga folder with the chapters of its volume files, when
// they're kept (MANGA-149): hidden, so other readers see the volumes only.
const ChaptersDir = ".chapters"

// VolumeFormats are the formats a volume file has. Only PackFormats can have the chapters
// inside alone: they're taken out of one again.
var (
	VolumeFormats = []libmangal.Format{libmangal.FormatCBZ, libmangal.FormatZIP, libmangal.FormatEPUB, libmangal.FormatPDF, libmangal.FormatTAR, libmangal.FormatTARGZ}
	PackFormats   = []libmangal.Format{libmangal.FormatCBZ, libmangal.FormatZIP}
)

// VolumeBuild is a volume file to write.
type VolumeBuild struct {
	Volume float32
	Title  string
	Format libmangal.Format
	// Chapters are its chapters' files, in reading order.
	Chapters []storage.Download
	// Covers are image files put in front, in order.
	Covers []string
	// WriteVolume puts the volume in the ComicInfo.xml too (download.metadata.comicinfo_xml_volume).
	WriteVolume bool
	RightToLeft bool
	// Edits are what's done to the chapters' pages on their way in, by their index; CoverEdit
	// to the covers'. The files themselves stay as they are.
	Edits     map[int]RepackOptions
	CoverEdit *RepackOptions

	// edited are the chapters' files with their edits done, covers the covers'
	edited map[int]string
	covers string
}

var packedIndex = regexp.MustCompile(`^\d+ `)

// ChapterName is the file name of the chapter by itself: a packed one's without its place
// in the volume.
func ChapterName(p string) string {
	if _, inner, ok := volfile.Split(p); ok {
		return packedIndex.ReplaceAllString(inner, "")
	}
	return filepath.Base(p)
}

// SkipPacked is why a change leaves a packed chapter as it is.
const SkipPacked = "it's inside its volume's file (lay the manga out with the chapters kept to change it)"

// IsPacked is whether the chapter at the path is inside a volume file.
func IsPacked(p string) bool {
	_, _, ok := volfile.Split(p)
	return ok
}

// InVolumeFile is whether the chapter at the path is in a volume file: inside it, or kept
// beside it.
func InVolumeFile(p string) bool {
	return IsPacked(p) || filepath.Base(filepath.Dir(p)) == ChaptersDir
}

// Manifest is what the volume file will say it has.
func (b VolumeBuild) manifest(fsys afero.Fs) (volfile.Manifest, []*pages.Chapter, error) {
	m := volfile.Manifest{Version: 1, Volume: b.Volume, Title: b.Title}
	width := max(2, len(strconv.Itoa(len(b.Chapters))))
	var opened []*pages.Chapter
	for i, dl := range b.Chapters {
		ch, err := pages.Open(fsys, cmp.Or(b.edited[i], dl.Path))
		if err != nil {
			return m, nil, fmt.Errorf("chapter %s: %w", stringutil.FormatFloat32(dl.Chapter), err)
		}
		if len(ch.Pages) == 0 {
			return m, nil, fmt.Errorf("chapter %s: %w", stringutil.FormatFloat32(dl.Chapter), pages.ErrNoPages)
		}
		name := ChapterName(dl.Path)
		name = strings.TrimSuffix(name, chapterExt(name))
		info, _, err := comicInfoData(fsys, dl)
		if err != nil {
			return m, nil, err
		}
		m.Chapters = append(m.Chapters, volfile.Chapter{Dir: fmt.Sprintf("%0*d %s", width, i+1, name), Number: dl.Chapter, Title: dl.ChapterTitle,
			Provider: dl.Provider, MangaID: dl.MangaID, URL: dl.ChapterURL, Volume: dl.Volume, Pages: len(ch.Pages), ComicInfo: string(info)})
		opened = append(opened, ch)
	}
	return m, opened, nil
}

// WriteVolume writes the volume file to w. The pages are the chapters' as they are. onPage is
// told the pages done.
func WriteVolume(ctx context.Context, fsys afero.Fs, w io.Writer, b VolumeBuild, onPage func(done, total int)) (volfile.Manifest, error) {
	m, chapters, err := b.manifest(fsys)
	if err != nil {
		return m, err
	}
	covers := len(b.Covers)
	var coverPages *pages.Chapter
	if b.covers != "" {
		if coverPages, err = pages.Open(fsys, b.covers); err != nil {
			return m, fmt.Errorf("covers: %w", err)
		}
		covers = len(coverPages.Pages)
	}
	total := covers
	for _, c := range m.Chapters {
		total += c.Pages
	}
	comicInfo, err := b.comicInfo(m, covers, total)
	if err != nil {
		return m, err
	}
	var out volumeWriter
	if b.Format == libmangal.FormatCBZ || b.Format == libmangal.FormatZIP {
		out = &zipVolume{zw: zip.NewWriter(w), manifest: m, comicInfo: comicInfo}
	} else {
		wo := libmangal.WriteOptions{ComicInfoXMLData: comicInfo, Title: b.Title, RightToLeft: b.RightToLeft, ComicInfoXMLOptions: metadata.ComicInfoXMLOptions{AddDate: true}}
		if ci, err := metadata.ReadComicInfoXML(bytes.NewReader(comicInfo)); err == nil {
			wo.ComicInfoXML = &ci
		}
		pw, err := libmangal.NewPageWriterContext(ctx, w, b.Format, wo)
		if err != nil {
			return m, err
		}
		out = pageVolume{pw}
	}
	done := 0
	page := func(name string, r io.ReadCloser) error {
		defer r.Close()
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := out.page(name, r); err != nil {
			return err
		}
		done++
		if onPage != nil {
			onPage(done, total)
		}
		return nil
	}
	coverName := func(i int, name string) string {
		return fmt.Sprintf("00 Cover/%04d%s", i+1, strings.ToLower(path.Ext(name)))
	}
	if coverPages != nil {
		for i := range coverPages.Pages {
			r, p, err := coverPages.Read(i)
			if err != nil {
				return m, fmt.Errorf("cover: %w", err)
			}
			if err := page(coverName(i, p.Name), r); err != nil {
				return m, err
			}
		}
	}
	for i, cover := range b.Covers {
		if coverPages != nil {
			break
		}
		f, err := fsys.Open(cover)
		if err != nil {
			return m, fmt.Errorf("cover: %w", err)
		}
		if err := page(coverName(i, filepath.ToSlash(cover)), f); err != nil {
			return m, err
		}
	}
	for i, ch := range chapters {
		for n := range ch.Pages {
			r, p, err := ch.Read(n)
			if err != nil {
				return m, fmt.Errorf("chapter %s, page %d: %w", stringutil.FormatFloat32(m.Chapters[i].Number), n+1, err)
			}
			if err := page(fmt.Sprintf("%s/%04d%s", m.Chapters[i].Dir, n+1, strings.ToLower(path.Ext(p.Name))), r); err != nil {
				return m, err
			}
		}
	}
	return m, out.close()
}

type volumeWriter interface {
	page(name string, r io.Reader) error
	close() error
}

type zipVolume struct {
	zw        *zip.Writer
	manifest  volfile.Manifest
	comicInfo []byte
}

func (z *zipVolume) page(name string, r io.Reader) error {
	w, err := z.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

func (z *zipVolume) close() error {
	manifest, err := json.MarshalIndent(z.manifest, "", " ")
	if err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{metadata.FilenameComicInfoXML, z.comicInfo}, {volfile.ManifestName, manifest}} {
		w, err := z.zw.Create(f.name)
		if err != nil {
			return err
		}
		if _, err := w.Write(f.data); err != nil {
			return err
		}
	}
	return z.zw.Close()
}

type pageVolume struct{ w *libmangal.PageWriter }

func (p pageVolume) page(name string, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return p.w.WritePage(libmangal.PageImage{Image: data, Extension: pageExt(data, name)})
}

func (p pageVolume) close() error { return p.w.Close() }

// comicInfo is the volume's ComicInfo.xml: the first chapter's (the manga's fields) without
// what's only the chapter's, and a bookmark where each chapter starts.
func (b VolumeBuild) comicInfo(m volfile.Manifest, covers, total int) ([]byte, error) {
	data := []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ComicInfo>\n</ComicInfo>")
	for _, c := range m.Chapters {
		if c.ComicInfo != "" {
			data = []byte(c.ComicInfo)
			break
		}
	}
	to := func(name, text string) ComicInfoField {
		return ComicInfoField{Name: name, Set: func(string) string { return text }}
	}
	volume := ""
	if b.WriteVolume && b.Volume == float32(int(b.Volume)) {
		volume = strconv.Itoa(int(b.Volume))
	}
	series := ""
	if len(b.Chapters) != 0 {
		series = b.Chapters[0].MangaTitle
	}
	data, err := setComicInfo(data, []ComicInfoField{
		to("Title", cmp.Or(b.Title, "Vol. "+stringutil.FormatFloat32(b.Volume))),
		{Name: "Series", Set: func(old string) string { return cmp.Or(old, series) }},
		// a number would make a reader take it for a chapter
		to("Number", ""), to("Volume", volume), to("PageCount", strconv.Itoa(total)), to("Web", ""), to("Pages", ""),
		{Name: "Notes", Set: func(string) string {
			return "Volume made by mangal of " + quantify(len(m.Chapters), "chapter", "chapters")
		}},
	})
	if err != nil {
		return nil, err
	}
	var marks bytes.Buffer
	marks.WriteString("  <Pages>\n")
	at := covers
	if at != 0 {
		marks.WriteString("    <Page Image=\"0\" Type=\"FrontCover\"/>\n")
	}
	for _, c := range m.Chapters {
		name := "Chapter " + stringutil.FormatFloat32(c.Number)
		if c.Title != "" && !OnlyNumber(c.Title, c.Number) {
			name += ": " + c.Title
		}
		fmt.Fprintf(&marks, "    <Page Image=\"%d\" Bookmark=\"", at)
		if err := xml.EscapeText(&marks, []byte(name)); err != nil {
			return nil, err
		}
		marks.WriteString("\"/>\n")
		at += c.Pages
	}
	marks.WriteString("  </Pages>\n")
	end := bytes.LastIndex(data, []byte("</ComicInfo>"))
	if end < 0 {
		return nil, errors.New("the ComicInfo.xml has no end")
	}
	return bytes.Join([][]byte{data[:end], data[end:]}, marks.Bytes()), nil
}

// BuildVolume writes the volume file in the trash batch, to be put in place by a journaled
// move (what an undo takes back). It's read back: a volume whose chapters can't be read is
// an error, before anything is moved.
func (f Files) BuildVolume(ctx context.Context, batch, mangaDir, name string, b VolumeBuild, onPage func(done, total int)) (staged string, m volfile.Manifest, err error) {
	staged, err = freeName(f.FS, inTrash(f.Root, filepath.Join(batch, "volumes"), filepath.Join(mangaDir, name)), false, nil)
	if err != nil {
		return "", m, err
	}
	if err := mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir); err != nil {
		return "", m, err
	}
	parts := staged + ".parts"
	defer f.FS.RemoveAll(parts)
	if err := b.edit(ctx, f, parts, onPage); err != nil {
		return "", m, fmt.Errorf("write %s: %w", name, err)
	}
	out, err := f.FS.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, f.Modes.File)
	if err != nil {
		return "", m, err
	}
	m, err = WriteVolume(ctx, f.FS, out, b, onPage)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil && (b.Format == libmangal.FormatCBZ || b.Format == libmangal.FormatZIP) {
		err = checkVolume(f.FS, staged, m)
	}
	if err != nil {
		_ = f.FS.Remove(staged)
		return "", m, fmt.Errorf("write %s: %w", name, err)
	}
	return staged, m, nil
}

// edit does the edits, each chapter's into a file of its own under dir: the volume is written
// from those.
func (b *VolumeBuild) edit(ctx context.Context, f Files, dir string, onPage func(done, total int)) error {
	if len(b.Edits) == 0 && (b.CoverEdit == nil || len(b.Covers) == 0) {
		return nil
	}
	if err := f.FS.MkdirAll(dir, f.Modes.Dir); err != nil {
		return err
	}
	step := func(_ string, done, total int) {
		if onPage != nil {
			onPage(done, total)
		}
	}
	b.edited = map[int]string{}
	for i, o := range b.Edits {
		to := filepath.Join(dir, strconv.Itoa(i)+".cbz")
		if _, err := Repack(ctx, f.FS, b.Chapters[i].Path, to, f.Modes.File, o, step); err != nil {
			return fmt.Errorf("chapter %s: %w", stringutil.FormatFloat32(b.Chapters[i].Chapter), err)
		}
		b.edited[i] = to
	}
	if b.CoverEdit == nil || len(b.Covers) == 0 {
		return nil
	}
	raw := filepath.Join(dir, "covers.cbz")
	if err := writeImages(f.FS, raw, f.Modes.File, b.Covers); err != nil {
		return fmt.Errorf("covers: %w", err)
	}
	b.covers = filepath.Join(dir, "covers done.cbz")
	if _, err := Repack(ctx, f.FS, raw, b.covers, f.Modes.File, *b.CoverEdit, step); err != nil {
		return fmt.Errorf("covers: %w", err)
	}
	return nil
}

// writeImages writes a CBZ of the image files, in order.
func writeImages(fsys afero.Fs, to string, mode os.FileMode, images []string) error {
	out, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	for i, img := range images {
		data, err := afero.ReadFile(fsys, img)
		if err == nil {
			var w io.Writer
			if w, err = zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%04d%s", i+1, strings.ToLower(filepath.Ext(img))), Method: zip.Store}); err == nil {
				_, err = w.Write(data)
			}
		}
		if err != nil {
			out.Close()
			return err
		}
	}
	return errors.Join(zw.Close(), out.Close())
}

// checkVolume reads every page of the volume file: the archive checks each one's sum.
func checkVolume(fsys afero.Fs, file string, m volfile.Manifest) error {
	for _, c := range m.Chapters {
		ch, err := pages.Open(fsys, filepath.Join(file, c.Name()))
		if err != nil {
			return err
		}
		if len(ch.Pages) != c.Pages {
			return fmt.Errorf("chapter %s has %d pages of %d", stringutil.FormatFloat32(c.Number), len(ch.Pages), c.Pages)
		}
		for i := range ch.Pages {
			r, _, err := ch.Read(i)
			if err != nil {
				return err
			}
			_, err = io.Copy(io.Discard, r)
			if closeErr := r.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return fmt.Errorf("chapter %s, page %d: %w", stringutil.FormatFloat32(c.Number), i+1, err)
			}
		}
	}
	return nil
}

// Near moves a staged file next to where it goes, hidden: when the trash is on another drive
// that's the copy, which can fail; putting it in place after is only a rename.
func (f Files) Near(ctx context.Context, staged, to string) (string, error) {
	near, err := freeName(f.FS, filepath.Join(filepath.Dir(to), "."+filepath.Base(to)+".part"), false, nil)
	if err != nil {
		return "", err
	}
	return near, f.Place(ctx, staged, near)
}

// Place moves a file within the library, journaled: never over another.
func (f Files) Place(ctx context.Context, from, to string) error {
	return moveFile(ctx, f.FS, f.Journal, from, to, f.Modes)
}

// TakeOut writes the packed chapter at from as a file of its own at to.
func (f Files) TakeOut(ctx context.Context, batch, from, to string) error {
	staged, err := freeName(f.FS, inTrash(f.Root, filepath.Join(batch, "taken out"), to), false, nil)
	if err != nil {
		return err
	}
	if err := mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir); err != nil {
		return err
	}
	if err := copyFile(f.FS, from, staged, f.Modes.File, nil); err != nil {
		_ = f.FS.Remove(staged)
		return fmt.Errorf("take out %s: %w", filepath.Base(from), err)
	}
	return f.Place(ctx, staged, to)
}

// WriteCopy puts data at to, staged in the trash batch first.
func (f Files) WriteCopy(ctx context.Context, batch string, data []byte, to string) error {
	staged, err := freeName(f.FS, inTrash(f.Root, filepath.Join(batch, "volumes"), to), false, nil)
	if err != nil {
		return err
	}
	if err := mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir); err != nil {
		return err
	}
	if err := afero.WriteFile(f.FS, staged, data, f.Modes.File); err != nil {
		return err
	}
	return f.Place(ctx, staged, to)
}

// TrashFile moves the file to the trash batch, if it's there.
func (f Files) TrashFile(ctx context.Context, batch, p string) error {
	return f.trashIfExists(ctx, batch, p)
}

// RemoveEmptyDir removes the folder when nothing is left in it.
func (f Files) RemoveEmptyDir(dir string) error {
	entries, err := afero.ReadDir(f.FS, dir)
	if err != nil || len(entries) != 0 {
		return nil
	}
	return removeDir(f.FS, f.Journal, dir)
}
