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
	"slices"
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
	env.BindMetadata = func(ctx context.Context, _ metadata.IDCode, _ string) (metadata.Metadata, error) {
		return env.Metadata(ctx, nil)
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
	// the folder has one cover file, name, with data; .covers/ has every other cover
	isCover := func(name string, data []byte) {
		t.Helper()
		found, err := library.FindCovers(c.env.FS, dir)
		if err != nil || len(found) != 1 || found[0] != name {
			t.Fatalf("cover files %q, want %s (%v)", found, name, err)
		}
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("%s isn't the one expected (%v)", name, err)
		}
		list, err := c.Covers.List(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, cv := range list.Covers {
			_, err := os.Stat(filepath.Join(dir, library.CoversDir, cv.File))
			if cv.Active == (err == nil) {
				t.Errorf("%s (active %v) in .covers/: %v", cv.File, cv.Active, err)
			}
		}
	}

	// AniList's is cover.jpg: recorded as al, active, no copy of it in .covers/
	fetch(1)
	if cv := active(); cv.Source != "al" || cv.Width != 90 || cv.PHash == "" || cv.File != library.CoverName("al", cv.Hash, ".png") {
		t.Fatalf("active %+v", cv)
	}
	isCover("cover.jpg", aPNG)
	if got, err := c.Covers.Image(ctx, m.ID, active().ID); err != nil || !bytes.Equal(got, aPNG) {
		t.Fatalf("image of the active cover: %v", err)
	}
	// re-encoded: the same art
	served = encodeJPEG(t, a)
	fetch(0)
	// new art, pinned: kept, not used
	served = encodePNG(t, b)
	fetch(1)
	isCover("cover.jpg", aPNG)
	// newest: the new one moves out of .covers/ as cover.png, cover.jpg moves in
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "newest"); err != nil {
		t.Fatal(err)
	}
	served = encodePNG(t, cc)
	if res := fetch(1); res.Active == 0 {
		t.Fatal("newest didn't make the new one active")
	}
	isCover("cover.png", served)
	ccPNG := served
	if _, err := os.Stat(filepath.Join(dir, library.CoversDir, library.CoverName("al", active().Hash, ".png"))); err == nil {
		t.Fatal("the active cover is in .covers/ too")
	}

	// uploads: not an image, then a custom cover; the same bytes are the same cover
	if _, err := c.Covers.Add(ctx, m.ID, []byte("hello"), CoverUpload{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("not an image: %v", err)
	}
	dJPEG := encodeJPEG(t, d)
	custom, err := c.Covers.Add(ctx, m.ID, dJPEG, CoverUpload{})
	if err != nil || custom.Source != CoverCustom || custom.Active {
		t.Fatalf("custom %+v %v", custom, err)
	}
	if again, err := c.Covers.Add(ctx, m.ID, dJPEG, CoverUpload{}); err != nil || again.ID != custom.ID {
		t.Fatalf("again %+v %v", again, err)
	}

	// from another manga of a metadata site (the picked one, whatever the manga is linked to)
	served = encodePNG(t, testArt(50))
	from, err := c.Covers.AddFrom(ctx, m.ID, CoverFrom{Source: "mangaupdates", ID: "77"})
	if err != nil || len(from.Added) != 1 || from.Added[0].Source != "mu" || from.Added[0].Active {
		t.Fatalf("from %+v %v", from, err)
	}
	if _, err := c.Covers.AddFrom(ctx, m.ID, CoverFrom{Source: "nope", ID: "77"}); err == nil {
		t.Fatal("a cover from an unknown source")
	}

	// use: the first cover (A) moves out as cover.png, C moves into .covers/ (no trash),
	// undo moves both back
	trash := filepath.Join(root, library.TrashDir)
	list, _ := c.Covers.List(ctx, m.ID)
	first := list.Covers[len(list.Covers)-1]
	was := active()
	p, err := c.Changes.Plan(ctx, UseCoverReq{Manga: m.ID, Cover: first.ID})
	if err != nil || p.Nothing {
		t.Fatalf("plan %q %v", p.Lines, err)
	}
	if d := p.Detail.(CoverDetail); d.File != "cover.png" || d.Old == nil || d.Old.ID != was.ID || d.OldFile != "cover.png" {
		t.Fatalf("detail %+v", d)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	isCover("cover.png", aPNG)
	if active().ID != first.ID {
		t.Fatal("not active")
	}
	if entries, _ := os.ReadDir(trash); len(entries) != 0 {
		t.Fatalf("something went to the trash: %v", entries)
	}
	undo := func() {
		t.Helper()
		up, err := c.Changes.Plan(ctx, UndoReq{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
	}
	undo()
	isCover("cover.png", ccPNG)
	if active().ID != was.ID {
		t.Fatal("undo didn't make it active again")
	}

	// a JPEG cover becomes cover.jpg, the PNG one moves in; undo restores the names
	jpegs := 0
	for _, cv := range list.Covers {
		if filepath.Ext(cv.File) == ".jpg" {
			p, err := c.Changes.Plan(ctx, UseCoverReq{Manga: m.ID, Cover: cv.ID})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
				t.Fatal(err)
			}
			isCover("cover.jpg", dJPEG)
			undo()
			isCover("cover.png", ccPNG)
			jpegs++
		}
	}
	if jpegs != 1 {
		t.Fatalf("%d JPEG covers, want the custom one", jpegs)
	}

	// a download writes a cover.jpg next to cover.png: it's a cover already, removed
	if err := os.WriteFile(coverJPG, aPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	fetch(0)
	isCover("cover.png", ccPNG)
	// one no cover is yet moves into .covers/ as a file cover
	other := encodePNG(t, testArt(9))
	if err := os.WriteFile(coverJPG, other, 0o644); err != nil {
		t.Fatal(err)
	}
	served = aPNG
	fetch(0)
	isCover("cover.png", ccPNG)
	list, _ = c.Covers.List(ctx, m.ID)
	if list.Covers[0].Source != CoverFile || list.Covers[0].Active {
		t.Fatalf("the stray cover.jpg: %+v", list.Covers[0])
	}

	// a source order: custom first
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "custom, anilist"); err != nil {
		t.Fatal(err)
	}
	served = encodePNG(t, testArt(5))
	fetch(1)
	isCover("cover.jpg", dJPEG)
	list, _ = c.Covers.List(ctx, m.ID)
	if len(list.Covers) != 7 {
		t.Errorf("%d covers, want 7", len(list.Covers))
	}
	if _, err := c.Covers.SetPrecedence(ctx, m.ID, "pinned, newest"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad precedence: %v", err)
	}
}

// covers deleted go to the trash, all but the one in use, and undo brings back their files,
// tags and the volume's chosen main one
func TestDeleteCovers(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dir := filepath.Join(root, "Berserk")
	if err := os.WriteFile(filepath.Join(dir, metadata.FilenameCoverJPG), encodePNG(t, testArt(1)), 0o644); err != nil {
		t.Fatal(err)
	}
	add := func(seed uint64) storage.Cover {
		t.Helper()
		cv, err := c.Covers.Add(ctx, m.ID, encodePNG(t, testArt(seed)), CoverUpload{Volume: 1})
		if err != nil {
			t.Fatal(err)
		}
		return cv
	}
	first, second := add(2), add(3)
	locale := "ja"
	if _, err := c.Volumes.SetCovers(ctx, m.ID, []int64{first.ID, second.ID}, CoverTags{Locale: &locale}); err != nil {
		t.Fatal(err)
	}
	lib := c.env.Storage.Library()
	if err := lib.SetVolume(m.ID, storage.VolumeInfo{Number: 1, Cover: second.ID}); err != nil {
		t.Fatal(err)
	}
	chosen := func() int64 {
		t.Helper()
		infos, err := lib.Volumes(m.ID)
		if err != nil || len(infos) != 1 {
			t.Fatal(infos, err)
		}
		return infos[0].Cover
	}
	list, err := c.Covers.List(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	inUse := list.Covers[len(list.Covers)-1]
	for _, cv := range list.Covers {
		if cv.Active {
			inUse = cv
		}
	}

	p, err := c.Changes.Plan(ctx, DeleteCoversReq{Manga: m.ID, Covers: []int64{second.ID, inUse.ID}})
	if err != nil {
		t.Fatal(err)
	}
	d := p.Detail.(CoverDeleteDetail)
	if len(d.Covers) != 1 || d.Kept == nil || d.Kept.ID != inUse.ID || len(d.Covers[0].MainOf) != 1 || len(p.Blocked) != 0 {
		t.Fatalf("detail %+v %v", d, p.Blocked)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, library.CoversDir, second.File)
	if _, err := os.Stat(file); err == nil || chosen() > 0 {
		t.Fatalf("still there: %v, main %d", err, chosen())
	}
	if list, _ := c.Covers.List(ctx, m.ID); len(list.Covers) != 2 {
		t.Fatalf("%d covers left", len(list.Covers))
	}
	added := add(4) // since the delete: its volume and id stay
	undo, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, undo, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil || chosen() != second.ID {
		t.Fatalf("not back: %v, main %d", err, chosen())
	}
	back, err := c.Covers.List(ctx, m.ID)
	if err != nil || len(back.Covers) != 4 {
		t.Fatal(back.Covers, err)
	}
	if !slices.ContainsFunc(back.Covers, func(cv storage.Cover) bool { return cv.ID == added.ID && cv.Volume == 1 }) {
		t.Fatalf("the cover added since lost its volume: %+v", back.Covers)
	}
	for _, cv := range back.Covers {
		if cv.ID == second.ID && (cv.Locale != "ja" || cv.Volume != 1) {
			t.Fatalf("tags %+v", cv)
		}
	}
}
