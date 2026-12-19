package health

import (
	"strings"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

func TestChapterRecordsAndUnattached(t *testing.T) {
	s := &snapshot{
		mangas: []storage.Manga{{ID: 3, Title: "Berserk"}},
		upgrade: library.UpgradePlan{Unfillable: 3, Kinds: []library.KindCount{
			{Kind: library.UpgradeOrigin, What: library.UpgradeWhat(library.UpgradeOrigin), Chapters: 273, Mangas: 1},
			{Kind: library.UpgradeHash, What: library.UpgradeWhat(library.UpgradeHash), Chapters: 900, Mangas: 40}},
			Mangas: []library.MangaUpgrade{{ID: 3, Title: "Berserk", NoSourceID: []library.ProviderRange{
				{Provider: "mango-mangadex", Chapters: 1, Ranges: "117"}, {Provider: "mango-batoto", Chapters: 2, Ranges: "1-2"}}}}},
		loaders:    []libmangal.ProviderLoader{loader{libmangal.ProviderInfo{ID: "mango-mangadex"}}},
		unattached: []storage.Unattached{{Provider: "mango-mangasee", MangaID: "b", Rows: 4}, {Provider: "x", MangaID: "y", Rows: 1}},
		resolve: func(p libmangal.ProviderInfo, id string) (storage.TrackKey, error) {
			if p.ID == "mango-mangasee" {
				return storage.TrackKey{Manga: 3}, nil
			}
			return storage.TrackKey{Provider: p.ID, MangaID: id}, nil
		},
	}
	f := checkChapterRecords(s)
	if len(f) != 1 || f[0].Severity != Warning || !strings.Contains(f[0].MessageText(), "db fills the provider manga (db only): 273 chapters") || len(f[0].Details) != 3 || steps(f[0])[0] != "upgrade" {
		t.Fatalf("L12 %+v", f)
	}
	// the chapters of an installed provider are an item with the fix, mango-batoto's never can be
	if items := f[0].Items; len(items) != 1 || items[0].Part != "mango-mangadex" || items[0].Subject.ID != 3 || items[0].MessageText() != "chapter 117 from mango-mangadex: no provider manga id" ||
		steps(items[0])[0] != "origin manga=3 provider=mango-mangadex" || !strings.Contains(f[0].MessageText(), "no provider manga id: 1 chapter") {
		t.Errorf("L12 items %+v", f[0])
	}
	u := checkUnattached(s)
	if len(u) != 1 || !strings.Contains(u[0].MessageText(), "the library's Berserk") {
		t.Errorf("L13 %+v", u)
	}
	if checkChapterRecords(&snapshot{}) != nil {
		t.Error("nothing to fill, a finding")
	}
}
