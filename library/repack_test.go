package library

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func pngPage(t *testing.T, w, h int, left, right color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			c := left
			if x >= w/2 {
				c = right
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestRepack(t *testing.T) {
	fsys := afero.NewMemMapFs()
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, p := range [][]byte{pngPage(t, 40, 60, red, red), pngPage(t, 40, 60, blue, blue), pngPage(t, 120, 60, red, blue)} {
		w, _ := zw.Create(string(rune('a'+i)) + ".png")
		_, _ = w.Write(p)
	}
	w, _ := zw.Create("ComicInfo.xml")
	_, _ = w.Write([]byte("<ComicInfo><Title>x</Title><PageCount>3</PageCount><Manga>YesAndRightToLeft</Manga></ComicInfo>"))
	_ = zw.Close()
	_ = afero.WriteFile(fsys, "/m/1.cbz", b.Bytes(), 0o644)

	if rtl, known := RightToLeft(fsys, "/m/1.cbz", "CBZ"); !rtl || !known {
		t.Errorf("rtl %v %v", rtl, known)
	}
	o := RepackOptions{Remove: []int{2}, Split: true, RightToLeft: true}
	plan, err := PlanRepack(fsys, "/m/1.cbz", o)
	if err != nil || plan.Pages != 3 || plan.Removed != 1 || plan.Spreads != 1 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	res, err := Repack(context.Background(), fsys, "/m/1.cbz", "/m/new.cbz", 0o644, o, nil)
	if err != nil || res.Pages != 3 || res.Spreads != 1 {
		t.Fatalf("repack %+v %v", res, err)
	}
	if want := []string{"removed 1 page", "split 1 spread (right to left)"}; !slices.Equal(res.Steps, want) {
		t.Errorf("steps %q", res.Steps)
	}
	data, _ := afero.ReadFile(fsys, "/m/new.cbz")
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var colors []color.Color
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, _ := f.Open()
		body, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "ComicInfo.xml" {
			if !bytes.Contains(body, []byte("<PageCount>3</PageCount>")) {
				t.Errorf("comicinfo %s", body)
			}
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(body))
		if err != nil {
			t.Fatal(f.Name, err)
		}
		colors = append(colors, img.At(img.Bounds().Min.X, img.Bounds().Min.Y))
	}
	if !slices.Equal(names, []string{"0001.png", "0002.png", "0003.png", "ComicInfo.xml"}) {
		t.Errorf("names %q", names)
	}
	// page 1 red, then the spread's right (blue) half first
	r := func(c color.Color) uint32 { r, _, _, _ := c.RGBA(); return r }
	if len(colors) != 3 || r(colors[0]) == 0 || r(colors[1]) != 0 || r(colors[2]) == 0 {
		t.Errorf("colors %v", colors)
	}
	if _, err := Repack(context.Background(), fsys, "/m/1.cbz", "/m/new.cbz", 0o644, o, nil); err == nil {
		t.Error("wrote over a file")
	}
	// webp
	res, err = Repack(context.Background(), fsys, "/m/1.cbz", "/m/webp.cbz", 0o644, RepackOptions{WebP: true, Quality: 50}, nil)
	if err != nil || res.Pages != 3 || !slices.Equal(res.Steps, []string{"webp 50"}) {
		t.Errorf("webp %+v %v", res, err)
	}
}

func TestRepackFormats(t *testing.T) {
	fsys := afero.NewMemMapFs()
	red := color.RGBA{255, 0, 0, 255}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, p := range [][]byte{pngPage(t, 40, 60, red, red), pngPage(t, 40, 60, red, red)} {
		w, _ := zw.Create(string(rune('a'+i)) + ".png")
		_, _ = w.Write(p)
	}
	w, _ := zw.Create("ComicInfo.xml")
	_, _ = w.Write([]byte("<ComicInfo><Title>Ch One</Title><PageCount>2</PageCount></ComicInfo>"))
	_ = zw.Close()
	_ = afero.WriteFile(fsys, "/m/1.cbz", b.Bytes(), 0o644)
	for _, f := range RepackFormats {
		dst := "/m/out" + f.Extension()
		res, err := Repack(context.Background(), fsys, "/m/1.cbz", dst, 0o644, RepackOptions{Format: f, RightToLeft: true}, nil)
		if err != nil || res.Pages != 2 {
			t.Fatalf("%s: %+v %v", f, res, err)
		}
		var want []string
		if f != libmangal.FormatCBZ {
			want = []string{"as " + f.String()}
		}
		if !slices.Equal(res.Steps, want) {
			t.Errorf("%s: steps %q", f, res.Steps)
		}
		ch, err := pages.Open(fsys, dst)
		if err != nil || ch.Format != f {
			t.Fatalf("%s: %+v %v", f, ch, err)
		}
		// ComicInfo.xml only where mangal reads it back (a zip), as a page it'd be skipped
		_, ok, err := comicInfoData(fsys, storage.Download{Path: dst, Format: f.String()})
		if err != nil || ok != (f == libmangal.FormatCBZ || f == libmangal.FormatZIP) {
			t.Errorf("%s: comicinfo %v %v", f, ok, err)
		}
		// an EPUB has the ComicInfo.xml's metadata in its package document
		if f == libmangal.FormatEPUB {
			data, _ := afero.ReadFile(fsys, dst)
			zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			opf, _ := zr.Open("OEBPS/content.opf")
			x, _ := io.ReadAll(opf)
			if !bytes.Contains(x, []byte("<dc:title>Ch One</dc:title>")) || !bytes.Contains(x, []byte(`page-progression-direction="rtl"`)) {
				t.Errorf("EPUB package:\n%s", x)
			}
		}
		// a PDF's pages aren't read back, only the file
		if f == libmangal.FormatPDF {
			if data, _ := afero.ReadFile(fsys, dst); !bytes.HasPrefix(data, []byte("%PDF-")) {
				t.Errorf("PDF: not a PDF")
			}
		} else if len(ch.Pages) != 2 {
			t.Errorf("%s: %d pages", f, len(ch.Pages))
		}
	}
	// a PDF has nothing to repack again
	if _, err := Repack(context.Background(), fsys, "/m/out.pdf", "/m/again.cbz", 0o644, RepackOptions{}, nil); err == nil {
		t.Error("repacked a PDF")
	}
}

// spreadWithGutter is a w x h spread of noise with a white gutter of width g at x.
func spreadWithGutter(w, h, x, g int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w {
		for j := range h {
			c := color.RGBA{uint8(i * 37 % 251), uint8(j * 91 % 241), uint8((i + j) * 13 % 239), 255}
			if i >= x && i < x+g {
				c = color.RGBA{255, 255, 255, 255}
			}
			img.Set(i, j, c)
		}
	}
	return img
}

func TestFindFold(t *testing.T) {
	// the gutter off the middle: cut in its middle
	if got := findFold(spreadWithGutter(200, 100, 104, 6)); got != 107 {
		t.Errorf("fold %d, want 107", got)
	}
	// no gutter (art across the fold): the middle
	if got := findFold(spreadWithGutter(200, 100, 0, 0)); got != 100 {
		t.Errorf("no gutter %d, want 100", got)
	}
	// a gutter outside the middle fifth is the art's, not the fold
	if got := findFold(spreadWithGutter(200, 100, 40, 6)); got != 100 {
		t.Errorf("far gutter %d, want 100", got)
	}
}

func TestSplitSkipsStrips(t *testing.T) {
	// a webtoon strip (taller than wide) is never a spread
	if isSpread(pages.Page{Width: 800, Height: 12000}) || isSpread(pages.Page{Width: 60, Height: 60}) {
		t.Error("strip or square split")
	}
	if !isSpread(pages.Page{Width: 120, Height: 60}) {
		t.Error("spread not split")
	}
}

// pagesOf are the chapter file's pages' bytes.
func pagesOf(t *testing.T, fsys afero.Fs, path string) [][]byte {
	t.Helper()
	ch, err := pages.Open(fsys, path)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for i := range ch.Pages {
		r, _, err := ch.Read(i)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r)
		r.Close()
		out = append(out, data)
	}
	return out
}

