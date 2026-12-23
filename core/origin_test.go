package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
)

type originLoader struct{ asked *[]string }

func (originLoader) String() string { return "op" }
func (originLoader) Info() libmangal.ProviderInfo {
	return libmangal.ProviderInfo{ID: "op", Name: "OP", Version: "0.1.0"}
}
func (l originLoader) Load(context.Context) (libmangal.Provider, error) {
	return originProvider{asked: l.asked}, nil
}

// originProvider has the manga "om" (Old Manga), counting what it's asked.
type originProvider struct {
	libmangal.Provider
	asked *[]string
}

func (originProvider) Info() libmangal.ProviderInfo { return originLoader{}.Info() }
func (originProvider) SetLogger(*logger.Logger)     {}
func (originProvider) Close() error                 { return nil }
func (p originProvider) MangaByID(_ context.Context, id string) (mangadata.Manga, bool, error) {
	*p.asked = append(*p.asked, "id "+id)
	if id != "om" {
		return nil, false, nil
	}
	return &testManga{info: mangadata.MangaInfo{ID: "om", Title: "Old Manga"}}, true, nil
}
func (p originProvider) SearchMangas(_ context.Context, query string) ([]mangadata.Manga, error) {
	*p.asked = append(*p.asked, "search "+query)
	return []mangadata.Manga{&testManga{info: mangadata.MangaInfo{ID: "om", Title: "Berserk"}}}, nil
}

// TestOrigin: only the chosen chapters of the provider get the site manga (a typed id is
// checked once), no source is added, the files stay; undo restores them.
func TestOrigin(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	var asked []string
	env := c.env
	env.Loaders = func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{originLoader{asked: &asked}}, nil
	}
	var err error
	if c, err = New(ctx, env); err != nil {
		t.Fatal(err)
	}
	m := addManga(t, c, filepath.Join("Src", "Berserk"), "src", "s1", "Berserk", 1, 2, 3, 4)
	lib := c.env.Storage.Library()
	if _, err := lib.DB.Exec(`UPDATE downloads SET provider = CASE WHEN chapter < 4 THEN 'op' ELSE provider END,
		manga_id = CASE WHEN chapter < 4 THEN '' ELSE manga_id END, chapter_url = 'https://old.example/' || chapter`); err != nil {
		t.Fatal(err)
	}
	ids := func() map[float32]string {
		t.Helper()
		downloads, err := lib.Downloads(m.ID)
		if err != nil {
			t.Fatal(err)
		}
		out := map[float32]string{}
		for _, d := range downloads {
			out[d.Chapter] = d.Provider + " " + d.MangaID
		}
		return out
	}

	// a typed id the site doesn't have
	if _, err := c.Changes.Plan(ctx, OriginReq{Manga: m.ID, Provider: "op", MangaID: "typo"}); err == nil || !strings.Contains(err.Error(), `no manga with id "typo" on op`) {
		t.Fatalf("typo: %v", err)
	}
	asked = nil
	plan, err := c.Changes.Plan(ctx, OriginReq{Manga: m.ID, Provider: "op", MangaID: "om", Chapters: "2-3"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Lines, "; "); got != `chapters 2-3 → op "Old Manga" (om)` || len(asked) != 1 {
		t.Fatalf("plan: %s, asked %q", got, asked)
	}
	res, err := c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
	if err != nil || res.Detail != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	want := map[float32]string{1: "op ", 2: "op om", 3: "op om", 4: "src s1"}
	if got := ids(); !equalMaps(got, want) {
		t.Errorf("ids %v, want %v", got, want)
	}
	if after, _ := c.manga(m.ID); len(after.Sources) != 1 || after.Path() != m.Path() {
		t.Errorf("the manga changed: %+v", after)
	}

	// linked after their download, their URL (an old site's) says nothing of the new id
	if hosts, err := lib.ChapterHosts(); err != nil || len(hosts[[2]string{"op", "om"}]) != 0 || len(hosts[[2]string{"src", "s1"}]) != 1 {
		t.Errorf("hosts %v %v", hosts, err)
	}

	// the rest without an id, from a search of the title; a picked manga isn't asked again
	asked = nil
	plan, err = c.Changes.Plan(ctx, OriginReq{Manga: m.ID, Provider: "op"})
	if err != nil || strings.Join(plan.Lines, "; ") != `chapter 1 → op "Berserk" (om)` || strings.Join(asked, ",") != "search Berserk" {
		t.Fatalf("search: %q %q %v", plan.Lines, asked, err)
	}
	asked = nil
	if plan, err = c.Changes.Plan(ctx, OriginReq{Manga: m.ID, Provider: "op", MangaID: "om", Title: "Berserk"}); err != nil || len(asked) != 0 {
		t.Fatalf("picked: %q %v", asked, err)
	}

	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := ids(); got[2] != "op " || got[3] != "op " {
		t.Errorf("undone: %v", got)
	}

	if _, err := c.Changes.Plan(ctx, OriginReq{Manga: m.ID, Provider: "op", MangaID: "om", Paths: []string{"nope"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a path of no chapter: %v", err)
	}
}

func equalMaps(a, b map[float32]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
