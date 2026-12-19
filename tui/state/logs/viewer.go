package logs

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/search"
	"github.com/luevano/mangal/v5/tui/util"
)

// maxEntries is about how many entries a viewer keeps, the latest.
const maxEntries = 50000

// followEvery is how often a followed log is read again.
var followEvery = 500 * time.Millisecond

// now is swapped in tests.
var now = time.Now

// levels are the minimum levels tab goes through.
var levels = []log.Level{log.LevelDebug, log.LevelInfo, log.LevelWarn, log.LevelError}

type kind int

const (
	kindSession kind = iota
	kindFile
	kindSearch
	// every file of a period, in order
	kindPeriod
)

type viewerKeys struct {
	up, down, pageUp, pageDown, top, bottom, find, next, prev, narrow, level, copy, clear key.Binding
	files, prevPeriod, nextPeriod                                                         key.Binding
}

var _ base.State = (*viewer)(nil)

// viewer is a pager of log entries: this session's, a file's (and the next ones, when it's
// the newest), a period's (and the next ones, when it's the current one) or a search's
// through every file. The entries are the logs' (this machine's of dir, or a server's).
type viewer struct {
	kind  kind
	dir   string
	logs  core.Logs
	file  log.File
	query string
	// host is the server's whose log it is, "" for this machine's; refusal why it can't be read
	host, refusal string
	// main is the window ctrl+l opens ("Logs"), note is said in its subtitle
	main bool
	note string
	// period is the period shown ("" the current one), stamps every period of the files
	// (oldest first) and currentPeriod the current one's, as of the last load
	period, currentPeriod string
	stamps                []string
	// followable: new entries come (this session, the newest file), follow shows them
	followable, follow bool
	// followed is the file of the latest entry followed
	followed string
	// stream has the new entries of the logs, while followed
	stream *stream
	gen    int

	loaded  bool
	entries []log.Entry
	dropped int
	// dated: the entries span more than a day, their date is shown
	dated bool

	level   log.Level
	find    *search.Model
	matcher *matcher
	// hits are whether each entry matches (matched once, when it comes); narrow: only
	// those are shown
	hits   []bool
	narrow bool
	// shown are the indexes of the entries at the level (and matching, narrowed), matches
	// the ones of shown that match, current the shown match (-1 for none)
	shown, matches []int
	current        int

	// heights are the rows of each shown entry at width (with its file's header in a
	// search), starts the first row of each
	width     int
	heights   []int
	starts    []int
	rows, top int
	size      base.Size
	keys      viewerKeys
}

func newViewer(k kind) *viewer {
	v := &viewer{
		kind:    k,
		current: -1,
		find:    search.New(i18n.T("tui.logs.find_placeholder", nil), "", 64, 0),
		keys: viewerKeys{
			up:         util.BindNamedKey("↑/k", i18n.T("tui.logs.key_up", nil), "up", "k"),
			down:       util.BindNamedKey("↓/j", i18n.T("tui.logs.key_down", nil), "down", "j"),
			pageUp:     util.BindNamedKey("pgup/b", i18n.T("tui.logs.key_page_up", nil), "pgup", "b"),
			pageDown:   util.BindNamedKey("pgdn/f/space", i18n.T("tui.logs.key_page_down", nil), "pgdown", "f", "space"),
			top:        util.BindNamedKey("g/home", i18n.T("tui.logs.key_top", nil), "g", "home"),
			bottom:     util.BindNamedKey("G/end", i18n.T("tui.logs.key_end", nil), "G", "end"),
			find:       util.Bind(i18n.T("tui.logs.key_find", nil), "/"),
			next:       base.KeyNextMatch,
			prev:       base.KeyPrevMatch,
			narrow:     base.KeyNarrow,
			level:      base.KeyLevel,
			copy:       base.KeyCopy,
			clear:      util.Bind(i18n.T("tui.logs.key_clear_find", nil), "esc"),
			files:      base.KeyLogFiles,
			prevPeriod: base.KeyPrevPeriod,
			nextPeriod: base.KeyNextPeriod,
		},
	}
	return v
}

func newSession() *viewer {
	v := newViewer(kindSession)
	v.followable, v.follow = true, true
	return v
}

