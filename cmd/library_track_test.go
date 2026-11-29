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
	lib, err := cache.Library()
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
		for _, f := range []string{"progress", "started", "off"} {
			libraryTrackCmd.Flags().Lookup(f).Changed = false
		}
		libraryTrackArgs.Off = false
	})

	if out, err := run(id); err != nil || !strings.Contains(out, "AniList  not tracked  id 30002") || !strings.Contains(out, "Kitsu  not tracked (no id") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	_ = libraryTrackCmd.Flags().Set("progress", "3")
	_ = libraryTrackCmd.Flags().Set("started", "2026-01-02")
	if out, err := run(id, "al"); err != nil || !strings.Contains(out, "AniList  tracked, 3 chapters read  started 2026-01-02") || !strings.Contains(out, "not logged into AniList") {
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
	_ = libraryTrackCmd.Flags().Set("off", "true")
	if out, err := run(id, "al"); err != nil || !strings.Contains(out, "not tracked on AniList anymore") {
		t.Fatalf("off: %v\n%s", err, out)
	}
}
