package cmd

import (
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

func TestLibraryTrack(t *testing.T) {
	libSt, err := cache.Storage()
	lib := libSt.Library()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := lib.RecordDownload(root, "Track", storage.Download{Path: root + "/Track/1.cbz", Provider: "p", MangaID: "track", MangaTitle: "Track", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := lib.MangaBySource("p", "track")
	if err := lib.AddMetadataIDs(m.ID, []metadata.ID{{Raw: "30002", Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist}}); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(m.ID, 10)
	run := func(args ...string) (string, error) {
		return runCmd(t, libraryTrackCmd, func() error { return libraryTrackCmd.RunE(libraryTrackCmd, args) })
	}
	t.Cleanup(func() {
		for _, f := range []string{"progress", "started", "id", "off", "sync", "remote", "provider", "manga-id"} {
			libraryTrackCmd.Flags().Lookup(f).Changed = false
		}
		libraryTrackArgs.ID = ""
		libraryTrackArgs.Off, libraryTrackArgs.Sync, libraryTrackArgs.Remote, libraryTrackArgs.Provider, libraryTrackArgs.MangaID = false, false, false, "", ""
	})

	if out, err := run(id); err != nil || !strings.Contains(out, "AniList  not tracked  id 30002") || !strings.Contains(out, "Kitsu  not tracked (no id") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	_ = libraryTrackCmd.Flags().Set("progress", "3")
	_ = libraryTrackCmd.Flags().Set("started", "2026-01-02")
	if out, err := run(id, "al"); err != nil || !strings.Contains(out, "AniList  tracked, 3 chapters read  started 2026-01-02  id 30002  pending") || !strings.Contains(out, "not logged into AniList") {
		t.Fatalf("track: %v\n%s", err, out)
	}
	if _, err := run(id, "kt"); err == nil || !strings.Contains(err.Error(), "link it first") {
		t.Errorf("kitsu without an id: %v", err)
	}
	if _, err := run(id, "mu"); err == nil {
		t.Error("mangaupdates isn't a tracker")
	}
	libraryTrackCmd.Flags().Lookup("progress").Changed = false
	libraryTrackCmd.Flags().Lookup("started").Changed = false
	// sent now: still not logged in
	_ = libraryTrackCmd.Flags().Set("sync", "true")
	if out, err := run(id); err != nil || !strings.Contains(out, "sent 0, 1 pending") || !strings.Contains(out, "AniList  tracked") {
		t.Errorf("sync: %v\n%s", err, out)
	}
	if out, err := run(); err != nil || !strings.Contains(out, "sent 0, 1 pending") || strings.Contains(out, "AniList") {
		t.Errorf("sync all: %v\n%s", err, out)
	}
	if _, err := run(id, "al"); err == nil {
		t.Error("sync of one tracker taken")
	}
	libraryTrackCmd.Flags().Lookup("sync").Changed, libraryTrackArgs.Sync = false, false
	if _, err := run(); err == nil {
		t.Error("no manga taken")
	}
	// a provider's manga outside the library
	_ = libraryTrackCmd.Flags().Set("provider", "p")
	_ = libraryTrackCmd.Flags().Set("manga-id", "elsewhere")
	if out, err := run(); err != nil || !strings.Contains(out, "AniList  not tracked (no id: bind it first, or --id)") {
		t.Errorf("provider list: %v\n%s", err, out)
	}
	if _, err := run("al"); err == nil || !strings.Contains(err.Error(), "bind it first") {
		t.Errorf("provider unbound: %v", err)
	}
	for _, f := range []string{"provider", "manga-id"} {
		libraryTrackCmd.Flags().Lookup(f).Changed = false
	}
	libraryTrackArgs.Provider, libraryTrackArgs.MangaID = "", ""
	// not logged in: the tracker can't be asked
	libraryTrackArgs.MarkRead = true
	if _, err := run(id, "al"); err == nil || !strings.Contains(err.Error(), "can't be asked") {
		t.Errorf("mark read: %v", err)
	}
	libraryTrackArgs.MarkRead = false
	_ = libraryTrackCmd.Flags().Set("off", "true")
	if out, err := run(id, "al"); err != nil || !strings.Contains(out, "not tracked on AniList anymore") {
		t.Fatalf("off: %v\n%s", err, out)
	}
	libraryTrackCmd.Flags().Lookup("off").Changed, libraryTrackArgs.Off = false, false
	// your own id: Kitsu without one of the manga
	_ = libraryTrackCmd.Flags().Set("id", "7")
	if out, err := run(id, "kt"); err != nil || !strings.Contains(out, "Kitsu  tracked, 0 chapters read  your id 7") {
		t.Errorf("own id: %v\n%s", err, out)
	}
}
