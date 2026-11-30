package client

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// fakeTracker is a tracker's list entry of the manga: what's set on it is recorded and
// applied.
type fakeTracker struct {
	entry   metadata.ListEntryState
	found   bool
	gets    int
	entries []metadata.ListEntry
	err     error
	// loggedOut trackers aren't logged in
	loggedOut map[metadata.IDCode]bool
}

func (f *fakeTracker) GetListEntryContext(context.Context, int) (metadata.ListEntryState, bool, error) {
	f.gets++
	return f.entry, f.found, f.err
}

func (f *fakeTracker) SetListEntryContext(_ context.Context, _ int, entry metadata.ListEntry) error {
	if f.err != nil {
		return f.err
	}
	f.entries = append(f.entries, entry)
	f.found = true
	if entry.Progress != nil {
		f.entry.Progress = *entry.Progress
	}
	if !entry.StartDate.IsZero() {
		f.entry.StartDate = entry.StartDate
	}
	return nil
}

// progress are the chapters read set on it.
func (f *fakeTracker) progress() []int {
	var out []int
	for _, e := range f.entries {
		if e.Progress != nil {
			out = append(out, *e.Progress)
		}
	}
	return out
}

// fakeTrackers makes every tracker the fake (logged in, unless loggedOut), and adds a
// library manga of the provider's manga with the AniList id 30013; it's its id.
func fakeTrackers(t *testing.T, provider, mangaID string, loggedOut ...metadata.IDCode) (*fakeTracker, int64) {
	t.Helper()
	fake := &fakeTracker{loggedOut: map[metadata.IDCode]bool{}}
	for _, c := range loggedOut {
		fake.loggedOut[c] = true
	}
	old := trackerFor
	trackerFor = func(_ context.Context, _ string, code metadata.IDCode) (trackerAPI, error) {
		if fake.loggedOut[code] {
			return nil, nil
		}
		return fake, nil
	}
	st, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	lib := st.Library()
	if err := lib.RecordDownload(t.TempDir(), mangaID, storage.Download{Path: t.TempDir() + "/1.cbz", Provider: provider, MangaID: mangaID, MangaTitle: mangaID, Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, err := lib.MangaBySource(provider, mangaID)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.AddMetadataIDs(m.ID, []metadata.ID{{Raw: "30013", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		trackerFor = old
		_ = lib.RemoveManga(m.ID)
		// nothing pending is left for the next tests
		_, _ = st.Data.Exec(`DELETE FROM tracking_sources`)
	})
	return fake, m.ID
}

func TestMarkDownloaded(t *testing.T) {
	t.Cleanup(func() {
		_ = config.Read.History.AnilistOnDownload.Set(false)
		config.Incognito = false
		for _, e := range []func(bool) error{config.Read.History.Local.Set, config.Read.History.Anilist.Set} {
			_ = e(true)
		}
	})
	fake, manga := fakeTrackers(t, "p", "op")
	m := &bindManga{id: "op"}
	results := Results{
		{Chapter: bindChapter{manga: m, number: 3}, Down: &metadata.DownloadedChapter{}},
		{Chapter: bindChapter{manga: m, number: 5.5}, Down: &metadata.DownloadedChapter{}},
		{Chapter: bindChapter{manga: m, number: 9}, Err: context.DeadlineExceeded},
	}
	options := libmangal.DownloadOptions{Directory: t.TempDir()}
	if err := config.Read.History.AnilistOnDownload.Set(true); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if fake.entries != nil {
		t.Fatalf("untracked, synced %v", fake.entries)
	}
	if _, _, err := SetTrack(context.Background(), testStorage(t), localUserT(t), storage.TrackKey{Manga: manga}, metadata.IDCodeAnilist, new(0), new("2026-01-02")); err != nil {
		t.Fatal(err)
	}
	fake.entries = nil
	if err := config.Read.History.AnilistOnDownload.Set(false); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if fake.entries != nil {
		t.Fatalf("off, synced %v", fake.entries)
	}
	if err := config.Read.History.AnilistOnDownload.Set(true); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if p := fake.progress(); len(p) != 1 || p[0] != 5 || !fake.entries[0].StartDate.IsZero() {
		t.Errorf("synced %+v, want the highest downloaded: 5", fake.entries)
	}
	// a read to the temp dir isn't a download
	markDownloaded(context.Background(), "p", Results{{Chapter: bindChapter{manga: m, number: 7}, Down: &metadata.DownloadedChapter{}}}, libmangal.DownloadOptions{Directory: path.Temp()})
	if len(fake.entries) != 1 {
		t.Errorf("temp dir synced: %v", fake.entries)
	}
	if err := config.SetIncognito(); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", Results{{Chapter: bindChapter{manga: m, number: 7}, Down: &metadata.DownloadedChapter{}}}, options)
	if len(fake.entries) != 1 || config.Read.History.Local.Get() || config.Read.History.Anilist.Get() {
		t.Errorf("incognito: synced %v, local %v", fake.entries, config.Read.History.Local.Get())
	}
}

func testStorage(t *testing.T) storage.Storage {
	t.Helper()
	st, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func localUserT(t *testing.T) string {
	t.Helper()
	user, err := cache.LocalUser()
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// TestTrackRead: an untracked manga sends nothing; turned on, the tracker's progress and
// start date are taken (B); a read counts and is sent, never lowering the tracker's, and
// keeps its start date; exact values are set exactly; the master switch off counts nothing.
func TestTrackRead(t *testing.T) {
	t.Cleanup(func() { _ = config.Read.History.Kitsu.Set(false) })
	if err := config.Read.History.Kitsu.Set(true); err != nil {
		t.Fatal(err)
	}
	fake, manga := fakeTrackers(t, "p", "berserk", metadata.IDCodeKitsu)
	key := storage.TrackKey{Manga: manga}
	user := localUserT(t)
	ctx := context.Background()
	st := testStorage(t)
	row := func() storage.Track {
		t.Helper()
		list, err := st.Tracking().Of(user).List(key)
		if err != nil || len(list) != 1 {
			t.Fatalf("rows %+v, %v", list, err)
		}
		return list[0]
	}

	// untracked: nothing is sent
	if synced, err := TrackRead(ctx, user, key, 3); err != nil || synced != nil || fake.gets != 0 {
		t.Fatalf("untracked: %v %v %d", synced, err, fake.gets)
	}
	// no kitsu id: it can't be tracked there
	if _, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeKitsu, nil, nil); !errors.Is(err, ErrNoTrackerID) {
		t.Errorf("no kitsu id: %v", err)
	}
	// turned on without values: the tracker's higher progress and its start date are taken,
	// nothing is written there
	if err := st.History().Of(user).Record(storage.Read{Provider: "p", MangaID: "berserk", Chapter: 4.5, LibraryManga: manga, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	fake.entry, fake.found = metadata.ListEntryState{Progress: 6, StartDate: localDate("2025-05-05"), Status: "CURRENT"}, true
	if synced, syncErr, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, nil); err != nil || syncErr != nil || !synced || fake.entries != nil {
		t.Fatalf("on: %t %v %v %+v", synced, syncErr, err, fake.entries)
	}
	if r := row(); r.Progress != 6 || r.Started != "2025-05-05" || r.Pending != 0 {
		t.Errorf("on: %+v", r)
	}
	// an older chapter: nothing; the next one is sent, the start date isn't
	if synced, _ := TrackRead(ctx, user, key, 2); synced != nil || fake.entries != nil {
		t.Errorf("older: %v %+v", synced, fake.entries)
	}
	if synced, err := TrackRead(ctx, user, key, 7); err != nil || len(synced) != 1 || len(fake.entries) != 1 || *fake.entries[0].Progress != 7 || !fake.entries[0].StartDate.IsZero() {
		t.Fatalf("next: %v %v %+v", synced, err, fake.entries)
	}
	// explicit values are set exactly, lower too
	if synced, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, new(1), new("2025-12-01")); err != nil || !synced || len(fake.entries) != 2 ||
		*fake.entries[1].Progress != 1 || fake.entries[1].StartDate.Format(time.DateOnly) != "2025-12-01" {
		t.Errorf("exact: %v %+v", err, fake.entries)
	}
	if r := row(); r.Progress != 1 || r.Started != "2025-12-01" || r.Pending != 0 {
		t.Errorf("row %+v", r)
	}
	// a start date typed only: the progress isn't sent
	if _, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, new("2025-12-02")); err != nil || len(fake.entries) != 3 || fake.entries[2].Progress != nil {
		t.Errorf("started only: %v %+v", err, fake.entries)
	}
	// the master switch off: counted nowhere
	if err := config.Read.History.Anilist.Set(false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Read.History.Anilist.Set(true) })
	if synced, _ := TrackRead(ctx, user, key, 8); synced != nil || len(fake.entries) != 3 || row().Progress != 1 {
		t.Errorf("off: %v %+v", synced, fake.entries)
	}
	// a bad date
	if _, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, new("12/01/2025")); err == nil {
		t.Error("bad date taken")
	}
}

// TestTrackPending: a read logged out or failing counts here and waits (pending); the next
// read sends every pending row, so does a login; the start date set by a read gives way to
// the tracker's.
func TestTrackPending(t *testing.T) {
	fake, manga := fakeTrackers(t, "p", "vagabond", metadata.IDCodeAnilist)
	key := storage.TrackKey{Manga: manga}
	user := localUserT(t)
	ctx := context.Background()
	st := testStorage(t)
	tracking := st.Tracking().Of(user)

	// on while logged out: saved, pending
	if synced, syncErr, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, nil); err != nil || syncErr != nil || synced {
		t.Fatalf("on: %t %v %v", synced, syncErr, err)
	}
	if synced, err := TrackRead(ctx, user, key, 3); err != nil || synced != nil {
		t.Fatalf("logged out: %v %v", synced, err)
	}
	rows, _ := tracking.PendingRows()
	if len(rows) != 1 || rows[0].Progress != 3 || rows[0].Started != time.Now().Format(time.DateOnly) || fake.gets != 0 {
		t.Fatalf("pending %+v, %d asked", rows, fake.gets)
	}
	// logged in: the login sends it; the tracker's start date and higher progress win
	delete(fake.loggedOut, metadata.IDCodeAnilist)
	fake.entry, fake.found = metadata.ListEntryState{Progress: 2, StartDate: localDate("2024-02-02")}, true
	logins.OnLogin(ctx, user, cache.AnilistAuthHistory)
	if len(fake.entries) != 1 || *fake.entries[0].Progress != 3 || !fake.entries[0].StartDate.IsZero() {
		t.Fatalf("login: %+v", fake.entries)
	}
	if list, _ := tracking.List(key); len(list) != 1 || list[0].Pending != 0 || list[0].Started != "2024-02-02" {
		t.Errorf("after the login %+v", list)
	}
	// a failed send: counted, pending; the next read sends both
	fake.err = errors.New("offline")
	if _, err := TrackRead(ctx, user, key, 4); err == nil {
		t.Error("no error")
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 1 || rows[0].Progress != 4 {
		t.Fatalf("failed %+v", rows)
	}
	fake.err = nil
	if synced, err := TrackRead(ctx, user, key, 5); err != nil || len(synced) != 1 || *fake.entries[len(fake.entries)-1].Progress != 5 {
		t.Fatalf("next read: %v %v %+v", synced, err, fake.entries)
	}
	// the tracker has none: the read's start date is sent
	fake.entry, fake.found = metadata.ListEntryState{}, false
	if _, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, new("")); err != nil {
		t.Fatal(err)
	}
	if err := tracking.Resend(key); err != nil {
		t.Fatal(err)
	}
	if _, err := TrackRead(ctx, user, key, 6); err != nil {
		t.Fatal(err)
	}
	if last := fake.entries[len(fake.entries)-1]; last.StartDate.Format(time.DateOnly) != time.Now().Format(time.DateOnly) || *last.Progress != 6 {
		t.Errorf("no start date there: %+v", last)
	}
	if rows, _ := tracking.PendingRows(); len(rows) != 0 {
		t.Errorf("left %+v", rows)
	}
}

