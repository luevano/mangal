package base

import (
	"github.com/luevano/mangal/v5/tui/util"

	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func ctrlW() tea.KeyPressMsg { return util.KeyPress("ctrl+w") }

// chain is home, library, manga, chapters, with chapters shown.
func chain(t *testing.T) (*model, []*keyedState) {
	t.Helper()
	windows := []*keyedState{keyed("Home", "home"), keyed("Library", "library"), keyed("Manga", "library/1"), keyed("Chapters", "chapters/p/1")}
	m := newTestModel(t, windows[0])
	for _, w := range windows[1:] {
		m.Update(State(w))
	}
	return m, windows
}

func press(m *model, keys ...tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = m.Update(k)
	}
	return cmd
}

func TestSwitcherJumpKeepsWindowsAhead(t *testing.T) {
	m, w := chain(t)
	press(m, ctrlW())
	if m.switcher == nil {
		t.Fatal("ctrl+w didn't open the switcher")
	}
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Windows", "Home", "  Library", "    Manga", "Chapters (shown)"} {
		if !strings.Contains(view, want) {
			t.Errorf("switcher view lacks %q:\n%s", want, view)
		}
	}
	// up twice: Library
	press(m, keyMsg("k"), util.KeyPress("up"), util.KeyPress("enter"))
	if m.switcher != nil {
		t.Error("the switcher stayed open")
	}
	checkTitles(t, m, "Home", "Library")
	if len(m.forward) != 2 || m.forward[0] != State(w[2]) || m.forward[1] != State(w[3]) {
		t.Fatalf("ahead %v, want Manga, Chapters", m.forward)
	}
	for _, s := range w {
		if s.destroyed {
			t.Errorf("%s destroyed", s.title)
		}
	}
	if w[3].ctx.Err() == nil {
		t.Error("a window ahead has a live ctx")
	}
	if !strings.Contains(ansi.Strip(m.viewBreadcrumb()), "2 ahead") {
		t.Errorf("breadcrumbs %q don't tell the windows ahead", ansi.Strip(m.viewBreadcrumb()))
	}

	// and forward again: the window is restored, with a new ctx
	press(m, ctrlW(), keyMsg("j"), keyMsg("l"), util.KeyPress("enter"))
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters")
	if len(m.forward) != 0 {
		t.Errorf("%d ahead, want none", len(m.forward))
	}
	if req, ok := restoredWith(&w[3].fakeState); !ok || req != nil {
		t.Errorf("chapters not restored: %v %v", req, ok)
	}
	if w[3].ctx.Err() != nil {
		t.Error("the restored window's ctx is done")
	}
}

func TestPushOfWindowAheadJumpsForward(t *testing.T) {
	m, w := chain(t)
	m.Update(State(keyed("Library again", "library")))
	checkTitles(t, m, "Home", "Library")
	again := keyed("Manga again", "library/1")
	m.Update(State(again))
	checkTitles(t, m, "Home", "Library", "Manga")
	if len(m.forward) != 1 || m.forward[0] != State(w[3]) {
		t.Errorf("ahead %v, want Chapters", m.forward)
	}
	if !again.destroyed || again.ctx != nil {
		t.Error("the request was shown or kept")
	}
	if req, ok := restoredWith(&w[2].fakeState); !ok || req != State(again) {
		t.Errorf("restored with %v, want the request", req)
	}
}

