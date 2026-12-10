package library

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// ChapterTitles are the titles of the chapters by number: of several with a number (one
// per scanlation group), the first with a title that says more than its number
// ("Chapter 1"), else the first with one.
func ChapterTitles(chapters []mangadata.Chapter) map[float32]string {
	titles := map[float32]string{}
	for _, c := range chapters {
		info := c.Info()
		if t, ok := titles[info.Number]; info.Title != "" && (!ok || onlyNumber(t, info.Number) && !onlyNumber(info.Title, info.Number)) {
			titles[info.Number] = info.Title
		}
	}
	return titles
}

// "Chapter 1", "Ch.1", "# 1", "Capítulo 1", "Глава 1", "第1話", "1화", "1"
var numberTitle = regexp.MustCompile(`(?i)^(?:(?:chapter|chap|ch|episode|ep|capítulo|capitulo|capitolo|cap|chapitre|kapitel|kap|rozdział|bölüm|chương|глава|розділ|第)\.?)?\s*#?\s*([0-9]+(?:\.[0-9]+)?)\s*(?:話|话|章|화|회)?\s*[:.\-–—]?$`)

// onlyNumber is true for a title that's only the chapter's number ("Chapter 1", "Ch. 1").
func onlyNumber(title string, number float32) bool {
	m := numberTitle.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return false
	}
	n, err := strconv.ParseFloat(m[1], 32)
	return err == nil && float32(n) == number
}

// retitles is true when title replaces current, the chapter's title: a title that's only
// the number never replaces one that says more.
func retitles(current, title string, number float32) bool {
	if title == "" || title == current {
		return false
	}
	return current == "" || onlyNumber(current, number) || !onlyNumber(title, number)
}

// Retitler gives the downloaded chapters of a library manga the titles another source has
// for their numbers: the files get the names the chapter name template gives them and,
// zips with a ComicInfo.xml, its Title.
type Retitler struct {
	Files
	Loaders []libmangal.ProviderLoader
	// ChapterName is the chapter name template.
	ChapterName func(libmangal.ProviderInfo, mangadata.Chapter) string
}

// Retitle is a downloaded chapter's new title.
type Retitle struct {
	Download storage.Download
	Title    string
	// To is the file's new path, Download.Path when its name stays.
	To string
	// ComicInfo is set when the file's ComicInfo.xml gets the title too.
	ComicInfo bool
	// Skip is why it isn't retitled.
	Skip string
}

// RetitlePlan is what retitling a library manga's chapters does.
type RetitlePlan struct {
	Manga storage.Manga
	// From is the provider's manga the titles are from.
	From     storage.Source
	Retitles []Retitle
	// Unmatched are the downloads without a title for their number.
	Unmatched []storage.Download
}

// PlanRetitle plans giving the manga's downloads the titles (by chapter number) of the
// provider's manga from: those whose title is another one.
func (r Retitler) PlanRetitle(m storage.Manga, from storage.Source, titles map[float32]string) (RetitlePlan, error) {
	if r.ChapterName == nil {
		return RetitlePlan{}, errors.New("no chapter name template")
	}
	plan := RetitlePlan{Manga: m, From: from}
	downloads, err := r.Library.Downloads(m.ID)
	if err != nil {
		return plan, err
	}
	taken := map[string]bool{}
	for _, dl := range downloads {
		title := titles[dl.Chapter]
		if title == "" {
			plan.Unmatched = append(plan.Unmatched, dl)
			continue
		}
		if !retitles(dl.ChapterTitle, title, dl.Chapter) {
			continue
		}
		rt := Retitle{Download: dl, Title: title, To: dl.Path}
		renamed := dl
		renamed.ChapterTitle = title
		if name := chapterFileName(r.ChapterName, r.Loaders, renamed); name != "" {
			rt.To = filepath.Join(filepath.Dir(dl.Path), name)
		}
		if exists, err := afero.Exists(r.FS, dl.Path); err != nil {
			return plan, err
		} else if !exists {
			rt.Skip = "the file is missing (mangal library scan)"
			plan.Retitles = append(plan.Retitles, rt)
			continue
		}
		if rt.To != dl.Path {
			switch exists, err := afero.Exists(r.FS, rt.To); {
			case err != nil:
				return plan, err
			case exists && !sameFile(r.FS, dl.Path, rt.To):
				rt.Skip = "a file of that name exists"
			case taken[rt.To]:
				rt.Skip = "another chapter gets that name"
			}
			taken[rt.To] = true
		}
		if rt.ComicInfo, err = hasComicInfo(r.FS, dl); err != nil {
			return plan, err
		}
		plan.Retitles = append(plan.Retitles, rt)
	}
	return plan, nil
}

