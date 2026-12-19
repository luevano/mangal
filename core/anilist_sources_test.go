package core

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// dexManga is a MangaDex manga linking the AniList id.
type dexManga struct {
	info mangadata.MangaInfo
	meta metadata.Metadata
}

func (m *dexManga) String() string                     { return m.info.Title }
func (m *dexManga) Info() mangadata.MangaInfo          { return m.info }
func (m *dexManga) Metadata() metadata.Metadata        { return m.meta }
func (m *dexManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }

func newDex(id, title, anilist string) mangadata.Manga {
	return &dexManga{info: mangadata.MangaInfo{ID: id, Title: title},
		meta: &mangadata.Metadata{EnglishTitle: title, OtherIDs: []metadata.ID{{Raw: anilist, Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}}}}
}

// adoptManga is a library manga without a source (an adopted folder) linked to AniList.
func adoptManga(t *testing.T, c *Core, dir, title, anilist string) storage.Manga {
	t.Helper()
	lib := c.env.Storage.Library()
	parent := filepath.Join(c.env.Root(), filepath.Dir(dir))
	ids := []metadata.ID{{Raw: anilist, Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}}
	if err := lib.RememberMangaDir(parent, filepath.Base(dir), libmangal.MangaDirInfo{MetadataIDs: ids}); err != nil {
		t.Fatal(err)
	}
	download(t, c, dir, "", "", title, 1)
	if _, err := lib.DB.Exec(`UPDATE library_mangas SET title = ? WHERE dir = ?`, title, filepath.Base(dir)); err != nil {
		t.Fatal(err)
	}
	m, _, err := lib.MangaByFolder(parent, filepath.Base(dir))
	if err != nil || len(m.Sources) != 0 {
		t.Fatalf("%s: %+v %v", dir, m, err)
	}
	return m
}

