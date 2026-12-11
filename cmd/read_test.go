package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// stubOpen records what read opens instead of opening it.
func stubOpen(t *testing.T) *[]string {
	t.Helper()
	var opened []string
	old := openChapter
	openChapter = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { openChapter = old })
	return &opened
}

// read opens the chapter picked (continue: the one after the last read) and marks it read
func TestRead(t *testing.T) {
	libSt, err := cache.Storage()
	lib := libSt.Library()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, ch := range []struct{ vol, n float32 }{{1, 1}, {1, 2}, {2, 1}} {
		p := fmt.Sprintf("%s/Reader/v%g-%g.cbz", root, ch.vol, ch.n)
		if err := lib.RecordDownload(root, "Reader", storage.Download{Path: p, Provider: "p", MangaID: "reader", MangaTitle: "Reader", Volume: ch.vol, Chapter: ch.n, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	m, _, _ := lib.MangaBySource("p", "reader")
	t.Cleanup(func() { _ = lib.RemoveManga(m.ID) })
	id := strconv.FormatInt(m.ID, 10)
	opened := stubOpen(t)

	if out, err := run(t, readCmd, id, "v2:1"); err != nil || !strings.Contains(out, "opened chapter v2:1") {
		t.Fatalf("v2:1: %q, %v", out, err)
	}
	if _, err := run(t, readCmd, id, "1"); err == nil || !strings.Contains(err.Error(), "picks 2 chapters") {
		t.Errorf("two chapters 1: %v", err)
	}
	if _, err := run(t, readCmd, id, "7"); err == nil || !strings.Contains(err.Error(), "downloaded") {
		t.Errorf("not downloaded: %v", err)
	}
	historySt, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	historyUser, err := cache.LocalUserOf(historySt)
	history := historySt.History().Of(historyUser)
	if err != nil {
		t.Fatal(err)
	}
	set, _ := history.ReadSet(storage.TrackKey{Manga: m.ID})
	if !set.Has(2, 1) || set.Has(1, 1) {
		t.Fatalf("reads %+v", set)
	}
	// v2:1 is the last read: nothing after it
	if out, err := run(t, readCmd, id, "continue"); err != nil || !strings.Contains(out, "every chapter is read") {
		t.Errorf("continue at the end: %q, %v", out, err)
	}
	if len(*opened) != 1 || !strings.HasSuffix((*opened)[0], "v2-1.cbz") {
		t.Errorf("opened %q", *opened)
	}
}

// on a server connection the chapter is the server's: fetched into the read cache, read there
func TestReadOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"GET /library/mangas/12/chapters": `[{"download":{"path":"Dark/1.pdf","provider":"p","manga_id":"d","manga_title":"Dark","volume":0,"chapter":1,"chapter_title":"","format":"PDF","pages":1,"downloaded":"2026-12-01T00:00:00Z"},"reads":0},
			{"download":{"path":"Dark/2.pdf","provider":"p","manga_id":"d","manga_title":"Dark","volume":0,"chapter":2,"chapter_title":"","format":"PDF","pages":1,"downloaded":"2026-12-01T00:00:00Z"},"reads":0}]`,
		"GET /history/chapters":       `[{"provider":"p","manga_id":"d","manga_title":"Dark","volume":0,"chapter":1,"chapter_title":"","count":1,"first":"2026-12-01T00:00:00Z","last":"2026-12-01T00:00:00Z"}]`,
		"GET /library/mangas/12/file": "%PDF-1.4 a chapter",
		"POST /history/mark":          `{"chapters":1,"changed":1}`,
	})
	opened := stubOpen(t)
	if out, err := run(t, readCmd, "12", "continue"); err != nil || !strings.Contains(out, "opened chapter 2") {
		t.Fatalf("continue: %q, %v", out, err)
	}
	if b, err := os.ReadFile((*opened)[0]); err != nil || string(b) != "%PDF-1.4 a chapter" {
		t.Errorf("opened %q: %q, %v", *opened, b, err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `POST /history/mark {"chapters":"2","library_manga":12}`) {
		t.Errorf("asked:\n%s", got)
	}
}