func newFile(dir string, f log.File, newest bool) *viewer {
	v := newViewer(kindFile)
	v.dir, v.logs, v.file = dir, logsOf(dir), f
	v.followable, v.follow = newest, newest
	return v
}

// newPeriod is the main viewer of a period of dir, "" for the current one (followed).
func newPeriod(dir, period string) *viewer {
	v := newViewer(kindPeriod)
	v.main, v.dir, v.logs, v.period = true, dir, logsOf(dir), period
	v.followable, v.follow = period == "", period == ""
	return v
}

// stream keeps the logs' new entries until a tick takes them; after is the last entry read
// before, the ones up to it are dropped (the stream starts first), file the latest's.
type stream struct {
	mu      sync.Mutex
	entries []log.Entry
	after   *log.Entry
	file    string
	err     error
	cancel  func()
}

func (st *stream) seen(e log.Entry) bool {
	return st.after != nil && (e.Time.Before(st.after.Time) || e == *st.after)
}

func (st *stream) add(e log.Entry) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.seen(e) {
		keepLast(&st.entries)(e)
		st.file = e.File
	}
	return nil
}

// skip drops the entries up to last, those to come too.
func (st *stream) skip(last log.Entry) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.after = &last
	st.entries = slices.DeleteFunc(st.entries, st.seen)
}

func (st *stream) take() ([]log.Entry, string, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	entries := st.entries
	st.entries = nil
	return entries, st.file, st.err
}

// skipRead drops what the stream got of the entries read (none for a nil stream).
func (st *stream) skipRead(entries []log.Entry) {
	if st != nil && len(entries) > 0 {
		st.skip(entries[len(entries)-1])
	}
}

func newSearch(dir, query string) *viewer {
	v := newViewer(kindSearch)
	v.dir, v.logs, v.query = dir, logsOf(dir), query
	v.matcher = newMatcher(query)
	return v
}

func (v *viewer) Key() string {
	if v.main {
		return "logs"
	}
	switch v.kind {
	case kindSession:
		return viewerKey(sessionKey)
	case kindSearch:
		return "logs-search/" + v.query
	}
	return viewerKey(v.file.Name)
}

func (v *viewer) Title() base.Title {
	switch {
	case v.main && v.host != "":
		return base.Title{Text: i18n.T("tui.logs.title_on", map[string]string{"what": v.host})}
	case v.main && v.period != "":
		return base.Title{Text: i18n.T("tui.logs.title_on", map[string]string{"what": v.period})}
	case v.main:
		return base.Title{Text: i18n.T("tui.logs.title", nil)}
	case v.kind == kindSession:
		return base.Title{Text: i18n.T("tui.logs.title_on", map[string]string{"what": i18n.T("tui.logs.this_session", nil)})}
	case v.kind == kindSearch:
		return base.Title{Text: i18n.T("tui.logs.title_search", map[string]string{"query": v.query})}
	}
	return base.Title{Text: i18n.T("tui.logs.title_on", map[string]string{"what": v.file.Name})}
}

// stampOf is the period of a log file's name (2026-10-13 of 2026-10-13.1.log).
func stampOf(name string) string {
	stamp, _, _ := strings.Cut(name, ".")
	return stamp
}

// following is the period followed: the current one's, or the next one's once there.
func (v *viewer) following() string {
	if v.followed != "" {
		return stampOf(v.followed)
	}
	return v.currentPeriod
}

