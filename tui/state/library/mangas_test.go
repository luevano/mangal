package library

import (
	"github.com/luevano/mangal/v5/tui/util"

	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/state/pick"
)

func press(k string) tea.KeyPressMsg {
	return util.KeyPress(k)
}

func TestOnScanned(t *testing.T) {
	s := newMangasState()
	missing := []storage.Manga{{Title: "Berserk", Parent: "/old", Dir: "Berserk"}}

	if cmd := s.onScanned(scannedMsg{result: library.ScanResult{Missing: missing}, otherRoot: "/old"}); cmd != nil {
		t.Error("the other root shows a report, want the dialog only")
	}
	if !s.Confirm.Active() || !strings.Contains(s.Confirm.View(), "/old") {
		t.Fatal("no dialog for the other download path")
	}
	msg := s.Confirm.Update(press("y"))()
	if got, ok := msg.(setRootMsg); !ok || got.dir != "/old" {
		t.Errorf("yes: got %#v, want setRootMsg{/old}", msg)
	}

	report := scanReport(library.ScanResult{Added: 2, Missing: missing, Unrecognized: []string{"/dl/x/extra.cbz"}})
	for _, want := range []string{"Added 2", "1 mangas weren't found", "Berserk  /old/Berserk", "1 files without a chapter number", "extra.cbz"} {
		if !strings.Contains(report, want) {
			t.Errorf("report misses %q:\n%s", want, report)
		}
	}
}

func TestDeleteKeepsTheMergeMarkUntilDone(t *testing.T) {
	s := newMangasState()
	items := []*mangaItem{{manga: storage.Manga{ID: 1, Title: "A"}}, {manga: storage.Manga{ID: 2, Title: "B"}}}
	s.onLoaded(mangasLoadedMsg{items: items})
	ctx := context.Background()

	s.Update(ctx, press("J"))
	if s.keep != 1 || !items[0].keep {
		t.Fatalf("keep = %d, want 1", s.keep)
	}
	s.Update(ctx, press("d"))
	if !s.Confirm.Active() {
		t.Fatal("no delete dialog")
	}
	if s.keep != 1 {
		t.Error("the dialog cleared the merge mark")
	}
	s.Update(ctx, press("n"))
	if s.Confirm.Active() || s.keep != 1 {
		t.Error("no: the mark should stay")
	}

	// deleted: the reload doesn't have it anymore
	s.onLoaded(mangasLoadedMsg{items: []*mangaItem{{manga: storage.Manga{ID: 2, Title: "B"}}}})
	if s.keep != 0 {
		t.Errorf("keep = %d after its manga left, want 0", s.keep)
	}
}

func TestMangaWatches(t *testing.T) {
	ctx := context.Background()
	s := newMangaState(storage.Manga{ID: 7, Title: "Berserk"})
	s.Resize(base.Size{Width: 100, Height: 30})
	if n, ok := s.Update(ctx, press("W"))().(base.NotificationMsg); !ok || n.Message != "Not watched, w watches it" {
		t.Errorf("W not watched: %#v", n)
	}
	// w without a source: nothing to watch it on
	if n, ok := s.Update(ctx, press("w"))().(base.NotificationMsg); !ok || !strings.Contains(n.Message, "No source") {
		t.Errorf("w without a source: %#v", n)
	}
	w := watch.Watch{ID: 3, Title: "Berserk", Provider: "mango-mangapill", Enabled: true, NextCheck: time.Now().Add(3*time.Hour + time.Minute), NextScheduled: time.Now().Add(3*time.Hour + time.Minute)}
	paused := watch.Watch{ID: 4, Title: "Berserk", Provider: "mango-mangadex", ProviderMissing: true}
	s.Update(ctx, mangaWatchesMsg{paused, w})
	view := s.View()
	for _, want := range []string{"watched on mango-mangapill: next check in 3h", "watched on mango-mangadex: paused, provider missing"} {
		if !strings.Contains(view, want) {
			t.Errorf("header misses %q:\n%s", want, view)
		}
	}
	if _, ok := s.Update(ctx, press("W"))().(base.State); !ok {
		t.Error("W on a watched manga isn't its watch")
	}
	// w on its source's watch opens it
	s.Update(ctx, mangaMsg(storage.Manga{ID: 7, Title: "Berserk", Sources: []storage.Source{{Provider: "mango-mangapill", MangaID: "", Title: "Berserk"}}}))
	if _, ok := s.Update(ctx, press("w"))().(base.State); !ok {
		t.Error("w on the watched source isn't its watch")
	}
}

