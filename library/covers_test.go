package library

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"golang.org/x/image/draw"
)

// the same art re-encoded or resized is within coverDistance, other art past it
func TestSameCover(t *testing.T) {
	// art is a few rectangles of other shades, placed by the seed
	art := func(seed uint64) image.Image {
		r := rand.New(rand.NewPCG(seed, seed))
		img := image.NewRGBA(image.Rect(0, 0, 300, 450))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{128}), image.Point{}, draw.Src)
		for range 12 {
			x, y := r.IntN(300), r.IntN(450)
			rect := image.Rect(x, y, x+20+r.IntN(120), y+20+r.IntN(160))
			draw.Draw(img, rect, image.NewUniform(color.RGBA{uint8(r.IntN(256)), uint8(r.IntN(256)), uint8(r.IntN(256)), 255}), image.Point{}, draw.Src)
		}
		return img
	}
	read := func(img image.Image, enc func(*bytes.Buffer, image.Image) error) CoverImage {
		t.Helper()
		var buf bytes.Buffer
		if err := enc(&buf, img); err != nil {
			t.Fatal(err)
		}
		c, err := ReadCoverImage(buf.Bytes())
		if err != nil || len(c.PHash) != 16 {
			t.Fatalf("%+v %v", c, err)
		}
		return c
	}
	asPNG := func(b *bytes.Buffer, img image.Image) error { return png.Encode(b, img) }
	asJPEG := func(b *bytes.Buffer, img image.Image) error { return jpeg.Encode(b, img, &jpeg.Options{Quality: 40}) }

	a := read(art(1), asPNG)
	small := image.NewRGBA(image.Rect(0, 0, 100, 150))
	draw.CatmullRom.Scale(small, small.Bounds(), art(1), art(1).Bounds(), draw.Src, nil)
	for name, same := range map[string]CoverImage{"jpeg": read(art(1), asJPEG), "resized": read(small, asJPEG)} {
		if !SameCover(a.PHash, same.PHash) {
			t.Errorf("%s: %s vs %s", name, a.PHash, same.PHash)
		}
	}
	if other := read(art(3), asPNG); SameCover(a.PHash, other.PHash) {
		t.Errorf("other art: %s vs %s", a.PHash, other.PHash)
	}
	if SameCover("", "") || SameCover(a.PHash, "zz") {
		t.Error("no hash is no art")
	}
}