func (v *viewer) Subtitle() string {
	var parts []string
	switch {
	case v.note != "":
		parts = append(parts, v.note)
	case v.kind == kindSearch:
		parts = append(parts, i18n.N("tui.logs.entries_every_file", len(v.entries), nil))
	case v.periods() && v.period == "" && v.following() != "":
		parts = append(parts, v.following())
	case v.kind == kindFile && v.followed != "" && v.followed != v.file.Name:
		parts = append(parts, i18n.T("tui.logs.now_in", map[string]string{"file": v.followed}))
	}
	if v.level != log.LevelDebug {
		parts = append(parts, i18n.T("tui.logs.level_up", map[string]string{"level": strings.ToLower(v.level.String())}))
	}
	if v.matcher != nil {
		switch {
		case len(v.matches) == 0:
			parts = append(parts, i18n.T("tui.logs.no_match", nil))
		case v.current < 0:
			parts = append(parts, i18n.N("tui.logs.matches", len(v.matches), nil))
		default:
			parts = append(parts, i18n.T("tui.logs.match_n", map[string]string{"current": strconv.Itoa(v.current + 1), "total": strconv.Itoa(len(v.matches))}))
		}
		if v.narrow {
			parts = append(parts, i18n.T("tui.logs.narrowed", nil))
		} else {
			parts = append(parts, i18n.T("tui.logs.all_lines", nil))
		}
	}
	switch {
	case v.follow:
		parts = append(parts, i18n.T("tui.logs.following", nil))
	case v.rows > v.height():
		parts = append(parts, fmt.Sprintf("%d%%", 100*min(v.rows, v.top+v.height())/v.rows))
	}
	if v.dropped > 0 {
		parts = append(parts, i18n.N("tui.logs.dropped", v.dropped, nil))
	}
	return strings.Join(parts, " · ")
}

func (v *viewer) Status() string { return "" }

func (v *viewer) Inputting() bool { return v.find.Searching() }

// Backable: esc stops finding first.
func (v *viewer) Backable() bool { return !v.find.Searching() && v.matcher == nil }

func (v *viewer) KeyMap() help.KeyMap {
	if v.find.Searching() {
		return inputKeys(i18n.T("tui.logs.key_find", nil))
	}
	k := v.keys
	k.clear.SetEnabled(v.matcher != nil)
	k.next.SetEnabled(len(v.matches) > 0)
	k.prev.SetEnabled(len(v.matches) > 0)
	k.narrow.SetEnabled(v.matcher != nil)
	k.copy.SetEnabled(len(v.shown) > 0)
	end := k.bottom
	if v.followable {
		end.SetHelp(end.Help().Key, i18n.T("tui.logs.key_follow", nil))
	}
	if !v.periods() {
		return util.KeyMap{
			Short: []key.Binding{k.find, k.next, k.narrow, k.level, end, k.clear},
			Full: [][]key.Binding{
				{k.find, k.next, k.prev, k.narrow, k.clear},
				{k.level, k.copy},
				{k.up, k.down, k.pageUp, k.pageDown},
				{k.top, end},
			},
		}
	}
	_, ok := v.stepPeriod(-1)
	k.prevPeriod.SetEnabled(ok)
	_, ok = v.stepPeriod(1)
	k.nextPeriod.SetEnabled(ok)
	return util.KeyMap{
		Short: []key.Binding{k.find, k.next, k.narrow, k.level, end, k.files, k.prevPeriod, k.nextPeriod, k.clear},
		Full: [][]key.Binding{
			{k.find, k.next, k.prev, k.narrow, k.clear},
			{k.level, k.copy},
			{k.files, k.prevPeriod, k.nextPeriod},
			{k.up, k.down, k.pageUp, k.pageDown},
			{k.top, end},
		},
	}
}

// periods: the files and the periods can be shown, the main viewer of this machine's log.
func (v *viewer) periods() bool { return v.main && v.host == "" }

// stepPeriod is the period d (1, -1) after the shown one, "" for the current one; ok is
// false past the ends.
func (v *viewer) stepPeriod(d int) (string, bool) {
	if v.kind != kindPeriod || !v.loaded {
		return "", false
	}
	var past []string
	for _, s := range v.stamps {
		if s != v.currentPeriod && s != v.following() {
			past = append(past, s)
		}
	}
	i := len(past)
	if v.period != "" {
		i = slices.Index(past, v.period)
	}
	switch j := i + d; {
	case j < 0 || (v.period == "" && j >= len(past)):
		return "", false
	case j >= len(past):
		return "", true
	default:
		return past[j], true
	}
}

// showPeriod shows another period ("" the current one), keeping the level and the find
// (narrowed or not).
func (v *viewer) showPeriod(ctx context.Context, period string) tea.Cmd {
	v.period = period
	v.followable, v.follow = period == "", period == ""
	v.loaded, v.followed = false, ""
	v.current, v.top = -1, 0
	v.setEntries(nil, true)
	return v.start(ctx)
}

