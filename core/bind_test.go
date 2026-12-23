package core

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// replacing or removing a binding is an undoable operation, a new one doesn't need it
func TestBind(t *testing.T) {
	c, _ := testCore(t)
	env := c.env
	env.CheckLink = func(_ context.Context, _ metadata.IDCode, id string) (metadata.Metadata, error) {
		if id == "404" {
			return nil, errors.New("not found")
		}
		return testMeta("A", id, ""), nil
	}
	c, _ = New(context.Background(), env)
	ctx := context.Background()
	bind := func(id string) OpResult {
		t.Helper()
		res, err := c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist, ID: id}, ApplyOpts{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := bind("1"); res.OpID != 0 || res.Detail.(metadata.Metadata).ID().Raw != "1" {
		t.Fatalf("new binding: %+v", res)
	}
	if res := bind("1"); res.OpID != 0 {
		t.Fatalf("same binding: %+v", res)
	}
	if res := bind("2"); res.OpID == 0 || res.Summary != "bind p m to AniList 2 (was 1)" {
		t.Fatalf("overwrite: %+v", res)
	}
	if _, err := c.Changes.Plan(ctx, BindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist, ID: "404"}); err == nil {
		t.Error("bound to a manga that isn't there")
	}
	res, err := c.Changes.Apply(ctx, UnbindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist}, ApplyOpts{})
	if err != nil || res.OpID == 0 {
		t.Fatalf("unbind: %+v %v", res, err)
	}
	if _, err := c.Changes.Apply(ctx, UnbindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist}, ApplyOpts{}); !errors.Is(err, ErrNothingToDo) {
		t.Errorf("unbind again: %v", err)
	}
	undoLast(t, c)
	if id, _ := c.env.Storage.Bindings().Get("p", "m"); len(id) != 1 || id[0].ID != "2" {
		t.Errorf("unbind not undone: %+v", id)
	}
}

// a binding change gives the folder's .libmangal.json the ids, undone with it
func TestBindMarker(t *testing.T) {
	c, root := testCore(t)
	env := c.env
	env.CheckLink = func(_ context.Context, _ metadata.IDCode, id string) (metadata.Metadata, error) {
		return testMeta("A", id, ""), nil
	}
	c, _ = New(context.Background(), env)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	al := metadata.ID{Raw: "1", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}
	if err := libmangal.WriteMangaDirInfo(afero.NewOsFs(), m.Path(), libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "b"}, MetadataIDs: []metadata.ID{al}}, 0o644); err != nil {
		t.Fatal(err)
	}
	ids := func() []metadata.ID {
		t.Helper()
		info, err := libmangal.ReadMangaDirInfo(afero.NewOsFs(), filepath.Join(root, "Berserk"))
		if err != nil {
			t.Fatal(err)
		}
		return info.MetadataIDs
	}
	kitsu := metadata.ID{Raw: "5", Source: metadata.IDSourceKitsu, Code: metadata.IDCodeKitsu}
	res, err := c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "b", Code: metadata.IDCodeKitsu, ID: "5"}, ApplyOpts{})
	if err != nil || res.OpID == 0 {
		t.Fatalf("new binding: %+v %v", res, err)
	}
	if got := ids(); !slices.Equal(got, []metadata.ID{al, kitsu}) {
		t.Errorf("marker ids %+v", got)
	}
	// nothing changes, nothing journaled
	if res, _ := c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "b", Code: metadata.IDCodeKitsu, ID: "5"}, ApplyOpts{}); res.OpID != 0 {
		t.Errorf("same binding journaled: %+v", res)
	}
	if _, err := c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "b", Code: metadata.IDCodeKitsu, ID: "6"}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := ids(); !slices.Contains(got, metadata.ID{Raw: "6", Source: metadata.IDSourceKitsu, Code: metadata.IDCodeKitsu}) || slices.Contains(got, kitsu) {
		t.Errorf("replaced binding, marker ids %+v", got)
	}
	undoLast(t, c)
	if got := ids(); !slices.Equal(got, []metadata.ID{al, kitsu}) {
		t.Errorf("undone, marker ids %+v", got)
	}
	// the new binding goes with its marker change
	undoLast(t, c)
	if got := ids(); !slices.Equal(got, []metadata.ID{al}) {
		t.Errorf("new binding undone, marker ids %+v", got)
	}
	if b, _ := c.env.Storage.Bindings().Get("p", "b"); len(b) != 0 {
		t.Errorf("new binding undone, bindings %+v", b)
	}
}

