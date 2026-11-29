package storage

import (
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
)

func TestTracking(t *testing.T) {
	data := openData(t)
	library := Library{DB: data}
	if err := library.RecordDownload("/lib", "Berserk", Download{Path: "/lib/Berserk/1.cbz", Provider: "p", MangaID: "berserk", MangaTitle: "Berserk", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	berserk, _, _ := library.MangaBySource("p", "berserk")
	tracking := Tracking{DB: data}.Of("david")

	// untracked: a read changes nothing
	if changed, err := tracking.Read(berserk.ID, 3, "2026-11-29"); err != nil || len(changed) != 0 {
		t.Fatalf("got %v, %v", changed, err)
	}
	if err := tracking.Set(Track{Manga: berserk.ID, Source: metadata.IDCodeAnilist, Progress: 5}); err != nil {
		t.Fatal(err)
	}
	if err := tracking.Set(Track{Manga: berserk.ID, Source: metadata.IDCodeKitsu, Started: "2026-01-02", Progress: 2}); err != nil {
		t.Fatal(err)
	}
	// lower than AniList's: only its start date; Kitsu's progress goes up
	changed, err := tracking.Read(berserk.ID, 3.5, "2026-11-29")
	if err != nil || len(changed) != 2 {
		t.Fatalf("got %+v, %v", changed, err)
	}
	if al := changed[0]; al.Source != metadata.IDCodeAnilist || al.Progressed || !al.StartedNow || al.Progress != 5 || al.Started != "2026-11-29" {
		t.Errorf("anilist %+v", al)
	}
	if kt := changed[1]; kt.Source != metadata.IDCodeKitsu || !kt.Progressed || kt.StartedNow || kt.Progress != 3 || kt.Started != "2026-01-02" {
		t.Errorf("kitsu %+v", kt)
	}
	// only the sources asked
	if changed, _ := tracking.Read(berserk.ID, 9, "2026-11-30", metadata.IDCodeAnilist); len(changed) != 1 || changed[0].Progress != 9 {
		t.Errorf("got %+v", changed)
	}
	// another user's are theirs
	if list, _ := (Tracking{DB: data}).Of("other").List(berserk.ID); len(list) != 0 {
		t.Errorf("other user %+v", list)
	}
	if err := tracking.Remove(berserk.ID, metadata.IDCodeKitsu); err != nil {
		t.Fatal(err)
	}
	if list, _ := tracking.List(berserk.ID); len(list) != 1 || list[0].Source != metadata.IDCodeAnilist || list[0].Progress != 9 {
		t.Errorf("got %+v", list)
	}
	// a rename takes it along
	if _, err := data.Exec(`INSERT INTO serve_users (name, hash, perms, created) VALUES ('david', '', 'admin', 0)`); err != nil {
		t.Fatal(err)
	}
	if err := (Users{DB: data}).Rename("david", "dave"); err != nil {
		t.Fatal(err)
	}
	if list, _ := (Tracking{DB: data}).Of("dave").List(berserk.ID); len(list) != 1 {
		t.Errorf("renamed %+v", list)
	}
	// forgetting the manga forgets its tracking
	if err := library.RemoveManga(berserk.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := data.QueryRow(`SELECT count(*) FROM tracking`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d rows left, %v", n, err)
	}
}

func TestSeedTracking(t *testing.T) {
	data := openData(t)
	st := Storage{Data: data}
	library, history := st.Library(), st.History()
	for _, m := range []string{"berserk", "monster", "unread"} {
		if err := library.RecordDownload("/lib", m, Download{Path: "/lib/" + m + "/1.cbz", Provider: "p", MangaID: m, MangaTitle: m, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	berserk, _, _ := library.MangaBySource("p", "berserk")
	monster, _, _ := library.MangaBySource("p", "monster")
	if err := st.Bindings().Set(Binding{Provider: "p", MangaID: "berserk", Source: metadata.IDCodeAnilist, ID: "30002"}); err != nil {
		t.Fatal(err)
	}
	if err := library.AddMetadataIDs(monster.ID, []metadata.ID{{Raw: "1", Code: metadata.IDCodeKitsu, Source: metadata.IDSourceKitsu}}); err != nil {
		t.Fatal(err)
	}
	first := time.Date(2025, 4, 3, 12, 0, 0, 0, time.Local)
	for i, ch := range []float32{1, 12.5, 4} {
		if err := history.Of("david").Record(Read{Provider: "p", MangaID: "berserk", MangaTitle: "Berserk", Chapter: ch, LibraryManga: berserk.ID, Last: first.AddDate(0, 0, i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := history.Of("david").Record(Read{Provider: "p", MangaID: "monster", MangaTitle: "Monster", Chapter: 2, LibraryManga: monster.ID, Last: first}); err != nil {
		t.Fatal(err)
	}

	// MyAnimeList is on but nothing has its id; Kitsu is off
	n, err := st.SeedTracking([]metadata.IDCode{metadata.IDCodeAnilist, metadata.IDCodeMyAnimeList})
	if err != nil || n != 1 {
		t.Fatalf("seeded %d, %v", n, err)
	}
	list, _ := st.Tracking().Of("david").List(berserk.ID)
	if len(list) != 1 || list[0].Source != metadata.IDCodeAnilist || list[0].Progress != 12 || list[0].Started != "2025-04-03" {
		t.Errorf("got %+v", list)
	}
	if list, _ := st.Tracking().Of("david").List(monster.ID); len(list) != 0 {
		t.Errorf("monster %+v", list)
	}
	// once
	if err := st.Tracking().Of("david").Remove(berserk.ID, metadata.IDCodeAnilist); err != nil {
		t.Fatal(err)
	}
	if n, err := st.SeedTracking([]metadata.IDCode{metadata.IDCodeAnilist}); err != nil || n != 0 {
		t.Errorf("seeded again %d, %v", n, err)
	}
}

func TestHistorySuggestion(t *testing.T) {
	data := openData(t)
	st := Storage{Data: data}
	if err := st.Library().RecordDownload("/lib", "Berserk", Download{Path: "/lib/Berserk/1.cbz", Provider: "p", MangaID: "berserk", MangaTitle: "Berserk", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	berserk, _, _ := st.Library().MangaBySource("p", "berserk")
	if n, err := st.History().Of("david").Suggestion(berserk.ID); err != nil || n != 0 {
		t.Errorf("none read: %d, %v", n, err)
	}
	for _, ch := range []float32{3, 7.5} {
		if err := st.History().Of("david").Record(Read{Provider: "p", MangaID: "berserk", Chapter: ch, LibraryManga: berserk.ID, Last: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := st.History().Of("david").Suggestion(berserk.ID); n != 7 {
		t.Errorf("got %d, want 7", n)
	}
	if n, _ := st.History().Of("other").Suggestion(berserk.ID); n != 0 {
		t.Errorf("other user %d", n)
	}
}