func (v *viewer) Resize(size base.Size) tea.Cmd {
	v.size = size
	v.find.Resize(size)
	v.layout()
	return nil
}

// inputKeys are the help while typing a find or search.
func inputKeys(action string) help.KeyMap {
	return util.KeyMap{Short: []key.Binding{util.Bind(action, "enter"), util.Bind(i18n.T("tui.logs.key_cancel", nil), "esc")}}
}

// height is the rows for the entries.
func (v *viewer) height() int {
	h := v.size.Height
	if v.find.Searching() {
		h -= 2
	}
	return max(1, h)
}

// entriesMsg are entries loaded (replace) or followed (from stream).
type entriesMsg struct {
	gen     int
	entries []log.Entry
	replace bool
	// followed is the file of the latest entry followed
	followed string
	// stream is the follow's, note why it stopped
	stream *stream
	note   string
}

// periodMsg is a period loaded: its entries, the periods of the files.
type periodMsg struct {
	gen                   int
	entries               []log.Entry
	stamps                []string
	period, currentPeriod string
	// unreadable: the current period's dir can't be read, this session's entries instead
	unreadable error
}

// followMsg is a tick of the follow: what its stream has is taken in Update (a tick
// dropped loses nothing).
type followMsg struct {
	gen    int
	stream *stream
}

func (v *viewer) Init(ctx context.Context) tea.Cmd {
	return v.start(ctx)
}

// start loads the entries, then follows them: the follow starts first, what it gets of
// the entries read is dropped.
func (v *viewer) start(ctx context.Context) tea.Cmd {
	v.gen++
	gen := v.gen
	if v.loaded && !v.followable {
		// read already, nothing comes
		return nil
	}
	if v.stream != nil {
		v.stream.cancel()
	}
	v.stream = nil
	if v.kind == kindSession {
		v.setEntries(log.Recent(), true)
		return v.tick(ctx)
	}
	if v.refusal != "" {
		v.followable, v.follow, v.note = false, false, v.refusal
		return nil
	}
	if v.followable {
		v.stream = v.startFollow(ctx)
	}
	if v.kind == kindPeriod {
		return v.loadPeriod(ctx, gen)
	}
	label := i18n.T("tui.logs.reading", map[string]string{"file": v.file.Name})
	if v.kind == kindSearch {
		label = i18n.T("tui.logs.searching", nil)
	}
	logs, file, m, search, st := v.logs, v.file, v.matcher, v.kind == kindSearch, v.stream
	return base.Load(ctx, label, func(ctx context.Context) ([]log.Entry, error) {
		var entries []log.Entry
		add := keepLast(&entries)
		if search {
			if m == nil {
				return nil, nil
			}
			return entries, logs.Entries(ctx, core.LogQuery{}, func(e log.Entry) error {
				if !m.match(e.Message) {
					return nil
				}
				return add(e)
			})
		}
		err := logs.Entries(ctx, core.LogQuery{Files: []string{file.Name}}, add)
		st.skipRead(entries)
		return entries, err
	}, func(entries []log.Entry) tea.Msg { return entriesMsg{gen: gen, entries: entries, replace: true} })
}

// startFollow follows the logs while ctx (this showing of the window) lasts, or until
// another follow replaces it.
func (v *viewer) startFollow(ctx context.Context) *stream {
	ctx, cancel := context.WithCancel(ctx)
	st := &stream{cancel: cancel}
	logs := v.logs
	go func() {
		defer cancel()
		release, ok := base.Track(ctx)
		if !ok {
			return
		}
		defer release()
		err := logs.Follow(ctx, core.LogQuery{}, st.add)
		st.mu.Lock()
		st.err = err
		st.mu.Unlock()
	}()
	return st
}

// logsOf are this machine's logs of the directory.
func logsOf(dir string) core.Logs { return core.NewLogs(func() string { return dir }) }

// scanFiles tells add the entries of the files, none for none.
func scanFiles(ctx context.Context, logs core.Logs, files []log.File, add func(log.Entry) error) error {
	if len(files) == 0 {
		return nil
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name
	}
	return logs.Entries(ctx, core.LogQuery{Files: names}, add)
}

