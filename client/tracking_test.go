package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// fakeTracker records what's set on it.
type fakeTracker struct {
	progress []int
	entries  []metadata.ListEntry
	err      error
}

func (f *fakeTracker) SetMangaProgressContext(_ context.Context, _, chapter int) error {
	f.progress = append(f.progress, chapter)
	return f.err
}

func (f *fakeTracker) SetListEntryContext(_ context.Context, _ int, entry metadata.ListEntry) error {
	f.entries = append(f.entries, entry)
	return f.err
}

// fakeTrackers makes every tracker the fake (logged in, unless loggedOut), and adds a
// library manga of the provider's manga with the AniList id 30013; it's its id.
func fakeTrackers(t *testing.T, provider, mangaID string, loggedOut ...metadata.IDCode) (*fakeTracker, int64) {
	t.Helper()
	fake := &fakeTracker{}
	old := trackerFor
	trackerFor = func(_ context.Context, _ string, code metadata.IDCode) (trackerAPI, error) {
		for _, c := range loggedOut {
			if c == code {
				return nil, nil
			}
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
	if fake.progress != nil {
		t.Fatalf("untracked, synced %v", fake.progress)
	}
	if _, _, err := SetTrack(context.Background(), testStorage(t), localUserT(t), manga, metadata.IDCodeAnilist, new(0), new("2026-01-02")); err != nil {
		t.Fatal(err)
	}
	fake.entries = nil
	if err := config.Read.History.AnilistOnDownload.Set(false); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if fake.progress != nil {
		t.Fatalf("off, synced %v", fake.progress)
	}
	if err := config.Read.History.AnilistOnDownload.Set(true); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if len(fake.progress) != 1 || fake.progress[0] != 5 || fake.entries != nil {
		t.Errorf("synced %v %v, want the highest downloaded: 5", fake.progress, fake.entries)
	}
	// a read to the temp dir isn't a download
	markDownloaded(context.Background(), "p", Results{{Chapter: bindChapter{manga: m, number: 7}, Down: &metadata.DownloadedChapter{}}}, libmangal.DownloadOptions{Directory: path.Temp()})
	if len(fake.progress) != 1 {
		t.Errorf("temp dir synced: %v", fake.progress)
	}
	if err := config.SetIncognito(); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", Results{{Chapter: bindChapter{manga: m, number: 7}, Down: &metadata.DownloadedChapter{}}}, options)
	if len(fake.progress) != 1 || config.Read.History.Local.Get() || config.Read.History.Anilist.Get() {
		t.Errorf("incognito: synced %v, local %v", fake.progress, config.Read.History.Local.Get())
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

func TestTrackRead(t *testing.T) {
	t.Cleanup(func() { _ = config.Read.History.Kitsu.Set(false) })
	if err := config.Read.History.Kitsu.Set(true); err != nil {
		t.Fatal(err)
	}
	fake, manga := fakeTrackers(t, "p", "berserk", metadata.IDCodeKitsu)
	user := localUserT(t)
	ctx := context.Background()

	// untracked: nothing is sent
	if synced, err := TrackRead(ctx, user, manga, 3); err != nil || synced != nil || fake.progress != nil {
		t.Fatalf("untracked: %v %v %v", synced, err, fake.progress)
	}
	// no kitsu id: it can't be tracked there
	if _, _, err := SetTrack(ctx, testStorage(t), user, manga, metadata.IDCodeKitsu, nil, nil); !errors.Is(err, ErrNoTrackerID) {
		t.Errorf("no kitsu id: %v", err)
	}
	// turned on without values: the suggestion, synced as a read
	st, _ := cache.Storage()
	if err := st.History().Of(user).Record(storage.Read{Provider: "p", MangaID: "berserk", Chapter: 4.5, LibraryManga: manga, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if synced, syncErr, err := SetTrack(ctx, testStorage(t), user, manga, metadata.IDCodeAnilist, nil, nil); err != nil || syncErr != nil || !synced || len(fake.progress) != 1 || fake.progress[0] != 4 {
		t.Fatalf("on: %t %v %v %v", synced, syncErr, err, fake.progress)
	}
	// a read: the start date is set and sent, an older chapter doesn't lower it
	if synced, err := TrackRead(ctx, user, manga, 2); err != nil || len(synced) != 1 || len(fake.progress) != 1 || len(fake.entries) != 1 || fake.entries[0].StartDate.Format(time.DateOnly) != time.Now().Format(time.DateOnly) || fake.entries[0].Progress != nil {
		t.Fatalf("first read: %v %v %v %+v", synced, err, fake.progress, fake.entries)
	}
	// the next chapter: +1
	if _, err := TrackRead(ctx, user, manga, 5); err != nil || len(fake.progress) != 2 || fake.progress[1] != 5 || len(fake.entries) != 1 {
		t.Fatalf("next: %v %v %+v", err, fake.progress, fake.entries)
	}
	// read again: nothing
	if synced, _ := TrackRead(ctx, user, manga, 5); synced != nil || len(fake.progress) != 2 {
		t.Errorf("again: %v %v", synced, fake.progress)
	}
	// explicit values are set exactly, lower too
	if synced, _, err := SetTrack(ctx, testStorage(t), user, manga, metadata.IDCodeAnilist, new(1), new("2025-12-01")); err != nil || !synced || len(fake.entries) != 2 || *fake.entries[1].Progress != 1 || fake.entries[1].StartDate.Format(time.DateOnly) != "2025-12-01" {
		t.Errorf("exact: %v %+v", err, fake.entries)
	}
	list, _ := st.Tracking().Of(user).List(manga)
	if len(list) != 1 || list[0].Progress != 1 || list[0].Started != "2025-12-01" {
		t.Errorf("row %+v", list)
	}
	// the master switch off: counted nowhere
	if err := config.Read.History.Anilist.Set(false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Read.History.Anilist.Set(true) })
	if synced, _ := TrackRead(ctx, user, manga, 8); synced != nil || len(fake.progress) != 2 {
		t.Errorf("off: %v %v", synced, fake.progress)
	}
	// a bad date
	if _, _, err := SetTrack(ctx, testStorage(t), user, manga, metadata.IDCodeAnilist, nil, new("12/01/2025")); err == nil {
		t.Error("bad date taken")
	}
}
