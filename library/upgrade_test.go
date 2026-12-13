package library

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func TestUpgrade(t *testing.T) {
	root := t.TempDir()
	lib := newLibrary(t)
	fsys := afero.NewOsFs()
	for _, dir := range []string{"Overgeared", "Solo"} {
		if err := lib.RememberMangaDir(root, dir, libmangal.MangaDirInfo{}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, dir, "[0001.0] One.cbz")
		writeCBZ(t, path, "1")
		if err := lib.RecordDownload(root, dir, storage.Download{Path: path, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	og, _, _ := lib.MangaByFolder(root, "Overgeared")
	// 5.29.3's backfill: a source its downloads didn't get
	if _, err := lib.DB.Exec(`INSERT INTO library_sources (provider, manga_id, manga, title) VALUES ('p', 'og', ?, 'Overgeared')`, og.ID); err != nil {
		t.Fatal(err)
	}
	mangas, _ := lib.Mangas()
	plan, err := PlanUpgrade(lib, mangas, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Kinds) != 3 || plan.Kinds[0].Kind != UpgradeOrigin || plan.Kinds[0].Chapters != 1 || plan.Kinds[1].Chapters != 2 || plan.Unfillable != 1 || plan.UpToDate != 0 {
		t.Fatalf("plan %+v", plan)
	}
	i := slices.IndexFunc(plan.Mangas, func(m MangaUpgrade) bool { return m.ID == og.ID })
	if i < 0 || len(plan.Mangas[i].Kinds) != 3 || plan.Mangas[i].Kinds[0].Ranges != "1" || plan.Mangas[i].Kinds[1].What != "db records the content hash (db only)" {
		t.Fatalf("manga %+v", plan.Mangas)
	}
	if s := plan.Summary(); s.Mangas[0].Chapters != nil || plan.Mangas[0].Chapters == nil || len(s.Mangas[0].Kinds) == 0 || plan.ChapterCount() != 2 {
		t.Errorf("summary %+v", s)
	}
	if err := ApplyUpgrade(context.Background(), fsys, lib, plan); err != nil {
		t.Fatal(err)
	}
	mangas, _ = lib.Mangas()
	plan, _ = PlanUpgrade(lib, mangas, nil)
	if len(plan.Kinds) != 0 || plan.Unfillable != 1 || plan.UpToDate != 1 {
		t.Errorf("after %+v", plan)
	}
	if d, _ := lib.Downloads(og.ID); d[0].Provider != "p" || d[0].Hash == "" || d[0].Writer != "" {
		t.Errorf("upgraded %+v", d[0])
	}
}

func TestRanges(t *testing.T) {
	if got := Ranges([]float32{5, 1, 2, 3, 200.5, 3, 7, 8}); got != "1-3, 5, 7-8, 200.5" {
		t.Errorf("got %q", got)
	}
	if got := Ranges([]float32{1, 2, 2.5, 3, 3.5, 5, 85.5, 7, 7.5}); got != "1-3 (+2 extras), 5, 7, 7.5, 85.5" {
		t.Errorf("extras %q", got)
	}
	if got := Ranges(nil); got != "" {
		t.Errorf("got %q", got)
	}
}

type siteLoader struct{ info libmangal.ProviderInfo }

func (l siteLoader) String() string               { return l.info.ID }
func (l siteLoader) Info() libmangal.ProviderInfo { return l.info }
func (l siteLoader) Load(context.Context) (libmangal.Provider, error) {
	return nil, nil
}

// a chapter keeps the provider of the site it came from, whatever folder it's in; its
// manga id comes only from the manga's source on that provider
func TestUpgradeSite(t *testing.T) {
	site := SiteProviders([]libmangal.ProviderLoader{
		siteLoader{libmangal.ProviderInfo{ID: "mango-mangadex", Website: "https://mangadex.org/"}},
		siteLoader{libmangal.ProviderInfo{ID: "mango-weebcentral", Website: "https://weebcentral.com",
			History: []libmangal.ProviderAlias{{ID: "mango-mangasee", Website: "https://mangasee123.com"}}}},
	})
	if site("https://mangadex.org/chapter/x") != "mango-mangadex" || site("https://www.mangasee123.com/read/y") != "mango-weebcentral" || site("https://other.org/z") != "" {
		t.Fatal("site providers")
	}
	root := t.TempDir()
	lib := newLibrary(t)
	if err := lib.RememberMangaDir(root, "Fragrant", libmangal.MangaDirInfo{}); err != nil {
		t.Fatal(err)
	}
	for i, u := range []string{"https://mangadex.org/chapter/1", "https://mangapill.com/chapters/2"} {
		path := filepath.Join(root, "Fragrant", fmt.Sprintf("%d.cbz", i+1))
		writeCBZ(t, path, "1")
		if err := lib.RecordDownload(root, "Fragrant", storage.Download{Path: path, Provider: "mango-mangapill", Chapter: float32(i + 1), ChapterURL: u, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	m, _, _ := lib.MangaByFolder(root, "Fragrant")
	if _, err := lib.DB.Exec(`INSERT INTO library_sources (provider, manga_id, manga, title) VALUES ('mango-mangadex', 'md', ?, 'Fragrant')`, m.ID); err != nil {
		t.Fatal(err)
	}
	if err := lib.FillOrigins(m.ID); err != nil {
		t.Fatal(err)
	}
	m, _, _ = lib.MangaByFolder(root, "Fragrant")
	plan, err := PlanUpgrade(lib, []storage.Manga{m}, func(u string) string {
		return map[string]string{"https://mangadex.org/chapter/1": "mango-mangadex", "https://mangapill.com/chapters/2": "mango-mangapill"}[u]
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Kinds[0].Kind != UpgradeSite || plan.Kinds[0].Chapters != 1 || plan.Unfillable != 1 {
		t.Fatalf("plan %+v", plan.Kinds)
	}
	if ns := plan.Mangas[0].NoSourceID; len(ns) != 1 || ns[0] != (ProviderRange{Provider: "mango-mangapill", Chapters: 1, Ranges: "2"}) {
		t.Fatalf("no source id %+v", ns)
	}
	if err := ApplyUpgrade(context.Background(), afero.NewOsFs(), lib, plan); err != nil {
		t.Fatal(err)
	}
	d, _ := lib.Downloads(m.ID)
	slices.SortFunc(d, func(a, b storage.Download) int { return int(a.Chapter - b.Chapter) })
	if d[0].Provider != "mango-mangadex" || d[0].MangaID != "md" || d[1].Provider != "mango-mangapill" || d[1].MangaID != "" {
		t.Errorf("origins %+v / %+v", d[0], d[1])
	}
}

// a range after "chapters" reads as a count: one chapter is "chapter 117"
func TestChaptersLabel(t *testing.T) {
	for ranges, want := range map[string]string{"117": "chapter 117", "12.5": "chapter 12.5", "1-79, 117": "chapters 1-79, 117", "1-2": "chapters 1-2", "1-79 (+2 extras)": "chapters 1-79 (+2 extras)"} {
		if got := ChaptersLabel(ranges); got != want {
			t.Errorf("%q: %q, want %q", ranges, got, want)
		}
	}
}

// chapters their site no longer has (library ids) are their own range: moved, not looked up
func TestUpgradeGone(t *testing.T) {
	root := t.TempDir()
	lib := newLibrary(t)
	if err := lib.RememberMangaDir(root, "Nano", libmangal.MangaDirInfo{}); err != nil {
		t.Fatal(err)
	}
	for i, u := range []string{"https://pill/c/1", "https://pill/c/2", "https://pill/c/3"} {
		path := filepath.Join(root, "Nano", fmt.Sprintf("%d.cbz", i+1))
		writeCBZ(t, path, "1")
		if err := lib.RecordDownload(root, "Nano", storage.Download{Path: path, Provider: "pill", ChapterURL: u, Chapter: float32(i + 1), Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			if err := lib.SetOriginGone(path); err != nil {
				t.Fatal(err)
			}
		}
	}
	mangas, _ := lib.Mangas()
	plan, err := PlanUpgrade(lib, mangas, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []ProviderRange{{Provider: "pill", Chapters: 1, Ranges: "1"}, {Provider: "pill", Chapters: 2, Ranges: "2-3", Gone: true}}
	if len(plan.Mangas) != 1 || !slices.Equal(plan.Mangas[0].NoSourceID, want) {
		t.Fatalf("no source id %+v", plan.Mangas)
	}
	ids, err := PlanIDLookup(lib, mangas, nil)
	if err != nil || ids.Chapters != 1 {
		t.Errorf("id lookup asks the gone ones: %+v, %v", ids, err)
	}
}