// keepLast adds the entries to a slice that keeps about the last maxEntries.
func keepLast(entries *[]log.Entry) func(log.Entry) error {
	return func(e log.Entry) error {
		*entries = append(*entries, e)
		if len(*entries) >= 2*maxEntries {
			*entries = append((*entries)[:0], (*entries)[len(*entries)-maxEntries:]...)
		}
		return nil
	}
}

// loadPeriod reads the files of the period, the current one followed.
func (v *viewer) loadPeriod(ctx context.Context, gen int) tea.Cmd {
	logs, period, st, local := v.logs, v.period, v.stream, v.host == ""
	label := i18n.T("tui.logs.reading_current", nil)
	if period != "" {
		label = i18n.T("tui.logs.reading_period", map[string]string{"period": period})
	}
	return base.Load(ctx, label, func(ctx context.Context) (periodMsg, error) {
		msg := periodMsg{gen: gen, period: period}
		files, err := logs.Files(ctx)
		if err != nil && period == "" && local {
			msg.unreadable = err
			return msg, nil
		}
		if err != nil {
			return msg, err
		}
		t := now()
		for _, f := range files {
			s := stampOf(f.Name)
			if len(msg.stamps) == 0 || msg.stamps[len(msg.stamps)-1] != s {
				msg.stamps = append(msg.stamps, s)
			}
			if !t.Before(f.Start) && t.Before(f.End) {
				msg.currentPeriod = s
			}
		}
		if msg.currentPeriod == "" {
			// a server's files don't say their period: the one still written
			for _, f := range files {
				if !f.Closed {
					msg.currentPeriod = stampOf(f.Name)
				}
			}
		}
		stamp := period
		if stamp == "" {
			stamp = msg.currentPeriod
		}
		var picked []log.File
		for _, f := range files {
			if stamp != "" && stampOf(f.Name) == stamp {
				picked = append(picked, f)
			}
		}
		err = scanFiles(ctx, logs, picked, keepLast(&msg.entries))
		st.skipRead(msg.entries)
		return msg, err
	}, func(msg periodMsg) tea.Msg { return msg })
}

// sameEntries: this session's entries didn't change (the ring only adds at the end).
func sameEntries(a, b []log.Entry) bool {
	return len(a) == len(b) && (len(a) == 0 || a[len(a)-1] == b[len(b)-1])
}

// tick reads the followed log again in a while.
func (v *viewer) tick(ctx context.Context) tea.Cmd {
	if !v.followable {
		return nil
	}
	gen, st := v.gen, v.stream
	return tea.Tick(followEvery, func(time.Time) tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		if st == nil {
			return entriesMsg{gen: gen, entries: log.Recent(), replace: true}
		}
		return followMsg{gen: gen, stream: st}
	})
}

func (v *viewer) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case base.RestoredMsg:
		return v.start(ctx)
	case periodMsg:
		if msg.gen != v.gen {
			return nil
		}
		if msg.unreadable != nil {
			v.kind, v.note = kindSession, i18n.T("tui.logs.no_file", map[string]string{"error": msg.unreadable.Error()})
			return v.start(ctx)
		}
		v.stamps, v.currentPeriod = msg.stamps, msg.currentPeriod
		return v.Update(ctx, entriesMsg{gen: msg.gen, entries: msg.entries, replace: true})
	case followMsg:
		if msg.stream != v.stream {
			return nil
		}
		entries, file, err := msg.stream.take()
		m := entriesMsg{gen: msg.gen, entries: entries, stream: msg.stream, followed: file}
		if err != nil {
			m.note = i18n.T("tui.logs.following_failed", map[string]string{"error": err.Error()})
			if v.host != "" {
				m.note = i18n.T("tui.logs.following_server_failed", map[string]string{"error": err.Error()})
			}
		}
		return v.Update(ctx, m)
	case entriesMsg:
		// what the follow got is added even from an older load; not another follow's
		// (another period)
		if (msg.replace && msg.gen != v.gen) || (!msg.replace && msg.stream != v.stream) {
			return nil
		}
		if msg.note != "" {
			v.note, v.followable, v.follow = msg.note, false, false
		}
		first := !v.loaded
		v.loaded = true
		if msg.followed != "" {
			v.followed = msg.followed
		}
		switch {
		case v.kind == kindSession && !first && sameEntries(v.entries, msg.entries):
		case msg.replace || len(msg.entries) > 0:
			v.setEntries(msg.entries, msg.replace)
		}
		if first && v.kind == kindSearch && len(v.matches) > 0 {
			v.goTo(len(v.matches) - 1)
		}
		if msg.gen != v.gen {
			return nil
		}
		return v.tick(ctx)
	case search.SearchMsg:
		v.setMatcher(newMatcher(string(msg)))
		return nil
	case search.SearchCancelMsg:
		v.layout()
		return nil
	case tea.KeyPressMsg:
		if v.find.Searching() {
			return v.find.Update(msg)
		}
		return v.key(ctx, msg)
	}
	if v.find.Searching() {
		return v.find.Update(msg)
	}
	return nil
}