func TestFormatBindings(t *testing.T) {
	one := []storage.Binding{{Provider: "p", MangaID: "1", Source: "al", ID: "132029", Default: true}, {Provider: "p", MangaID: "1", Source: "mal", ID: "30230"}}
	if got := formatBindings(one); got != "al 132029 (default), mal 30230" {
		t.Errorf("one source: %q", got)
	}
	several := append(one, storage.Binding{Provider: "q", MangaID: "9", Source: "al", ID: "132029", Default: true}, storage.Binding{Source: "kt", ID: "38"})
	if got := formatBindings(several); got != "p: al 132029 (default), mal 30230; q: al 132029 (default); library: kt 38" {
		t.Errorf("several: %q", got)
	}
	if formatBindings(nil) != "" {
		t.Error("none")
	}
}

// TestKeys: no key means two things on a screen (its keys, the list's, the global ones).
func TestKeys(t *testing.T) {
	mangas := newMangasState()
	manga := newMangaState(storage.Manga{ID: 7, Title: "Berserk"})
	trash := newTrashState()
	move := newMoveState(storage.Manga{ID: 7, Title: "Berserk"}, "mango-mangapill")
	links := newLinksState(storage.Manga{ID: 7, Title: "Berserk"})
	rename := newRenameState(nil)
	providers := pick.NewProviders("", nil)
	for name, keys := range map[string][]string{
		"move":      base.KeyCollisions(move.Keys(), move.List.KeyMap.Browsing()...),
		"providers": base.KeyCollisions(providers.Keys(), providers.List.KeyMap.Browsing()...),
		"mangas":    base.KeyCollisions(mangas.keyMap(), mangas.List.KeyMap.Browsing()...),
		"manga":     base.KeyCollisions(manga.keyMap(), manga.List.KeyMap.Browsing()...),
		"trash":     base.KeyCollisions(trash.keyMap(), trash.List.KeyMap.Browsing()...),
		"links":     base.KeyCollisions(links.keyMap(), links.List.KeyMap.Browsing()...),
		"rename":    base.KeyCollisions(rename.keyMap(), rename.List.KeyMap.Browsing()...),
	} {
		if len(keys) != 0 {
			t.Errorf("%s: %v", name, keys)
		}
	}
}

func TestSourcesShown(t *testing.T) {
	m := storage.Manga{ID: 2, Title: "Dungeon Odyssey", Parent: "/dl", Dir: "DO", Sources: []storage.Source{
		{Provider: "mango-weebcentral", MangaID: "01J", Moved: time.Date(2026, 10, 12, 4, 0, 0, 0, time.Local), Current: true},
		{Provider: "mango-asurascans", MangaID: "dungeon-odyssey"},
	}}
	if d := (&mangaItem{manga: m}).Description(); !strings.Contains(d, "mango-weebcentral (was mango-asurascans)") {
		t.Errorf("row %q", d)
	}
	h := newMangaState(m).header()
	if !strings.Contains(h, "source: mango-weebcentral 01J · moved 2026-10-12\nprevious: mango-asurascans dungeon-odyssey") {
		t.Errorf("header %q", h)
	}
}