// a merge gives the kept folder's .libmangal.json the other's ids, undone with it
func TestMergeMarker(t *testing.T) {
	c, _ := testCore(t)
	keep := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	other := addManga(t, c, "Berserk (2)", "q", "b2", "Berserk", 2)
	if err := c.env.Storage.Bindings().Set(storage.Binding{Provider: "q", MangaID: "b2", Source: metadata.IDCodeKitsu, ID: "5"}); err != nil {
		t.Fatal(err)
	}
	if err := libmangal.WriteMangaDirInfo(afero.NewOsFs(), keep.Path(), libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "b"}}, 0o644); err != nil {
		t.Fatal(err)
	}
	ids := func() []metadata.ID {
		t.Helper()
		info, err := libmangal.ReadMangaDirInfo(afero.NewOsFs(), keep.Path())
		if err != nil {
			t.Fatal(err)
		}
		return info.MetadataIDs
	}
	ctx := context.Background()
	p, err := c.Changes.Plan(ctx, MergeReq{Keep: keep.ID, Other: other.ID})
	if err != nil || !slices.Contains(p.Lines, markerLine(keep).String()) {
		t.Fatalf("plan %q, %v", p.Lines, err)
	}
	if _, err := c.Changes.Apply(ctx, MergeReq{Keep: keep.ID, Other: other.ID}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := ids(); !slices.Equal(got, []metadata.ID{{Raw: "5", Source: metadata.IDSourceKitsu, Code: metadata.IDCodeKitsu}}) {
		t.Errorf("merged, marker ids %+v", got)
	}
	undoLast(t, c)
	if got := ids(); len(got) != 0 {
		t.Errorf("merge undone, marker ids %+v", got)
	}
}

// approving an automatic binding keeps its score and is undone; a library manga approves
// its sources'; a person binding the same id makes it theirs, undone too
func TestApproveBinding(t *testing.T) {
	c, _ := testCore(t)
	env := c.env
	env.CheckLink = func(_ context.Context, _ metadata.IDCode, id string) (metadata.Metadata, error) {
		return testMeta("A", id, ""), nil
	}
	c, _ = New(context.Background(), env)
	ctx := context.Background()
	bindings := c.env.Storage.Bindings()
	m := addManga(t, c, "Berserk", "p", "m", "Berserk", 1)
	if err := bindings.Set(storage.Binding{Provider: "p", MangaID: "m", Source: metadata.IDCodeAnilist, ID: "7", Origin: storage.OriginAutomatic, Score: 0.6}); err != nil {
		t.Fatal(err)
	}
	get := func() storage.Binding {
		t.Helper()
		b, _, err := bindings.Default("p", "m")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	res, err := c.Changes.Apply(ctx, ApproveReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist}, ApplyOpts{})
	if err != nil || res.OpID == 0 {
		t.Fatalf("approve: %+v %v", res, err)
	}
	if b := get(); !b.Approved || b.Score != 0.6 {
		t.Errorf("approved %+v", b)
	}
	if _, err := c.Changes.Apply(ctx, ApproveReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist}, ApplyOpts{}); !errors.Is(err, ErrNothingToDo) {
		t.Errorf("approve again: %v", err)
	}
	undoLast(t, c)
	if b := get(); b.Approved || !b.Unsure() {
		t.Errorf("approval not undone: %+v", b)
	}

	if _, err := c.Changes.Apply(ctx, ApproveReq{Manga: m.ID, Code: metadata.IDCodeAnilist}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if b := get(); !b.Approved {
		t.Errorf("library manga's not approved: %+v", b)
	}
	undoLast(t, c)

	res, err = c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeAnilist, ID: "7"}, ApplyOpts{})
	if err != nil || res.OpID == 0 {
		t.Fatalf("bind the same id: %+v %v", res, err)
	}
	if b := get(); b.Origin != storage.OriginPicked {
		t.Errorf("picked %+v", b)
	}
	undoLast(t, c)
	if b := get(); b.Origin != storage.OriginAutomatic || b.Score != 0.6 {
		t.Errorf("pick not undone: %+v", b)
	}
}

// a MyAnimeList id nobody can check (no API client) still binds a provider's manga, as it
// links a library one
func TestBindUnchecked(t *testing.T) {
	ctx := context.Background()
	c, _ := testCore(t)
	env := c.env
	env.CheckLink = func(context.Context, metadata.IDCode, string) (metadata.Metadata, error) { return nil, nil }
	c, _ = New(ctx, env)
	req := BindReq{Provider: "p", MangaID: "m", Code: metadata.IDCodeMyAnimeList, ID: "583"}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Lines) == 0 || !strings.Contains(p.Lines[0], "not checked") {
		t.Fatalf("plan %+v, %v", p, err)
	}
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if id, err := boundID(c.env.Storage.Bindings(), "p", "m", metadata.IDCodeMyAnimeList); err != nil || id != "583" {
		t.Errorf("bound to %q, %v", id, err)
	}
}
