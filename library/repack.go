package library

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/gen2brain/vpx/webp"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// RepackFormats are the formats a repack writes. A PDF's pages can't be read back
// (pages.ErrNoPages): it's only read whole, never repacked again or compared.
var RepackFormats = []libmangal.Format{libmangal.FormatCBZ, libmangal.FormatZIP, libmangal.FormatTAR, libmangal.FormatTARGZ, libmangal.FormatEPUB, libmangal.FormatPDF}

// RepackOptions are what a repack does to a chapter (MANGA-102), in this order: pages
// removed, upscaled, spreads split, WebP, written as Format.
type RepackOptions struct {
	// Format is what the repack writes (RepackFormats), CBZ for 0.
	Format libmangal.Format
	// Remove are the pages (from 1, in reading order) left out.
	Remove []int
	// Insert are images put in as pages.
	Insert []PageInsert
	// Upscale, if set, upscales the pages in a folder under TempDir (mangal's cache).
	Upscale *Upscaler
	TempDir string
	// Split cuts the spreads (pages wider than tall) in two, the right half first when
	// RightToLeft: in the middle, or at the fold (findFold) with Fold. Taller pages
	// (webtoon strips) are never cut. RightToLeft is also an EPUB's page progression.
	Split       bool
	Fold        bool
	RightToLeft bool
	// WebP encodes the pages as WebP (Quality, libmangal.DefaultImageQuality for 0): a
	// page keeps its bytes when it's WebP already or the WebP isn't smaller, as downloads do.
	WebP    bool
	Quality int
	// Stream writes each page as it's made (libmangal's PageWriter) instead of holding them
	// all until the file is written: for chapters too big for memory. A PDF is still
	// written whole.
	Stream bool
}

// PageInsert is an image put in after the chapter's page After (from 1, 0 for in front).
type PageInsert struct {
	After int
	File  string
}

// Steps says what the options do to a chapter in format from (0 for any), as a version's
// steps: "removed 2 pages", "split 3 spreads (right to left)", "webp 90", "as ZIP".
func (o RepackOptions) Steps(spreads int, from libmangal.Format) []string {
	var steps []string
	if len(o.Remove) != 0 {
		steps = append(steps, "removed "+quantify(len(o.Remove), "page", "pages"))
	}
	if len(o.Insert) != 0 {
		steps = append(steps, "added "+quantify(len(o.Insert), "page", "pages"))
	}
	if o.Upscale != nil {
		steps = append(steps, o.Upscale.Step())
	}
	if o.Split && spreads != 0 {
		dir := "left to right"
		if o.RightToLeft {
			dir = "right to left"
		}
		if o.Fold {
			dir += ", at the fold"
		}
		steps = append(steps, fmt.Sprintf("split %s (%s)", quantify(spreads, "spread", "spreads"), dir))
	}
	if o.WebP {
		steps = append(steps, fmt.Sprintf("webp %d", o.quality()))
	}
	if from != 0 && o.format() != from {
		steps = append(steps, "as "+o.format().String())
	}
	return steps
}

func (o RepackOptions) format() libmangal.Format {
	if o.Format == 0 {
		return libmangal.FormatCBZ
	}
	return o.Format
}

func (o RepackOptions) quality() int {
	if o.Quality <= 0 || o.Quality > 100 {
		return libmangal.DefaultImageQuality
	}
	return o.Quality
}