func TestDuplicatesFilter(t *testing.T) {
	ctx := context.Background()
	s := newMangasState()
	keep := storage.Manga{ID: 2, Title: "One-Punch Man", Dir: "OPM2", Chapters: 40}
	other := storage.Manga{ID: 1, Title: "OPM", Dir: "OPM1", Chapters: 3}
	dups := []library.Duplicate{{ID: "al", Raw: "74347", Mangas: []library.DuplicateManga{{Manga: keep}, {Manga: other}}}}
	items := []*mangaItem{
		{manga: storage.Manga{ID: 3, Title: "Berserk"}},
		{manga: other, duplicate: true, dupKeep: 2},
		{manga: keep, duplicate: true},
	}
	s.onLoaded(mangasLoadedMsg{items: items, dups: dups})
	if got := s.Subtitle(); !strings.Contains(got, "2 duplicates (D)") {
		t.Errorf("subtitle %q", got)
	}
	if !strings.Contains(items[1].Title(), "(duplicate)") {
		t.Errorf("title %q", items[1].Title())
	}
	s.Update(ctx, press("D"))
	shown := s.List.Items()
	if len(shown) != 2 || shown[0].(*mangaItem).manga.ID != 2 || shown[1].(*mangaItem).manga.ID != 1 {
		t.Fatalf("duplicates only: %v", shown)
	}
	// J on the other one merges it into its keep
	s.List.Select(1)
	s.Update(ctx, press("J"))
	if s.keep != 2 || !items[2].keep {
		t.Errorf("keep = %d, want the suggested 2", s.keep)
	}
	s.Update(ctx, press("D"))
	if len(s.List.Items()) != 3 {
		t.Errorf("all again: %d", len(s.List.Items()))
	}
}

func TestAskLinks(t *testing.T) {
	d := newDialog()
	d.Resize(base.Size{Width: 120, Height: 40})
	m := storage.Manga{ID: 4, Title: "Onepunch-Man", Parent: "/dl/mango-mangadex", Dir: "Onepunch-Man"}
	plan := library.LinkPlan{
		Info:    library.LinkInfo{Manga: m},
		Links:   library.Links{"al": "74347"},
		Changes: []library.LinkChange{{Code: "al", Old: []string{"21087"}, New: "74347"}},
		Rename:  &library.Rename{From: "/dl/mango-mangadex/Onepunch-Man", To: "/dl/mango-mangadex/One-Punch Man (2012) [alid-74347]"},
		Watches: []library.LinkWatch{{Watch: storage.Watch{ID: 4, Provider: "mango-weebcentral", MangaID: "w"}, Code: "al", Has: "21087", Want: "74347"}},
		Root:    "/dl",
	}
	if cmd := askLinks(d, "", linkPlannedMsg{plan: core.Plan{Change: core.LinkReq{Manga: 4, Links: plan.Links}, Detail: core.LinkDetail{Plan: plan}}}); cmd != nil || !d.Active() {
		t.Fatal("no choice dialog")
	}
	view := d.View()
	for _, want := range []string{"AniList: 21087 -> 74347", "[alid-74347]", "watch 4", "link only", "rename the folder", "bind the watches", "all of it"} {
		if !strings.Contains(view, want) {
			t.Errorf("dialog misses %q:\n%s", want, view)
		}
	}
	// nothing to change nor imply
	plan.Changes, plan.Rename, plan.Watches = nil, nil, nil
	d = newDialog()
	if msg, ok := askLinks(d, "", linkPlannedMsg{plan: core.Plan{Detail: core.LinkDetail{Plan: plan}}})().(base.NotificationMsg); !ok || d.Active() || !strings.Contains(msg.Message, "already") {
		t.Errorf("no change: %#v", msg)
	}
}

// TestDeleteMissing: d on a manga whose folder is gone forgets it, d (or y) confirms.
func TestDeleteMissing(t *testing.T) {
	s := newMangasState()
	s.onLoaded(mangasLoadedMsg{items: []*mangaItem{{manga: storage.Manga{ID: 1, Title: "A"}, missing: true}}})
	s.Update(context.Background(), press("d"))
	if !s.Confirm.Active() || !strings.Contains(s.Confirm.View(), "Its folder is gone") {
		t.Fatalf("d on a missing manga:\n%s", s.Confirm.View())
	}
}

