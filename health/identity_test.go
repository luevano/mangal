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
		upgrade: library.UpgradePlan{Unfillable: 2, Kinds: []library.KindCount{
			{Kind: library.UpgradeOrigin, What: library.UpgradeWhat(library.UpgradeOrigin), Chapters: 273, Mangas: 1},
			{Kind: library.UpgradeHash, What: library.UpgradeWhat(library.UpgradeHash), Chapters: 900, Mangas: 40}}},
		unattached: []storage.Unattached{{Provider: "mango-mangasee", MangaID: "b", Rows: 4}, {Provider: "x", MangaID: "y", Rows: 1}},
		resolve: func(p libmangal.ProviderInfo, id string) (storage.TrackKey, error) {
			if p.ID == "mango-mangasee" {
				return storage.TrackKey{Manga: 3}, nil
			}
			return storage.TrackKey{Provider: p.ID, MangaID: id}, nil
		},
	}
	f := checkChapterRecords(s)
	if len(f) != 1 || f[0].Severity != Warning || !strings.Contains(f[0].Message, "db fills the provider manga (db only): 273 chapters") || len(f[0].Details) != 3 || f[0].Fix.Commands[0] != "mangal library upgrade" {
		t.Errorf("L12 %+v", f)
	}
	u := checkUnattached(s)
	if len(u) != 1 || !strings.Contains(u[0].Message, "the library's Berserk") {
		t.Errorf("L13 %+v", u)
	}
	if checkChapterRecords(&snapshot{}) != nil {
		t.Error("nothing to fill, a finding")
	}
}