func TestNewWindowAsksToCloseWindowsAhead(t *testing.T) {
	m, w := chain(t)
	m.Update(JumpTo("library")())
	checkTitles(t, m, "Home", "Library")
	trash := keyed("Trash", "trash")
	if _, cmd := m.Update(State(trash)); cmd != nil || m.aheadAsk == nil {
		t.Fatal("a new window opened without asking")
	}
	checkTitles(t, m, "Home", "Library")
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Close 2 windows ahead?") {
		t.Errorf("no question:\n%s", view)
	}
	// other keys don't reach the state
	press(m, keyMsg("x"))
	if w[1].received(keyMsg("x")) {
		t.Error("a key went to the state while asking")
	}

	// no: nothing changes, the new window is dropped
	press(m, keyMsg("n"))
	checkTitles(t, m, "Home", "Library")
	if m.aheadAsk != nil || len(m.forward) != 2 || w[2].destroyed || w[3].destroyed {
		t.Error("no didn't keep the windows ahead")
	}
	if !trash.destroyed || trash.ctx != nil {
		t.Error("the cancelled window was shown or kept")
	}

	// esc cancels too
	m.Update(State(keyed("Trash", "trash")))
	press(m, util.KeyPress("esc"))
	checkTitles(t, m, "Home", "Library")
	if m.aheadAsk != nil || len(m.forward) != 2 {
		t.Error("esc didn't cancel")
	}

	// yes: they're closed and the new one opens
	trash = keyed("Trash", "trash")
	m.Update(State(trash))
	cmd := press(m, keyMsg("y"))
	checkTitles(t, m, "Home", "Library", "Trash")
	if !w[2].destroyed || !w[3].destroyed || len(m.forward) != 0 || m.aheadAsk != nil {
		t.Error("the windows ahead weren't closed")
	}
	if trash.ctx == nil {
		t.Error("the new window wasn't initialized")
	}
	if !containsNotification(cmd, "Closed 2 windows ahead") {
		t.Error("no notice of the closed windows")
	}

	// nothing ahead: no question
	if m.Update(State(keyed("Watches", "watches"))); m.aheadAsk != nil {
		t.Error("asked without windows ahead")
	}
	checkTitles(t, m, "Home", "Library", "Trash", "Watches")
}

func TestOpenWindowAheadDoesntAsk(t *testing.T) {
	m, _ := chain(t)
	m.Update(JumpTo("library")())
	m.Update(State(keyed("Chapters again", "chapters/p/1")))
	if m.aheadAsk != nil {
		t.Error("asked for a window that's open")
	}
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters")
}

func TestBackClosesWindowsAhead(t *testing.T) {
	m, w := chain(t)
	m.Update(JumpTo("library/1")())
	m.Update(BackMsg{Steps: 1})
	checkTitles(t, m, "Home", "Library")
	if !w[2].destroyed || !w[3].destroyed || len(m.forward) != 0 {
		t.Error("esc didn't close the window and the ones ahead of it")
	}
}

func TestSwitcherClosesAbove(t *testing.T) {
	m, w := chain(t)
	// from the chapters, close everything over the library: back to it
	press(m, ctrlW(), keyMsg("k"), keyMsg("k"), keyMsg("d"))
	checkTitles(t, m, "Home", "Library")
	if !w[2].destroyed || !w[3].destroyed || w[1].destroyed {
		t.Error("not exactly the windows over the library were closed")
	}
	if req, ok := restoredWith(&w[1].fakeState); !ok || req != nil {
		t.Error("the library wasn't restored")
	}
	press(m, util.KeyPress("esc"))
	if m.switcher != nil {
		t.Error("esc didn't close the switcher")
	}

	// only windows ahead: the shown one stays
	m, w = chain(t)
	m.Update(JumpTo("library")())
	press(m, ctrlW(), keyMsg("j"), keyMsg("d"), ctrlW())
	checkTitles(t, m, "Home", "Library")
	if len(m.forward) != 1 || w[2].destroyed || !w[3].destroyed {
		t.Errorf("ahead %v: want Manga kept, Chapters closed", m.forward)
	}
}

func TestJumpToClosedWindow(t *testing.T) {
	m, _ := chain(t)
	_, cmd := m.Update(JumpTo("watches")())
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters")
	if !containsNotification(cmd, "That screen isn't open anymore") {
		t.Error("no notice")
	}
}

type fakeActivity struct {
	continuing string
	running    []string
	msgs       chan tea.Msg
	stopped    bool
}

type noticeMsg string

func (n noticeMsg) Notice() string { return string(n) }

func (a *fakeActivity) Wait(ctx context.Context) tea.Msg {
	select {
	case msg := <-a.msgs:
		return msg
	case <-ctx.Done():
		return nil
	}
}
func (a *fakeActivity) Status() string         { return "1 running" }
func (a *fakeActivity) Running() []string      { return a.running }
func (a *fakeActivity) Continuing() string     { return a.continuing }
func (a *fakeActivity) Shutdown(time.Duration) { a.stopped = true }

func withActivity(t *testing.T, a Activity) {
	t.Helper()
	old := CurrentActivity
	CurrentActivity = a
	t.Cleanup(func() { CurrentActivity = old })
}

