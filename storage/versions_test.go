package storage

import (
	"path/filepath"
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
	// rewritten in place: the version in use has the file's size too
	if err := lib.SetHash("/lib/M/1.cbz", "h", 45, 1, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if v, _ := lib.DownloadVersions("/lib/M/1.cbz"); len(v) != 1 || v[0].Size != 45 {
		t.Fatalf("size after a rewrite: %+v", v)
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

// the versions recorded before their origin: the originals get their download's manga and
// chapter, a provider's keeps what it had (its titles unknown)
func TestMigrateVersionOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	// the schema before versionOrigin (its index in dataMigrations)
	old, err := Open(path, dataMigrations[:62])
	if err != nil {
		t.Fatal(err)
	}
	// the row as that schema has it (RecordDownload writes the columns added since)
	if _, err := old.Exec(`INSERT INTO downloads (path, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, format, pages, downloaded)
VALUES ('/lib/M/1.cbz', 'p', 'm', 'Chainsaw Man', 0, 1, 'Dog & Chainsaw', 'https://p/1', 'CBZ', 10, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO chapter_versions (download, file, kind, provider, chapter_url, format, created, active) VALUES
('/lib/M/1.cbz', '', 'original', 'p', 'https://p/1', 'CBZ', 1, 1), ('/lib/M/1.cbz', '1-aa.cbz', 'provider', 'q', 'https://q/1', 'CBZ', 2, 0)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	list, err := Library{DB: data}.DownloadVersions("/lib/M/1.cbz")
	if err != nil || len(list) != 2 {
		t.Fatalf("versions %+v %v", list, err)
	}
	orig, other := list[0], list[1]
	if orig.MangaID != "m" || orig.MangaTitle != "Chainsaw Man" || orig.ChapterTitle != "Dog & Chainsaw" || orig.Chapter == nil || *orig.Chapter != 1 || orig.Provider != "p" {
		t.Errorf("original %+v", orig)
	}
	if other.Provider != "q" || other.ChapterURL != "https://q/1" || other.MangaTitle != "" || other.ChapterTitle != "" || other.Chapter != nil || other.Source != 0 {
		t.Errorf("provider version %+v", other)
	}
}
