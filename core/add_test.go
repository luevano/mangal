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
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

func testAddCore(t *testing.T) (*Core, string) {
	t.Helper()
	c, root := testCore(t)
	env := c.env
	env.AddManga = func(_ context.Context, provider, id string, match bool) (libmangal.ProviderInfo, mangadata.MangaInfo, *storage.Binding, error) {
		if id == "404" {
			return libmangal.ProviderInfo{}, mangadata.MangaInfo{}, nil, &NotFoundError{What: "no manga"}
		}
		info, manga := libmangal.ProviderInfo{ID: provider, Name: provider}, mangadata.MangaInfo{ID: id, Title: "Dark Gathering"}
		if !match {
			return info, manga, nil, nil
		}
		return info, manga, &storage.Binding{Provider: provider, MangaID: id, Source: metadata.IDCodeAnilist, ID: "1", Origin: storage.OriginAutomatic, Score: 0.8}, nil
	}
	env.BindMetadata = func(_ context.Context, _ metadata.IDCode, id string) (metadata.Metadata, error) {
		return testMeta("Dark Gathering "+id, id, ""), nil
	}
	env.CheckLink = env.BindMetadata
	env.Metadata = func(_ context.Context, ids []metadata.ID) (metadata.Metadata, error) {
		return testMeta("Dark Gathering "+ids[0].Raw, ids[0].Raw, ""), nil
	}
	env.MangaName = func(in libmangal.NameInput) string {
		if in.Metadata != nil {
			return in.Metadata.Title()
		}
		return in.Manga.Title
	}
	c, err := New(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	return c, root
}

func TestAdd(t *testing.T) {
	c, root := testAddCore(t)
	ctx := context.Background()
	lib := c.env.Storage.Library()

	// no bindings: what a download would bind, its folder named from it
	p, err := c.Changes.Plan(ctx, AddReq{Provider: "p", MangaID: "dg"})
	if err != nil {
		t.Fatal(err)
	}
	d := p.Detail.(AddDetail)
	if d.Folder != "Dark Gathering 1" || len(d.Bindings) != 1 || d.Bindings[0].Origin != string(storage.OriginAutomatic) || len(p.Blocked) != 0 {
		t.Fatalf("plan %+v %+v", p, d)
	}

	// picked another, watched and started
	req := AddReq{Provider: "p", MangaID: "dg", Bindings: []Binding{{Source: metadata.IDCodeAnilist, ID: "2"}}, Watch: AddWatchStarted}
	res, err := c.Changes.Apply(ctx, req, ApplyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Detail.(AddResult)
	w, ok, _ := c.env.Storage.Watches().Find("p", "dg")
	if res.OpID == 0 || r.Manga == 0 || !ok || r.Watch != w.ID || !w.Enabled || w.LibraryManga != r.Manga {
		t.Fatalf("applied %+v, watch %+v", res, w)
	}
	// nothing else wrote while it ran: undoable
	if op, ok, _ := c.env.Storage.Journal().Last(); !ok || op.Interfered != "" {
		t.Fatalf("journal %+v", op)
	}
	m, _, _ := lib.MangaByID(r.Manga)
	if m.State != storage.StateAdded || m.Path() != filepath.Join(root, "Dark Gathering 2") || len(m.Sources) != 1 {
		t.Fatalf("added %+v", m)
	}
	if b, _ := c.env.Storage.Bindings().Get("p", "dg"); len(b) != 1 || b[0].ID != "2" || b[0].Origin != storage.OriginPicked {
		t.Fatalf("bindings %+v", b)
	}

	// added again: blocked
	if p, err := c.Changes.Plan(ctx, req); err != nil || len(p.Blocked) == 0 {
		t.Errorf("added twice: %+v %v", p, err)
	}

	// a binding change names the planned folder again
	if _, err := c.Changes.Apply(ctx, BindReq{Provider: "p", MangaID: "dg", Code: metadata.IDCodeAnilist, ID: "3"}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if m, _, _ = lib.MangaByID(r.Manga); m.Dir != "Dark Gathering 3" {
		t.Errorf("replanned %+v", m)
	}

	// so does a link from its library page, with nothing to rename
	if _, err := c.Changes.Apply(ctx, LinkReq{Manga: r.Manga, Links: library.Links{metadata.IDCodeAnilist: "4"}, Rename: true}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if m, _, _ = lib.MangaByID(r.Manga); m.Dir != "Dark Gathering 4" || m.State != storage.StateAdded {
		t.Errorf("linked %+v", m)
	}

	// undone: gone with its bindings (the link's and bind's undo first)
	undoLast(t, c)
	undoLast(t, c)
	undoLast(t, c)
	if _, ok, _ := lib.MangaByID(r.Manga); ok {
		t.Error("add not undone")
	}
	if b, _ := c.env.Storage.Bindings().Get("p", "dg"); len(b) != 0 {
		t.Errorf("bindings not undone: %+v", b)
	}
	if _, ok, _ := c.env.Storage.Watches().Find("p", "dg"); ok {
		t.Error("watch not undone")
	}

	if _, err := c.Changes.Plan(ctx, AddReq{Provider: "p", MangaID: "404"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a manga that isn't there: %v", err)
	}
	if _, err := c.Changes.Plan(ctx, AddReq{Provider: "p", MangaID: "dg", Watch: "now"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a bad watch: %v", err)
	}
}

// the same manga from another provider: its own folder when the name template gives a
// free one, else (or by choice) another source of the library's (MANGA-123)
func TestAddOtherProvider(t *testing.T) {
	c, root := testAddCore(t)
	ctx := context.Background()
	lib := c.env.Storage.Library()
	al2 := []Binding{{Source: metadata.IDCodeAnilist, ID: "2"}}
	res, err := c.Changes.Apply(ctx, AddReq{Provider: "p", MangaID: "dg", Bindings: al2}, ApplyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	first := res.Detail.(AddResult).Manga

	// the same folder: blocked, the other source the way out
	q := AddReq{Provider: "q", MangaID: "dg", Bindings: al2}
	p, err := c.Changes.Plan(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	d := p.Detail.(AddDetail)
	if len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], "another provider") || d.Other == nil || d.Other.ID != first || d.Other.Provider != "p" {
		t.Fatalf("same folder: %+v %+v", p, d)
	}

	// a free folder: its own, downloads go there
	c.env.MangaName = func(in libmangal.NameInput) string { return in.Metadata.Title() + " [" + in.Provider.ID + "]" }
	p, err = c.Changes.Plan(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	d = p.Detail.(AddDetail)
	if len(p.Blocked) != 0 || d.Folder != "Dark Gathering 2 [q]" || d.Outcome.Dir != d.Folder || d.Outcome.Metadata == nil ||
		!slices.Equal(reasonCodes(&d.Outcome), []string{library.ReasonNoProviderDir, library.ReasonNameMetadata}) || d.Other == nil || !slices.ContainsFunc(p.Lines, func(l string) bool {
		return l == "the library has Dark Gathering from p in Dark Gathering 2; this one gets its own folder Dark Gathering 2 [q]"
	}) {
		t.Fatalf("free folder: %+v %+v", p, d)
	}
	res, err = c.Changes.ApplyPlan(ctx, p, ApplyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	own := res.Detail.(AddResult).Manga
	ids := []metadata.ID{{Raw: "2", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}
	for provider, want := range map[string]int64{"p": first, "q": own} {
		m, err := lib.Match(libmangal.ProviderInfo{ID: provider}, "dg", ids, false)
		if err != nil || !m.Linked || m.Manga.ID != want {
			t.Errorf("%s's downloads go to %+v (%v), want manga %d", provider, m, err, want)
		}
	}
	if dir, found, err := lib.FindMangaDir(root, libmangal.ProviderInfo{ID: "q"}, libmangal.MangaDirInfo{Provider: "q", Manga: mangadata.MangaInfo{ID: "dg"}, MetadataIDs: ids}); err != nil || !found || dir != "Dark Gathering 2 [q]" {
		t.Errorf("q's folder %q %t %v", dir, found, err)
	}
	undoLast(t, c)

	// another source of the library's: its folder, the watch with it, undoable
	q.AsSourceOf, q.Watch = first, AddWatchStarted
	p, err = c.Changes.Plan(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if d = p.Detail.(AddDetail); len(p.Blocked) != 0 || d.Folder != "Dark Gathering 2" || !strings.Contains(p.Summary, "as another provider of") ||
		d.Outcome.Dir != d.Folder || !slices.Equal(reasonCodes(&d.Outcome), []string{library.ReasonExtraSource}) {
		t.Fatalf("as a source: %+v %+v", p, d)
	}
	if res, err = c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil || res.Detail.(AddResult).Manga != first {
		t.Fatalf("as a source: %+v %v", res, err)
	}
	m, _, _ := lib.MangaByID(first)
	w, ok, _ := c.env.Storage.Watches().Find("q", "dg")
	if len(m.Sources) != 2 || !ok || w.LibraryManga != first {
		t.Fatalf("as a source: %+v, watch %+v", m, w)
	}
	if op, ok, _ := c.env.Storage.Journal().Last(); !ok || op.Interfered != "" {
		t.Fatalf("journal %+v", op)
	}
	// one source per provider
	if p, err := c.Changes.Plan(ctx, AddReq{Provider: "q", MangaID: "dg9", Bindings: al2, AsSourceOf: first}); err != nil || len(p.Blocked) == 0 {
		t.Errorf("a second q source: %+v %v", p, err)
	}
	undoLast(t, c)
	if m, _, _ = lib.MangaByID(first); len(m.Sources) != 1 {
		t.Errorf("undone: %+v", m.Sources)
	}
	if _, ok, _ := c.env.Storage.Watches().Find("q", "dg"); ok {
		t.Error("watch not undone")
	}
}