// a merge asked for (health) while the library is in the history: that library does it
func TestRestoredWithMerge(t *testing.T) {
	s := newMangasState()
	// NewMerge's, without opening the library
	req := newMangasState()
	req.keep, req.duplicates, req.pendingMerge = 2, true, 1
	if req.Key() != s.Key() {
		t.Fatal("the merge's library isn't the library window")
	}
	s.Update(context.Background(), base.RestoredMsg{Request: req})
	if s.keep != 2 || !s.duplicates || s.pendingMerge != 1 {
		t.Errorf("keep %d, duplicates %v, pending %d", s.keep, s.duplicates, s.pendingMerge)
	}
}

// emptying the trash lists the undos it blocks, like the cli
func TestEmptyTrashListsBlockedUndos(t *testing.T) {
	ctx := context.Background()
	s := newTrashState()
	s.Resize(base.Size{Width: 120, Height: 40})
	s.Update(ctx, trashLoadedMsg{&batchItem{batch: library.TrashBatch{Name: "b"}}})
	if cmd := s.Update(ctx, press("d")); cmd == nil || s.Confirm.Active() {
		t.Fatal("d asks before checking the undos")
	}
	started := time.Date(2026, 10, 12, 9, 30, 0, 0, time.Local)
	s.Update(ctx, TrashCheckedMsg{Plan: core.Plan{Detail: core.EmptyTrashPlan{Files: 3, Blocked: []storage.Op{{ID: 7, Started: started, Kind: "delete", Summary: "delete Berserk"}}}}})
	if !s.Confirm.Active() {
		t.Fatal("no confirm")
	}
	view := s.Confirm.View()
	for _, want := range []string{"These operations can't be undone", "7  2026-10-12 09:30:00  delete", "delete Berserk", "Delete everything in the trash?"} {
		if !strings.Contains(view, want) {
			t.Errorf("confirm misses %q:\n%s", want, view)
		}
	}
	s.Update(ctx, press("n"))
	s.Update(ctx, TrashCheckedMsg{Plan: core.Plan{Detail: core.EmptyTrashPlan{Files: 3}}})
	if view := s.Confirm.View(); strings.Contains(view, "These operations") {
		t.Errorf("nothing blocked, still lists:\n%s", view)
	}
}

// TestReloadsOnOtherProcesses: the library and a manga's screen reload when another process
// changed the library (a download, a delete, a rename), not on the settings.
func TestReloadsOnOtherProcesses(t *testing.T) {
	ctx := context.Background()
	for name, s := range map[string]base.State{"library": newMangasState(), "manga": newMangaState(storage.Manga{ID: 7, Title: "Berserk"})} {
		if s.Update(ctx, base.DBChangedMsg{Topics: []string{storage.RevSettings}}) != nil {
			t.Errorf("%s reloads on the settings", name)
		}
		for _, topic := range []string{storage.RevLibrary, storage.RevJournal} {
			if s.Update(ctx, base.DBChangedMsg{Topics: []string{topic}}) == nil {
				t.Errorf("%s doesn't reload on %s", name, topic)
			}
		}
	}
}

func TestMangaKeys(t *testing.T) {
	if bad := base.KeyInconsistencies(newMangaState(storage.Manga{ID: 3, Title: "Berserk"}).keyMap()); len(bad) != 0 {
		t.Errorf("manga keys: %v", bad)
	}
}

// the publication status is a tag at the title's end, with the web's labels
func TestStatusTag(t *testing.T) {
	m := storage.Manga{ID: 3, Title: "Kingdom", Status: storage.PublicationNotYetReleased}
	title := ansi.Strip((&mangaItem{manga: m}).Title())
	if !strings.HasSuffix(title, " Not yet released ") {
		t.Errorf("title %q", title)
	}
	if statusTag("") != "" || statusTag(storage.PublicationUnknown) != "" {
		t.Error("a tag for an unknown status")
	}
	if !strings.Contains(newMangaState(storage.Manga{ID: 4, Title: "x", Status: storage.PublicationHiatus}).header(), "Hiatus") {
		t.Error("no status in the header")
	}
}
