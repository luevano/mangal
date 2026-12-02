package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/spf13/afero"
)

// TestUpgrade: the library's mangas, a manga's ranges, its chapters (E), and the upgrade
// key's confirmed plan applied.
func TestUpgrade(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	lib := storage.Library{DB: db}
	dir := filepath.Join(root, "Dark Gathering")
	_ = os.MkdirAll(dir, 0o755)
	for _, n := range []string{"1", "2"} {
		path := filepath.Join(dir, n+".cbz")
		_ = os.WriteFile(path, []byte("x"), 0o644)
		if err := lib.RecordDownload(root, "Dark Gathering", storage.Download{Path: path, Provider: "p", MangaID: "dg", MangaTitle: "Dark Gathering", Chapter: map[string]float32{"1": 1, "2": 2}[n], Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	m, _, _ := lib.MangaBySource("p", "dg")
	c := useCore(t, lib, afero.NewOsFs(), root)

	if s, ok := newMangasState().Update(ctx, press("alt+s"))().(*upgradeState); !ok || s.manga != 0 {
		t.Fatal("alt+s doesn't open the library upgrade")
	}

	all := NewUpgrade(0, "").(*upgradeState)
	all.Resize(base.Size{Width: 120, Height: 30})
	plan, err := c.Library.Upgrade(ctx, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	all.Update(ctx, upgradeLoadedMsg{plan: plan})
	if view := ansi.Strip(all.View()); !strings.Contains(view, "Dark Gathering") || !strings.Contains(view, "hash 2") || !strings.Contains(all.Subtitle(), "hash 2 chapters") {
		t.Fatalf("library:\n%s\n%s", view, all.Subtitle())
	}
	one, ok := all.Update(ctx, press("enter"))().(*upgradeState)
	if !ok || one.manga != m.ID {
		t.Fatal("enter doesn't open the manga")
	}

	one.Resize(base.Size{Width: 120, Height: 30})
	if plan, err = c.Library.Upgrade(ctx, m.ID, false); err != nil {
		t.Fatal(err)
	}
	one.Update(ctx, upgradeLoadedMsg{plan: plan})
	if view := ansi.Strip(one.View()); !strings.Contains(view, "chapters 1-2") || !strings.Contains(view, "content hash") {
		t.Fatalf("ranges:\n%s", view)
	}
	one.Update(ctx, press("E"))
	if view := ansi.Strip(one.View()); !strings.Contains(view, "chapter 1: hash") || !strings.Contains(view, "1.cbz") {
		t.Fatalf("chapters:\n%s", view)
	}

	for _, s := range []*upgradeState{all, one} {
		if bad := base.KeyInconsistencies(s.keyMap()); len(bad) != 0 {
			t.Errorf("keys: %v", bad)
		}
		if keys := base.KeyCollisions(s.keyMap(), s.List.KeyMap.Browsing()...); len(keys) != 0 {
			t.Errorf("collisions: %v", keys)
		}
	}

	p, err := c.Changes.Plan(ctx, core.UpgradeReq{Manga: m.ID})
	if err != nil {
		t.Fatal(err)
	}
	one.Update(ctx, upgradePlannedMsg{plan: p})
	if !one.Confirm.Active() || !strings.Contains(ansi.Strip(one.View()), `Upgrade 2 chapters of "Dark Gathering"?`) {
		t.Fatalf("no confirmation:\n%s", one.View())
	}
	act, ok := one.Update(ctx, press("y"))().(actionMsg)
	if !ok {
		t.Fatal("yes isn't the upgrade")
	}
	if _, err := act.do(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if dls, _ := lib.Downloads(m.ID); dls[0].Hash == "" || dls[1].Hash == "" {
		t.Errorf("upgraded %+v", dls)
	}
}

// TestUpgradeIDs: the ids key plans the id lookup, shows it per site, and applies it once
// confirmed (a site not installed is skipped, said in the notice).
func TestUpgradeIDs(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	lib := storage.Library{DB: db}
	path := filepath.Join(root, "Dark Gathering", "1.cbz")
	if err := lib.RecordDownload(root, "Dark Gathering", storage.Download{Path: path, Provider: "p", MangaID: "dg", MangaTitle: "Dark Gathering", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE downloads SET provider = 'q', manga_id = '', chapter_url = 'https://q/c/1'`); err != nil {
		t.Fatal(err)
	}
	useCore(t, lib, afero.NewOsFs(), root)

	s := NewUpgrade(0, "").(*upgradeState)
	s.Resize(base.Size{Width: 120, Height: 30})
	msg := s.Update(ctx, press("alt+e"))
	if msg == nil {
		t.Fatal("alt+e plans nothing")
	}
	c, err := base.Changes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Plan(ctx, core.IDLookupReq{})
	if err != nil {
		t.Fatal(err)
	}
	s.Update(ctx, idsPlannedMsg{plan: p})
	if view := ansi.Strip(s.View()); !s.Confirm.Active() || !strings.Contains(view, "q: 1 chapter in 1 manga") {
		t.Fatalf("no confirmation:\n%s", view)
	}
	act, ok := s.Update(ctx, press("y"))().(actionMsg)
	if !ok {
		t.Fatal("yes isn't the lookup")
	}
	r, err := act.do(ctx, func(string) {})
	if err != nil || !strings.Contains(r.notify, "recorded the manga id of 0 chapters: q: skipped") {
		t.Errorf("%+v, %v", r, err)
	}
}
