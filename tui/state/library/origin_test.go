package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	list "charm.land/bubbles/v2/list"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/spf13/afero"
)

// TestOrigin: alt+x on the library manga's selected chapter opens the search on its
// provider; the manga picked is set on that chapter only, after the confirm.
func TestOrigin(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	lib := storage.Library{DB: db}
	dir := filepath.Join(root, "Berserk")
	_ = os.MkdirAll(dir, 0o755)
	for _, n := range []string{"1", "2"} {
		path := filepath.Join(dir, n+".cbz")
		_ = os.WriteFile(path, []byte("x"), 0o644)
		if err := lib.RecordDownload(root, "Berserk", storage.Download{Path: path, Provider: "src", MangaID: "s1", MangaTitle: "Berserk", Chapter: map[string]float32{"1": 1, "2": 2}[n], Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	m, _, _ := lib.MangaBySource("src", "s1")
	if _, err := lib.DB.Exec(`UPDATE downloads SET provider = 'old', manga_id = ''`); err != nil {
		t.Fatal(err)
	}
	c := useCore(t, lib, afero.NewOsFs(), root)
	base.Core = func() (*core.Core, error) { return c, nil }

	s := newMangaState(m)
	s.Resize(base.Size{Width: 120, Height: 40})
	dls, _ := lib.Downloads(m.ID)
	s.Update(ctx, downloadsMsg{items: []list.Item{&downloadItem{download: dls[0]}, &downloadItem{download: dls[1]}}})
	s.List.Select(1)
	s.Update(ctx, press("space"))
	st, ok := s.Update(ctx, press("alt+x"))().(*originState)
	if !ok || st.provider != "old" || len(st.paths) != 1 || st.paths[0] != dls[1].Path || st.Search.Query() != "Berserk" {
		t.Fatalf("alt+x: %+v", st)
	}
	st.Resize(base.Size{Width: 120, Height: 40})
	if _, ok := st.planCmd(ctx, "mango-other", &testManga{mangadata.MangaInfo{ID: "x"}})().(base.NotificationMsg); !ok {
		t.Error("another provider's manga is planned")
	}
	plan, err := c.Changes.Plan(ctx, core.OriginReq{Manga: m.ID, Provider: st.provider, MangaID: "om", Title: "Old Berserk", Paths: st.paths})
	if err != nil {
		t.Fatal(err)
	}
	st.Update(ctx, originPlannedMsg{plan: plan})
	if !st.Confirm.Active() || !strings.Contains(st.View(), `chapter 2 → old "Old Berserk" (om)`) {
		t.Fatalf("no confirmation:\n%s", st.View())
	}
	act, ok := st.Update(ctx, press("y"))().(actionMsg)
	if !ok {
		t.Fatal("yes isn't the change")
	}
	if _, err := act.do(ctx, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if dls, _ := lib.Downloads(m.ID); dls[0].MangaID != "" || dls[1].MangaID != "om" || dls[1].Provider != "old" {
		t.Errorf("set %+v", dls)
	}
}