func TestQuitAsksWhileJobsRun(t *testing.T) {
	a := &fakeActivity{running: []string{"download One Piece (3 chapters)"}, msgs: make(chan tea.Msg, 1)}
	withActivity(t, a)
	home := &fakeState{title: "home"}
	m := newTestModel(t, home)
	if !strings.Contains(ansi.Strip(m.View().Content), "1 running") {
		t.Error("the header lacks the activity")
	}

	cmd := press(m, util.KeyPress("ctrl+c"))
	if cmd != nil || m.quitAsk == nil {
		t.Fatal("ctrl+c quit without asking")
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Quit?") || !strings.Contains(view, "One Piece") {
		t.Errorf("the question doesn't list the jobs:\n%s", view)
	}
	// other keys don't reach the state
	press(m, keyMsg("x"))
	if home.received(keyMsg("x")) {
		t.Error("a key went to the state while asking")
	}
	press(m, keyMsg("n"))
	if m.quitAsk != nil {
		t.Fatal("n didn't stay")
	}
	press(m, util.KeyPress("ctrl+c"))
	cmd = press(m, keyMsg("y"))
	if cmd == nil {
		t.Fatal("y didn't quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("y didn't quit")
	}
	m.shutdown(time.Second)
	if !a.stopped {
		t.Error("the activity wasn't shut down")
	}

	// nothing running: no question
	a.running = nil
	m = newTestModel(t, &fakeState{title: "home"})
	if cmd := press(m, util.KeyPress("ctrl+c")); cmd == nil {
		t.Error("ctrl+c asked without jobs")
	}
}

func TestActivityReachesState(t *testing.T) {
	a := &fakeActivity{msgs: make(chan tea.Msg, 1)}
	withActivity(t, a)
	home := &fakeState{title: "home"}
	m := newTestModel(t, home)
	a.msgs <- noticeMsg("Downloaded One Piece")
	msg := m.listenActivity()()
	m.Update(msg)
	if !home.received(noticeMsg("Downloaded One Piece")) {
		t.Error("the state didn't get the activity msg")
	}
	if m.notification != "Downloaded One Piece" {
		t.Errorf("notification %q", m.notification)
	}
}

func TestDownloadsKey(t *testing.T) {
	old := NewDownloads
	NewDownloads = func() State { return keyed("Downloads", "downloads") }
	t.Cleanup(func() { NewDownloads = old })
	m, _ := chain(t)
	press(m, keyMsg("Q"))
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters", "Downloads")
	press(m, ctrlW(), keyMsg("k"), util.KeyPress("enter"), keyMsg("Q"))
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters", "Downloads")
}

func TestLogsKey(t *testing.T) {
	old := NewLogs
	NewLogs = func() State { return keyed("Logs", "logs") }
	t.Cleanup(func() { NewLogs = old })
	m, _ := chain(t)
	press(m, util.KeyPress("ctrl+l"))
	checkTitles(t, m, "Home", "Library", "Manga", "Chapters", "Logs")
	if m.inViewport {
		t.Error("ctrl+l shows the recent lines")
	}
}

// A switch ends the program like quitting: it asks first what that cancels, n stays.
func TestSwitchAsksWhileJobsRun(t *testing.T) {
	a := &fakeActivity{running: []string{"download One Piece (3 chapters)"}, msgs: make(chan tea.Msg, 1)}
	withActivity(t, a)
	m := newTestModel(t, &fakeState{title: "home"})
	m.update(SwitchMsg{Value: "nas"})
	if m.quitAsk == nil || !strings.Contains(ansi.Strip(m.View().Content), "Switch to nas?") {
		t.Fatal("didn't ask")
	}
	press(m, keyMsg("n"))
	if m.quitAsk != nil || m.switchTo != nil {
		t.Fatal("n didn't stay")
	}
	m.update(SwitchMsg{Value: "nas"})
	if cmd := press(m, keyMsg("y")); cmd == nil {
		t.Fatal("y didn't end it")
	}
	if !m.quitting || m.switchTo == nil || m.switchTo.Value != "nas" {
		t.Errorf("quitting %v, to %v", m.quitting, m.switchTo)
	}
}

func TestQuitSaysWhatGoesOn(t *testing.T) {
	a := &fakeActivity{continuing: "2 downloads continue in mangal serve", msgs: make(chan tea.Msg, 1)}
	withActivity(t, a)
	m := newTestModel(t, &fakeState{title: "home"})
	if cmd := press(m, util.KeyPress("ctrl+c")); cmd != nil {
		t.Fatal("quit without saying")
	}
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, a.continuing) || strings.Contains(view, "cancelled") {
		t.Errorf("the question:\n%s", view)
	}
	if cmd := press(m, keyMsg("y")); cmd == nil {
		t.Error("y didn't quit")
	}
}