func quantify(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// isSpread: a page wider than tall (the chapter info's spreads), never a webtoon strip.
func isSpread(p pages.Page) bool { return p.Width > p.Height && p.Height > 0 }

// RepackPlan is what a repack of a chapter would do, read from its pages' headers.
type RepackPlan struct {
	// Format is the chapter's.
	Format                  libmangal.Format
	Pages, Removed, Spreads int
	// Bad are pages to remove the chapter doesn't have.
	Bad []int
}

// PlanRepack reads the chapter's pages' headers for what the options would do to it.
func PlanRepack(fsys afero.Fs, path string, o RepackOptions) (RepackPlan, error) {
	ch, err := pages.Open(fsys, path)
	if err != nil {
		return RepackPlan{}, err
	}
	if len(ch.Pages) == 0 {
		return RepackPlan{}, fmt.Errorf("%s has no pages to repack (a %s)", filepath.Base(path), ch.Format)
	}
	p := RepackPlan{Format: ch.Format, Pages: len(ch.Pages)}
	removed := map[int]bool{}
	for _, n := range o.Remove {
		if n < 1 || n > len(ch.Pages) {
			p.Bad = append(p.Bad, n)
		} else if !removed[n] {
			removed[n] = true
			p.Removed++
		}
	}
	for _, in := range o.Insert {
		if in.After < 0 || in.After > len(ch.Pages) {
			p.Bad = append(p.Bad, in.After)
		}
	}
	if o.Split {
		ch.ReadDimensions()
		for i, pg := range ch.Pages {
			if !removed[i+1] && isSpread(pg) {
				p.Spreads++
			}
		}
	}
	return p, nil
}

// RightToLeft is whether the chapter's ComicInfo.xml says it reads right to left (Manga
// YesAndRightToLeft), false and not known when it doesn't say (no ComicInfo.xml, no Manga,
// or Unknown).
func RightToLeft(fsys afero.Fs, path, format string) (rtl, known bool) {
	data, ok, err := comicInfoData(fsys, storage.Download{Path: path, Format: format})
	if err != nil || !ok {
		return false, false
	}
	texts, err := comicInfoTexts(data)
	if err != nil {
		return false, false
	}
	switch texts["Manga"] {
	case "YesAndRightToLeft":
		return true, true
	case "Yes", "No":
		return false, true
	}
	return false, false
}

// RepackResult is what a repack wrote.
type RepackResult struct {
	Pages, Spreads int
	Steps          []string
}

// Repack writes the chapter at src as a new file at dst (never over a file) in the
// options' format, its pages changed as the options say. Its ComicInfo.xml (when it has
// one, a CBZ's or ZIP's) is copied with the new PageCount into a CBZ or ZIP, and is an
// EPUB's metadata; PDF, TAR and TARGZ carry none. onPage, if set, is told each page done
// of each step ("upscaling", "packing"). The pages are held in memory until written,
// unless o.Stream.
func Repack(ctx context.Context, fsys afero.Fs, src, dst string, mode os.FileMode, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
	ch, err := openRepack(fsys, src, o)
	if err != nil {
		return RepackResult{}, err
	}
	out, err := fsys.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return RepackResult{}, err
	}
	res, err := repackTo(ctx, fsys, ch, out, o, onPage)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = fsys.Remove(dst)
		return RepackResult{}, fmt.Errorf("repack %s: %w", filepath.Base(src), err)
	}
	return res, nil
}

func openRepack(fsys afero.Fs, src string, o RepackOptions) (*pages.Chapter, error) {
	ch, err := pages.Open(fsys, src)
	if err != nil {
		return nil, err
	}
	if len(ch.Pages) == 0 {
		return nil, fmt.Errorf("%s has no pages to repack (a %s)", filepath.Base(src), ch.Format)
	}
	if o.Split {
		ch.ReadDimensions()
	}
	return ch, nil
}

// repackTo writes the repacked chapter to w: page by page with o.Stream, else at once.
func repackTo(ctx context.Context, fsys afero.Fs, ch *pages.Chapter, w io.Writer, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
	if !o.Stream {
		r, err := repackPages(ctx, fsys, ch, o, onPage)
		if err != nil {
			return r.Result, err
		}
		err = r.Write(ctx, w)
		r.Release()
		return r.Result, err
	}
	wo, err := writeOptions(fsys, ch, repackCount(ch, o), o)
	if err != nil {
		return RepackResult{}, err
	}
	pw, err := libmangal.NewPageWriterContext(ctx, w, o.format(), wo)
	if err != nil {
		return RepackResult{}, err
	}
	res, err := repack(ctx, fsys, ch, o, onPage, pw.WritePage)
	if err != nil {
		_ = pw.Close()
		return res, err
	}
	return res, pw.Close()
}

// Repacked is a chapter repacked in memory, not written yet (a preview, or a repack
// that isn't streamed).
type Repacked struct {
	Pages  []libmangal.PageImage
	Format libmangal.Format
	Result RepackResult
	write  libmangal.WriteOptions
}

// RepackPages repacks the chapter at src in memory: its pages as o makes them, ready to
// be written (Repacked.Write) or shown.
func RepackPages(ctx context.Context, fsys afero.Fs, src string, o RepackOptions, onPage func(step string, done, total int)) (Repacked, error) {
	ch, err := openRepack(fsys, src, o)
	if err != nil {
		return Repacked{}, err
	}
	r, err := repackPages(ctx, fsys, ch, o, onPage)
	if err != nil {
		return Repacked{}, fmt.Errorf("repack %s: %w", filepath.Base(src), err)
	}
	return r, nil
}

