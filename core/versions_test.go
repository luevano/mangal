package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// a version kept in .versions/ becomes the chapter (another format: another extension),
// the old one goes to .versions/, undo puts them back
func TestUseVersion(t *testing.T) {
	c, root := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	dir := filepath.Join(root, "Berserk")
	if err := os.MkdirAll(filepath.Join(dir, library.VersionsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, library.VersionsDir, "1-aa.zip"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	v, err := c.env.Storage.Library().AddVersion(storage.Version{Download: dl.Path, File: "1-aa.zip", Kind: storage.VersionProvider, Provider: "q", Format: "ZIP", Created: time.Now()})
	if err != nil {
		t.Fatal(err)
	}

	p, err := c.Changes.Plan(ctx, UseVersionReq{Manga: m.ID, Version: v.ID})
	if err != nil || p.Nothing || len(p.Blocked) != 0 {
		t.Fatalf("plan %q %q %v", p.Lines, p.Blocked, err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	zip := library.VersionTarget(dl.Path, "x.zip")
	if data, err := os.ReadFile(zip); err != nil || string(data) != "zip" {
		t.Fatalf("chapter %q %v", data, err)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 2 || list.Versions[0].ID != v.ID || list.Versions[0].Download != zip || list.Versions[1].Kind != storage.VersionOriginal || list.Versions[1].File == "" {
		t.Fatalf("versions %+v", list.Versions)
	}
	if data, err := os.ReadFile(filepath.Join(dir, library.VersionsDir, list.Versions[1].File)); err != nil || string(data) != "cbz" {
		t.Fatalf("original %q %v", data, err)
	}
	if got := downloadsOf(t, c, m.ID)[0]; got.Path != zip || got.Format != "ZIP" {
		t.Errorf("download %+v", got)
	}

	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dl.Path); err != nil || string(data) != "cbz" {
		t.Fatalf("undone %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dir, library.VersionsDir, "1-aa.zip")); err != nil {
		t.Errorf("version not back: %v", err)
	}
}

func downloadsOf(t *testing.T, c *Core, manga int64) []storage.Download {
	t.Helper()
	dls, err := c.env.Storage.Library().Downloads(manga)
	if err != nil || len(dls) == 0 {
		t.Fatalf("downloads %v %v", dls, err)
	}
	return dls
}
