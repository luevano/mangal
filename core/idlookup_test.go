package core

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/mangal/v5/library"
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
func (p idProvider) MangaIDByChapterURL(_ context.Context, url string) (string, bool, error) {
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
	if got := strings.Join(plan.Lines, "; "); got != "p: 2 chapters in 1 manga; q: 1 chapter in 1 manga (can't be looked up: not installed)" {
		t.Fatalf("plan: %s", got)
	}
	// a site that can't be looked up is listed, nothing to apply
	if only, err := c.Changes.Plan(ctx, IDLookupReq{Providers: []string{"q"}}); err != nil || !only.Nothing || len(only.Lines) != 2 {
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
	if got := strings.Join(lines, "; "); got != "p: 1 chapter of 2 got their manga id (0 requests, 1 not on the site any more)" {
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

// fakeSite answers the lookups like a site would, counting them by kind.
type fakeSite struct {
	// id is the provider's, one per test: clients are held by it across cores
	id string
	// mangas are the chapters' manga ids by URL
	mangas map[string]string
	// lists are the manga ids' chapter URLs, all of mangas' when nil
	lists  map[string][]string
	titles map[string][]string
	calls  map[string]int
}

func (s *fakeSite) MangaIDByChapterURL(_ context.Context, url string) (string, bool, error) {
	s.calls["lookup"]++
	id, ok := s.mangas[url]
	return id, ok, nil
}

func (s *fakeSite) ChapterURLsByMangaID(_ context.Context, id string) ([]string, error) {
	s.calls["list"]++
	if s.lists != nil {
		return s.lists[id], nil
	}
	var urls []string
	for _, url := range slices.Sorted(maps.Keys(s.mangas)) {
		if s.mangas[url] == id {
			urls = append(urls, url)
		}
	}
	return urls, nil
}

func (s *fakeSite) MangaIDsByTitle(_ context.Context, title string) ([]string, error) {
	s.calls["titles"]++
	return s.titles[title], nil
}

type siteLoader struct {
	p    libmangal.Provider
	site *fakeSite
}

func (l siteLoader) String() string { return l.site.id }
func (l siteLoader) Info() libmangal.ProviderInfo {
	return libmangal.ProviderInfo{ID: l.site.id, Name: "P", Version: "0.1.0"}
}
func (l siteLoader) Load(context.Context) (libmangal.Provider, error) { return l.p, nil }

// lookupProvider can only look chapters up, listProvider lists a manga's chapters too,
// titleProvider names mangas by title too.
type lookupProvider struct {
	libmangal.Provider
	site *fakeSite
}

func (p lookupProvider) Info() libmangal.ProviderInfo { return siteLoader{site: p.site}.Info() }
func (lookupProvider) SetLogger(*logger.Logger)       {}
func (lookupProvider) Close() error                   { return nil }
func (p lookupProvider) MangaIDByChapterURL(ctx context.Context, url string) (string, bool, error) {
	return p.site.MangaIDByChapterURL(ctx, url)
}

type listProvider struct{ lookupProvider }

func (p listProvider) ChapterURLsByMangaID(ctx context.Context, id string) ([]string, error) {
	return p.site.ChapterURLsByMangaID(ctx, id)
}

type titleProvider struct{ listProvider }

// batchProvider looks many chapters up at once too.
type batchProvider struct{ titleProvider }

func (p batchProvider) MangaIDsByChapterURLs(_ context.Context, urls []string) (map[string]string, error) {
	p.site.calls["batch"]++
	ids := map[string]string{}
	for _, url := range urls {
		if id, ok := p.site.mangas[url]; ok {
			ids[url] = id
		}
	}
	return ids, nil
}

func (p titleProvider) MangaIDsByTitle(ctx context.Context, title string) ([]string, error) {
	return p.site.MangaIDsByTitle(ctx, title)
}

// lookupCore is a core with the site's provider.
func lookupCore(t *testing.T, p libmangal.Provider, site *fakeSite) *Core {
	t.Helper()
	c, _ := testCore(t)
	env := c.env
	env.Loaders = func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{siteLoader{p, site}}, nil
	}
	c, err := New(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// chapters are n chapters of library manga 1 at https://p/c/<first + i>.
func chapters(first, n int) []library.IDLookupChapter {
	var items []library.IDLookupChapter
	for i := range n {
		items = append(items, library.IDLookupChapter{Path: fmt.Sprint(first + i), ChapterURL: fmt.Sprintf("https://p/c/%d", first+i), Manga: 1, Title: "Berserk"})
	}
	return items
}

// mangasOf: chapters first.. of the manga id.
func mangasOf(into map[string]string, id string, first, n int) map[string]string {
	if into == nil {
		into = map[string]string{}
	}
	for i := range n {
		into[fmt.Sprintf("https://p/c/%d", first+i)] = id
	}
	return into
}

// TestIDLookupPerManga: a library manga costs a lookup and its site manga's list, not a
// request per chapter.
func TestIDLookupPerManga(t *testing.T) {
	split := mangasOf(mangasOf(nil, "a", 0, 5), "b", 5, 5)
	partial := mangasOf(nil, "a", 0, 10)
	for _, tt := range []struct {
		name  string
		p     func(*fakeSite) libmangal.Provider
		site  fakeSite
		items []library.IDLookupChapter
		calls map[string]int
		found int
	}{
		{"one manga", func(s *fakeSite) libmangal.Provider { return listProvider{lookupProvider{site: s}} },
			fakeSite{mangas: mangasOf(nil, "a", 0, 10)}, chapters(0, 10), map[string]int{"lookup": 1, "list": 1}, 10},
		{"two site mangas", func(s *fakeSite) libmangal.Provider { return listProvider{lookupProvider{site: s}} },
			fakeSite{mangas: split}, chapters(0, 10), map[string]int{"lookup": 2, "list": 2}, 10},
		// the list misses 2: each is looked up, the list isn't asked again
		{"partial list", func(s *fakeSite) libmangal.Provider { return listProvider{lookupProvider{site: s}} },
			fakeSite{mangas: partial, lists: map[string][]string{"a": slices.Sorted(maps.Keys(mangasOf(nil, "a", 0, 8)))}}, chapters(0, 10), map[string]int{"lookup": 3, "list": 1}, 10},
		{"no lists", func(s *fakeSite) libmangal.Provider { return lookupProvider{site: s} },
			fakeSite{mangas: mangasOf(nil, "a", 0, 10)}, chapters(0, 10), map[string]int{"lookup": 10}, 10},
		// the title names the manga: no lookup at all
		{"by title", func(s *fakeSite) libmangal.Provider { return titleProvider{listProvider{lookupProvider{site: s}}} },
			fakeSite{mangas: mangasOf(nil, "a", 0, 10), titles: map[string][]string{"Berserk": {"x", "a"}}}, chapters(0, 10), map[string]int{"titles": 1, "list": 2}, 10},
		{"title of another manga", func(s *fakeSite) libmangal.Provider { return titleProvider{listProvider{lookupProvider{site: s}}} },
			fakeSite{mangas: mangasOf(nil, "a", 0, 10), titles: map[string][]string{"Berserk": {"x"}}}, chapters(0, 10), map[string]int{"titles": 1, "list": 2, "lookup": 1}, 10},
		// every chapter at once, 2 the site doesn't have
		{"batch", func(s *fakeSite) libmangal.Provider {
			return batchProvider{titleProvider{listProvider{lookupProvider{site: s}}}}
		}, fakeSite{mangas: mangasOf(nil, "a", 0, 8), titles: map[string][]string{"Berserk": {"a"}}}, chapters(0, 10), map[string]int{"batch": 1}, 8},
		// 2 the site doesn't have
		{"gone", func(s *fakeSite) libmangal.Provider { return listProvider{lookupProvider{site: s}} },
			fakeSite{mangas: mangasOf(nil, "a", 0, 8)}, chapters(0, 10), map[string]int{"lookup": 3, "list": 1}, 8},
		// a removed manga: its first, last and middle chapters asked, the rest gone without asking
		{"removed manga", func(s *fakeSite) libmangal.Provider { return listProvider{lookupProvider{site: s}} },
			fakeSite{mangas: map[string]string{}}, chapters(0, 90), map[string]int{"lookup": 3}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			site := tt.site
			site.id, site.calls = "p-"+strings.ReplaceAll(tt.name, " ", "-"), map[string]int{}
			c := lookupCore(t, tt.p(&site), &site)
			found, line, warn := c.lookupIDs(context.Background(), library.ProviderIDs{Provider: site.id, Items: tt.items})
			if warn || len(found)-countGone(found) != tt.found || len(found) != len(tt.items) {
				t.Errorf("found %d, warn %v: %s", len(found), warn, line)
			}
			for _, f := range found {
				if want := site.mangas[fmt.Sprintf("https://p/c/%s", f.path)]; f.id != want {
					t.Errorf("chapter %s: %q, want %q", f.path, f.id, want)
				}
			}
			if !maps.Equal(site.calls, tt.calls) {
				t.Errorf("calls %v, want %v", site.calls, tt.calls)
			}
		})
	}
}

// the URLs downloads recorded match the site's list despite the host's case, "www." or
// a trailing slash
func TestIDLookupSameURL(t *testing.T) {
	site := &fakeSite{id: "p-same-url", mangas: mangasOf(nil, "a", 0, 2), calls: map[string]int{}}
	c := lookupCore(t, listProvider{lookupProvider{site: site}}, site)
	items := chapters(0, 2)
	items[1].ChapterURL = "https://WWW.P/c/1/"
	found, line, _ := c.lookupIDs(context.Background(), library.ProviderIDs{Provider: site.id, Items: items})
	if len(found) != 2 || site.calls["lookup"] != 1 {
		t.Errorf("found %d with %v: %s", len(found), site.calls, line)
	}
	if !strings.HasSuffix(line.String(), "p-same-url: 2 chapters of 2 got their manga id (0 requests)") {
		t.Errorf("line %q", line)
	}
}
