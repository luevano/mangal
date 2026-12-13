package library

import (
	"archive/zip"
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

	"github.com/gen2brain/vpx/webp"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// RepackOptions are what a repack does to a chapter (MANGA-102), in this order: pages
// removed, upscaled, spreads split, WebP.
type RepackOptions struct {
	// Remove are the pages (from 1, in reading order) left out.
	Remove []int
	// Upscale, if set, upscales the pages in a folder under TempDir (mangal's cache).
	Upscale *Upscaler
	TempDir string
	// Split cuts the spreads (pages wider than tall) in two, the right half first when
	// RightToLeft.
	Split       bool
	RightToLeft bool
	// WebP encodes the pages as WebP (Quality, libmangal.DefaultImageQuality for 0): a
	// page keeps its bytes when it's WebP already or the WebP isn't smaller, as downloads do.
	WebP    bool
	Quality int
}

// Steps says what the options do, as a version's steps: "removed 2 pages", "split 3
// spreads (right to left)", "webp 90".
func (o RepackOptions) Steps(spreads int) []string {
	var steps []string
	if len(o.Remove) != 0 {
		steps = append(steps, "removed "+quantify(len(o.Remove), "page", "pages"))
	}
	if o.Upscale != nil {
		steps = append(steps, o.Upscale.Step())
	}
	if o.Split && spreads != 0 {
		dir := "left to right"
		if o.RightToLeft {
			dir = "right to left"
		}
		steps = append(steps, fmt.Sprintf("split %s (%s)", quantify(spreads, "spread", "spreads"), dir))
	}
	if o.WebP {
		steps = append(steps, fmt.Sprintf("webp %d", o.quality()))
	}
	return steps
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

// isSpread: a page wider than tall (the chapter info's spreads).
func isSpread(p pages.Page) bool { return p.Width > p.Height && p.Height > 0 }

// RepackPlan is what a repack of a chapter would do, read from its pages' headers.
type RepackPlan struct {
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
	p := RepackPlan{Pages: len(ch.Pages)}
	removed := map[int]bool{}
	for _, n := range o.Remove {
		if n < 1 || n > len(ch.Pages) {
			p.Bad = append(p.Bad, n)
		} else if !removed[n] {
			removed[n] = true
			p.Removed++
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

// Repack writes the chapter at src as a new CBZ at dst (never over a file), its pages
// changed as the options say and its ComicInfo.xml (when it has one) copied with the new
// PageCount. onPage, if set, is told each page done of each step ("upscaling", "packing").
func Repack(ctx context.Context, fsys afero.Fs, src, dst string, mode os.FileMode, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
	ch, err := pages.Open(fsys, src)
	if err != nil {
		return RepackResult{}, err
	}
	if len(ch.Pages) == 0 {
		return RepackResult{}, fmt.Errorf("%s has no pages to repack (a %s)", filepath.Base(src), ch.Format)
	}
	if o.Split {
		ch.ReadDimensions()
	}
	out, err := fsys.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return RepackResult{}, err
	}
	res, err := repack(ctx, fsys, ch, out, o, onPage)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = fsys.Remove(dst)
		return RepackResult{}, fmt.Errorf("repack %s: %w", filepath.Base(src), err)
	}
	return res, nil
}

func repack(ctx context.Context, fsys afero.Fs, ch *pages.Chapter, out io.Writer, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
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
	zw := zip.NewWriter(out)
	n := 0
	add := func(data []byte, ext string) error {
		n++
		w, err := zw.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%04d%s", n, ext), Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	for i, pg := range ch.Pages {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if slices.Contains(o.Remove, i+1) {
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
				if err := add(h, ext); err != nil {
					return res, err
				}
			}
			res.Spreads++
		} else {
			if o.WebP {
				data = toWebP(data, o.quality())
			}
			if err := add(data, pageExt(data, pg.Name)); err != nil {
				return res, err
			}
		}
		onPage("packing", i+1, len(ch.Pages))
	}
	if err := copyComicInfo(fsys, ch, zw, n); err != nil {
		return res, err
	}
	res.Pages, res.Steps = n, o.Steps(res.Spreads)
	return res, zw.Close()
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
	left, right := crop(img, image.Rect(b.Min.X, b.Min.Y, mid, b.Max.Y)), crop(img, image.Rect(mid, b.Min.Y, b.Max.X, b.Max.Y))
	halves := []image.Image{left, right}
	if o.RightToLeft {
		halves = []image.Image{right, left}
	}
	var out [][]byte
	ext := ".png"
	for _, h := range halves {
		var buf bytes.Buffer
		switch {
		case o.WebP || format == "webp":
			err, ext = webp.Encode(&buf, h, webp.EncodeOptions{Quality: o.quality(), Method: 4, Threads: 1}), ".webp"
		case format == "jpeg":
			err, ext = jpeg.Encode(&buf, h, &jpeg.Options{Quality: o.quality()}), ".jpg"
		default:
			err = png.Encode(&buf, h)
		}
		if err != nil {
			return nil, "", err
		}
		out = append(out, buf.Bytes())
	}
	return out, ext, nil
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
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, webp.EncodeOptions{Quality: quality, Method: 4, Threads: 1}); err != nil || buf.Len() >= len(data) {
		return data
	}
	return buf.Bytes()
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

// copyComicInfo writes the chapter's ComicInfo.xml (a zip's) with PageCount set to pages.
func copyComicInfo(fsys afero.Fs, ch *pages.Chapter, zw *zip.Writer, count int) error {
	data, ok, err := comicInfoData(fsys, storage.Download{Path: ch.Path, Format: ch.Format.String()})
	if err != nil || !ok {
		return err
	}
	if data, err = setComicInfo(data, []ComicInfoField{{Name: "PageCount", Set: func(string) string { return strconv.Itoa(count) }}}); err != nil {
		return err
	}
	w, err := zw.Create(metadata.FilenameComicInfoXML)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// RepackVersion repacks the chapter at src into the manga's VersionsDir as name, written
// in the trash batch first so the journaled move is what undo takes back.
func (f Files) RepackVersion(ctx context.Context, batch, src, mangaDir, name string, o RepackOptions, onPage func(step string, done, total int)) (RepackResult, error) {
	staged, err := freeName(f.FS, inTrash(f.Root, filepath.Join(batch, "repack"), filepath.Join(mangaDir, name)), false, nil)
	if err != nil {
		return RepackResult{}, err
	}
	if err := mkdirAll(f.FS, f.Journal, filepath.Dir(staged), f.Modes.Dir); err != nil {
		return RepackResult{}, err
	}
	res, err := Repack(ctx, f.FS, src, staged, f.Modes.File, o, onPage)
	if err != nil {
		return res, err
	}
	return res, f.KeepVersion(ctx, staged, mangaDir, name)
}

// TrashVersion moves a version's file to the trash batch.
func (f Files) TrashVersion(ctx context.Context, batch, mangaDir string, v storage.Version) error {
	return f.trashIfExists(ctx, batch, VersionPath(mangaDir, v))
}

// NewTrashBatch is a new trash batch's name.
func NewTrashBatch() string { return newTrashBatch() }
