package storage

import (
	"testing"
	"time"
)

func TestVersions(t *testing.T) {
	lib := Library{DB: openData(t)}
	if err := lib.RecordDownload("/lib", "M", Download{Path: "/lib/M/1.cbz", Provider: "p", MangaID: "m", MangaTitle: "M", Chapter: 1, Format: "CBZ", Pages: 10}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := lib.MangaByFolder("/lib", "M")
	orig := Version{Download: "/lib/M/1.cbz", Kind: VersionOriginal, Provider: "p", Format: "CBZ", Pages: 10, Created: time.Unix(100, 0), Active: true}
	orig, err := lib.AddVersion(orig)
	if err != nil {
		t.Fatal(err)
	}
	repack, err := lib.AddVersion(Version{Download: "/lib/M/1.cbz", File: "1-abc.cbz", Kind: VersionRepack, Steps: []string{"split spreads"}, Format: "CBZ", Pages: 12, Created: time.Unix(200, 0)})
	if err != nil {
		t.Fatal(err)
	}
	// a rename carries the versions
	if err := lib.SetDownloadPath("/lib/M/1.cbz", "/lib/M/1 a.cbz"); err != nil {
		t.Fatal(err)
	}
	list, err := lib.Versions(m.ID)
	if err != nil || len(list) != 2 || list[0].ID != orig.ID || !list[0].Active || list[1].Download != "/lib/M/1 a.cbz" || list[1].Steps[0] != "split spreads" {
		t.Fatalf("versions %+v, %v", list, err)
	}
	orig.Download = "/lib/M/1 a.cbz"
	if err := lib.SwitchVersion(VersionSwitch{To: list[1], From: orig, Parked: "1-def.cbz", Path: "/lib/M/1 a.cbz", Hash: "h", Size: 5}); err != nil {
		t.Fatal(err)
	}
	list, _ = lib.DownloadVersions("/lib/M/1 a.cbz")
	if len(list) != 2 || list[0].ID != repack.ID || list[0].File != "" || list[1].File != "1-def.cbz" || list[1].Active {
		t.Fatalf("switched %+v", list)
	}
	dls, _ := lib.Downloads(m.ID)
	if dls[0].Pages != 12 || dls[0].Hash != "h" {
		t.Errorf("download %+v", dls[0])
	}
	if err := lib.SetKeepOriginal(m.ID, KeepOriginalOn); err != nil {
		t.Fatal(err)
	}
	if v, _ := lib.KeepOriginal(m.ID); v != KeepOriginalOn {
		t.Errorf("keep original %q", v)
	}
	// forgetting the download forgets its versions
	if err := lib.RemoveDownload("/lib/M/1 a.cbz"); err != nil {
		t.Fatal(err)
	}
	if list, _ := lib.DownloadVersions("/lib/M/1 a.cbz"); len(list) != 0 {
		t.Errorf("versions left %+v", list)
	}
}
