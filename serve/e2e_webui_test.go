//go:build webui

package serve

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web"
	"github.com/spf13/afero"
)

// TestWebUI drives the built web UI (npm run build, then go test -tags webui) in a
// headless browser against a server on a fixture library: library → manga → reader
// (paged, a page turned, webtoon), then a merge of the duplicates through the plan dialog
// and its undo, the upgrade view (a manga's ranges and chapters, the export), the
// notifications. It needs a Chromium (the system's or go-rod's downloaded one), else it's
// skipped; it never downloads one.
func TestWebUI(t *testing.T) {
	bin, ok := launcher.LookPath()
	if !ok {
		if b := launcher.NewBrowser(); b.Validate() == nil {
			bin, ok = b.BinPath(), true
		}
	}
	if !ok {
		t.Skip("no chromium")
	}
	s := newE2EServer(t)

	u := launcher.New().Bin(bin).Headless(true).Leakless(false).MustLaunch()
	b := rod.New().ControlURL(u).MustConnect()
	t.Cleanup(b.MustClose)
	page := b.MustPage("")
	// no slides: a bar would be clicked on its way in
	if err := (proto.EmulationSetEmulatedMedia{Features: []*proto.EmulationMediaFeature{{Name: "prefers-reduced-motion", Value: "reduce"}}}).Call(page); err != nil {
		t.Fatal(err)
	}
	page.MustSetViewport(1280, 900, 1, false)
	// each step gets its time
	step := func() *rod.Page { return page.Timeout(20 * time.Second) }
	// pickProvider picks the provider of the id typed in a provider manga field
	pickProvider := func(id string) {
		if err := step().MustElement("[data-test=pm-provider]").Select([]string{`[value="` + id + `"]`}, true, rod.SelectorTypeCSSSector); err != nil {
			t.Fatal(err)
		}
	}
	// barItem clicks a library toolbar item, in the bar or folded into its menu
	barItem := func(key string) {
		sel := "[data-test=library-bar] [data-test=" + key + "]"
		step().MustElement("[data-test=library-bar]")
		if has, _, _ := page.Has(sel); !has {
			step().MustElement("[data-test=bar-more]").MustClick()
		}
		step().MustElement(sel).MustClick()
	}

	// nobody logged in: the login page, a wrong password, then the right one
	addUser(t, s, "david", "correct horse", Scopes...)
	s.api.Users = core.NewUsersOf(storage.Users{DB: s.svc.Watches.DB})
	step().MustNavigate(s.URL + "/#/library")
	step().MustElement("[data-test=login-page]")
	step().MustElement("[data-test=login-name]").MustInput("david")
	step().MustElement("[data-test=login-password]").MustInput("wrong password")
	step().MustElement("[data-test=login-submit]").MustClick()
	step().MustElementR("[data-test=login-error]", "Wrong name or password")
	step().MustElement("[data-test=login-password]").MustSelectAllText().MustInput("correct horse")
	step().MustElement("[data-test=login-submit]").MustClick()
	step().MustElement("[data-test=library-table]")
	if who := step().MustElement("[data-test=me]").MustText(); who != "david" {
		t.Errorf("logged in as %q", who)
	}
	// the theme picker: light, its tokens, then dark (the rest of the test's theme)
	theme := func(id string) (string, string) {
		step().MustElement("[data-test=theme]").MustClick()
		step().MustElement("[data-test=theme-" + id + "]").MustClick()
		return page.MustEval(`() => document.documentElement.dataset.bsTheme`).Str(),
			page.MustEval(`() => getComputedStyle(document.documentElement).getPropertyValue('--mg-accent').trim()`).Str()
	}
	if th, accent := theme("light"); th != "light" || accent != "#076f84" {
		t.Errorf("light theme: %s, accent %q", th, accent)
	}
	if th, accent := theme("dark"); th != "dark" || accent != "#0dcaf0" {
		t.Errorf("dark theme: %s, accent %q", th, accent)
	}
	if n := len(step().MustElements("[data-test=library-table] tbody tr")); n != 2 {
		t.Fatalf("%d mangas listed", n)
	}
	step().MustElementR("[data-test=library-table] a", "Berserk").MustClick()
	if title := step().MustElement("[data-test=manga-title]").MustText(); title != "Berserk" {
		t.Fatalf("manga page %q", title)
	}
	// the change provider button joined to the provider badge: hover changes its colour only,
	// its box stays and the badge stays painted over the part of it running under the badge
	chg := step().MustElement("[data-test=change-provider]")
	joined := func() (string, string) {
		return fmt.Sprint(*chg.MustShape().Box()), chg.MustEval(`() => { const r = this.getBoundingClientRect(); return document.elementFromPoint(r.x + 2, r.y + r.height / 2).closest('.badge').dataset.test ?? 'badge' }`).String()
	}
	restBox, restTop := joined()
	chg.MustHover()
	if box, top := joined(); box != restBox || top != restTop || top != "badge" {
		t.Errorf("change provider at rest %s (%s on top), hovered %s (%s on top)", restBox, restTop, box, top)
	}
	// the manga's url gets its slug; a stale one is replaced, the id decides
	berserkURL := regexp.MustCompile(`#/library/(\d+)/berserk$`)
	waitURL := func(re *regexp.Regexp) []string {
		t.Helper()
		for range 100 {
			if m := re.FindStringSubmatch(page.MustInfo().URL); m != nil {
				return m
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("url %s, want %s", page.MustInfo().URL, re)
		return nil
	}
	berserkID := waitURL(berserkURL)[1]
	step().MustNavigate(s.URL + "/#/library/" + berserkID + "/old-name")
	step().MustElementR("[data-test=manga-title]", "^Berserk$")
	waitURL(berserkURL)

	// the reader: paged, a page turned with the arrow, then webtoon
	step().MustElement("[data-test=read-next]").MustClick()
	// both bars go and come back
	step().MustElement("[data-test=reader-image]").MustWaitLoad()
	page.Keyboard.MustType('m')
	step().MustElement("[data-test=reader-bar].away")
	step().MustElement("[data-test=reader-bottom].away")
	step().MustElement("[data-test=reader-menu]:not([inert])").MustEval("() => this.click()")
	step().MustElement("[data-test=reader-bar]:not(.away)")
	img := step().MustElement("[data-test=reader-image]")
	img.MustWaitLoad()
	if w := img.MustEval(`() => this.naturalWidth`).Int(); w != 8 {
		t.Errorf("page width %d", w)
	}
	if got := step().MustElement("[data-test=reader-page]").MustText(); got != "1 / 3" {
		t.Errorf("page %q", got)
	}
	page.Keyboard.MustType(input.ArrowRight)
	step().MustElementR("[data-test=reader-page]", "^2 / 3$")
	// double pages: the first alone, then 2-3; thumbnails; zoom
	page.Keyboard.MustType('d')
	step().MustElementR("[data-test=reader-page]", "^2-3 / 3$")
	if n := len(step().MustElements("[data-test=reader-paged] .reader-zoom img")); n != 2 {
		t.Errorf("%d pages in the spread", n)
	}
	page.Keyboard.MustType('t')
	if n := len(step().MustElements("[data-test=reader-thumbs] img")); n != 3 {
		t.Errorf("%d thumbnails", n)
	}
	page.Keyboard.MustType('+')
	step().MustElement("[data-test=reader-paged].zoomed")
	page.Keyboard.MustType('0')
	page.Keyboard.MustType('d')
	step().MustElementR("[data-test=reader-page]", "^2 / 3$")
	step().MustElement("[data-test=mode-webtoon]").MustClick()
	step().MustElement("[data-test=reader-webtoon]")
	if n := len(step().MustElements("[data-test=reader-webtoon] img")); n != 3 {
		t.Errorf("%d pages in the strip", n)
	}

	// the metadata search fills a link's id
	metadataProvider = func(metadata.IDSource) (metadataSearcher, error) {
		return fakeSearcher{results: []metadata.Metadata{
			&mangadata.Metadata{EnglishTitle: "Berserk: The Prototype", ProviderID: "1", ProviderIDCode: "al"},
			&mangadata.Metadata{EnglishTitle: "Berserk", DateStart: metadata.Date{Year: 1989}, ProviderID: "30002", ProviderIDCode: "al"},
		}}, nil
	}
	t.Cleanup(func() { metadataProvider = defaultMetadataProvider })
	step().MustNavigate(s.URL + "/#/library")
	// a ticked manga: the count stays, the selection after it; its rewrite plan, per manga
	step().MustElementR("[data-test=library-table] tr", "Berserk").MustElement("[data-test=select-manga]").MustClick()
	step().MustElementR("[data-test=library-count]", "\\d+ manga · 1 selected")
	step().MustElement("[data-test=rewrite-selected]").MustClick()
	step().MustElementR("[data-test=rewrite-summary]", "1 manga · 0 files changed .* 1 without metadata")
	step().MustElement("[data-test=rewrite-filter-all]").MustClick()
	step().MustElementR("[data-test=rewrite-row]", "Berserk[\\s\\S]*no AniList metadata for 30002")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElement("[data-test=select-all]").MustClick()
	step().MustElementR("[data-test=library-table] a", "^Berserk$").MustClick()
	// bind: the bound id is marked (no pick); another one plans the replace, the bound one
	// and the pick side by side (cancelled here)
	step().MustElement("[data-test=links-scope-library]").MustClick()
	step().MustElement("[data-test=bind-any]").MustClick()
	step().MustElementR("[data-test=metadata-result]", "Berserk \\(1989\\)").MustElement("[data-test=metadata-bound]")
	step().MustElementR("[data-test=metadata-result]", "Prototype").MustElement("[data-test=metadata-pick]").MustClick()
	step().MustElementR("[data-test=plan-dialog] .modal-title", "Rebind AniList from 30002 to 1")
	step().MustElementR("[data-test=plan-compare]", "Prototype")
	// (the fake AniList doesn't know 1: the plan stops there); closed, back at the search
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElement("[data-test=metadata-picker] .btn-close").MustClick()

	// read marks: every chapter ticked and marked unread, continue at the first; marked read
	// up to it, nothing to continue
	step().MustElement("[data-test=select-all]").MustClick()
	step().MustElementR("[data-test=selection-bar]", "1 selected")
	step().MustElement("[data-test=mark-selected-unread]").MustClick()
	step().MustElementR(".toast", "Marked [01] chapters? unread")
	step().MustElementR("[data-test=read-next]", "(Start|Continue): chapter 1 \\(Chapter 1\\)")
	step().MustElement("[data-test=mark-up-to]").MustClick()
	step().MustElementR(".toast", "Marked 1 chapter read")
	step().MustElement("[data-test=chapters-table] .bi-eye-slash")
	if has, _, _ := page.Has("[data-test=read-next]"); has {
		t.Error("every chapter read, still a Continue button")
	}

	// tracking: on for a library manga and for a provider's manga outside the library, pending
	// while nobody's logged into the tracker
	// the manga's id is on its badge, a row without one offers the link instead
	step().MustElement(`[data-test=meta-badge] [title^="AniList 30002:"]`)
	step().MustElement("#track-anilist:enabled")
	step().MustElement("#track-anilist").MustClick()
	step().MustElement("[data-test=tracking-anilist] [data-test=tracking-save]").MustClick()
	step().MustElement("[data-test=tracking-anilist] [data-test=tracking-pending]")
	step().MustElement("[data-test=tracking-sync]").MustClick()
	step().MustElementR(".toast", "Sent 0, 1 pending")
	if err := (storage.Bindings{DB: s.src.library.DB}).Set(storage.Binding{Provider: "reader", MangaID: "m", Source: metadata.IDCodeAnilist, ID: "19"}); err != nil {
		t.Fatal(err)
	}
	step().MustNavigate(s.URL + "/#/providers/reader/manga/m")
	// one query, retried: the panel of the page before can still be there
	step().MustElement("[data-test=tracking-title][title*='online manga']")
	step().MustElement(`[data-test=meta-badge] [title^="AniList 19:"]`)
	step().MustElement("[data-test=tracking-kitsu] [data-test=tracking-link]")
	step().MustElement("#track-kitsu:disabled")
	step().MustElement("#track-anilist").MustClick()
	step().MustElement("[data-test=tracking-anilist] [data-test=tracking-save]").MustClick()
	step().MustElement("[data-test=tracking-anilist] [data-test=tracking-pending]")
	step().MustElement("[data-test=tracking-remote]").MustClick()
	if n := len(page.MustElements("[data-test=tracking-there]")); n != 0 {
		t.Errorf("%d trackers asked, nobody's logged in", n)
	}
	// your own id: picked from the tracker's search, then back to the manga's
	step().MustElement("[data-test=tracking-menu-anilist]").MustClick()
	step().MustElement("[data-test=tracking-anilist] [data-test=tracking-pick-id]").MustClick()
	step().MustElementR("[data-test=metadata-result]", "Berserk \\(1989\\)").MustElement("[data-test=metadata-pick]").MustClick()
	step().MustElementR("[data-test=tracking-anilist] [data-test=tracking-own-id]", "your id 30002")
	step().MustElement("[data-test=tracking-menu-anilist]").MustClick()
	step().MustElementR("[data-test=tracking-anilist] [data-test=tracking-manga-id]", `\(19\)`).MustClick()
	step().MustWait(`() => !document.querySelector('[data-test=tracking-own-id]')`)

	// a provider's manga: chapter 1 ticked and marked read, continue at 2; both marked unread
	step().MustElementR("[data-test=read-next]", "Start: chapter 1")
	step().MustElement("[data-test=provider-chapters] [data-test=select-chapter]").MustClick()
	step().MustElementR("[data-test=selection-bar]", "1 selected")
	step().MustElement("[data-test=mark-selected-read]").MustClick()
	step().MustElementR(".toast", "Marked 1 chapter read")
	step().MustElementR("[data-test=read-next]", "Continue: chapter 2")
	step().MustElement("[data-test=select-all]").MustClick()
	step().MustElementR("[data-test=selection-bar]", "2 selected")
	step().MustElement("[data-test=mark-selected-unread]").MustClick()
	step().MustElementR(".toast", "Marked 1 chapter unread")
	step().MustElementR("[data-test=read-next]", "Start: chapter 1")

	// merge the duplicates through the plan dialog, then undo it
	step().MustNavigate(s.URL + "/#/library/duplicates")
	step().MustElement("[data-test=duplicate] [data-test=merge-into]").MustClick()
	step().MustElementR("[data-test=plan-rows]", "kept")
	// the plan names the mangas by their references
	step().MustElementR("[data-test=plan-rows] [data-test=manga-ref]", "^"+berserkID+"/berserk$")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	if mangas, _ := s.api.services(context.Background()); mangas != nil {
		list, _ := mangas.Library.Mangas(context.Background(), core.MangasOptions{})
		if len(list.Mangas) != 1 {
			t.Errorf("%d mangas after the merge", len(list.Mangas))
		}
	}
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustNavigate(s.URL + "/#/library/ops")
	step().MustElement("[data-test=undo]").MustClick()
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	c, _ := s.api.services(context.Background())
	if list, _ := c.Library.Mangas(context.Background(), core.MangasOptions{}); len(list.Mangas) != 2 {
		t.Errorf("%d mangas after the undo", len(list.Mangas))
	}
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()

	// the merge and its undo are david's notifications (the server keeps them): the bell
	// lists them, mark all read empties its count, View all opens the page
	step().MustElementR("[data-test=bell] [data-test=unread]", "^[1-9]")
	// an item goes to its operation, not to the notifications page
	step().MustNavigate(s.URL + "/#/library")
	step().MustElement("[data-test=bell]").MustClick()
	item := step().MustElementR("[data-test=bell-item]", "[Mm]erge")
	// selecting its text isn't a click: it stays
	box := item.MustElement(".text-break").MustShape().Box()
	page.Mouse.MustMoveTo(box.X+2, box.Y+5)
	page.Mouse.MustDown("left")
	page.Mouse.MustMoveTo(box.X+box.Width-2, box.Y+5)
	page.Mouse.MustUp("left")
	if sel := page.MustEval(`() => String(getSelection())`).Str(); sel == "" {
		t.Error("the bell item's text can't be selected")
	}
	if h := page.MustEval(`() => location.hash`).Str(); h != "#/library" {
		t.Errorf("selecting the bell item's text went to %s", h)
	}
	// off the selected text: a click on the selection only drops it
	item.MustElement("time").MustClick()
	step().MustWait(`() => location.hash.startsWith('#/library/ops?op=')`)
	step().MustElement("[data-test=bell]").MustClick()
	step().MustElementR("[data-test=bell-item]", "[Mm]erge")
	step().MustElement("[data-test=bell-mark-all]").MustClick()
	step().MustWait(`() => !document.querySelector('[data-test=bell] [data-test=unread]')`)
	step().MustElement("[data-test=bell-all]").MustClick()
	// a click goes to its operation, picked on the operations page
	step().MustElementR("[data-test=notification]", "[Mm]erge").MustClick()
	step().MustWait(`() => location.hash.startsWith('#/library/ops?op=')`)
	step().MustElement("tr.table-active")

	// a notification about a manga that's gone: greyed, "(gone)", not a link (no chevron), in
	// the bell and on the page; screenshots dark and light when MANGAL_E2E_SHOTS names a folder
	if _, err := (storage.Notifications{DB: s.src.library.DB, User: "david"}).AddAbout(storage.Subject{Kind: storage.SubjectManga, ID: "999999"},
		storage.CategoryDownload, storage.LevelSuccess, "Downloaded Vagabond: chapter 1", time.Now()); err != nil {
		t.Fatal(err)
	}
	goneShot := func(name string) {
		dir := os.Getenv("MANGAL_E2E_SHOTS")
		if dir == "" {
			return
		}
		for _, theme := range []string{"dark", "light"} {
			page.MustEval(`(t) => document.documentElement.setAttribute('data-bs-theme', t)`, theme)
			if err := os.WriteFile(filepath.Join(dir, name+"-"+theme+".png"), page.MustScreenshot(), 0o644); err != nil {
				t.Error(err)
			}
		}
		page.MustEval(`() => document.documentElement.setAttribute('data-bs-theme', 'dark')`)
	}
	// added behind the app's back: no live event, the bell loads it on a reload
	step().MustNavigate(s.URL + "/#/library")
	page.MustReload()
	step().MustElement("[data-test=bell]").MustClick()
	goneItem := step().MustElementR("[data-test=bell-item]", "Vagabond")
	goneItem.MustElement("[data-test=gone]")
	if cls := goneItem.MustProperty("className").String(); !strings.Contains(cls, "text-secondary") {
		t.Errorf("gone bell item's classes %q", cls)
	}
	if role := goneItem.MustAttribute("role"); role != nil && *role == "link" {
		t.Error("a gone bell item is a link")
	}
	if has, _, _ := goneItem.Has(".goto-chevron"); has {
		t.Error("a chevron on a gone bell item")
	}
	goneItem.MustHover()
	goneShot("bell-gone")
	step().MustElement("[data-test=bell-all]").MustClick()
	gone := step().MustElementR("[data-test=notification]", "Vagabond")
	gone.MustElement("[data-test=gone]")
	if cls := gone.MustProperty("className").String(); !strings.Contains(cls, "text-secondary") || strings.Contains(cls, "goto-on") {
		t.Errorf("gone row's classes %q", cls)
	}
	// greyed: the cells, not only the row
	if c, n := gone.MustElement("td.text-break").MustEval(`() => getComputedStyle(this).color`).String(),
		step().MustElementR("[data-test=notification]", "Undo merge").MustElement("td.text-break").MustEval(`() => getComputedStyle(this).color`).String(); c == n {
		t.Errorf("the gone row's text is %s, as the others'", c)
	}
	if has, _, _ := gone.Has(".goto-chevron"); has {
		t.Error("a chevron on a gone row")
	}
	goneShot("notifications-gone")

	// change provider: Berserk's (a site that isn't installed) to the reader's manga, the plan
	// says why it lands where it does; applied, then undone from the operations
	step().MustNavigate(s.URL + "/#/library")
	step().MustElementR("[data-test=library-table] a", "^Berserk$").MustClick()
	step().MustElement("[data-test=change-provider]").MustClick()
	pickProvider("reader")
	step().MustElement("[data-test=pm-id]").MustInput("m")
	step().MustElement("[data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=plan-dialog] .modal-title", "Change the provider of Berserk to reader")
	step().MustElement("[data-test=outcome-reasons]")
	step().MustElementR("[data-test=plan-apply]", "^Change provider$").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	if m, ok, err := s.src.library.MangaBySource("reader", "m"); err != nil || !ok || m.Title != "M" {
		t.Errorf("changed to %+v %t %v", m, ok, err)
	}
	step().MustNavigate(s.URL + "/#/library/ops")
	step().MustElementR("tr", "change the provider of").MustElement("[data-test=undo]").MustClick()
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	if _, ok, err := s.src.library.MangaBySource("reader", "m"); err != nil || ok {
		t.Errorf("the reader's still a provider after the undo: %t %v", ok, err)
	}

	// an adopted folder without a source (only its AniList id, Overgeared's shape): its
	// chapters marked read on the library manga page are read after a reload
	adopted := t.TempDir()
	if err := s.src.library.RememberMangaDir(adopted, "Overgeared", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{{Code: metadata.IDCodeAnilist, Raw: "117460"}}}); err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= 2; n++ {
		if err := s.src.library.RecordDownload(adopted, "Overgeared", storage.Download{Path: filepath.Join(adopted, "Overgeared", fmt.Sprintf("[%06d.0] Chapter %d.cbz", n, n)),
			Chapter: float32(n), ChapterTitle: fmt.Sprint("Chapter ", n), Format: "CBZ", Pages: 3}); err != nil {
			t.Fatal(err)
		}
	}
	og, _, _ := s.src.library.MangaByFolder(adopted, "Overgeared")
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, og.ID))
	step().MustElementR("[data-test=read-next]", "Start: chapter 1")
	// sorted descending, chapter 1's "up to here" still marks chapter 1 only (by number, not
	// by position); the unread filter then shows chapter 2 alone
	step().MustElement("[data-test=sort-number]").MustClick()
	step().MustElementR("[data-test=chapters-table] tbody:first-of-type tr:first-child td[data-col=number]", "^2$")
	step().MustElement("[data-test=chapters-table] tbody:nth-of-type(2) tr:first-child [data-test=mark-up-to]").MustClick()
	step().MustElementR(".toast", "Marked 1 chapter read")
	step().MustElementR("[data-test=read-next]", "Continue: chapter 2")
	step().MustElement("[data-test=filter-read]").MustClick()
	step().MustElement("[data-test=filter-value-read]").MustClick()
	if n := len(step().MustElements("[data-test=chapters-table] tbody tr")); n != 1 {
		t.Errorf("%d unread chapters shown", n)
	}
	step().MustElement("[data-test=select-all]").MustClick()
	step().MustElementR("[data-test=selection-bar]", "1 selected")
	step().MustElement("[data-test=mark-selected-read]").MustClick()
	step().MustElementR(".toast", "Marked 1 chapter read")
	step().MustElement("[data-test=filter-read]").MustClick()
	step().MustElement("[data-test=filter-all]").MustClick()
	page.MustReload()
	step().MustElement("[data-test=chapters-table]")
	if n := len(step().MustElements("[data-test=chapters-table] .bi-eye-slash")); n < 2 {
		t.Errorf("%d chapters read after the reload", n)
	}
	if has, _, _ := page.Has("[data-test=read-next]"); has {
		t.Error("the adopted folder's chapters read, still a Continue button")
	}

	// the chapters' columns, the library list's module: Format dragged wider on its edge, Vol
	// hidden in the columns menu; both kept for the user over a reload, Reset undoes them.
	// Screenshots (dark, 1280 and 390) with the menu open when MANGAL_E2E_SHOTS names a folder
	edge := step().MustElement("[data-test=chapters-table] th:has([data-test=sort-format]) .col-resize").MustShape().Box()
	page.Mouse.MustMoveTo(edge.X+edge.Width/2, edge.Y+edge.Height/2)
	page.Mouse.MustDown("left")
	page.Mouse.MustMoveTo(edge.X+edge.Width/2+100, edge.Y+edge.Height/2)
	page.Mouse.MustUp("left")
	formatWidth := func() string {
		return step().MustElement("[data-test=chapters-table] th:has([data-test=sort-format])").MustEval(`function () { return this.style.width }`).Str()
	}
	if formatWidth() == "" {
		t.Error("dragging Format's edge didn't size it")
	}
	step().MustElement("[data-test=chapters-table] [data-test=columns]").MustClick()
	step().MustElement("[data-test=column-size] input").MustClick()
	if dir := os.Getenv("MANGAL_E2E_SHOTS"); dir != "" {
		page.MustEval(`() => document.documentElement.setAttribute('data-bs-theme', 'dark')`)
		for _, w := range []int{1280, 390} {
			page.MustSetViewport(w, 900, 1, w < 500)
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("chapter-columns-%d-dark.png", w)), page.MustScreenshot(), 0o644); err != nil {
				t.Error(err)
			}
		}
		page.MustSetViewport(1280, 900, 1, false)
	}
	page.Keyboard.MustType(input.Escape)
	// the layout is saved after a pause
	time.Sleep(time.Second)
	page.MustReload()
	step().MustElement("[data-test=chapters-table]")
	if has, _, _ := page.Has("[data-test=chapters-table] [data-col=size]"); has {
		t.Error("Size shown again after the reload")
	}
	if formatWidth() == "" {
		t.Error("Format's width lost over the reload")
	}
	step().MustElement("[data-test=chapters-table] [data-test=columns]").MustClick()
	step().MustElementR("[data-test=chapters-table] .columns-menu button", "Reset").MustClick()
	step().MustElement("[data-test=chapters-table] [data-col=size]")
	page.Keyboard.MustType(input.Escape)

	// covers: an upload is kept, "Use this" makes it the cover file through the plan
	coverFile := filepath.Join(t.TempDir(), "mine.png")
	var art bytes.Buffer
	if err := png.Encode(&art, image.NewGray(image.Rect(0, 0, 50, 70))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(coverFile, art.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	// a folder of its own: the fixture's is missing
	if err := os.MkdirAll(og.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	page.MustReload()
	step().MustElement("[data-test=tab-covers]").MustClick()
	step().MustElementR("[data-test=covers]", "No covers kept yet")
	step().MustElement("[data-test=upload-cover]").MustSetFiles(coverFile)
	step().MustElementR(".toast", "Cover uploaded")
	step().MustElementR("[data-test=cover]", "Uploaded")
	step().MustElement("[data-test=use-cover]").MustClick()
	step().MustElementR("[data-test=cover-plan-new]", `\.covers/custom-.*cover\.png`)
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElement("[data-test=active-cover]")
	// a PNG: it moved out of .covers/ as cover.png
	if got, err := os.ReadFile(filepath.Join(og.Path(), "cover.png")); err != nil || !bytes.Equal(got, art.Bytes()) {
		t.Errorf("cover.png isn't the upload: %v", err)
	}
	step().MustElement("[data-test=tab-chapters]").MustClick()
	step().MustElement("[data-test=chapters-table]")

	// link provider from the "no provider" badge: the plan, applied (the badge is the
	// provider's), undone
	step().MustElement("[data-test=no-provider]").MustClick()
	step().MustElementR(".modal-title", "^Link Overgeared to a provider$")
	pickProvider("reader")
	step().MustElement("[data-test=pm-id]").MustInput("m")
	step().MustElement("[data-test=form-submit]").MustClick()
	// the fixture's folder has no title: its folder's name
	step().MustElementR("[data-test=plan-dialog] .modal-title", "^Link Overgeared to reader$")
	step().MustElement("[data-test=outcome-reasons]")
	step().MustElementR("[data-test=plan-apply]", "^Link provider$").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElement("[data-test=change-provider]")
	if has, _, _ := page.Has("[data-test=no-provider]"); has {
		t.Error("still no provider after the link")
	}
	step().MustNavigate(s.URL + "/#/library/ops")
	step().MustElementR("tr", "change the provider of").MustElement("[data-test=undo]").MustClick()
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, og.ID))
	step().MustElement("[data-test=no-provider]")

	// folder names: a template's preview, nothing saved on Cancel
	step().MustNavigate(s.URL + "/#/library")
	barItem("folder-names-open")
	step().MustElement("[data-test=folder-template]").MustSelectAllText().MustInput("{{ .Manga.Title }} folder")
	// the fixture's folders have no metadata here (the fallback template): the preview answers
	step().MustElementR("[data-test=folder-summary]", `\d+ renamed · \d+ moved`)
	// a broken template: its problem inline, no rename
	step().MustElement("[data-test=folder-template]").MustSelectAllText().MustInput("{{ .Manga.Nope }}")
	step().MustElementR("[data-test=template-error]", "can't evaluate field Nope")
	if !step().MustElement("[data-test=folder-apply]").MustProperty("disabled").Bool() {
		t.Error("a broken template can be applied")
	}
	step().MustElement("[data-test=folder-template]").MustSelectAllText().MustInput("{{ .Manga.Title }} folder")
	step().MustElement("[data-test=folder-filter-all]").MustClick()
	step().MustElement("[data-test=folder-row] button").MustClick()
	step().MustElementR("[data-test=folder-detail]", "Named from")
	step().MustElementR("[data-test=folder-apply]", "^Save and rename$")
	step().MustElementR("[data-test=folder-names] button", "^Cancel$").MustClick()

	// the upgrade: the summary from the library's toolbar, a manga's ranges and chapters,
	// the export
	barItem("upgrade")
	step().MustElementR("[data-test=upgrade-kinds]", "content hash")
	step().MustElementR("[data-test=upgrade-kinds]", "no provider")
	step().MustElement(`[data-test=upgrade-open][aria-label$="Berserk"]`).MustClick()
	step().MustElementR("[data-test=upgrade-range]", "chapters? [\\d, -]+: db records the content hash")
	step().MustElement("[data-test=upgrade-chapters]").MustClick()
	step().MustElementR("[data-test=upgrade-chapter]", `Chapter \d\.cbz`)
	// the download: its name and the blob's JSON
	page.MustEval(`() => {
		const create = URL.createObjectURL
		URL.createObjectURL = (b) => { window.__blob = b; return create(b) }
		HTMLAnchorElement.prototype.click = function () { window.__download = this.download }
	}`)
	step().MustElement("[data-test=export]").MustClick()
	step().MustWait(`() => window.__download !== undefined`)
	if name := page.MustEval(`() => window.__download`).String(); name != "mangal-upgrade.json" {
		t.Errorf("export named %q", name)
	}
	if n := page.MustEval(`() => window.__blob.text().then(t => JSON.parse(t).mangas.filter(m => m.chapters?.length).length)`).Int(); n != 3 {
		t.Errorf("export: %d mangas with chapters", n)
	}

	// the chapters without a source id by site: a site that isn't installed says so, no lookup
	if _, err := s.src.library.DB.Exec(`UPDATE downloads SET provider = 'other', manga_id = '', chapter_url = 'https://other/c/' || chapter`); err != nil {
		t.Fatal(err)
	}
	page.MustReload()
	step().MustElementR("[data-test=ids-provider]", "other")
	step().MustElementR("[data-test=ids-cant]", "not installed")
	if has, _, _ := page.Has("[data-test=ids-one]"); has {
		t.Error("a lookup offered on a site that can't")
	}

	// a manga's selected chapters get a typed site manga (the site isn't installed: not checked)
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, og.ID))
	step().MustElement("[data-test=select-all]").MustClick()
	step().MustElement("[data-test=origin-selected]").MustClick()
	step().MustElement("[data-test=origin-id]").MustInput("x1")
	step().MustElement("[data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=origin-row]", "x1")
	step().MustElementR("[data-test=origin-row]", "chapters 1-2")
	step().MustElementR("[data-test=plan-warning]", "isn't checked")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	if dls, _ := s.src.library.Downloads(og.ID); len(dls) != 2 || dls[0].MangaID != "x1" || dls[1].MangaID != "x1" {
		t.Errorf("origin set %+v", dls)
	}

	// versions: chapter 1 of Berserk repacked, its page 2 picked off in the page grid, made
	// active (the default): the chapter has 2 pages, the original isn't kept (the trash has
	// it); the info dialog says so, the versions tree lists the repack
	var berserk storage.Manga
	list, err := c.Library.Mangas(context.Background(), core.MangasOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list.Mangas {
		if filepath.Base(m.Path()) == "Berserk" {
			berserk = m
		}
	}
	if berserk.ID == 0 {
		t.Fatalf("no Berserk in %+v", list.Mangas)
	}
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, berserk.ID))
	if _, err := step().Element("[data-test=repack-chapter]"); err != nil {
		t.Fatalf("no repack button on %s: %s", page.MustInfo().URL, page.MustEval(`() => document.body.innerText`).String())
	}
	step().MustElement("[data-test=repack-chapter]").MustClick()
	step().MustElement("[data-test=repack-dialog] [data-test=repack-page]")
	if n := len(step().MustElements("[data-test=repack-page]")); n != 3 {
		t.Errorf("%d pages in the grid", n)
	}
	step().MustElements("[data-test=repack-page]")[1].MustClick()
	step().MustElementR("[data-test=repack-outcome]", "go to the trash")
	// a preview first (on by default for one chapter that fits in memory): the plan says so,
	// the compare shows the chapter and the preview, Keep plans and writes it
	if !step().MustElement("[data-test=repack-preview]").MustProperty("checked").Bool() {
		t.Error("preview first isn't on by default")
	}
	step().MustElement("[data-test=repack-dialog] [data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=repack-row]", "removes page 2")
	step().MustElementR("[data-test=repack-row]", "3 → 2 pages")
	step().MustElementR("[data-test=memory-mode]", "in memory")
	step().MustElementR("[data-test=plan-apply]", "Make the preview").MustClick()
	step().MustElement("[data-test=preview-keep]")
	if _, err := step().ElementR("[data-test=compare-page]", "page 1 of 3"); err != nil {
		t.Fatalf("the preview's compare: %s", page.MustEval(`() => document.querySelector('[data-test=compare-dialog]').innerText`).String())
	}
	if n := len(step().MustElements("[data-test=compare-image]")); n != 2 {
		t.Errorf("%d images in the preview's compare", n)
	}
	// one side a page on: the offset shows, the shared buttons keep it, Line up drops it
	step().MustElements("[data-test=compare-side-next]")[1].MustClick()
	step().MustElementR("[data-test=compare-offset]", "right \\+1")
	step().MustElement("[data-test=compare-line-up]").MustClick()
	step().MustWait(`() => !document.querySelector('[data-test=compare-offset]')`)
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || dls[0].Pages != 3 {
		t.Errorf("a preview changed the chapter %+v", dls)
	}
	step().MustElement("[data-test=preview-keep]").MustClick()
	step().MustElementR("[data-test=repack-row]", "3 → 2 pages")
	step().MustElementR("[data-test=plan-apply]", "Keep").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	// the apply queued a job: its repack is the chapter once the job is done
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) == 1 && dls[0].Pages == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the repack's job didn't finish")
		}
	}
	step().MustElement("[data-test=chapter-info-button]").MustClick()
	step().MustElementR("[data-test=info-pages]", "^2 ")
	// an informational dialog closes on a click outside it
	page.Mouse.MustMoveTo(5, 300).MustClick("left")
	step().MustElement("[data-test=chapters-table]")
	if has, _, _ := page.Has("[data-test=chapter-info]"); has {
		t.Error("the chapter info stays open after a click outside")
	}
	// another provider, next to the tabs: what it gets, escape closes it
	step().MustElement("[data-test=from-other-provider]").MustClick()
	step().MustElement("[data-test=fetch-mode-source]")
	page.Keyboard.MustType(input.Escape)
	if has, _, _ := page.Has("[data-test=fetch-modes]"); has {
		t.Error("escape didn't close the other provider's dialog")
	}
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || dls[0].Pages != 2 {
		t.Errorf("downloads after the repack %+v", dls)
	}

	// the reader on the chapter as it is: its page URLs
	step().MustElement("[data-test=read-chapter]").MustClick()
	step().MustElementR("[data-test=reader-page]", "^1 / 2$")
	before := step().MustElement("img[src*='/pages/']").MustProperty("src").String()
	page.MustNavigateBack()

	// a second repack kept aside (page 1 left out, WebP: its steps saved as a profile and
	// picked): once its job is done the banner compares it with the chapter side by side, as
	// its row's compare does
	step().MustElement("[data-test=repack-chapter]").MustClick()
	step().MustElement("[data-test=repack-page]").MustClick()
	step().MustElement("[data-test=processing-webp]").MustClick()
	step().MustElement("[data-test=processing-save-as]").MustClick()
	step().MustElement("[data-test=processing-save-name]").MustInput("Small")
	step().MustElement("[data-test=processing-save]").MustClick()
	step().MustElementR("[data-test=processing-steps]", "Small")
	step().MustElementR("[data-test=processing-step]", "WebP 90")
	if profiles, err := (storage.Profiles{DB: s.src.library.DB}).List("david"); err != nil || len(profiles) != 1 || profiles[0].Name != "Small" || profiles[0].User != "david" {
		t.Errorf("profiles %+v %v", profiles, err)
	}
	step().MustElement("[data-test=repack-active]").MustClick()
	step().MustElementR("[data-test=repack-outcome]", "stay as they are")
	step().MustElement("[data-test=repack-preview]").MustClick()
	step().MustElement("[data-test=repack-dialog] [data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=repack-row]", "WebP 90")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElement("[data-test=repack-compare]").MustClick()
	step().MustElement("[data-test=compare-dialog]")
	step().MustElementR("[data-test=compare-page]", "page 1 of 2")
	if n := len(step().MustElements("[data-test=compare-image]")); n != 2 {
		t.Errorf("%d images compared", n)
	}
	step().MustElement("[data-test=compare-dialog] .btn-close").MustClick()
	// the chapter's other versions are collapsed under it: open them (kept in the URL)
	step().MustElement("[data-test=version-toggle]").MustClick()
	step().MustElementR("[data-test=version-row] [data-test=version-kind]", "^processed$")
	step().MustElement("[data-test=version-row] [data-test=compare-version]").MustClick()
	step().MustElement("[data-test=compare-dialog]")
	step().MustElement("[data-test=compare-dialog] .btn-close").MustClick()

	// use it: the reader reads its one page, at other page URLs than the old file's
	step().MustElement("[data-test=version-row] [data-test=use-version]").MustClick()
	step().MustElementR("[data-test=plan-dialog] [data-test=change-row]", "In use[\\s\\S]*webp 90")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustElementR("[data-test=chapters-table] [data-test=version-in-use]", "in use")
	step().MustElement("[data-test=read-chapter]").MustClick()
	step().MustElementR("[data-test=reader-page]", "^1 / 1$")
	if after := step().MustElement("img[src*='/pages/']").MustProperty("src").String(); after == before || !strings.Contains(after, "v=") {
		t.Errorf("page URL after the switch %q, before %q", after, before)
	}
	page.MustNavigateBack()
	// the one it replaced is read without switching, then deleted (to the trash)
	step().MustElement("[data-test=version-row] [data-test=read-version]").MustClick()
	step().MustElementR("[data-test=reader-page]", "^1 / 2$")
	if src := step().MustElement("img[src*='/pages/']").MustProperty("src").String(); !strings.Contains(src, "version=") {
		t.Errorf("a version's page URL %q", src)
	}
	page.MustNavigateBack()
	// deleting the chapter in use: its other version takes over (all of them offered too),
	// undo brings the deleted one back in use
	step().MustElement("[data-test=chapters-table] [data-test=delete-chapter]").MustClick()
	step().MustElementR("[data-test=delete-takeover-why]", "most recently made")
	step().MustElement("[data-test=delete-takeover-all] + label").MustClick()
	step().MustElementR("[data-test=plan-dialog]", "Also deletes")
	step().MustElementR("[data-test=delete-takeover] input[type=radio]:not([data-test=delete-takeover-all]) + label", "Processed").MustClick()
	step().MustElement("[data-test=delete-stays]")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || dls[0].Pages != 2 {
		t.Errorf("downloads after the delete %+v", dls)
	}
	step().MustElement("[data-test=plan-undo]").MustClick()
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || dls[0].Pages != 1 {
		t.Errorf("downloads after its undo %+v", dls)
	}
	step().MustElement("[data-test=version-row] [data-test=delete-version]").MustClick()
	step().MustElement("[data-test=version-plan-delete]")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustWait(`() => !document.querySelector('[data-test=version-row]')`)
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || dls[0].Pages != 1 {
		t.Errorf("downloads after the switch %+v", dls)
	}
	// the chapter's file deleted outside mangal while it has a version: a scan keeps it,
	// greyed with "file gone"; Use version ▸ plans the takeover, the row is normal again
	{
		dls, err := s.src.library.Downloads(berserk.ID)
		if err != nil || len(dls) != 1 {
			t.Fatalf("downloads %+v %v", dls, err)
		}
		dl := dls[0]
		data, err := os.ReadFile(dl.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(berserk.Path(), library.VersionsDir, "1-e2e.cbz"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := s.src.library.AddVersion(storage.Version{Download: dl.Path, File: "1-e2e.cbz", Kind: storage.VersionOriginal, Format: dl.Format, Created: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(dl.Path); err != nil {
			t.Fatal(err)
		}
		if res, err := (library.Scanner{FS: afero.NewOsFs(), Library: s.src.library}).ScanManga(context.Background(), berserk, filepath.Dir(berserk.Path()), false); err != nil || res.Gone != 1 {
			t.Fatalf("scan %+v %v", res, err)
		}
	}
	page.MustReload()
	step().MustElement("[data-test=gone-row].text-secondary [data-test=file-gone]")
	step().MustElementR("[data-test=gone-row] [data-test=use-version]", "Use version").MustClick()
	step().MustElement("[data-test=delete-file-gone]")
	step().MustElement("[data-test=delete-stays]")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustWait(`() => !document.querySelector('[data-test=gone-row]')`)
	step().MustElement("[data-test=chapters-table] [data-test=save-chapter]")
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 1 || !dls[0].Gone.IsZero() {
		t.Errorf("downloads after the takeover %+v", dls)
	}

	// "make it active" is remembered off: back on for what follows
	step().MustElement("[data-test=repack-chapter]").MustClick()
	step().MustElement("[data-test=repack-active]").MustClick()
	step().MustElement("[data-test=repack-dialog] .btn-close").MustClick()

	// its own processing of new chapters (WebP), then the offered repack of the chapter there
	// the sticky nav would cover the header's Settings once the page scrolled
	page.MustEval(`() => window.scrollTo(0, 0)`)
	step().MustElement("[data-test=more-actions] button").MustClick()
	step().MustElement("[data-test=processing]").MustClick()
	step().MustElement("[data-test=processing-dialog]")
	step().MustElement("[data-test=processing-pick]").MustSelect("Custom steps")
	// the custom steps unfold: a click while they move misses
	step().MustElement("[data-test=processing-webp]").MustWaitStable().MustClick()
	step().MustElement("[data-test=processing-dialog] [data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=processing-offer]", "Repack the 1 chapters already here too")
	step().MustElement("[data-test=processing-repack]").MustClick()
	step().MustElementR("[data-test=repack-row]", "WebP 90")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	// the offer stays under a plan that wasn't applied
	step().MustElement("[data-test=processing-dialog] .btn-close").MustClick()
	if v, err := s.src.library.Processing(berserk.ID); err != nil || !strings.Contains(v, `"webp":true`) {
		t.Errorf("processing %q %v", v, err)
	}

	// another provider's versions: their format, the profile picked, its steps shown
	step().MustElement("[data-test=from-other-provider]").MustClick()
	step().MustElement("[data-test=fetch-options] [data-test=fetch-format]")
	step().MustElement("[data-test=fetch-options] [data-test=processing-pick]").MustSelect("Small")
	step().MustElementR("[data-test=fetch-options] [data-test=processing-step]", "WebP 90")
	page.Keyboard.MustType(input.Escape)

	// add to library: Berserk from the reader, which the library has from another provider,
	// in its own folder; the other source offered
	if err := (storage.Bindings{DB: s.src.library.DB}).Set(storage.Binding{Provider: "reader", MangaID: "m", Source: metadata.IDCodeAnilist, ID: "30002"}); err != nil {
		t.Fatal(err)
	}
	step().MustNavigate(s.URL + "/#/providers/reader/manga/m")
	step().MustElement("[data-test=add-to-library]").MustClick()
	step().MustElementR("[data-test=add-folder]", "^M$")
	step().MustElementR("[data-test=add-dialog] label", "Another provider of Berserk")
	if checked := step().MustElement("[data-test=add-own-folder]").MustProperty("checked").Bool(); !checked {
		t.Error("its own folder isn't the default")
	}
	// as another provider of Berserk: its folder, nothing moves
	step().MustElement("[data-test=add-as-source] + label").MustClick()
	step().MustElementR("[data-test=add-folder]", "^Berserk$")
	step().MustElement("[data-test=add-submit]").MustClick()
	step().MustElementR("[data-test=add-plan]", "Added as\\s*another provider\\s*of\\s*Berserk")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	if m, ok, err := s.src.library.MangaBySource("reader", "m"); err != nil || !ok || m.ID != berserk.ID {
		t.Errorf("added %+v %t %v, want Berserk %d", m, ok, err, berserk.ID)
	}
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	// undone, then added in its own folder (the default) for what follows
	step().MustNavigate(s.URL + "/#/library/ops")
	step().MustElementR("tr", "as another provider of Berserk").MustElement("[data-test=undo]").MustClick()
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	step().MustNavigate(s.URL + "/#/providers/reader/manga/m")
	step().MustElement("[data-test=add-to-library]").MustClick()
	step().MustElementR("[data-test=add-folder]", "^M$")
	step().MustElement("[data-test=add-submit]").MustClick()
	step().MustElementR("[data-test=add-plan]", "Also in library\\s*Berserk")
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	if m, ok, err := s.src.library.MangaBySource("reader", "m"); err != nil || !ok || m.Dir != "M" || m.State != storage.StateAdded {
		t.Errorf("added %+v %t %v", m, ok, err)
	}
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()

	// the added manga has no chapters: Find chapters lists the reader's, both ticked go as
	// one download; Download all missing plans them and queues another. A job holding the
	// reader keeps them queued (nothing downloads). One chapter list for both; ticking a row
	// puts the selection's actions in the tab row, the table doesn't move
	hold := s.api.Jobs.Add(jobs.Spec{Title: "hold", Providers: []string{"reader"}, Run: func(ctx context.Context, _ *jobs.Progress) error {
		<-ctx.Done()
		return ctx.Err()
	}})
	added, _, _ := s.src.library.MangaBySource("reader", "m")
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, added.ID))
	// the provider page listed them: they show at once, from the server's cache; Clear hides them
	step().MustElementR("[data-test=found-age]", "listed")
	step().MustElement("[data-test=clear-found]").MustClick()
	step().MustElementR("[data-test=find-hint]", "Find chapters lists the ones on")
	if has, _, _ := page.Has("[data-test=read-next]"); has {
		t.Error("a read button without chapters")
	}
	page.MustEval(`() => performance.clearResourceTimings()`)
	lists := func() int {
		return page.MustEval(`() => performance.getEntriesByType('resource').filter((e) => e.name.includes('/providers/reader/chapters')).length`).Int()
	}
	step().MustElement("[data-test=find-chapters]").MustClick()
	step().MustElement("[data-test=clear-found]")
	// nothing read: start with the provider's first, online
	step().MustElementR("[data-test=read-next]", "Start: chapter 1")
	missing := step().MustElements("[data-test=missing-row]")
	if len(missing) != 2 {
		t.Fatalf("%d chapters found", len(missing))
	}
	// wide enough for the tabs, the selection and the tools (found ones shown) on one line
	page.MustSetViewport(2000, 900, 1, false)
	tableY := func() float64 { return step().MustElement("[data-test=chapters-table]").MustShape().Box().Y }
	y := tableY()
	for _, r := range missing {
		r.MustElement("[data-test=select-chapter]").MustClick()
	}
	// the selection right after the tabs, on their line, left of the tools that stay
	// always docked at the window's bottom: the table stays
	if pos := step().MustElement("[data-test=selection-bar]").MustEval(`() => getComputedStyle(this).position`).String(); pos != "fixed" {
		t.Errorf("selection at %s", pos)
	}
	if after := tableY(); after != y {
		t.Errorf("ticking a row moved the table from %v to %v", y, after)
	}
	// what the download does before it's queued: the server's default here
	step().MustElementR("[data-test=tab-actions] [data-test=download-processing-badge]", `no processing · \w+`)
	step().MustElement("[data-test=download-selected]").MustClick()
	step().MustElementR(".toast-body", "Queued")
	downloads := func() (out []jobs.Job) {
		for _, j := range s.api.Jobs.Jobs() {
			if j.ID != hold.ID && j.Kind == jobs.KindDownload {
				out = append(out, j)
			}
		}
		return out
	}
	if d := downloads(); len(d) != 1 || !strings.Contains(d[0].Title, "chapters 1-2 (2)") {
		t.Errorf("downloads %+v", d)
	}
	step().MustElement("[data-test=download-missing]").MustClick()
	step().MustElementR("[data-test=plan-dialog]", "2 of 2 selected")
	if n := len(step().MustElements("[data-test=plan-dialog] [data-test=fetch-row]")); n != 2 {
		t.Errorf("%d chapters planned", n)
	}
	step().MustElement("[data-test=plan-apply]").MustClick()
	step().MustElement("[data-test=plan-done]")
	if d := downloads(); len(d) != 2 {
		t.Errorf("%d downloads queued", len(d))
	}
	if n := lists(); n != 1 {
		t.Errorf("the chapters were listed %d times", n)
	}
	step().MustElement("[data-test=plan-dialog] .btn-close").MustClick()
	s.api.Jobs.CancelAll()

	// chapter 1 downloaded and read: a reload keeps the found chapters (the server's cache),
	// the All read pill unfolds on hover with the next one after the read, Read chapter 2
	// online reads it
	if err := os.MkdirAll(added.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(added.Path(), "1.cbz"), []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.src.library.RecordDownload(filepath.Dir(added.Path()), added.Dir, storage.Download{Path: filepath.Join(added.Path(), "1.cbz"),
		Provider: "reader", MangaID: "m", MangaTitle: "M", Chapter: 1, ChapterTitle: "1", Format: "CBZ", Pages: 3}); err != nil {
		t.Fatal(err)
	}
	if code := page.MustEval(`(id) => fetch('/api/v1/history/mark', { method: 'POST', headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ library_manga: id, chapters: '1' }) }).then((r) => r.status)`, added.ID).Int(); code != http.StatusOK {
		t.Fatalf("mark chapter 1 read: %d", code)
	}
	step().MustNavigate(fmt.Sprintf("%s/#/library/%d", s.URL, added.ID))
	page.MustReload()
	step().MustElement("[data-test=chapters-table]")
	pill := step().MustElement("[data-test=all-read]")
	actions := step().MustElement("[data-test=all-read] [data-test=folded-actions]")
	if w := actions.MustEval(`() => this.getBoundingClientRect().width`).Num(); w > 1 {
		t.Errorf("the pill's actions are %vpx wide at rest", w)
	}
	step().MustElementR("[data-test=found-age]", "listed")
	if n := len(step().MustElements("[data-test=missing-row]")); n != 1 {
		t.Errorf("%d found chapters after the reload", n)
	}
	pill.MustHover()
	step().MustElementR("[data-test=read-next-online]", "^Read chapter 2 online$").MustWaitVisible().MustClick()
	step().MustElement("[data-test=reader]")
	if u := page.MustInfo().URL; !strings.Contains(u, "/read/reader/m") || !strings.Contains(u, "chapter=2") {
		t.Errorf("read online at %s", u)
	}
	step().MustNavigate(s.URL + "/#/library")

	// Accounts' users (david is an admin): add a user (a reader), make a token
	step().MustElement("[data-test=nav-accounts]").MustClick()
	step().MustElement("[data-test=pane-users]").MustClick()
	step().MustElement("[data-test=users-table]")
	step().MustElement("[data-test=user-add]").MustClick()
	step().MustElement("[data-test=u-name]").MustInput("guest")
	step().MustElement("[data-test=u-password]").MustInput("battery staple")
	// a user always has progress, a token can go without
	progressBox := func() (checked, disabled bool) {
		step().MustElement("[data-test=show-all]").MustClick()
		box := step().MustElement("#perm-progress")
		return box.MustProperty("checked").Bool(), box.MustProperty("disabled").Bool()
	}
	if checked, disabled := progressBox(); !checked || !disabled {
		t.Errorf("a user's progress: checked %v, disabled %v", checked, disabled)
	}
	step().MustElement("[data-test=form-submit]").MustClick()
	step().MustElementR("[data-test=users-table] td", "^guest$")
	step().MustElement("[data-test=pane-tokens]").MustClick()
	step().MustElement("[data-test=token-add]").MustClick()
	if checked, disabled := progressBox(); checked || disabled {
		t.Errorf("a token's progress: checked %v, disabled %v", checked, disabled)
	}
	step().MustElement("[data-test=u-name]").MustInput("script")
	step().MustElement("[data-test=form-submit]").MustClick()
	if secret := step().MustElement("[data-test=token-secret]").MustProperty("value").String(); len(secret) != 48 {
		t.Errorf("token secret %q", secret)
	}
	step().MustElementR(".modal-footer button", "Done").MustClick()
	step().MustElementR("[data-test=tokens-table] td", "^script$")

	// the health page: the findings beside the status widgets; the storage bar with a piece
	// for the versions not in use (one recorded here, 25 MB: not grouped into Other), a
	// piece lighting its row
	if dls, _ := s.src.library.Downloads(berserk.ID); len(dls) != 0 {
		if _, err := s.src.library.AddVersion(storage.Version{Download: dls[0].Path, File: "e2e-storage.cbz", Kind: storage.VersionRepack, Format: "CBZ", Size: 25e6, Created: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	step().MustNavigate(s.URL + "/#/health")
	step().MustElement("[data-test=widget-storage] [data-test=disk]")
	// the fixture's files are tiny: the rest is one Other, its rows listed under it
	step().MustElement("[data-test=widget-storage] [data-test=piece-other]")
	step().MustElement("[data-test=widget-storage] [data-test=row-library].storage-sub")
	step().MustElement("[data-test=widget-storage] [data-test=legend-versions]")
	step().MustElement("[data-test=widget-storage] [data-test=piece-versions]").MustHover()
	step().MustElement("[data-test=row-versions].storage-on")
	step().MustElementR("[data-test=piece-versions] .stacked-pop", "^Versions$")
	step().MustElementR("[data-test=widget-library]", "mangas")
	step().MustElement("[data-test=widget-server]")
	step().MustElement("[data-test=health-toolbar] [data-test=filter-box]")
	step().MustElement("[data-test=health-toolbar] [data-test=health-counts]")
	// a count filters to its findings, the clear brings all back
	all := len(step().MustElements("[data-test=finding]"))
	step().MustElement("[data-test=count-error]").MustClick()
	step().MustElement("[data-test=count-error][aria-pressed=true]")
	step().MustElement("[data-test=count-clear]").MustClick()
	step().MustElement("[data-test=count-error][aria-pressed=false]")
	if n := len(step().MustElements("[data-test=finding]")); n != all {
		t.Errorf("%d findings after clearing, %d before", n, all)
	}
	// the duplicates' merge: which one stays, by reference
	step().MustElementR("[data-test=duplicate-mangas] [data-test=manga-ref]", `^\d+/berserk$`)

	// a phone: no page scrolls sideways; the bell's menu (the nav collapsed) stays on screen
	page.MustSetViewport(390, 844, 1, true)
	for _, p := range []string{"library", fmt.Sprintf("library/%d", berserk.ID), "providers/reader/manga/m", "health", "notifications", "config", "accounts", "users", "watches", "jobs"} {
		step().MustNavigate(s.URL + "/#/" + p)
		step().MustElement(".app-tabs")
		page.MustWaitIdle()
		time.Sleep(300 * time.Millisecond)
		if w := page.MustEval(`() => document.documentElement.scrollWidth - document.documentElement.clientWidth`).Int(); w > 0 {
			t.Errorf("%s is %dpx wider than a phone", p, w)
		}
	}
	step().MustElement(".navbar-toggler").MustClick()
	step().MustElement("[data-test=bell]").MustClick()
	if out := step().MustElement(".bell-menu").MustEval(`() => { const r = this.getBoundingClientRect(); return r.left < 0 || r.right > document.documentElement.clientWidth }`).Bool(); out {
		t.Error("the bell's menu opens off screen")
	}
	page.MustSetViewport(1280, 900, 1, false)

	// logging out goes back to the login page, the API answers no more
	step().MustElement("[data-test=logout]").MustClick()
	step().MustElement("[data-test=login-page]")
	if got := page.MustEval(`() => fetch('/api/v1/watches').then(r => r.status)`).Int(); got != 401 {
		t.Errorf("after logout: %d", got)
	}
}

// newE2EServer serves the API and the UI over a library of two folders of Berserk (the
// same AniList id), each with a chapter of 3 pages.
func newE2EServer(t *testing.T) *testServer {
	s := newTestServer(t, "")
	root := t.TempDir()
	var pageData bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 12))
	img.Set(1, 1, color.White)
	png.Encode(&pageData, img)
	for i, dir := range []string{"Berserk", "Berserk (1989)"} {
		mangaDir := filepath.Join(root, dir)
		if err := os.MkdirAll(mangaDir, 0o755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(mangaDir, fmt.Sprintf("[000%d.0] Chapter %d.cbz", i+1, i+1))
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for n := 1; n <= 3; n++ {
			w, _ := zw.Create(fmt.Sprintf("%04d.png", n))
			io.Copy(w, bytes.NewReader(pageData.Bytes()))
		}
		zw.Close()
		if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := s.src.library.RecordDownload(root, dir, storage.Download{Path: file, Provider: "fake", MangaID: fmt.Sprint("b", i),
			MangaTitle: "Berserk", Chapter: float32(i + 1), ChapterTitle: fmt.Sprint("Chapter ", i+1), Format: "CBZ", Pages: 3}); err != nil {
			t.Fatal(err)
		}
		if err := s.src.library.RememberMangaDir(root, dir, libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{{Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist, Raw: "30002"}}}); err != nil {
			t.Fatal(err)
		}
	}
	// the repack's job
	s.api.Jobs = jobs.New(context.Background())
	t.Cleanup(func() { s.api.Jobs.Shutdown(0) })
	backups := t.TempDir()
	cacheDB, err := storage.OpenCache(filepath.Join(t.TempDir(), storage.FilenameCache))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cacheDB.Close() })
	s.api.Core = func(m watch.Manager) (*core.Core, error) {
		return core.New(context.Background(), core.Env{
			Storage:    storage.Storage{Data: s.src.library.DB, Cache: cacheDB},
			FS:         afero.NewOsFs(),
			Root:       func() string { return root },
			Modes:      func() library.Modes { return library.DefaultModes },
			BackupsDir: backups,
			Loaders:    func() ([]libmangal.ProviderLoader, error) { return nil, nil },
			Watches:    func(context.Context) (watch.Manager, error) { return m, nil },
			Metadata:   func(context.Context, []metadata.ID) (metadata.Metadata, error) { return nil, nil },
			// the provider manga page's marks
			ProviderChapters: readerChapters,
			// add to library: the reader's manga, its bindings as they are
			AddManga: func(context.Context, string, string, bool) (libmangal.ProviderInfo, mangadata.MangaInfo, *storage.Binding, error) {
				return readerLoader{}.Info(), mangadata.MangaInfo{ID: "m", Title: "M"}, nil, nil
			},
			BindMetadata: func(context.Context, metadata.IDCode, string) (metadata.Metadata, error) {
				return nil, errors.New("no metadata in the e2e")
			},
		})
	}
	// the live "changed" events of the fixture's data (the notifications' among them)
	s.api.watchData(t.Context(), s.src.library.DB)
	browser, err := web.NewBrowser(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	s.api.Browser = browser
	// its provider manga page: the reader's manga, no site asked
	browserLoaders = func(*web.Server) []libmangal.ProviderLoader { return []libmangal.ProviderLoader{readerLoader{}} }
	t.Cleanup(func() { browserLoaders = (*web.Server).Loaders })
	srv := httptest.NewUnstartedServer(nil)
	app, err := s.api.NewApp(AppOptions{Web: true, Guard: s.api.Auth.guard(srv.Listener.Addr())})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = app
	srv.Start()
	t.Cleanup(srv.Close)
	s.Server = srv
	return s
}