// ToDo are the retitles not skipped.
func (p RetitlePlan) ToDo() []Retitle {
	return slices.DeleteFunc(slices.Clone(p.Retitles), func(r Retitle) bool { return r.Skip != "" })
}

// Lines describe the plan.
func (p RetitlePlan) Lines() []string {
	var lines []string
	for _, r := range p.Retitles {
		lines = append(lines, r.Line())
		if r.To != r.Download.Path {
			lines = append(lines, fmt.Sprintf("  %s -> %s", filepath.Base(r.Download.Path), filepath.Base(r.To)))
		}
	}
	if len(p.Unmatched) != 0 {
		var numbers []string
		for _, dl := range p.Unmatched {
			n := stringutil.FormatFloat32(dl.Chapter)
			if !slices.Contains(numbers, n) {
				numbers = append(numbers, n)
			}
		}
		lines = append(lines, fmt.Sprintf("no title for chapters %s", strings.Join(numbers, ", ")))
	}
	return lines
}

// Line describes the retitle.
func (r Retitle) Line() string {
	line := fmt.Sprintf("%s (%s): %q -> %q", stringutil.FormatFloat32(r.Download.Chapter), r.Download.Format, r.Download.ChapterTitle, r.Title)
	switch {
	case r.Skip != "":
		line += ", skipped: " + r.Skip
	case r.ComicInfo:
		line += ", ComicInfo.xml too"
	}
	return line
}

// ApplyRetitleContext retitles the planned chapters, each one whole or not at all: a zip
// with a ComicInfo.xml is written anew, the original goes to the trash. onDone (may be
// nil) is told each retitle's index in plan.ToDo() and its error; it stops when ctx is
// done.
func (r Retitler) ApplyRetitleContext(ctx context.Context, plan RetitlePlan, onDone func(i int, err error)) error {
	todo := plan.ToDo()
	batch := newTrashBatch()
	for i, rt := range todo {
		if err := ctx.Err(); err != nil {
			return err
		}
		report(r.OnProgress, Progress{Message: "retitling", Done: i + 1, Total: len(todo), Item: rt.Title})
		err := r.retitle(ctx, batch, rt, plan.From)
		if onDone != nil {
			onDone(i, err)
		}
	}
	return nil
}

// retitle retitles one chapter, moving back what it moved when it fails.
func (r Retitler) retitle(ctx context.Context, batch string, rt Retitle, src storage.Source) error {
	from := rt.Download.Path
	var undo []func() error
	fail := func(err error) error {
		for _, u := range slices.Backward(undo) {
			if uErr := u(); uErr != nil {
				return fmt.Errorf("%w (and moving it back: %w)", err, uErr)
			}
		}
		return err
	}
	mv := func(a, b string) error {
		// only the case changes, on a case-insensitive filesystem
		if sameFile(r.FS, a, b) {
			return renameCase(r.FS, r.Journal, a, b)
		}
		return moveFile(ctx, r.FS, r.Journal, a, b, r.Modes)
	}
	move := func(a, b string) error {
		if err := mv(a, b); err != nil {
			return err
		}
		undo = append(undo, func() error { return mv(b, a) })
		return nil
	}
	if rt.ComicInfo {
		// written in the trash: undoing the retitle moves it back there
		staged, err := freeName(r.FS, inTrash(r.Root, filepath.Join(batch, "retitled"), rt.To), false, nil)
		if err != nil {
			return err
		}
		if err := mkdirAll(r.FS, r.Journal, filepath.Dir(staged), r.Modes.Dir); err != nil {
			return err
		}
		dl := rt.Download
		origin := Origin{Provider: dl.Provider, MangaID: dl.MangaID, ChapterURL: dl.ChapterURL, TitleProvider: src.Provider, TitleMangaID: src.MangaID}
		if err := writeRetitledZip(r.FS, from, staged, rt.Title, origin, r.Modes.File); err != nil {
			return errors.Join(err, removeIfExists(r.FS, staged))
		}
		trashed, err := freeName(r.FS, inTrash(r.Root, batch, from), false, nil)
		if err != nil {
			return errors.Join(err, r.FS.Remove(staged))
		}
		if err := move(from, trashed); err != nil {
			return errors.Join(err, r.FS.Remove(staged))
		}
		if err := move(staged, rt.To); err != nil {
			return fail(errors.Join(err, r.FS.Remove(staged)))
		}
	} else if rt.To != from {
		if err := move(from, rt.To); err != nil {
			return err
		}
	}
	var h FileHash
	if rt.ComicInfo {
		var err error
		if h, err = HashFile(r.FS, rt.To); err != nil {
			return fail(err)
		}
	}
	if err := r.Library.Retitle(from, rt.To, rt.Title, src); err != nil {
		return fail(err)
	}
	if rt.ComicInfo {
		return r.Library.SetHash(rt.To, h.Hash, h.Size, h.MTime, time.Time{})
	}
	return nil
}

