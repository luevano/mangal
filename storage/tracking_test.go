package storage

import (
	"testing"
	"time"

	"github.com/luevano/libmangal"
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
	if changed, err := tracking.Read(TrackKey{Manga: berserk.ID}, 3, "2026-11-29"); err != nil || len(changed) != 0 {
		t.Fatalf("got %v, %v", changed, err)
	}
	if err := tracking.Set(Track{TrackKey: TrackKey{Manga: berserk.ID}, Source: metadata.IDCodeAnilist, Progress: 5}); err != nil {
		t.Fatal(err)
	}
	if err := tracking.Set(Track{TrackKey: TrackKey{Manga: berserk.ID}, Source: metadata.IDCodeKitsu, Started: "2026-01-02", Progress: 2}); err != nil {
		t.Fatal(err)
	}
	// lower than AniList's: only its start date; Kitsu's progress goes up
	changed, err := tracking.Read(TrackKey{Manga: berserk.ID}, 3.5, "2026-11-29")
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
	if changed, _ := tracking.Read(TrackKey{Manga: berserk.ID}, 9, "2026-11-30", metadata.IDCodeAnilist); len(changed) != 1 || changed[0].Progress != 9 {
		t.Errorf("got %+v", changed)
	}
	// another user's are theirs
	if list, _ := (Tracking{DB: data}).Of("other").List(TrackKey{Manga: berserk.ID}); len(list) != 0 {
		t.Errorf("other user %+v", list)
	}
	if err := tracking.Remove(TrackKey{Manga: berserk.ID}, metadata.IDCodeKitsu); err != nil {
		t.Fatal(err)
	}
	if list, _ := tracking.List(TrackKey{Manga: berserk.ID}); len(list) != 1 || list[0].Source != metadata.IDCodeAnilist || list[0].Progress != 9 {
		t.Errorf("got %+v", list)
	}
	// a rename takes it along
	if _, err := data.Exec(`INSERT INTO serve_users (name, hash, perms, created) VALUES ('david', '', 'admin', 0)`); err != nil {
		t.Fatal(err)
	}
	if err := (Users{DB: data}).Rename("david", "dave"); err != nil {
		t.Fatal(err)
	}
	if list, _ := (Tracking{DB: data}).Of("dave").List(TrackKey{Manga: berserk.ID}); len(list) != 1 {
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
	n, err := st.SeedTracking(func(string) []metadata.IDCode {
		return []metadata.IDCode{metadata.IDCodeAnilist, metadata.IDCodeMyAnimeList}
	})
	if err != nil || n != 1 {
		t.Fatalf("seeded %d, %v", n, err)
	}
	list, _ := st.Tracking().Of("david").List(TrackKey{Manga: berserk.ID})
	if len(list) != 1 || list[0].Source != metadata.IDCodeAnilist || list[0].Progress != 12 || list[0].Started != "2025-04-03" {
		t.Errorf("got %+v", list)
	}
	if list, _ := st.Tracking().Of("david").List(TrackKey{Manga: monster.ID}); len(list) != 0 {
		t.Errorf("monster %+v", list)
	}
	// never asked about: not sent alone, a read of a chapter it has already sends it
	tracking := st.Tracking().Of("david")
	if rows, err := tracking.PendingRows(); err != nil || len(rows) != 0 {
		t.Errorf("pending after seeding %+v %v", rows, err)
	}
	if changed, err := tracking.Read(TrackKey{Manga: berserk.ID}, 12, "2026-11-30"); err != nil || len(changed) != 1 || changed[0].Progressed || changed[0].Progress != 12 {
		t.Errorf("read %+v %v", changed, err)
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 1 || rows[0].Pending&PendingRead == 0 {
		t.Errorf("pending after the read %+v", rows)
	}
	// once
	if err := st.Tracking().Of("david").Remove(TrackKey{Manga: berserk.ID}, metadata.IDCodeAnilist); err != nil {
		t.Fatal(err)
	}
	if n, err := st.SeedTracking(func(string) []metadata.IDCode { return []metadata.IDCode{metadata.IDCodeAnilist} }); err != nil || n != 0 {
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
	if n, err := st.History().Of("david").Suggestion(TrackKey{Manga: berserk.ID}); err != nil || n != 0 {
		t.Errorf("none read: %d, %v", n, err)
	}
	for _, ch := range []float32{3, 7.5} {
		if err := st.History().Of("david").Record(Read{Provider: "p", MangaID: "berserk", Chapter: ch, LibraryManga: berserk.ID, Last: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := st.History().Of("david").Suggestion(TrackKey{Manga: berserk.ID}); n != 7 {
		t.Errorf("got %d, want 7", n)
	}
	if n, _ := st.History().Of("other").Suggestion(TrackKey{Manga: berserk.ID}); n != 0 {
		t.Errorf("other user %d", n)
	}
}

// TestTrackingPending: a read marks the row pending, Sent clears it with the tracker's
// values unless the row changed meanwhile, Resend marks it again.
func TestTrackingPending(t *testing.T) {
	data := openData(t)
	library := Library{DB: data}
	if err := library.RecordDownload("/lib", "Berserk", Download{Path: "/lib/Berserk/1.cbz", Provider: "p", MangaID: "berserk", MangaTitle: "Berserk", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	berserk, _, _ := library.MangaBySource("p", "berserk")
	key := TrackKey{Manga: berserk.ID}
	tracking := Tracking{DB: data}.Of("david")
	if err := tracking.Set(Track{TrackKey: key, Source: metadata.IDCodeAnilist, Progress: 2}); err != nil {
		t.Fatal(err)
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 0 {
		t.Fatalf("pending %+v", rows)
	}
	if _, err := tracking.Read(key, 3, "2026-11-29"); err != nil {
		t.Fatal(err)
	}
	rows, err := tracking.PendingRows()
	if err != nil || len(rows) != 1 || rows[0].Pending != PendingRead || rows[0].Progress != 3 || rows[0].Manga != berserk.ID {
		t.Fatalf("pending %+v, %v", rows, err)
	}
	before := rows[0]
	// another read meanwhile: not cleared
	if _, err := tracking.Read(key, 4, "2026-11-29"); err != nil {
		t.Fatal(err)
	}
	after := before
	after.Progress, after.Started = 10, "2025-01-01"
	if done, err := tracking.Sent(before, after); err != nil || done {
		t.Errorf("changed meanwhile: %t %v", done, err)
	}
	rows, _ = tracking.PendingRows()
	before = rows[0]
	if done, err := tracking.Sent(before, after); err != nil || !done {
		t.Fatalf("sent: %t %v", done, err)
	}
	if list, _ := tracking.List(key); len(list) != 1 || list[0].Pending != 0 || list[0].Progress != 10 || list[0].Started != "2025-01-01" {
		t.Errorf("after %+v", list)
	}
	if err := tracking.Resend(key); err != nil {
		t.Fatal(err)
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 1 || rows[0].Pending != PendingRead {
		t.Errorf("resend %+v", rows)
	}
}

// TestTrackingSources: a provider's manga outside the library is tracked by its source, the
// rows move to the library manga once the source joins it (a download, an added source).
func TestTrackingSources(t *testing.T) {
	data := openData(t)
	st := Storage{Data: data}
	library, tracking := st.Library(), st.Tracking().Of("david")
	monster := TrackKey{Provider: "p", MangaID: "monster"}
	if err := tracking.Set(Track{TrackKey: monster, Source: metadata.IDCodeAnilist, Progress: 1, Pending: PendingRead}); err != nil {
		t.Fatal(err)
	}
	if err := tracking.Set(Track{TrackKey: monster, Source: metadata.IDCodeKitsu, Started: "2026-01-02", Progress: 1, Status: metadata.ListOnHold, Score: 14, Finished: "2026-02-03", Private: true}); err != nil {
		t.Fatal(err)
	}
	if changed, err := tracking.Read(monster, 5, "2026-11-29", metadata.IDCodeAnilist); err != nil || len(changed) != 1 || changed[0].Progress != 5 || changed[0].Started != "2026-11-29" {
		t.Fatalf("read %+v, %v", changed, err)
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 1 || rows[0].TrackKey != monster {
		t.Errorf("pending %+v", rows)
	}
	if err := st.History().Of("david").Record(Read{Provider: "p", MangaID: "monster", Chapter: 6.5, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.History().Of("david").Suggestion(monster); n != 6 {
		t.Errorf("suggestion %d", n)
	}

	// downloaded: the library manga has them now
	if err := library.RecordDownload("/lib", "Monster", Download{Path: "/lib/Monster/1.cbz", Provider: "p", MangaID: "monster", MangaTitle: "Monster", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := library.MangaBySource("p", "monster")
	list, _ := tracking.List(TrackKey{Manga: m.ID})
	if len(list) != 2 || list[0].Source != metadata.IDCodeAnilist || list[0].Progress != 5 || list[0].Pending != PendingRead || list[1].Started != "2026-01-02" ||
		list[1].Status != metadata.ListOnHold || list[1].Score != 14 || list[1].Finished != "2026-02-03" || !list[1].Private {
		t.Errorf("moved %+v", list)
	}
	if left, _ := tracking.List(monster); len(left) != 0 {
		t.Errorf("left %+v", left)
	}

	// a source added to a tracked library manga: the higher progress and the first start date win
	vagabond := TrackKey{Provider: "q", MangaID: "monster"}
	if err := tracking.Set(Track{TrackKey: vagabond, Source: metadata.IDCodeAnilist, Started: "2020-01-01", Progress: 9, Pending: PendingProgress}); err != nil {
		t.Fatal(err)
	}
	if err := tracking.Set(Track{TrackKey: vagabond, Source: metadata.IDCodeKitsu, Started: "2020-01-01", Progress: 0, Status: metadata.ListDropped, Score: 2}); err != nil {
		t.Fatal(err)
	}
	if added, err := library.AddSource(m.ID, Source{Provider: "q", MangaID: "monster", Title: "Monster"}); err != nil || !added {
		t.Fatalf("add source %t %v", added, err)
	}
	list, _ = tracking.List(TrackKey{Manga: m.ID})
	if len(list) != 2 || list[0].Progress != 9 || list[0].Started != "2026-11-29" || list[0].Pending != PendingRead|PendingProgress ||
		list[1].Progress != 1 || list[1].Started != "2026-01-02" || list[1].Status != metadata.ListOnHold || list[1].Score != 14 {
		t.Errorf("merged %+v", list)
	}
}

func TestMigrateOldIDsTracking(t *testing.T) {
	cache, data := openBoth(t)
	st := Storage{Cache: cache, Data: data}
	tracking := st.Tracking().Of("david")
	for _, tr := range []Track{
		{TrackKey: TrackKey{Provider: "mango-mangasee", MangaID: "berserk"}, Source: metadata.IDCodeAnilist, Progress: 1},
		{TrackKey: TrackKey{Provider: "mango-weebcentral", MangaID: "berserk"}, Source: metadata.IDCodeAnilist, Progress: 4},
		{TrackKey: TrackKey{Provider: "mango-mangasee", MangaID: "vagabond"}, Source: metadata.IDCodeKitsu, Progress: 2},
	} {
		if err := tracking.Set(tr); err != nil {
			t.Fatal(err)
		}
	}
	oldIDs, err := st.FindOldIDs([]libmangal.ProviderLoader{loader{weebCentral}})
	if err != nil || len(oldIDs) != 1 || oldIDs[0].Tracking != 2 {
		t.Fatalf("got %+v, %v", oldIDs, err)
	}
	if err := st.MigrateOldIDs(oldIDs); err != nil {
		t.Fatal(err)
	}
	if b, _ := tracking.List(TrackKey{Provider: "mango-weebcentral", MangaID: "berserk"}); len(b) != 1 || b[0].Progress != 4 {
		t.Errorf("berserk %+v", b)
	}
	if v, _ := tracking.List(TrackKey{Provider: "mango-weebcentral", MangaID: "vagabond"}); len(v) != 1 || v[0].Progress != 2 {
		t.Errorf("vagabond %+v", v)
	}
	var n int
	if err := data.QueryRow(`SELECT count(*) FROM tracking_sources WHERE provider = 'mango-mangasee'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d left, %v", n, err)
	}
}