// TestTrackSource: a provider's manga outside the library is tracked by its source with the
// id of its binding, and its rows move to the library manga when it's downloaded.
func TestTrackSource(t *testing.T) {
	fake, _ := fakeTrackers(t, "p", "unused")
	user := localUserT(t)
	ctx := context.Background()
	st := testStorage(t)
	key := storage.TrackKey{Provider: "p", MangaID: "monster"}
	if _, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, nil); !errors.Is(err, ErrNoTrackerID) {
		t.Fatalf("unbound: %v", err)
	}
	if err := st.Bindings().Set(storage.Binding{Provider: "p", MangaID: "monster", Source: metadata.IDCodeAnilist, ID: "19"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = st.Bindings().Remove("p", "monster", metadata.IDCodeAnilist) })
	if got, _ := st.Library().Resolve(libmangal.ProviderInfo{ID: "p"}, "monster"); got != key {
		t.Errorf("key %+v", got)
	}
	if synced, _, err := SetTrack(ctx, st, user, key, metadata.IDCodeAnilist, nil, nil); err != nil || !synced {
		t.Fatalf("on: %t %v", synced, err)
	}
	if synced, err := TrackRead(ctx, user, key, 2); err != nil || len(synced) != 1 || *fake.entries[len(fake.entries)-1].Progress != 2 {
		t.Fatalf("read: %v %v %+v", synced, err, fake.entries)
	}
	if err := st.Library().RecordDownload(t.TempDir(), "Monster", storage.Download{Path: t.TempDir() + "/1.cbz", Provider: "p", MangaID: "monster", MangaTitle: "Monster", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := st.Library().MangaBySource("p", "monster")
	t.Cleanup(func() { _ = st.Library().RemoveManga(m.ID) })
	if got, _ := st.Library().Resolve(libmangal.ProviderInfo{ID: "p"}, "monster"); got != (storage.TrackKey{Manga: m.ID}) {
		t.Errorf("key in the library %+v", got)
	}
	if list, _ := st.Tracking().Of(user).List(storage.TrackKey{Manga: m.ID}); len(list) != 1 || list[0].Progress != 2 {
		t.Errorf("moved %+v", list)
	}
}

// the library manga's own id wins over its sources' bindings
func TestTrackerIDOwnFirst(t *testing.T) {
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib, bindings := storage.Library{DB: db}, storage.Bindings{DB: db}
	if err := bindings.Set(storage.Binding{Provider: "p", MangaID: "a", Source: metadata.IDCodeAnilist, ID: "2"}); err != nil {
		t.Fatal(err)
	}
	if err := lib.RecordDownload("/lib", "A", storage.Download{Path: "/lib/A/1.cbz", Provider: "p", MangaID: "a", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := lib.MangaByFolder("/lib", "A")
	if id, _ := TrackerID(bindings, storage.TrackKey{Manga: m.ID}, metadata.IDCodeAnilist); id != "2" {
		t.Errorf("from the source: %q", id)
	}
	if err := lib.SetLinks(storage.LinkChange{Manga: m.ID, Links: map[metadata.IDCode]string{metadata.IDCodeAnilist: "7"}}); err != nil {
		t.Fatal(err)
	}
	if id, _ := TrackerID(bindings, storage.TrackKey{Manga: m.ID}, metadata.IDCodeAnilist); id != "7" {
		t.Errorf("own: %q", id)
	}
}