func (v *viewer) key(ctx context.Context, msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	page := max(1, v.height()-1)
	switch {
	case v.periods() && key.Matches(msg, k.files):
		return push(newFiles(v.dir))
	case v.periods() && key.Matches(msg, k.prevPeriod):
		if p, ok := v.stepPeriod(-1); ok {
			return v.showPeriod(ctx, p)
		}
	case v.periods() && key.Matches(msg, k.nextPeriod):
		if p, ok := v.stepPeriod(1); ok {
			return v.showPeriod(ctx, p)
		}
	case key.Matches(msg, k.find):
		cmd := v.find.Focus()
		v.layout()
		return cmd
	case key.Matches(msg, k.clear) && v.matcher != nil:
		v.setMatcher(nil)
	case key.Matches(msg, k.narrow) && v.matcher != nil:
		v.narrow = !v.narrow
		v.filter()
	case key.Matches(msg, k.next):
		v.step(1)
	case key.Matches(msg, k.prev):
		v.step(-1)
	case key.Matches(msg, k.level):
		i := 0
		for j, l := range levels {
			if l == v.level {
				i = j
			}
		}
		v.level = levels[(i+1)%len(levels)]
		v.filter()
	case key.Matches(msg, k.copy):
		var sb strings.Builder
		for _, i := range v.shown {
			sb.WriteString(v.entries[i].String())
			sb.WriteByte('\n')
		}
		return base.Notify(util.CopyNotice(sb.String(), i18n.N("tui.logs.copied", len(v.shown), nil)))
	case key.Matches(msg, k.up):
		v.scroll(-1)
	case key.Matches(msg, k.down):
		v.scroll(1)
	case key.Matches(msg, k.pageUp):
		v.scroll(-page)
	case key.Matches(msg, k.pageDown):
		v.scroll(page)
	case key.Matches(msg, k.top):
		v.follow = false
		v.top = 0
	case key.Matches(msg, k.bottom):
		v.follow = v.followable
		v.top = v.maxTop()
	}
	return nil
}

// setEntries replaces the entries, or adds them: only the added ones are matched, and
// shown and measured unless the first ones were dropped.
func (v *viewer) setEntries(entries []log.Entry, replace bool) {
	keep := v.keptEntry()
	var kept log.Entry
	if keep >= 0 {
		kept = v.entries[keep]
	}
	from := len(v.entries)
	if replace {
		v.entries, v.hits, v.dropped, from = nil, nil, 0, 0
	}
	v.entries = append(v.entries, entries...)
	v.hits = append(v.hits, v.matchAll(entries)...)
	whole := replace
	// a tenth more first: all is shown again once some go
	if n := len(v.entries) - maxEntries; n > maxEntries/10 {
		v.entries = append(v.entries[:0], v.entries[n:]...)
		v.hits = append(v.hits[:0], v.hits[n:]...)
		v.dropped += n
		whole = true
		if !replace {
			keep -= n
		}
	}
	if replace && keep >= 0 {
		// the same entry in the new ones (the session's are read again each tick)
		keep = slices.IndexFunc(v.entries, func(e log.Entry) bool { return e.Time.Equal(kept.Time) && e.Message == kept.Message })
	}
	if len(v.entries) > 0 {
		first, last := v.entries[0].Time, v.entries[len(v.entries)-1].Time
		dated := display.Time(first).Format(time.DateOnly) != display.Time(last).Format(time.DateOnly)
		// the stamps' width changes
		whole = whole || dated != v.dated
		v.dated = dated
	}
	if whole {
		v.filterKeep(max(keep, -1))
		return
	}
	n := len(v.shown)
	v.pick(from)
	v.measure(n)
	if v.follow {
		v.top = v.maxTop()
	}
}