func TestRepackStream(t *testing.T) {
	fsys := afero.NewMemMapFs()
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, p := range [][]byte{pngPage(t, 40, 60, red, red), pngPage(t, 120, 60, red, blue), pngPage(t, 40, 60, blue, blue)} {
		w, _ := zw.Create(string(rune('a'+i)) + ".png")
		_, _ = w.Write(p)
	}
	w, _ := zw.Create("ComicInfo.xml")
	_, _ = w.Write([]byte("<ComicInfo><Title>Ch One</Title><PageCount>3</PageCount></ComicInfo>"))
	_ = zw.Close()
	_ = afero.WriteFile(fsys, "/m/1.cbz", b.Bytes(), 0o644)

	for _, f := range []libmangal.Format{libmangal.FormatCBZ, libmangal.FormatTARGZ, libmangal.FormatEPUB} {
		o := RepackOptions{Format: f, Split: true, WebP: true, Remove: []int{3}}
		memory, streamed := "/m/memory"+f.Extension(), "/m/streamed"+f.Extension()
		want, err := Repack(context.Background(), fsys, "/m/1.cbz", memory, 0o644, o, nil)
		if err != nil {
			t.Fatal(err)
		}
		o.Stream = true
		got, err := Repack(context.Background(), fsys, "/m/1.cbz", streamed, 0o644, o, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Pages != 3 || got.Pages != want.Pages || !slices.Equal(got.Steps, want.Steps) {
			t.Errorf("%s: streamed %+v, in memory %+v", f, got, want)
		}
		if a, b := pagesOf(t, fsys, streamed), pagesOf(t, fsys, memory); !slices.EqualFunc(a, b, bytes.Equal) || len(a) != 3 {
			t.Errorf("%s: the streamed pages differ from the ones made in memory", f)
		}
		if f == libmangal.FormatCBZ {
			if data, ok, _ := comicInfoData(fsys, storage.Download{Path: streamed, Format: "CBZ"}); !ok || !bytes.Contains(data, []byte("<PageCount>3</PageCount>")) {
				t.Errorf("streamed ComicInfo.xml: %s", data)
			}
		}
	}

	// in memory, then written: the same pages, and released
	r, err := RepackPages(context.Background(), fsys, "/m/1.cbz", RepackOptions{Split: true}, nil)
	if err != nil || len(r.Pages) != 4 || r.Size() == 0 {
		t.Fatalf("%d pages, %v", len(r.Pages), err)
	}
	var out bytes.Buffer
	if err := r.Write(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	r.Release()
	if r.Pages != nil || r.Size() != 0 {
		t.Error("released, the pages are still held")
	}
}
