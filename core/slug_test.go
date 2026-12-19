package core

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

// the slug follows a bind, a rebind, an unbind and a provider change, undone with them
func TestSlugFollows(t *testing.T) {
	c, _ := testLinkCore(t)
	env := c.env
	env.BindMetadata = func(_ context.Context, _ metadata.IDCode, id string) (metadata.Metadata, error) {
		return testMeta("A", id, ""), nil
	}
	c, _ = New(context.Background(), env)
	ctx := context.Background()
	titles := storage.MetadataTitles{DB: c.env.Storage.Data}
	// what client records of the metadata it fetches
	_ = titles.Set(metadata.IDCodeAnilist, "1", "Shingeki no Kyojin")
	_ = titles.Set(metadata.IDCodeAnilist, "2", "Shingeki no Kyojin: Before the Fall")
	m := addManga(t, c, filepath.Join("Asura Scans", "AoT"), "mango-asurascans", "a", "Attack on Titan", 1)
	slug := func() string {
		t.Helper()
		got, err := c.Library.Manga(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Slug
	}
	apply := func(req Change) {
		t.Helper()
		if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
	}
	if s := slug(); s != "attack-on-titan" {
		t.Fatalf("provider's: %q", s)
	}
	apply(BindReq{Provider: "mango-asurascans", MangaID: "a", Code: metadata.IDCodeAnilist, ID: "1"})
	if s := slug(); s != "shingeki-no-kyojin" {
		t.Errorf("bound: %q", s)
	}
	apply(BindReq{Provider: "mango-asurascans", MangaID: "a", Code: metadata.IDCodeAnilist, ID: "2"})
	if s := slug(); s != "shingeki-no-kyojin-before-the-fall" {
		t.Errorf("rebound: %q", s)
	}
	undoLast(t, c)
	if s := slug(); s != "shingeki-no-kyojin" {
		t.Errorf("rebind undone: %q", s)
	}
	apply(UnbindReq{Provider: "mango-asurascans", MangaID: "a", Code: metadata.IDCodeAnilist})
	if s := slug(); s != "attack-on-titan" {
		t.Errorf("unbound: %q", s)
	}
	undoLast(t, c)
	if s := slug(); s != "shingeki-no-kyojin" {
		t.Errorf("unbind undone: %q", s)
	}
	apply(UnbindReq{Provider: "mango-asurascans", MangaID: "a", Code: metadata.IDCodeAnilist})

	// another provider
	apply(MoveReq{Manga: m.ID, Provider: libmangal.ProviderInfo{ID: "mango-weebcentral", Name: "Weeb Central"}, To: &testManga{mangadata.MangaInfo{ID: "01J", Title: "Attack on Titan: No Regrets"}}})
	if s := slug(); s != "attack-on-titan-no-regrets" {
		t.Errorf("moved: %q", s)
	}
	undoLast(t, c)
	if s := slug(); s != "attack-on-titan" {
		t.Errorf("move undone: %q", s)
	}
}

// a manga argument: its id, its reference, a slug alone when unique
func TestResolveManga(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	a := addManga(t, c, "Berserk", "p", "a", "Berserk", 1)
	b := addManga(t, c, "Berserk (2)", "q", "b", "Berserk", 1)
	v := addManga(t, c, "Vagabond", "p", "v", "Vagabond", 1)
	for arg, want := range map[string]int64{"11": 11, "11/stale-name": 11, "vagabond": v.ID, "Vagabond": v.ID} {
		if got, err := ResolveManga(ctx, c.Library, arg); err != nil || got != want {
			t.Errorf("%q: %d %v, want %d", arg, got, err, want)
		}
	}
	_, err := ResolveManga(ctx, c.Library, "berserk")
	if err == nil || !strings.Contains(err.Error(), a.Ref().String()) || !strings.Contains(err.Error(), b.Ref().String()) {
		t.Errorf("two with the slug: %v", err)
	}
	if _, err := ResolveManga(ctx, c.Library, "monster"); err == nil {
		t.Error("no such slug")
	}
	if a.Ref().String() != fmt.Sprintf("#%d berserk", a.ID) {
		t.Errorf("ref %q", a.Ref())
	}
}