func repackPages(ctx context.Context, fsys afero.Fs, ch *pages.Chapter, o RepackOptions, onPage func(step string, done, total int)) (Repacked, error) {
	r := Repacked{Format: o.format()}
	var err error
	r.Result, err = repack(ctx, fsys, ch, o, onPage, func(p libmangal.PageImage) error {
		r.Pages = append(r.Pages, p)
		return nil
	})
	if err != nil {
		r.Release()
		return r, err
	}
	r.write, err = writeOptions(fsys, ch, len(r.Pages), o)
	return r, err
}

// Write writes the pages as a chapter file to w.
func (r Repacked) Write(ctx context.Context, w io.Writer) error {
	return libmangal.WritePagesContext(ctx, w, r.Format, r.Pages, r.write)
}

// Size is the pages' bytes.
func (r Repacked) Size() int64 {
	var n int64
	for _, p := range r.Pages {
		n += int64(len(p.Image))
	}
	return n
}

// Release drops the pages so their memory can be collected, even while r is still
// referenced (a preview's entry).
func (r *Repacked) Release() {
	for i := range r.Pages {
		r.Pages[i].Image = nil
	}
	r.Pages = nil
}

// repackCount is how many pages a repack of ch makes: the kept ones, a spread two when
// split (its dimensions read: openRepack).
func repackCount(ch *pages.Chapter, o RepackOptions) int {
	n := len(o.Insert)
	for i, pg := range ch.Pages {
		switch {
		case slices.Contains(o.Remove, i+1):
		case o.Split && isSpread(pg):
			n += 2
		default:
			n++
		}
	}
	return n
}

// repack makes the chapter's pages as o says, giving each to emit as it's made (in order).
func repack(ctx context.Context, fsys afero.Fs, ch *pages.Chapter, o RepackOptions, onPage func(step string, done, total int), emit func(libmangal.PageImage) error) (RepackResult, error) {
	if onPage == nil {
		onPage = func(string, int, int) {}
	}
	var res RepackResult
	var up map[int]string
	if o.Upscale != nil {
		dir, err := upscaleDir(o.TempDir)
		if err != nil {
			return res, fmt.Errorf("upscale: %w", err)
		}
		defer os.RemoveAll(dir)
		if up, err = upscalePages(ctx, ch, dir, o, onPage); err != nil {
			return res, err
		}
	}
	insert := func(after int) error {
		for _, in := range o.Insert {
			if in.After != after {
				continue
			}
			data, err := afero.ReadFile(fsys, in.File)
			if err != nil {
				return fmt.Errorf("page to add: %w", err)
			}
			if o.WebP {
				data = toWebP(data, o.quality())
			}
			if err := emit(libmangal.PageImage{Image: data, Extension: pageExt(data, in.File)}); err != nil {
				return err
			}
			res.Pages++
		}
		return nil
	}
	if err := insert(0); err != nil {
		return res, err
	}
	for i, pg := range ch.Pages {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if slices.Contains(o.Remove, i+1) {
			if err := insert(i + 1); err != nil {
				return res, err
			}
			continue
		}
		data, err := readPage(ch, i, up)
		if err != nil {
			return res, fmt.Errorf("page %d: %w", i+1, err)
		}
		if o.Split && isSpread(pg) {
			halves, ext, err := splitPage(data, o)
			if err != nil {
				return res, fmt.Errorf("page %d: %w", i+1, err)
			}
			for _, h := range halves {
				if err := emit(libmangal.PageImage{Image: h, Extension: ext}); err != nil {
					return res, err
				}
				res.Pages++
			}
			res.Spreads++
		} else {
			if o.WebP {
				data = toWebP(data, o.quality())
			}
			if err := emit(libmangal.PageImage{Image: data, Extension: pageExt(data, pg.Name)}); err != nil {
				return res, err
			}
			res.Pages++
		}
		if err := insert(i + 1); err != nil {
			return res, err
		}
		onPage("packing", i+1, len(ch.Pages))
	}
	res.Steps = o.Steps(res.Spreads, ch.Format)
	return res, nil
}

