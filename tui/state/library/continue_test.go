package library

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/spf13/afero"
)

// > opens the chapter after the highest read, said in the header, and marks it read
func TestContinueReading(t *testing.T) {
	db, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	lib := storage.Library{DB: db}
	c := useCore(t, lib, afero.NewMemMapFs(), "/dl")
	for _, n := range []float32{1, 2, 3} {
		if err := lib.RecordDownload("/dl", "Berserk", storage.Download{Path: fmt.Sprintf("/dl/Berserk/%g.cbz", n),
			Provider: "p", MangaID: "b", MangaTitle: "Berserk", Chapter: n, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	history := c.Env().Storage.History().Of(core.HistoryUser(context.Background()))
	if err := history.Record(storage.Read{Provider: "p", MangaID: "b", Chapter: 1, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	var opened []string
	old := openFile
	openFile = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openFile = old })

	ctx := context.Background()
	m, _, _ := lib.MangaBySource("p", "b")
	s := newMangaState(m)
	for _, msg := range base.Drain(s.reload(ctx)) {
		s.Update(ctx, msg)
	}
	if !strings.Contains(s.header(), "continue: 2 (> reads it)") {
		t.Fatalf("header %q", s.header())
	}
	for _, msg := range base.Drain(s.Update(ctx, press(">"))) {
		s.Update(ctx, msg)
	}
	if len(opened) != 1 || opened[0] != "/dl/Berserk/2.cbz" {
		t.Errorf("opened %q", opened)
	}
	if read, _ := history.ReadSet(storage.TrackKey{Manga: m.ID}); read[2][0].Count != 1 {
		t.Errorf("not marked read: %v", read)
	}
}
