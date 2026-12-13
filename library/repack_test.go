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