// writeOptions are the chapter's ComicInfo.xml (a CBZ's or ZIP's) with PageCount set to
// count, kept as it is for a CBZ or ZIP and as an EPUB's metadata, and the EPUB's title and
// direction.
func writeOptions(fsys afero.Fs, ch *pages.Chapter, count int, o RepackOptions) (libmangal.WriteOptions, error) {
	wo := libmangal.WriteOptions{RightToLeft: o.RightToLeft, ComicInfoXMLOptions: metadata.ComicInfoXMLOptions{AddDate: true}}
	name := filepath.Base(ch.Path)
	wo.Title = strings.TrimSuffix(name, ch.Format.Extension())
	data, ok, err := comicInfoData(fsys, storage.Download{Path: ch.Path, Format: ch.Format.String()})
	if err != nil || !ok {
		return wo, err
	}
	if data, err = setComicInfo(data, []ComicInfoField{{Name: "PageCount", Set: func(string) string { return strconv.Itoa(count) }}}); err != nil {
		return wo, err
	}
	wo.ComicInfoXMLData = data
	if o.format() == libmangal.FormatEPUB {
		ci, err := metadata.ReadComicInfoXML(bytes.NewReader(data))
		if err != nil {
			return wo, err
		}
		wo.ComicInfoXML = &ci
		if ci.Title != "" {
			wo.Title = ci.Title
		}
	}
	return wo, nil
}

// readPage is the page's bytes: its upscaled file's when up has it.
func readPage(ch *pages.Chapter, i int, up map[int]string) ([]byte, error) {
	if f, ok := up[i]; ok {
		return os.ReadFile(f)
	}
	r, _, err := ch.Read(i)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

// upscalePages writes the pages kept to dir/in, runs the upscaler into dir/out and
// returns the upscaled file of each page (by index).
func upscalePages(ctx context.Context, ch *pages.Chapter, dir string, o RepackOptions, onPage func(step string, done, total int)) (map[int]string, error) {
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	for _, d := range []string{in, out} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return nil, fmt.Errorf("upscale: %w", err)
		}
	}
	names := map[int]string{}
	for i, pg := range ch.Pages {
		if slices.Contains(o.Remove, i+1) {
			continue
		}
		data, err := readPage(ch, i, nil)
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", i+1, err)
		}
		names[i] = fmt.Sprintf("%04d", i+1)
		if err := os.WriteFile(filepath.Join(in, names[i]+pageExt(data, pg.Name)), data, 0o600); err != nil {
			return nil, fmt.Errorf("upscale: %w", err)
		}
	}
	onPage("upscaling", 0, len(names))
	if err := o.Upscale.Run(ctx, in, out, len(names), func(done, total int) { onPage("upscaling", done, total) }); err != nil {
		return nil, err
	}
	up := map[int]string{}
	for i, name := range names {
		f, err := upscaled(out, name)
		if err != nil {
			return nil, fmt.Errorf("page %d: %w", i+1, err)
		}
		up[i] = f
	}
	return up, nil
}

// splitPage is the spread's halves in reading order, encoded as WebP (o.WebP), else as
// the page was (PNG for what Go can't encode).
func splitPage(data []byte, o RepackOptions) ([][]byte, string, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	b := img.Bounds()
	mid := b.Min.X + b.Dx()/2
	if o.Fold {
		mid = findFold(img)
	}
	left, right := crop(img, image.Rect(b.Min.X, b.Min.Y, mid, b.Max.Y)), crop(img, image.Rect(mid, b.Min.Y, b.Max.X, b.Max.Y))
	halves := []image.Image{left, right}
	if o.RightToLeft {
		halves = []image.Image{right, left}
	}
	var out [][]byte
	ext := ".png"
	buf := getBuffer()
	defer putBuffer(buf)
	for _, h := range halves {
		buf.Reset()
		switch {
		case o.WebP || format == "webp":
			err, ext = webp.Encode(buf, h, webp.EncodeOptions{Quality: o.quality(), Method: 4, Threads: 1}), ".webp"
		case format == "jpeg":
			err, ext = jpeg.Encode(buf, h, &jpeg.Options{Quality: o.quality()}), ".jpg"
		default:
			err = png.Encode(buf, h)
		}
		if err != nil {
			return nil, "", err
		}
		out = append(out, bytes.Clone(buf.Bytes()))
	}
	return out, ext, nil
}