func removeIfExists(fsys afero.Fs, path string) error {
	if err := fsys.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// hasComicInfo is true when the download is a zip with a ComicInfo.xml.
func hasComicInfo(fsys afero.Fs, dl storage.Download) (bool, error) {
	if dl.Format != libmangal.FormatCBZ.String() && dl.Format != libmangal.FormatZIP.String() {
		return false, nil
	}
	f, err := fsys.Open(dl.Path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		// not a zip after all: only renamed
		return false, nil
	}
	return slices.ContainsFunc(zr.File, func(f *zip.File) bool { return f.Name == metadata.FilenameComicInfoXML }), nil
}

// writeRetitledZip writes the zip from to the new file to, its ComicInfo.xml's Title set
// to title and its Notes line to the origin's: the other entries are copied as they are,
// not recompressed.
func writeRetitledZip(fsys afero.Fs, from, to, title string, origin Origin, mode os.FileMode) error {
	in, err := fsys.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(in, info.Size())
	if err != nil {
		return fmt.Errorf("read %s: %w", from, err)
	}
	out, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	err = copyRetitled(zr, zw, title, origin)
	if err == nil {
		err = zw.Close()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", to, err)
	}
	return nil
}

func copyRetitled(zr *zip.Reader, zw *zip.Writer, title string, origin Origin) error {
	for _, f := range zr.File {
		if f.Name != metadata.FilenameComicInfoXML {
			if err := zw.Copy(f); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if data, err = setComicInfoElement(data, "Title", func(string) string { return title }, nil); err != nil {
			return err
		}
		setNotes := func(notes string) string { return SetNotesLine(notes, origin) }
		if data, err = setComicInfoElement(data, "Notes", setNotes, beforeNotes); err != nil {
			return err
		}
		fh := f.FileHeader
		fh.CRC32, fh.CompressedSize64, fh.UncompressedSize64 = 0, 0, 0
		w, err := zw.CreateHeader(&fh)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	return zw.SetComment(zr.Comment)
}

// beforeNotes are the ComicInfo.xml schema's elements before Notes.
var beforeNotes = []string{"Title", "Series", "Number", "Count", "Volume", "AlternateSeries", "AlternateNumber", "AlternateCount", "Summary"}

// setComicInfoElement is the ComicInfo.xml with the text of its element name set to
// set(its text), the rest byte for byte (a read and Marshal would drop what libmangal
// doesn't know or write): a missing element is added after the last of after there is,
// else first.
func setComicInfoElement(data []byte, name string, set func(string) string, after []string) ([]byte, error) {
	read := func(err error) error { return fmt.Errorf("read %s: %w", metadata.FilenameComicInfoXML, err) }
	elem := func(text string) ([]byte, error) {
		var b bytes.Buffer
		fmt.Fprintf(&b, "<%s>", name)
		err := xml.EscapeText(&b, []byte(set(text)))
		fmt.Fprintf(&b, "</%s>", name)
		return b.Bytes(), err
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	rootEnd, afterEnd := int64(-1), int64(-1)
	for {
		start := d.InputOffset()
		tok, err := d.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, read(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				rootEnd = d.InputOffset()
			}
			if depth != 2 {
				continue
			}
			var text strings.Builder
			for depth > 1 {
				tok, err := d.RawToken()
				if err != nil {
					return nil, read(err)
				}
				switch tok := tok.(type) {
				case xml.StartElement:
					depth++
				case xml.EndElement:
					depth--
				case xml.CharData:
					if depth == 2 {
						text.Write(tok)
					}
				}
			}
			switch {
			case t.Name.Local == name:
				e, err := elem(text.String())
				if err != nil {
					return nil, err
				}
				return slices.Concat(data[:start], e, data[d.InputOffset():]), nil
			case slices.Contains(after, t.Name.Local):
				afterEnd = d.InputOffset()
			}
		case xml.EndElement:
			depth--
		}
	}
	if rootEnd < 0 {
		return nil, fmt.Errorf("%s has no root element", metadata.FilenameComicInfoXML)
	}
	at := rootEnd
	if afterEnd >= 0 {
		at = afterEnd
	}
	e, err := elem("")
	if err != nil {
		return nil, err
	}
	// indented as libmangal writes it
	return slices.Concat(data[:at], []byte("\n  "), e, data[at:]), nil
}
