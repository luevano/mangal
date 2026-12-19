package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// goneSetup is chapter 1 of Berserk with two versions, its file deleted outside mangal
// and the manga scanned: the chapter is kept, its file gone.
func goneSetup(t *testing.T) (*Core, storage.Manga, storage.Download, []storage.Version) {
	t.Helper()
	c, root := testCore(t)
	lib := c.env.Storage.Library()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1, 2)
	dl := downloadsOf(t, c, m.ID)[0]
	dir := filepath.Join(root, "Berserk", library.VersionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var versions []storage.Version
	for i, file := range []string{"1-aa.cbz", "1-bb.cbz"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
		v, err := lib.AddVersion(storage.Version{Download: dl.Path, File: file, Kind: storage.VersionRepack, Format: "CBZ", Created: time.Unix(int64(10+i), 0)})
		if err != nil {
			t.Fatal(err)
		}
		versions = append(versions, v)
	}
	if err := os.Remove(dl.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := (library.Scanner{FS: c.env.FS, Library: lib}).ScanManga(context.Background(), m, root, false); err != nil {
		t.Fatal(err)
	}
	return c, m, dl, versions
}

func goneFinding(t *testing.T, c *Core, m storage.Manga) health.Finding {
	t.Helper()
	f, err := c.Health.Finding(context.Background(), fmt.Sprintf("L15/manga/%d/1", m.ID), false)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func readFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func TestGoneChapterFix(t *testing.T) {
	c, m, dl, versions := goneSetup(t)
	lib := c.env.Storage.Library()
	gone := func() bool {
		t.Helper()
		return !downloadsOf(t, c, m.ID)[0].Gone.IsZero()
	}
	if !gone() {
		t.Fatal("not gone after the scan")
	}
	f := goneFinding(t, c, m)
	if len(f.Refs) != 1 || f.Refs[0].ID != m.ID {
		t.Errorf("refs %+v", f.Refs)
	}
	if a := f.Fix.Action; a == nil || a.Kind != health.ActionUseVersion || len(a.IDs) != 2 || a.IDs[0] != fmt.Sprint(versions[1].ID) {
		t.Fatalf("finding %+v", f)
	}

	// the default: the newest takes over; undo brings the gone state back
	res, err := fix(t, c, f, "", true)
	if err != nil || !res.Applied {
		t.Fatalf("fix %+v %v", res, err)
	}
	if readFile(dl.Path) != "1-bb.cbz" || gone() {
		t.Fatalf("chapter %q gone %t", readFile(dl.Path), gone())
	}
	undoLast(t, c)
	if _, err := os.Stat(dl.Path); !os.IsNotExist(err) || !gone() {
		t.Fatalf("undone: %v gone %t", err, gone())
	}
	if list, _ := lib.DownloadVersions(dl.Path); len(list) != 2 {
		t.Fatalf("undone versions %+v", list)
	}

	// picked
	if res, err = fix(t, c, f, fmt.Sprint(versions[0].ID), true); err != nil || !res.Applied {
		t.Fatalf("picked %+v %v", res, err)
	}
	if readFile(dl.Path) != "1-aa.cbz" {
		t.Fatalf("picked chapter %q", readFile(dl.Path))
	}
	// fixed: nothing to do any more
	if res, err = fix(t, c, f, "", false); err != nil || !res.Nothing {
		t.Fatalf("again %+v %v", res, err)
	}
	undoLast(t, c)

	// all: the chapter and its versions go
	if res, err = fix(t, c, f, health.ChoiceAllVersions, true); err != nil || !res.Applied {
		t.Fatalf("all %+v %v", res, err)
	}
	if dls := downloadsOf(t, c, m.ID); len(dls) != 1 || dls[0].Chapter != 2 {
		t.Fatalf("downloads %+v", dls)
	}
	undoLast(t, c)
	if dls := downloadsOf(t, c, m.ID); len(dls) != 2 || dls[0].Gone.IsZero() {
		t.Fatalf("undone all %+v", dls)
	}
	if _, err := fix(t, c, f, "7", false); err == nil {
		t.Error("a version not offered")
	}
}

// a gone chapter isn't the next one to read
func TestGoneChapterNotNext(t *testing.T) {
	c, m, _, _ := goneSetup(t)
	states, _, err := LibraryChapters(context.Background(), c.Services, m.ID)
	if err != nil || len(states) != 2 || states[0].Next || !states[1].Next {
		t.Fatalf("states %+v %v", states, err)
	}
}

// files of .versions/ no row points to (a scan forgot their chapter): brought back, or
// trashed; both undone
func TestOrphanVersions(t *testing.T) {
	c, root := testCore(t)
	lib := c.env.Storage.Library()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dir := filepath.Join(root, "Berserk", library.VersionsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// chapter 1 is there, chapter 3 was forgotten (two files: the newer becomes it)
	files := []string{"1-aa.cbz", "3-bb.cbz", "3-cc.cbz", "notes.txt"}
	for i, name := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(path, time.Unix(int64(100+i), 0), time.Unix(int64(100+i), 0))
	}
	f, err := c.Health.Finding(context.Background(), fmt.Sprintf("L16/manga/%d", m.ID), false)
	if err != nil || f.Fix.Action == nil || len(f.Fix.Action.Paths) != 4 || len(f.Refs) != 1 {
		t.Fatalf("finding %+v %v", f, err)
	}

	res, err := fix(t, c, f, "", true)
	if err != nil || !res.Applied {
		t.Fatalf("restore %+v %v", res, err)
	}
	dls := downloadsOf(t, c, m.ID)
	if len(dls) != 2 || dls[1].Chapter != 3 || readFile(dls[1].Path) != "3-cc.cbz" {
		t.Fatalf("downloads %+v", dls)
	}
	if list, _ := lib.DownloadVersions(dls[1].Path); len(list) != 2 || !slices.ContainsFunc(list, func(v storage.Version) bool { return v.File == "3-bb.cbz" }) {
		t.Fatalf("chapter 3 versions %+v", list)
	}
	if list, _ := lib.DownloadVersions(dls[0].Path); len(list) != 2 || list[1].File != "1-aa.cbz" {
		t.Fatalf("chapter 1 versions %+v", list)
	}
	if _, err := c.Health.Finding(context.Background(), f.Key, false); err == nil {
		// only notes.txt is left
		f2, _ := c.Health.Finding(context.Background(), f.Key, false)
		if len(f2.Fix.Action.Paths) != 1 {
			t.Fatalf("left %+v", f2.Fix.Action.Paths)
		}
	}
	undoLast(t, c)
	if dls := downloadsOf(t, c, m.ID); len(dls) != 1 {
		t.Fatalf("undone downloads %+v", dls)
	}
	if readFile(filepath.Join(dir, "3-cc.cbz")) != "3-cc.cbz" {
		t.Fatal("3-cc.cbz isn't back in .versions/")
	}

	if res, err = fix(t, c, f, health.ChoiceDelete, true); err != nil || !res.Applied {
		t.Fatalf("delete %+v %v", res, err)
	}
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", name, err)
		}
	}
	undoLast(t, c)
	for _, name := range files {
		if readFile(filepath.Join(dir, name)) != name {
			t.Errorf("%s not back", name)
		}
	}
}
