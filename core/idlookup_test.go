package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
)

type idLoader struct{ ids map[string]string }

func (idLoader) String() string { return "p" }
func (idLoader) Info() libmangal.ProviderInfo {
	return libmangal.ProviderInfo{ID: "p", Name: "P", Version: "0.1.0"}
}
func (l idLoader) Load(context.Context) (libmangal.Provider, error) {
	return idProvider{ids: l.ids}, nil
}

type idProvider struct {
	libmangal.Provider
	ids map[string]string
}

func (idProvider) Info() libmangal.ProviderInfo { return idLoader{}.Info() }
func (idProvider) SetLogger(*logger.Logger)     {}
func (idProvider) Close() error                 { return nil }
func (p idProvider) ChapterMangaID(_ context.Context, url string) (string, bool, error) {
	id, ok := p.ids[url]
	return id, ok, nil
}

// TestIDLookup: chapters of a provider the manga has no source on get the id their site
// gives, one the site doesn't have stays without, a provider not installed is skipped.
func TestIDLookup(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	env := c.env
	env.Loaders = func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{idLoader{ids: map[string]string{"https://p/c/1": "pm"}}}, nil
	}
	var err error
	if c, err = New(ctx, env); err != nil {
		t.Fatal(err)
	}
	m := addManga(t, c, filepath.Join("Src", "Berserk"), "src", "s1", "Berserk", 1, 2, 3, 4)
	lib := c.env.Storage.Library()
	for n, set := range map[int][2]string{1: {"p", "https://p/c/1"}, 2: {"p", "https://p/c/gone"}, 3: {"q", "https://q/c/3"}} {
		if _, err := lib.DB.Exec(`UPDATE downloads SET provider = ?, manga_id = '', chapter_url = ? WHERE chapter = ?`, set[0], set[1], n); err != nil {
			t.Fatal(err)
		}
	}

	plan, err := c.Changes.Plan(ctx, IDLookupReq{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(plan.Lines, "; "); got != "p: 2 chapters in 1 manga; q: 1 chapter in 1 manga" {
		t.Fatalf("plan: %s", got)
	}
	if only, err := c.Changes.Plan(ctx, IDLookupReq{Providers: []string{"q"}}); err != nil || len(only.Lines) != 1 {
		t.Fatalf("q only: %v %v", only.Lines, err)
	}
	res, err := c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range res.Lines {
		lines = append(lines, l.Text)
	}
	if got := strings.Join(lines, "; "); !strings.HasPrefix(got, "p: 1 chapter of 2 got their manga id (1 not on the site any more); q: skipped") {
		t.Errorf("lines: %s", got)
	}
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range downloads {
		want := map[float32]string{1: "pm", 2: "", 3: "", 4: "s1"}[d.Chapter]
		if d.MangaID != want {
			t.Errorf("chapter %g: manga id %q, want %q", d.Chapter, d.MangaID, want)
		}
	}
	if res.Snapshot == "" {
		t.Error("no snapshot to undo")
	}
}