// TestSources: one MangaDex manga with the AniList id is linked as a move (undone by an
// undo), several are a pick (a choice links one, a dismiss keeps neither), none is listed.
func TestSources(t *testing.T) {
	c, root := testLinkCore(t)
	ctx := context.Background()
	env := c.env
	dex := libmangal.ProviderInfo{ID: "mango-mangadex", Name: "MangaDex"}
	results := map[string][]mangadata.Manga{
		"Kagurabachi": {newDex("k", "Kagurabachi", "1"), newDex("x", "Kagurabachi Fan", "9")},
		"Dandadan":    {newDex("d", "Dandadan", "2"), newDex("dc", "Dandadan (Colored)", "2")},
	}
	env.SourceFinder = func() (library.SourceFinder, error) {
		return library.SourceFinder{Search: func(_ context.Context, q string) (libmangal.ProviderInfo, []mangadata.Manga, error) {
			return dex, results[q], nil
		}}, nil
	}
	var err error
	if c, err = New(ctx, env); err != nil {
		t.Fatal(err)
	}
	kagura := adoptManga(t, c, filepath.Join("MangaPlus", "Kagurabachi"), "Kagurabachi", "1")
	dandadan := adoptManga(t, c, filepath.Join("MangaDex", "Dandadan"), "Dandadan", "2")
	obscure := adoptManga(t, c, filepath.Join("MangaDex", "Obscure"), "Obscure", "3")

	p, err := c.Changes.Plan(ctx, SourcesReq{})
	if err != nil {
		t.Fatal(err)
	}
	d := p.Detail.(SourcesDetail)
	if d.Linked != 1 || d.Picks != 1 || d.None != 1 || p.Lines[0] != "1 linked, 1 to pick, 1 not on MangaDex" || p.Nothing {
		t.Fatalf("plan %q", p.Lines)
	}
	// by title
	if r := d.Results[1]; r.Manga != kagura.ID || r.To.ID != "k" || r.Outcome == nil || r.Outcome.Dir != filepath.Join("MangaDex", "Kagurabachi") || len(r.Outcome.Reasons) == 0 || d.Results[0].Manga != dandadan.ID || len(d.Results[0].Candidates) != 2 || d.Results[2].Manga != obscure.ID {
		t.Errorf("results %+v", d.Results)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(root, "MangaDex", "Kagurabachi", "[0001.0] Chapter 1.cbz")) {
		t.Fatal("not moved to MangaDex's directory")
	}
	if got, _ := c.Library.Manga(ctx, kagura.ID); len(got.Sources) != 1 || got.Sources[0].MangaID != "k" {
		t.Errorf("sources %+v", got.Sources)
	}
	undoLast(t, c)
	if got, _ := c.Library.Manga(ctx, kagura.ID); len(got.Sources) != 0 || !exists(filepath.Join(root, "MangaPlus", "Kagurabachi")) {
		t.Errorf("not undone %+v", got)
	}

	// the pick through health: a choice is needed, then links that one
	pick := health.Finding{Key: "M3/manga/2/pick-source", Fix: health.Fix{Action: &health.Action{Kind: health.ActionSources, Manga: dandadan.ID, IDs: []string{"d", "dc"}}}}
	if _, err := c.Changes.Plan(ctx, HealthFixReq{Finding: pick}); !errors.Is(err, health.ErrChoice) {
		t.Errorf("no choice: %v", err)
	}
	p, err = c.Changes.Plan(ctx, HealthFixReq{Finding: pick, Choice: "dc"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.Library.Manga(ctx, dandadan.ID); len(got.Sources) != 1 || got.Sources[0].MangaID != "dc" {
		t.Errorf("picked %+v", got.Sources)
	}
	if _, err := c.Changes.Plan(ctx, SourcesReq{Mangas: []int64{obscure.ID}, Choice: "d"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a choice not found: %v", err)
	}

	// a dismissed pick stays dismissed
	undoLast(t, c)
	if _, err := c.Changes.Apply(ctx, DismissPickReq{Manga: dandadan.ID, Source: storage.PickSource}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	p, err = c.Changes.Plan(ctx, SourcesReq{Mangas: []int64{dandadan.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Detail.(SourcesDetail); !d.Results[0].Dismissed || !p.Nothing {
		t.Errorf("dismissed %+v", d)
	}
}

// TestSourcesElsewhere: a folder under another provider's directory isn't linked by
// itself; asked for by its id (the health fix) it's linked, the folder moving to
// MangaDex's (the outcome says why), undone by an undo.
func TestSourcesElsewhere(t *testing.T) {
	c, root := testLinkCore(t)
	ctx := context.Background()
	env := c.env
	dex := libmangal.ProviderInfo{ID: "mango-mangadex", Name: "MangaDex"}
	env.SourceFinder = func() (library.SourceFinder, error) {
		return library.SourceFinder{
			Search: func(context.Context, string) (libmangal.ProviderInfo, []mangadata.Manga, error) {
				return dex, []mangadata.Manga{newDex("k", "Kagurabachi", "1")}, nil
			},
			InPlace: func(m storage.Manga, _ libmangal.ProviderInfo) bool { return filepath.Base(m.Parent) == "MangaDex" },
		}, nil
	}
	var err error
	if c, err = New(ctx, env); err != nil {
		t.Fatal(err)
	}
	kagura := adoptManga(t, c, filepath.Join("MangaPlus", "Kagurabachi"), "Kagurabachi", "1")

	p, err := c.Changes.Plan(ctx, SourcesReq{})
	if err != nil {
		t.Fatal(err)
	}
	if d := p.Detail.(SourcesDetail); d.Linked != 0 || d.Elsewhere != 1 || d.Results[0].Elsewhere != "MangaPlus" || !p.Nothing {
		t.Fatalf("all: %+v", d)
	}

	f := health.Finding{Key: "L14/manga/1", Fix: health.Fix{Action: &health.Action{Kind: health.ActionSources, Manga: kagura.ID}}}
	p, err = c.Changes.Plan(ctx, HealthFixReq{Finding: f})
	if err != nil {
		t.Fatal(err)
	}
	fr := p.Detail.(health.FixResult)
	var d SourcesDetail
	if err := json.Unmarshal(fr.Detail, &d); err != nil || fr.Change != string(KindSources) || len(d.Results) != 1 {
		t.Fatalf("one: %+v", d)
	}
	if r := d.Results[0]; d.Linked != 1 || r.Elsewhere != "" || r.To.ID != "k" || r.Folder != filepath.Join("MangaDex", "Kagurabachi") ||
		r.Outcome == nil || r.Outcome.Dir != r.Folder || len(r.Outcome.Reasons) == 0 {
		t.Fatalf("one: %+v", r)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(root, "MangaDex", "Kagurabachi", "[0001.0] Chapter 1.cbz")) || exists(filepath.Join(root, "MangaPlus", "Kagurabachi")) {
		t.Fatal("not moved to MangaDex's directory")
	}
	undoLast(t, c)
	if got, _ := c.Library.Manga(ctx, kagura.ID); len(got.Sources) != 0 || !exists(filepath.Join(root, "MangaPlus", "Kagurabachi", "[0001.0] Chapter 1.cbz")) {
		t.Errorf("not undone %+v", got)
	}
}
