package display

import (
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

func TestDuplicateLines(t *testing.T) {
	al := func(raw string) metadata.ID {
		return metadata.ID{Raw: raw, Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}
	}
	mal := func(raw string) metadata.ID {
		return metadata.ID{Raw: raw, Source: metadata.IDSourceMyAnimeList, Code: metadata.IDCodeMyAnimeList}
	}
	mangas := []storage.Manga{
		{ID: 1, Title: "OPM", Parent: "/dl/mango-mangadex", Dir: "OPM [alid-74347]", Chapters: 3, MetadataIDs: []metadata.ID{al("74347"), mal("44347")}},
		{ID: 2, Title: "One-Punch Man", Parent: "/dl/mango-mangadex", Dir: "One-Punch Man (2012) [alid-74347]", Chapters: 40,
			Sources: []storage.Source{{Provider: "mango-mangadex", MangaID: "d8a9", Current: true}}},
		{ID: 3, Title: "Berserk", Parent: "/dl/mango-mangadex", Dir: "Berserk", Chapters: 10, MetadataIDs: []metadata.ID{al("30002"), mal("2")}},
		{ID: 4, Title: "Berserk copy", Parent: "/dl/Weeb Central", Dir: "Berserk", Chapters: 12, MetadataIDs: []metadata.ID{mal("2")}},
		{ID: 5, Title: "Alone", Parent: "/dl", Dir: "Alone", MetadataIDs: []metadata.ID{al("1")}},
	}
	// one-punch man's AniList id is its source's binding, its MAL id the same as OPM's
	bindings := []storage.Binding{
		{Provider: "mango-mangadex", MangaID: "d8a9", Source: metadata.IDCodeAnilist, ID: "74347"},
		{Provider: "mango-mangadex", MangaID: "d8a9", Source: metadata.IDCodeMyAnimeList, ID: "44347"},
	}
	watched := func(m storage.Manga) bool { return m.ID == 3 }

	got := strings.Join(DuplicateLines(library.Duplicates(mangas, bindings, watched), "/dl"), "\n")
	for _, want := range []string{
		"1 AniList id is in more than one folder (merge them into the keep):",
		"  AniList 74347:",
		"    keep 2  One-Punch Man  40 chapters  mango-mangadex  mango-mangadex/One-Punch Man (2012) [alid-74347]",
		"         1  OPM  3 chapters  no provider  mango-mangadex/OPM [alid-74347]",
		"1 MyAnimeList id is in more than one folder",
		"    keep 3  Berserk  10 chapters  no provider, watched  mango-mangadex/Berserk",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lines miss %q:\n%s", want, got)
		}
	}
}

func TestSourceLines(t *testing.T) {
	moved := time.Date(2026, 10, 12, 4, 0, 0, 0, time.Local)
	several := []storage.Source{
		{Provider: "mango-weebcentral", MangaID: "01J", Moved: moved, Current: true},
		{Provider: "mango-asurascans", MangaID: "dungeon-odyssey"},
	}
	lines := SourceLines(several)
	if len(lines) != 2 || lines[0] != "source: mango-weebcentral 01J · moved 2026-10-12" || lines[1] != "previous: mango-asurascans dungeon-odyssey" {
		t.Errorf("lines %q", lines)
	}
}