// matchAll is whether each entry matches, all false without a find.
func (v *viewer) matchAll(entries []log.Entry) []bool {
	hits := make([]bool, len(entries))
	if v.matcher != nil {
		for i, e := range entries {
			hits[i] = v.matcher.match(e.Message)
		}
	}
	return hits
}

// pick adds the entries from the index on to the shown ones (and their matches).
func (v *viewer) pick(from int) {
	narrowed := v.narrow && v.matcher != nil
	for i := from; i < len(v.entries); i++ {
		if v.entries[i].Level < v.level || (narrowed && !v.hits[i]) {
			continue
		}
		if v.matcher != nil && v.hits[i] {
			v.matches = append(v.matches, len(v.shown))
		}
		v.shown = append(v.shown, i)
	}
}

// keptEntry is the entry filter keeps in view: the current match's, else the top one's;
// -1 for none.
func (v *viewer) keptEntry() int {
	if v.current >= 0 {
		return v.shown[v.matches[v.current]]
	}
	if i := v.entryAt(v.top); i >= 0 {
		return v.shown[i]
	}
	return -1
}

// filter picks the shown entries and their matches, keeping the current match (or the
// top entry) in view.
func (v *viewer) filter() {
	v.filterKeep(v.keptEntry())
}

// filterKeep is filter keeping the entry with the index (-1 for none) in view.
func (v *viewer) filterKeep(keep int) {
	v.shown, v.matches = v.shown[:0], v.matches[:0]
	v.pick(0)
	v.current = -1
	if v.matcher != nil && keep >= 0 {
		for m, i := range v.matches {
			if v.shown[i] == keep {
				v.current = m
			}
		}
	}
	v.layout()
	if v.follow {
		return
	}
	if v.current >= 0 {
		v.goTo(v.current)
		return
	}
	if keep >= 0 {
		i := sort.SearchInts(v.shown, keep)
		if i < len(v.starts) {
			v.top = min(v.starts[i], v.maxTop())
		}
	}
}

// setMatcher finds the query's matcher (nil for none, which also stops narrowing): the
// current match is the first one from the top shown.
func (v *viewer) setMatcher(m *matcher) {
	from := -1
	if i := v.entryAt(v.top); i >= 0 {
		from = v.shown[i]
	}
	v.matcher = m
	if m == nil {
		v.narrow = false
	}
	v.hits = v.matchAll(v.entries)
	v.current = -1
	v.filter()
	if m == nil || len(v.matches) == 0 {
		return
	}
	i := sort.Search(len(v.matches), func(i int) bool { return v.shown[v.matches[i]] >= from })
	if v.follow || i == len(v.matches) {
		i = len(v.matches) - 1
	}
	v.goTo(i)
}

// step goes to the next (1) or previous (-1) match, around.
func (v *viewer) step(d int) {
	if len(v.matches) == 0 {
		return
	}
	m := v.current
	if m < 0 {
		m = sort.SearchInts(v.matches, max(0, v.entryAt(v.top)))
		if d < 0 {
			m--
		}
	} else {
		m += d
	}
	v.goTo((m%len(v.matches) + len(v.matches)) % len(v.matches))
}

// goTo makes the match current and shows it a third down the view.
func (v *viewer) goTo(m int) {
	v.current = m
	v.follow = false
	v.top = max(0, min(v.starts[v.matches[m]]-v.height()/3, v.maxTop()))
}

func (v *viewer) scroll(n int) {
	v.top = max(0, min(v.top+n, v.maxTop()))
	v.follow = v.followable && n > 0 && v.top == v.maxTop()
}

func (v *viewer) maxTop() int { return max(0, v.rows-v.height()) }

