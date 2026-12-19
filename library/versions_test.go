package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func TestVersionNames(t *testing.T) {
	if got := VersionTarget("/m/1 a.cbz", "1-ab.tar.gz"); got != "/m/1 a.tar.gz" {
		t.Errorf("target %q", got)
	}
	if got := VersionTarget("/m/1 a", "1-ab.cbz"); got != "/m/1 a.cbz" {
		t.Errorf("target of a folder %q", got)
	}
	if n := VersionName(12.5, "x.tar.gz"); len(n) != len("12.5-00000000.tar.gz") || filepath.Ext(n) != ".gz" {
		t.Errorf("name %q", n)
	}
}

// versioned is a manga folder with chapter 1 and a repack of it kept in .versions/.
func versioned(t *testing.T, root, dir string, number float32) (storage.Library, storage.Manga, storage.Version) {
	t.Helper()
	lib := newLibrary(t)
	name := "[0001.0] One.cbz"
	touch(t, filepath.Join(root, dir, name))
	record(t, lib, root, dir, name, number, "p")
	touch(t, filepath.Join(root, dir, VersionsDir, "1-aa.cbz"))
	v, err := lib.AddVersion(storage.Version{Download: filepath.Join(root, dir, name), File: "1-aa.cbz", Kind: storage.VersionRepack, Format: "CBZ", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	m, _, _ := lib.MangaByFolder(root, dir)
	return lib, m, v
}

func TestVersionsScanDeleteSwitch(t *testing.T) {
	root := t.TempDir()
	lib, m, v := versioned(t, root, "Berserk", 1)
	files := Files{FS: afero.NewOsFs(), Library: lib, Root: root, Modes: DefaultModes}

	// a scan never takes .versions/ for chapters
	res, err := Scanner{FS: files.FS, Library: lib}.ScanManga(context.Background(), m, root, false)
	if err != nil || res.Added != 0 {
		t.Fatalf("scan %+v, %v", res, err)
	}

	active := filepath.Join(m.Path(), "[0001.0] One.cbz")
	parked := filepath.Join(m.Path(), VersionsDir, "1-bb.cbz")
	if err := files.SwitchVersion(context.Background(), active, parked, VersionPath(m.Path(), v), active); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parked); err != nil {
		t.Errorf("parked: %v", err)
	}
	if _, err := os.Stat(VersionPath(m.Path(), v)); !os.IsNotExist(err) {
		t.Errorf("version still in .versions/: %v", err)
	}

}

func TestMergeMovesVersions(t *testing.T) {
	root := t.TempDir()
	lib, other, v := versioned(t, root, "Berserk B", 1)
	touch(t, filepath.Join(root, "Berserk", "[0002.0] Two.cbz"))
	record(t, lib, root, "Berserk", "[0002.0] Two.cbz", 2, "a")
	keep, _, _ := lib.MangaByFolder(root, "Berserk")

	files := Files{FS: afero.NewOsFs(), Library: lib, Root: root, Modes: DefaultModes}
	plan, err := files.PlanMerge(keep, other)
	if err != nil {
		t.Fatal(err)
	}
	if err := files.ApplyMerge(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keep.Path(), VersionsDir, v.File)); err != nil {
		t.Errorf("version not moved: %v", err)
	}
	list, _ := lib.Versions(keep.ID)
	if len(list) != 1 || list[0].Download != filepath.Join(keep.Path(), "[0001.0] One.cbz") {
		t.Errorf("versions %+v", list)
	}

	// deleting the chapter trashes its versions
	dls, _ := lib.Downloads(keep.ID)
	if err := files.DeleteDownload(keep, dls[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(keep.Path(), VersionsDir, v.File)); !os.IsNotExist(err) {
		t.Errorf("version not trashed: %v", err)
	}
}

func TestScanKeepsGoneChapterWithVersions(t *testing.T) {
	root := t.TempDir()
	lib, m, v := versioned(t, root, "Berserk", 1)
	touch(t, filepath.Join(m.Path(), "[0002.0] Two.cbz"))
	record(t, lib, root, "Berserk", "[0002.0] Two.cbz", 2, "p")
	scan := func() ScanResult {
		t.Helper()
		res, err := Scanner{FS: afero.NewOsFs(), Library: lib}.ScanManga(context.Background(), m, root, false)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	one := filepath.Join(m.Path(), "[0001.0] One.cbz")
	_ = os.Remove(one)
	_ = os.Remove(filepath.Join(m.Path(), "[0002.0] Two.cbz"))
	if res := scan(); res.Gone != 1 || res.Removed != 1 {
		t.Fatalf("scan %+v", res)
	}
	dls, _ := lib.Downloads(m.ID)
	if len(dls) != 1 || dls[0].Path != one || dls[0].Gone.IsZero() {
		t.Fatalf("downloads %+v", dls)
	}
	if list, _ := lib.DownloadVersions(one); len(list) != 1 || list[0].ID != v.ID {
		t.Errorf("versions %+v", list)
	}
	gone, err := lib.GoneDownloads()
	if err != nil || len(gone[m.ID]) != 1 {
		t.Errorf("gone %+v, %v", gone, err)
	}

	// back: no longer gone
	touch(t, one)
	scan()
	if dls, _ := lib.Downloads(m.ID); !dls[0].Gone.IsZero() {
		t.Errorf("still gone %+v", dls[0])
	}

	// gone with its version files gone too: forgotten
	_ = os.Remove(one)
	_ = os.Remove(VersionPath(m.Path(), v))
	if res := scan(); res.Removed != 1 || res.Gone != 0 {
		t.Errorf("scan %+v", res)
	}
}