// findFold is where a spread's pages meet: the middle of the most uniform run of columns
// (the gutter, white or dark) in the middle fifth, the middle itself when no column there
// is close to uniform (art across the fold).
func findFold(img image.Image) int {
	b := img.Bounds()
	mid := b.Min.X + b.Dx()/2
	span := b.Dx() / 10
	if span == 0 || b.Dy() == 0 {
		return mid
	}
	// a column's luma variance, its rows sampled
	step := max(1, b.Dy()/400)
	variance := func(x int) float64 {
		var sum, sq, n float64
		for y := b.Min.Y; y < b.Max.Y; y += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			l := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(bl)) / 257
			sum, sq, n = sum+l, sq+l*l, n+1
		}
		m := sum / n
		return sq/n - m*m
	}
	lo, hi := mid-span, mid+span
	v := make([]float64, hi-lo)
	best := -1
	for i := range v {
		v[i] = variance(lo + i)
		if best < 0 || v[i] < v[best] || v[i] == v[best] && abs(lo+i-mid) < abs(lo+best-mid) {
			best = i
		}
	}
	// a standard deviation over 8 (of 255) isn't a gutter
	if v[best] > 64 {
		return mid
	}
	// the cut goes in the middle of the gutter's run of columns as uniform
	near := func(i int) bool { return i >= 0 && i < len(v) && v[i] <= v[best]+4 }
	first, last := best, best
	for near(first - 1) {
		first--
	}
	for near(last + 1) {
		last++
	}
	return lo + (first+last+1)/2
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func crop(img image.Image, r image.Rectangle) image.Image {
	if s, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return s.SubImage(r)
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	return dst
}

// toWebP is the page as WebP when it's smaller (the download's conversion's rules), else
// as it is.
func toWebP(data []byte, quality int) []byte {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format == "webp" {
		return data
	}
	buf := getBuffer()
	defer putBuffer(buf)
	if err := webp.Encode(buf, img, webp.EncodeOptions{Quality: quality, Method: 4, Threads: 1}); err != nil || buf.Len() >= len(data) {
		return data
	}
	return bytes.Clone(buf.Bytes())
}

// encodeBuffers are the pages' encode buffers, reused: an upscaled page's grow to MBs.
var encodeBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func getBuffer() *bytes.Buffer { return encodeBuffers.Get().(*bytes.Buffer) }

// putBuffer gives buf back for reuse, unless it grew past 64 MB (not kept around).
func putBuffer(buf *bytes.Buffer) {
	if buf.Cap() > 64<<20 {
		return
	}
	buf.Reset()
	encodeBuffers.Put(buf)
}

// pageExt is the extension of the page's data: its format's, else the name's.
func pageExt(data []byte, name string) string {
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if format == "jpeg" {
			return ".jpg"
		}
		return "." + format
	}
	return strings.ToLower(filepath.Ext(name))
}

// RepackVersion repacks the chapter at src into the manga's VersionsDir as name, written
// in the trash batch first so the journaled move is what undo takes back.
func (f Files) RepackVersion(ctx context.Context, batch, src, mangaDir, name string, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
	staged, err := f.stageVersion(batch, mangaDir, name)
	if err != nil {
		return RepackResult{}, err
	}
	res, err := Repack(ctx, f.FS, src, staged, f.Modes.File, o, onPage)
	if err != nil {
		return res, err
	}
	return res, f.KeepVersion(ctx, staged, mangaDir, name)
}

// KeepRepacked writes a chapter repacked in memory into the manga's VersionsDir as
// name, written in the trash batch first so the journaled move is what undo takes back.
func (f Files) KeepRepacked(ctx context.Context, batch, mangaDir, name string, r Repacked) error {
	staged, err := f.stageVersion(batch, mangaDir, name)
	if err != nil {
		return err
	}
	out, err := f.FS.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, f.Modes.File)
	if err != nil {
		return err
	}
	err = r.Write(ctx, out)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = f.FS.Remove(staged)
		return err
	}
	return f.KeepVersion(ctx, staged, mangaDir, name)
}

// stageVersion is a free path for the version name in the trash batch, its folder made.
func (f Files) stageVersion(batch, mangaDir, name string) (string, error) {
	staged, err := freeName(f.FS, inTrash(f.Root, filepath.Join(batch, "repack"), filepath.Join(mangaDir, name)), false, nil)
	if err != nil {
		return "", err
	}
	return staged, mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir)
}

// TrashVersion moves a version's file to the trash batch.
func (f Files) TrashVersion(ctx context.Context, batch, mangaDir string, v storage.Version) error {
	return f.trashIfExists(ctx, batch, VersionPath(mangaDir, v))
}

// NewTrashBatch is a new trash batch's name.
func NewTrashBatch() string { return newTrashBatch() }