// entryAt is the shown entry at a row, -1 for none.
func (v *viewer) entryAt(row int) int {
	if len(v.starts) == 0 {
		return -1
	}
	return max(0, sort.Search(len(v.starts), func(i int) bool { return v.starts[i] > row })-1)
}

// layout measures the shown entries at the width.
func (v *viewer) layout() {
	v.width = max(1, v.size.Width)
	v.heights, v.starts, v.rows = v.heights[:0], v.starts[:0], 0
	v.measure(0)
	if v.follow {
		v.top = v.maxTop()
	}
	v.top = min(v.top, v.maxTop())
}

// measure adds the rows of the shown entries from the index on.
func (v *viewer) measure(from int) {
	for i := from; i < len(v.shown); i++ {
		h := 0
		if v.header(i) != "" {
			h++
		}
		for line := range strings.SplitSeq(v.plain(i), "\n") {
			h += max(1, (ansi.StringWidth(line)+v.width-1)/v.width)
		}
		v.heights = append(v.heights, h)
		v.starts = append(v.starts, v.rows)
		v.rows += h
	}
}

// header is the file of a search's shown entry when it's another than the previous one's.
func (v *viewer) header(i int) string {
	if v.kind != kindSearch {
		return ""
	}
	f := v.entries[v.shown[i]].File
	if i > 0 && v.entries[v.shown[i-1]].File == f {
		return ""
	}
	return "── " + f
}

func (v *viewer) stamp(e log.Entry) string {
	if v.dated {
		return display.Time(e.Time).Format("01-02 15:04:05")
	}
	return display.Time(e.Time).Format(time.TimeOnly)
}

func levelName(l log.Level) string {
	return fmt.Sprintf("%-5s", l.String())
}

// plain is the shown entry's text without styles.
func (v *viewer) plain(i int) string {
	e := v.entries[v.shown[i]]
	return v.stamp(e) + " " + levelName(e.Level) + " " + e.Message
}

// render is the shown entry's rows.
func (v *viewer) render(i int) []string {
	e := v.entries[v.shown[i]]
	stamp := style.Normal.Secondary.Render(v.stamp(e))
	current := v.current >= 0 && v.matches[v.current] == i
	if current {
		stamp = lipgloss.NewStyle().Reverse(true).Render(v.stamp(e))
	}
	level := levelName(e.Level)
	switch e.Level {
	case log.LevelDebug:
		level = style.Normal.Secondary.Render(level)
	case log.LevelWarn:
		level = style.Bold.Warning.Render(level)
	case log.LevelError:
		level = style.Bold.Error.Render(level)
	}
	msg := e.Message
	// every match is highlighted, only the visible ones are looked for
	if v.matcher != nil && v.hits[v.shown[i]] {
		st := matchStyle
		if current {
			st = currentMatchStyle
		}
		msg = highlight(msg, v.matcher.spans(msg), st)
	}
	var rows []string
	if h := v.header(i); h != "" {
		rows = append(rows, style.Bold.Accent.Render(ansi.Truncate(h, v.width, "…")))
	}
	text := ansi.Hardwrap(stamp+" "+level+" "+msg, v.width, true)
	return append(rows, strings.Split(text, "\n")...)
}

func (v *viewer) View() string {
	var out []string
	if v.find.Searching() {
		out = append(out, v.find.View(), "")
	}
	switch {
	case !v.loaded && v.kind != kindSession:
		return strings.Join(out, "\n")
	case len(v.shown) == 0:
		what := i18n.T("tui.logs.no_entries", nil)
		switch {
		case len(v.entries) > 0:
			what = i18n.T("tui.logs.no_entries_level", map[string]string{"level": strings.ToLower(v.level.String())})
		case v.kind == kindSearch:
			what = i18n.T("tui.logs.nothing_matches", nil)
		}
		return strings.Join(append(out, style.Italic.Secondary.Render(what)), "\n")
	}
	height := v.height()
	i := v.entryAt(v.top)
	skip := v.top - v.starts[i]
	var rows []string
	for ; i < len(v.shown) && len(rows) < height+skip; i++ {
		rows = append(rows, v.render(i)...)
	}
	rows = rows[min(skip, len(rows)):]
	rows = rows[:min(height, len(rows))]
	return strings.Join(append(out, rows...), "\n")
}
