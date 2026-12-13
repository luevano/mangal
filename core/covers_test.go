package core

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// testArt is a picture of random grey blocks: another seed is other art.
func testArt(seed uint64) image.Image {
	r := rand.New(rand.NewPCG(seed, seed))
	img := image.NewGray(image.Rect(0, 0, 90, 80))
	for by := range 8 {
		for bx := range 9 {
			g := color.Gray{Y: uint8(r.IntN(256))}
			for y := by * 10; y < by*10+10; y++ {
				for x := bx * 10; x < bx*10+10; x++ {
					img.SetGray(x, y, g)
				}
			}
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// covers are kept in .covers/ and never removed: the same art re-encoded isn't new, the
// precedence picks a new one (pinned none, newest, a source order), an upload is a custom
// one, "use" makes one cover.jpg and undo puts the old one back
func TestCovers(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	a, b, cc, d := testArt(1), testArt(2), testArt(3), testArt(4)
	aPNG := encodePNG(t, a)
	served := aPNG
	env := c.env
	env.Metadata = func(_ context.Context, ids []metadata.ID) (metadata.Metadata, error) {
		meta := testMeta("Berserk", "30002", "").(*mangadata.Metadata)
		meta.CoverImage = "https://img/b.jpg"
		return meta, nil
	}
	env.Cover = func(context.Context, string) ([]byte, error) { return served, nil }
	c, _ = New(ctx, env)
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	if err := c.env.Storage.Bindings().Set(storage.Binding{Provider: "p", MangaID: "b", Source: metadata.IDCodeAnilist, ID: "30002"}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "Berserk")
	coverJPG := filepath.Join(dir, metadata.FilenameCoverJPG)
	if err := os.WriteFile(coverJPG, aPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	fetch := func(want int) CoverFetch {
		t.Helper()
		res, err := c.Covers.Fetch(ctx, m.ID)
		if err != nil || len(res.Added) != want {
			t.Fatalf("fetch: %d added (want %d) %v %v", len(res.Added), want, res.Warnings, err)
		}
		return res
	}
	active := func() storage.Cover {
		t.Helper()
		list, err := c.Covers.List(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, cv := range list.Covers {
			if cv.Active {
				return cv
			}
		}
		t.Fatal("no active cover")
		return storage.Cover{}
	}
	isCover := func(data []byte) {
		t.Helper()
		got, err := os.ReadFile(coverJPG)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("cover.jpg isn't the one expected (%v)", err)
		}
	}

	// AniList's is cover.jpg: kept as al, active
	fetch(1)
	if cv := active(); cv.Source != "al" || cv.Width != 90 || cv.PHash == "" {
		t.Fatalf("active %+v", cv)
	}
	// re-encoded: the same art
	served = encodeJPEG(t, a)
	fetch(0)
	// new art, pinned: kept, not used
	served = encodePNG(t, b)
	fetch(1)
	isCover(aPNG)
	// newest: the new one is used, the old cover.jpg goes to the trash
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "newest"); err != nil {
		t.Fatal(err)
	}
	served = encodePNG(t, cc)
	if res := fetch(1); res.Active == 0 {
		t.Fatal("newest didn't make the new one active")
	}
	isCover(served)
	ccPNG := served

	// uploads: not an image, then a custom cover; the same bytes are the same cover
	if _, err := c.Covers.Add(ctx, m.ID, []byte("hello")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("not an image: %v", err)
	}
	dJPEG := encodeJPEG(t, d)
	custom, err := c.Covers.Add(ctx, m.ID, dJPEG)
	if err != nil || custom.Source != CoverCustom || custom.Active {
		t.Fatalf("custom %+v %v", custom, err)
	}
	if again, err := c.Covers.Add(ctx, m.ID, dJPEG); err != nil || again.ID != custom.ID {
		t.Fatalf("again %+v %v", again, err)
	}

	// use: the first cover (A) becomes cover.jpg, undo puts C back
	list, _ := c.Covers.List(ctx, m.ID)
	first := list.Covers[len(list.Covers)-1]
	p, err := c.Changes.Plan(ctx, UseCoverReq{Manga: m.ID, Cover: first.ID})
	if err != nil || p.Nothing {
		t.Fatalf("plan %q %v", p.Lines, err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	isCover(aPNG)
	if active().ID != first.ID {
		t.Fatal("not active")
	}
	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	isCover(ccPNG)

	// a source order: custom first
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "custom, anilist"); err != nil {
		t.Fatal(err)
	}
	served = encodePNG(t, testArt(5))
	fetch(1)
	isCover(dJPEG)

	// nothing was removed: every cover still in .covers/
	list, _ = c.Covers.List(ctx, m.ID)
	for _, cv := range list.Covers {
		if _, err := os.Stat(filepath.Join(dir, library.CoversDir, cv.File)); err != nil {
			t.Errorf("%s: %v", cv.File, err)
		}
	}
	if len(list.Covers) != 5 {
		t.Errorf("%d covers, want 5", len(list.Covers))
	}
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "pinned, newest"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad precedence: %v", err)
	}
}
