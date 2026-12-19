// Package config is the TUI's config window: every config key, changed in place.
package config

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	mconfig "github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.ConfigWindow = (*state)(nil)

type mode int

const (
	browsing mode = iota
	// a text input for the selected key
	editing
	// the entries of a map key
	mapping
	// the settings' history
	historying
)

// detailsHeight is the lines under the list: the selected key's description, hint and
// input or error.
const detailsHeight = 7

type state struct {
	// list has the section headers and the keys of the expanded ones, or every key while
	// searching
	list *list.Model
	// expanded sections, searching is a search through every key (collapsed ones too)
	expanded  map[string]bool
	searching bool
	mode      mode
	// key being edited or mapped
	key   string
	input *huhform.Field
	// form has the input
	form *huhform.Form
	// err is the last change's error, shown inline
	err  string
	maps mapEditor
	size base.Size
	// confirmReset is the map key whose reset (removing every entry) waits for a second
	// press of the reset key
	confirmReset string
	// Host asks before an entry of a map is removed
	confirm.Host

	keys keyMap

	// reload marks the loaded providers stale
	reload func()
	// cfg is the services' Config (when nil): every key here, the server's on a remote; it
	// has the settings' history and its undo
	cfg     core.Config
	history historyView
	// listed are cfg's keys, as listed and changed
	listed map[string]core.ConfigEntry

	// remote is the server of a remote TUI: its keys are shown and set there, this
	// mangal's (config.Side client and both) are mine's, own; filter is the window's,
	// again once they're loaded
	remote *base.Remote
	mine   core.Config
	own    map[string]core.ConfigEntry
	filter string
	// onServer is whether the shown row of a both key (listed twice) is the server's
	onServer bool
}

// listMsg are the keys of cfg and mine (on a remote), or why not.
type listMsg struct {
	entries, own []core.ConfigEntry
	err, ownErr  error
}

// serverMsg is a key of the server as a change left it, or why it wasn't changed.
type serverMsg struct {
	key string
	e   core.ConfigEntry
	err error
}

// historyView is the settings' history: every key's, or one's.
type historyView struct {
	key     string
	changes []core.ConfigChange
	cursor  int
}

// mapEditor edits the entries of a map key.
type mapEditor struct {
	ids    []string
	cursor int
	// inputting the url of id, or the id of a new entry when adding
	inputting, adding bool
	id                string
}

// New is the config window, filtered to filter if not empty.
func New(filter string) base.State {
	l := list.New(2, 0, i18n.N("tui.config.keys", 1, nil), i18n.N("tui.config.keys", 2, nil), []item{}, func(i item) _list.DefaultItem { return i })
	input := huhform.Text("", "", "", nil)
	s := &state{
		list:     l,
		expanded: map[string]bool{},
		input:    input,
		form:     huhform.New(input),
		keys:     newKeyMap(),
		Host:     confirm.NewHost(40, color.Warning),
		reload:   base.ReloadProviders,
		listed:   map[string]core.ConfigEntry{},
		remote:   base.CurrentRemote,
		filter:   filter,
	}
	if s.remote != nil {
		s.mine, s.own = core.OwnConfig(), map[string]core.ConfigEntry{}
	}
	s.showRows()
	s.Filter(filter)
	return s
}

// rows are the section headers with the keys of the expanded ones, or every key while
// searching.
func (s *state) rows() []_list.Item {
	var rows []_list.Item
	for _, section := range sectionsOf(s.items()) {
		if !s.searching {
			section.expanded = s.expanded[section.name]
			rows = append(rows, section)
			if !section.expanded {
				continue
			}
		}
		for _, i := range section.items {
			if base := i.baseSection(); !s.searching && i.key != base {
				i.prefix = base + "."
			}
			rows = append(rows, i)
		}
	}
	return rows
}

// thisMangal is the group of this machine's keys on a server.
var thisMangal = i18n.T("tui.config.this_mangal", nil)

// items are the keys by section: on a remote this mangal's (client and both) first, then the
// server's (both and server).
func (s *state) items() []item {
	var items []item
	if s.remote == nil {
		for _, e := range s.listed {
			items = append(items, item{key: e.Key, e: e})
		}
		return sortItems(items)
	}
	for _, e := range s.own {
		items = append(items, item{key: e.Key, e: e, group: thisMangal})
	}
	for _, e := range s.listed {
		if mconfig.Side(e.Key) != mconfig.SideClient {
			items = append(items, item{key: e.Key, e: e, group: s.remote.Name(), server: true})
		}
	}
	return sortItems(items)
}

// itemOf is the key's item, the server's on a remote.
func (s *state) itemOf(key string) item {
	if s.remote == nil {
		return item{key: key, e: s.listed[key]}
	}
	e, ok := s.listed[key]
	switch side := mconfig.Side(key); {
	case !ok || side == mconfig.SideClient:
		return item{key: key, e: s.own[key]}
	case side == mconfig.SideBoth:
		// listed twice: the selected row says which, an open editor keeps it
		if i, ok := s.list.SelectedItem().(item); ok && i.key == key && s.mode == browsing {
			s.onServer = i.server
		}
		if !s.onServer {
			return item{key: key, e: s.own[key]}
		}
	}
	return item{key: key, e: e, server: true}
}

// load reads the keys: cfg's, and mine's on a remote.
func (s *state) load(ctx context.Context) tea.Cmd {
	cfg, err := s.config()
	if err != nil {
		s.err = err.Error()
		return nil
	}
	mine := s.mine
	label := i18n.T("tui.config.reading", nil)
	if s.remote != nil {
		label = i18n.T("tui.config.reading_server", nil)
	}
	return base.Load(ctx, label, func(ctx context.Context) (listMsg, error) {
		var m listMsg
		if mine != nil {
			m.own, m.ownErr = mine.List(ctx)
		}
		m.entries, m.err = cfg.List(ctx)
		return m, nil
	}, func(m listMsg) tea.Msg { return m })
}

// serverRefusal is why the server's key can't be changed from here, "" when it can (or
// the server says: serve.hide_unavailable false).
func (s *state) serverRefusal(i item) string {
	switch {
	case i.secret():
		return i18n.T("tui.config.refuse_secret", nil)
	case i.e.Stored == mconfig.StoredUser:
		if us, _ := mconfig.UserSettingOf(i.e.Key); !s.remote.Has(us.Perm) {
			return i18n.T("tui.config.refuse_user", map[string]string{"permission": us.Perm, "server": s.remote.Name()})
		}
	case !s.remote.CanConfig():
		return i18n.T("tui.config.refuse_admin", map[string]string{"server": s.remote.Name()})
	}
	return ""
}

// setServer sets the server's key, its serverMsg says how it went.
func (s *state) setServer(ctx context.Context, key string, value any) tea.Cmd {
	cfg, err := s.config()
	if err != nil {
		s.err = err.Error()
		return nil
	}
	remote := s.remote
	return base.Load(ctx, i18n.T("tui.config.saving_server", map[string]string{"key": key}), func(ctx context.Context) (serverMsg, error) {
		e, err := cfg.Set(ctx, key, value)
		if err == nil {
			remote.RefreshConfig(ctx)
		}
		return serverMsg{key: key, e: e, err: err}, nil
	}, func(m serverMsg) tea.Msg { return m })
}

// serverAnswer applies the server's answer to a change.
func (s *state) serverAnswer(msg serverMsg) tea.Cmd {
	if msg.err != nil {
		s.err = errorText(msg.key, msg.err)
		return nil
	}
	s.err = ""
	s.listed[msg.key] = msg.e
	if s.mode == mapping && s.key == msg.key {
		s.syncIDs()
	}
	cmd := s.refresh()
	if msg.e.Applies == "restart" {
		return tea.Batch(cmd, base.NotifyWarning(i18n.T("tui.config.saved_server_restart", map[string]string{"key": msg.key})))
	}
	return tea.Batch(cmd, base.Notify(i18n.T("tui.config.saved_server", map[string]string{"key": msg.key})))
}

// rowID is what a row is (a key, or a section header), to keep it selected.
func rowID(row _list.Item) string {
	switch r := row.(type) {
	case item:
		if r.group != "" {
			return r.group + "/" + r.key
		}
		return r.key
	case sectionItem:
		return "section:" + r.name
	}
	return ""
}

// showRows lists the rows again, the selected one kept (or its section's header).
func (s *state) showRows() tea.Cmd {
	row := s.list.SelectedItem()
	selected := rowID(row)
	cmd := s.list.SetItems(s.rows())
	// SetItems enables it again
	s.list.KeyMap.Reverse.SetEnabled(false)
	section := strings.TrimPrefix(selected, "section:")
	if i, ok := row.(item); ok {
		section = i.section()
	}
	for n, row := range s.list.Items() {
		if id := rowID(row); id == selected || (id == "section:"+section && !s.expanded[section]) {
			s.list.Select(n)
			break
		}
	}
	return cmd
}

// refresh shows the rows as their entries are now: the filter and the selected row stay.
func (s *state) refresh() tea.Cmd {
	cmd := s.list.SetItemsKeep(s.rows())
	s.list.KeyMap.Reverse.SetEnabled(false)
	return cmd
}

// search lists every key for a search through all of them.
func (s *state) search() tea.Cmd {
	if s.searching {
		return nil
	}
	s.searching = true
	return s.showRows()
}

// toggleAll expands every section, or collapses them all when they all are.
func (s *state) toggleAll() tea.Cmd {
	sections := sectionsOf(s.items())
	all := true
	for _, section := range sections {
		all = all && s.expanded[section.name]
	}
	for _, section := range sections {
		s.expanded[section.name] = !all
	}
	return s.showRows()
}

// Filter implements base.ConfigWindow: a search through every key.
func (s *state) Filter(filter string) tea.Cmd {
	s.mode = browsing
	s.err = ""
	if filter == "" {
		s.list.ResetFilter()
		return nil
	}
	s.search()
	s.list.SetFilterText(filter)
	// the key itself first, the fuzzy matches after it
	for n, i := range s.list.VisibleItems() {
		if i.(item).key == filter {
			s.list.Select(n)
		}
	}
	return nil
}

func (s *state) Key() string       { return "config" }
func (s *state) Title() base.Title { return base.Title{Text: i18n.T("config.title", nil)} }

func (s *state) Subtitle() string {
	if s.searching {
		return i18n.T("tui.config.every_section", map[string]string{"subtitle": s.list.Subtitle()})
	}
	if s.remote != nil {
		return i18n.N("tui.config.subtitle_server", len(s.items()), map[string]string{"server": s.remote.Name()})
	}
	return i18n.N("tui.config.subtitle", len(s.listed), map[string]string{"file": mconfig.Path})
}

func (s *state) Status() string { return s.list.Status() }

func (s *state) Backable() bool {
	return s.Host.Backable(s.mode == browsing && s.list.Unfiltered())
}

func (s *state) Inputting() bool {
	return s.Host.Inputting(s.list.Filtering() || s.mode == editing || (s.mode == mapping && s.maps.inputting))
}

func (s *state) KeyMap() help.KeyMap { return s.Host.KeyMap(s.keyMap()) }

func (s *state) keyMap() help.KeyMap {
	switch s.mode {
	case editing:
		return util.KeyMap{Short: []key.Binding{s.keys.save, s.keys.cancel}}
	case mapping:
		if s.maps.inputting {
			return util.KeyMap{Short: []key.Binding{s.keys.save, s.keys.cancel}}
		}
		return util.KeyMap{Short: []key.Binding{s.keys.add, s.keys.editEntry, s.keys.remove, s.keys.up, s.keys.down, s.keys.close}}
	case historying:
		return util.KeyMap{Short: []key.Binding{s.keys.undo, s.keys.up, s.keys.down, s.keys.close}}
	}
	return base.CombinedKeyMap(util.KeyMap{Short: []key.Binding{s.keys.change, s.keys.reset, s.keys.expandAll, s.keys.history}}, s.list.KeyMap)
}

func (s *state) Resize(size base.Size) tea.Cmd {
	s.size = size
	s.input.SetWidth(max(10, size.Width-4))
	return s.Host.Resize(size, func(size base.Size) tea.Cmd {
		return s.list.Resize(base.Size{Width: size.Width, Height: max(2, size.Height-detailsHeight)})
	})
}

func (s *state) Init(ctx context.Context) tea.Cmd { return s.load(ctx) }

func (s *state) selected() (string, bool) {
	i, ok := s.list.SelectedItem().(item)
	return i.key, ok
}

// removeEntryMsg is the removal of a map entry, confirmed.
type removeEntryMsg struct{ key, id string }

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case removeEntryMsg:
		return s.removeEntry(ctx, msg)
	case listMsg:
		for _, e := range msg.own {
			if mconfig.Side(e.Key) != mconfig.SideServer {
				s.own[e.Key] = e
			}
		}
		switch {
		case msg.ownErr != nil:
			s.err = i18n.T("tui.config.own_error", map[string]string{"error": msg.ownErr.Error()})
		case msg.err != nil && s.remote != nil:
			s.err = i18n.T("tui.config.server_error", map[string]string{"error": msg.err.Error()})
		case msg.err != nil:
			s.err = i18n.T("tui.config.error", map[string]string{"error": msg.err.Error()})
		}
		for _, e := range msg.entries {
			s.listed[e.Key] = e
		}
		cmd := s.refresh()
		if k, _ := s.selected(); s.filter != "" && k != s.filter && s.mode == browsing {
			cmd = tea.Batch(cmd, s.Filter(s.filter))
		}
		s.filter = ""
		return cmd
	case serverMsg:
		return s.serverAnswer(msg)
	case historyMsg:
		s.showHistory(msg)
		return nil
	case undoneMsg:
		return s.undone(ctx, msg)
	case base.DBChangedMsg:
		if msg.Has(storage.RevSettings) {
			return s.load(ctx)
		}
	}
	switch s.mode {
	case editing:
		return s.updateEditing(ctx, msg)
	case mapping:
		return s.updateMapping(ctx, msg)
	case historying:
		return s.updateHistory(ctx, msg)
	}
	if msg, ok := msg.(tea.KeyPressMsg); ok && !s.list.Filtering() {
		if key.Matches(msg, s.keys.history) {
			k, _ := s.selected()
			return s.openHistory(ctx, k)
		}
		if section, ok := s.list.SelectedItem().(sectionItem); ok && key.Matches(msg, s.keys.change) {
			s.expanded[section.name] = !s.expanded[section.name]
			return s.showRows()
		}
		switch {
		case key.Matches(msg, s.keys.expandAll) && !s.searching:
			return s.toggleAll()
		case key.Matches(msg, s.list.KeyMap.List.Filter) && s.list.Unfiltered():
			// the search goes through every key, the collapsed sections' too
			return tea.Batch(s.search(), s.list.Update(msg))
		}
		k, ok := s.selected()
		confirmed := s.confirmReset == k
		s.confirmReset = ""
		switch {
		case !ok:
		case key.Matches(msg, s.keys.change):
			return s.change(ctx, k)
		case key.Matches(msg, s.keys.reset):
			i := s.itemOf(k)
			if (i.kind() == mconfig.KindMap || i.kind() == mconfig.KindList) && !confirmed {
				s.confirmReset = k
				return base.Notify(i18n.T("tui.config.reset_again", map[string]string{"key": s.keys.reset.Help().Key}))
			}
			cmd, _ := s.set(ctx, k, i.def())
			return cmd
		}
	}
	cmd := s.list.Update(msg)
	if s.searching && s.list.Unfiltered() && !s.list.Filtering() {
		// the search ended (esc): back to the sections as they were
		s.searching = false
		return tea.Batch(cmd, s.showRows())
	}
	return cmd
}

// change toggles a bool, cycles an enum, or opens the editor of the key.
func (s *state) change(ctx context.Context, key string) tea.Cmd {
	s.err = ""
	i := s.itemOf(key)
	if i.server {
		if s.err = s.serverRefusal(i); s.err != "" {
			return nil
		}
	}
	raw := s.editValue(i)
	switch i.kind() {
	case mconfig.KindBool:
		b, _ := raw.(bool)
		cmd, _ := s.set(ctx, key, !b)
		return cmd
	case mconfig.KindList:
		s.err = i18n.T("tui.config.list_of_tables", map[string]string{"key": key})
		return nil
	case mconfig.KindMap:
		m, _ := raw.(map[string]any)
		s.mode = mapping
		s.key = key
		s.maps = mapEditor{ids: slices.Sorted(maps.Keys(m))}
		return nil
	}
	if values := i.values(); values != nil {
		current := fmt.Sprint(raw)
		next := values[0]
		for n, v := range values {
			if strings.EqualFold(v, current) {
				next = values[(n+1)%len(values)]
			}
		}
		cmd, _ := s.set(ctx, key, next)
		return cmd
	}
	s.mode = editing
	s.key = key
	return s.openInput(fmt.Sprint(raw), "", i.secret())
}

func (s *state) openInput(value, placeholder string, secret bool) tea.Cmd {
	s.input.SetValue(value)
	s.input.SetPlaceholder(placeholder)
	s.input.SetSecret(secret)
	return s.form.Focus(0)
}

// editValue is the value a change starts from: the entry's, but for this machine's the
// stored value under an override (the change goes there) and a secret's own (masked in
// the entry; the editor masks it), what its config doesn't hand out.
func (s *state) editValue(i item) any {
	raw, _ := i.raw()
	if i.server || (i.e.Env == "" && !i.secret()) {
		return raw
	}
	get := mconfig.Get
	if i.e.Env != "" {
		get = mconfig.FileValue
	}
	if v, err := get(i.key); err == nil {
		return v
	}
	return i.def()
}

// set validates the value and writes it where the key is stored, through the key's
// config. ok is false for an invalid value, nothing changes then. A server's key is sent
// to the server: its serverMsg says how it went.
func (s *state) set(ctx context.Context, key string, value any) (cmd tea.Cmd, ok bool) {
	if i := s.itemOf(key); i.server {
		if s.err = s.serverRefusal(i); s.err != "" {
			return nil, false
		}
		return s.setServer(ctx, key, value), true
	}
	cfg, err := s.ownConfig()
	if err != nil {
		s.err = err.Error()
		return nil, false
	}
	// this machine's at once, as it was before the services: a file or database write
	e, err := cfg.Set(ctx, key, value)
	if err != nil {
		s.err = errorText(key, err)
		return nil, false
	}
	s.err = ""
	s.keepOwn(e)
	notice, warn := i18n.T("config.saved", map[string]string{"key": key}), false
	if mode, readable := mconfig.ReadableByOthers(); readable && e.Secret && e.Stored == string(mconfig.StoredFile) {
		notice = i18n.T("tui.config.saved_readable", map[string]string{"key": key, "mode": fmt.Sprintf("%o", mode)})
		warn = true
	}
	var detect tea.Cmd
	switch effectOf(key) {
	case applyReload:
		s.reload()
	case applyIcons:
		icon.SetType(mconfig.Icons.Get())
	case applyTheme:
		color.SetTheme(mconfig.Theme.Get())
		// back to auto: the terminal's background again
		detect = tea.RequestBackgroundColor
	}
	if e.Applies == "restart" {
		notice, warn = i18n.T("tui.config.saved_restart", map[string]string{"key": key}), true
	}
	rows := s.refresh()
	if warn {
		return tea.Batch(base.NotifyWarning(notice), detect, rows), true
	}
	return tea.Batch(base.Notify(notice), detect, rows), true
}

// ownConfig is this machine's Config: mine on a remote, cfg here.
func (s *state) ownConfig() (core.Config, error) {
	if s.mine != nil {
		return s.mine, nil
	}
	return s.config()
}

// keepOwn keeps this machine's entry as a change left it.
func (s *state) keepOwn(e core.ConfigEntry) {
	if s.own != nil {
		s.own[e.Key] = e
		return
	}
	s.listed[e.Key] = e
}

func (s *state) config() (core.Config, error) {
	if s.cfg != nil {
		return s.cfg, nil
	}
	svc, err := base.Services()
	return svc.Config, err
}

// historyMsg is the changes of a key (openHistory), err why they can't be shown.
type historyMsg struct {
	key     string
	changes []core.ConfigChange
	err     error
}

// undoneMsg is a change undone (or why not).
type undoneMsg struct {
	entry core.ConfigEntry
	id    int64
	err   error
}

// openHistory lists the changes of key, every key's when "".
func (s *state) openHistory(ctx context.Context, key string) tea.Cmd {
	cfg, err := s.config()
	if err != nil {
		s.err = err.Error()
		return nil
	}
	return base.Load(ctx, "", func(ctx context.Context) (historyMsg, error) {
		changes, err := cfg.History(ctx, key, 200)
		return historyMsg{key: key, changes: changes, err: err}, nil
	}, func(msg historyMsg) tea.Msg { return msg })
}

func (s *state) showHistory(msg historyMsg) {
	if msg.err != nil {
		s.err = msg.err.Error()
		return
	}
	s.err = ""
	s.mode = historying
	s.history = historyView{key: msg.key, changes: msg.changes, cursor: min(s.history.cursor, max(0, len(msg.changes)-1))}
}

func (s *state) undoCmd(ctx context.Context, id int64) tea.Cmd {
	cfg, err := s.config()
	if err != nil {
		s.err = err.Error()
		return nil
	}
	return base.Load(ctx, "", func(ctx context.Context) (undoneMsg, error) {
		e, err := cfg.Undo(ctx, id)
		return undoneMsg{entry: e, id: id, err: err}, nil
	}, func(msg undoneMsg) tea.Msg { return msg })
}

func (s *state) undone(ctx context.Context, msg undoneMsg) tea.Cmd {
	if msg.err != nil {
		s.err = msg.err.Error()
		return nil
	}
	e := msg.entry
	if _, ok := s.listed[e.Key]; ok {
		s.listed[e.Key] = e
	}
	if s.remote == nil && effectOf(e.Key) == applyReload {
		s.reload()
	}
	s.history.cursor = 0
	return tea.Batch(s.openHistory(ctx, s.history.key), s.refresh(), base.Notify(i18n.T("tui.config.undone", map[string]string{"key": e.Key, "value": fmt.Sprint(e.Value), "change": strconv.FormatInt(msg.id, 10)})))
}

func (s *state) updateHistory(ctx context.Context, msg tea.Msg) tea.Cmd {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	h := &s.history
	switch {
	case key.Matches(keyMsg, s.keys.close):
		s.mode = browsing
		s.err = ""
	case key.Matches(keyMsg, s.keys.up):
		if len(h.changes) > 0 {
			h.cursor = (h.cursor - 1 + len(h.changes)) % len(h.changes)
		}
	case key.Matches(keyMsg, s.keys.down):
		if len(h.changes) > 0 {
			h.cursor = (h.cursor + 1) % len(h.changes)
		}
	case key.Matches(keyMsg, s.keys.undo):
		if len(h.changes) == 0 {
			return nil
		}
		return s.undoCmd(ctx, h.changes[h.cursor].ID)
	}
	return nil
}

func (s *state) viewHistory() string {
	h := s.history
	title := i18n.T("tui.config.history", nil)
	if h.key != "" {
		title = i18n.T("tui.config.history_of", map[string]string{"key": h.key})
	}
	lines := []string{style.Bold.Accent.Render(title), ""}
	if len(h.changes) == 0 {
		lines = append(lines, style.Normal.Secondary.Render(i18n.T("tui.config.no_changes", nil)))
	}
	value := func(v *string) string {
		if v == nil {
			return i18n.T("config.default", nil)
		}
		return ansi.Truncate(*v, maxValueWidth, "…")
	}
	height := max(3, s.size.Height-4)
	first := max(0, min(h.cursor-height/2, len(h.changes)-height))
	for n := first; n < min(len(h.changes), first+height); n++ {
		c := h.changes[n]
		cursor := "  "
		line := fmt.Sprintf("%s  %s: %s → %s  (%s)", display.Time(c.At).Format("2006-01-02 15:04"), c.Key, value(c.Old), value(c.New), c.Who)
		if n == h.cursor {
			cursor = style.Bold.Accent.Render(icon.Item.Raw()) + " "
			line = style.Bold.Base.Render(line)
		}
		lines = append(lines, cursor+line)
	}
	if s.err != "" {
		lines = append(lines, "", style.Normal.Error.Width(max(20, s.size.Width)).Render(s.err))
	}
	return strings.Join(lines, "\n")
}

// errorText is the error without the key, shown next to it.
func errorText(key string, err error) string {
	return strings.TrimPrefix(err.Error(), fmt.Sprintf("config key %q: ", key))
}

func (s *state) updateEditing(ctx context.Context, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(msg, s.keys.save):
			cmd, ok := s.set(ctx, s.key, s.input.Raw())
			if ok {
				s.closeInput()
			}
			return cmd
		case key.Matches(msg, s.keys.cancel):
			s.closeInput()
			s.err = ""
			return nil
		}
	}
	_, cmd := s.form.Update(msg)
	return cmd
}

func (s *state) closeInput() {
	s.input.SetValue("")
	if s.mode == editing {
		s.mode = browsing
	}
	s.maps.inputting = false
}

func (s *state) updateMapping(ctx context.Context, msg tea.Msg) tea.Cmd {
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if s.maps.inputting {
		if ok && key.Matches(keyMsg, s.keys.save) {
			return s.saveEntry(ctx)
		}
		if ok && key.Matches(keyMsg, s.keys.cancel) {
			s.closeInput()
			s.err = ""
			return nil
		}
		_, cmd := s.form.Update(msg)
		return cmd
	}
	if !ok {
		return nil
	}
	m := &s.maps
	switch {
	case key.Matches(keyMsg, s.keys.close):
		s.mode = browsing
		s.err = ""
	case key.Matches(keyMsg, s.keys.up):
		if len(m.ids) > 0 {
			m.cursor = (m.cursor - 1 + len(m.ids)) % len(m.ids)
		}
	case key.Matches(keyMsg, s.keys.down):
		if len(m.ids) > 0 {
			m.cursor = (m.cursor + 1) % len(m.ids)
		}
	case key.Matches(keyMsg, s.keys.add):
		m.inputting, m.adding, m.id = true, true, ""
		s.err = ""
		return s.openInput("", i18n.T("tui.config.provider_id", nil), false)
	case key.Matches(keyMsg, s.keys.editEntry):
		if len(m.ids) == 0 {
			return nil
		}
		m.inputting, m.adding, m.id = true, false, m.ids[m.cursor]
		s.err = ""
		return s.openInput(s.entries()[m.id].(string), i18n.T("tui.config.url", nil), false)
	case key.Matches(keyMsg, s.keys.remove):
		if len(m.ids) == 0 {
			return nil
		}
		k, id := s.key, m.ids[m.cursor]
		s.Confirm.AskDelete(i18n.T("plan.verb.remove", nil), i18n.T("tui.config.ask_remove", map[string]string{"entry": id, "key": k}), s.View(), func() tea.Msg { return removeEntryMsg{key: k, id: id} })
	}
	return nil
}

func (s *state) removeEntry(ctx context.Context, msg removeEntryMsg) tea.Cmd {
	if s.mode != mapping || s.key != msg.key {
		return nil
	}
	entries := s.entries()
	delete(entries, msg.id)
	cmd, ok := s.set(ctx, s.key, entries)
	if ok {
		s.syncIDs()
	}
	return cmd
}

// saveEntry takes the id of a new entry, or sets the url of the entry.
func (s *state) saveEntry(ctx context.Context) tea.Cmd {
	m := &s.maps
	value := s.input.Value()
	if m.adding && m.id == "" {
		if value == "" {
			s.err = i18n.T("tui.config.empty_id", nil)
			return nil
		}
		m.id = value
		url := ""
		if v, ok := s.entries()[value].(string); ok {
			url = v
		}
		return s.openInput(url, i18n.T("tui.config.url", nil), false)
	}
	entries := s.entries()
	entries[m.id] = value
	cmd, ok := s.set(ctx, s.key, entries)
	if ok {
		id := m.id
		s.closeInput()
		s.syncIDs()
		m.cursor = max(0, slices.Index(m.ids, id))
	}
	return cmd
}

// entries is a copy of the map key's entries.
func (s *state) entries() map[string]any {
	raw, _ := s.itemOf(s.key).raw()
	m, _ := raw.(map[string]any)
	return maps.Clone(m)
}

func (s *state) syncIDs() {
	s.maps.ids = slices.Sorted(maps.Keys(s.entries()))
	s.maps.cursor = min(s.maps.cursor, max(0, len(s.maps.ids)-1))
}

func (s *state) View() string {
	return s.Host.View(func() string {
		switch s.mode {
		case mapping:
			return s.viewMap()
		case historying:
			return s.viewHistory()
		}
		return lipgloss.JoinVertical(lipgloss.Left, s.list.View(), s.viewDetails())
	})
}

func (s *state) viewDetails() string {
	key, ok := s.selected()
	if s.mode == editing {
		key, ok = s.key, true
	}
	if !ok {
		return ""
	}
	width := max(20, s.size.Width)
	lines := []string{style.Bold.Accent.Render(key)}
	i := s.itemOf(key)
	desc := lipgloss.NewStyle().Width(width).Render(i.description())
	lines = append(lines, strings.Split(desc, "\n")...)
	if len(lines) > 4 {
		lines = append(lines[:3], lines[3]+"…")
	}

	var extra []string
	if !i.secret() && i.kind() != mconfig.KindMap && i.kind() != mconfig.KindList {
		if def := i.def(); def != nil {
			extra = append(extra, i18n.T("tui.config.default_value", map[string]string{"value": fmt.Sprint(def)}))
		}
	}
	if i.server {
		extra = append(extra, serverDetails(i.e)...)
	} else {
		if hint := effectOf(key).hint(); hint != "" {
			extra = append(extra, hint)
		}
		extra = append(extra, storedLabel(i.e))
		switch src := i.e.Source; src.Kind {
		case "env", "flag":
			extra = append(extra, style.Normal.Warning.Render(i18n.T("tui.config.overrides", map[string]string{"name": src.Name})))
		}
		if i.e.Restart {
			extra = append(extra, style.Normal.Warning.Render(i18n.T("tui.config.changed_since_start", nil)))
		}
	}
	if len(extra) > 0 {
		lines = append(lines, style.Normal.Secondary.Width(width).Render(strings.Join(extra, " · ")))
	}
	if s.mode == editing {
		lines = append(lines, s.form.View())
	}
	if s.err != "" {
		lines = append(lines, style.Normal.Error.Width(width).Render(s.err))
	}
	return lipgloss.NewStyle().Height(detailsHeight).MaxHeight(detailsHeight).Render(strings.Join(lines, "\n"))
}

func (s *state) viewMap() string {
	m := s.maps
	lines := []string{style.Bold.Accent.Render(s.key), ""}
	entries := s.entries()
	if len(m.ids) == 0 {
		lines = append(lines, style.Normal.Secondary.Render(i18n.T("tui.config.no_entries", map[string]string{"key": s.keys.add.Help().Key})))
	}
	for n, id := range m.ids {
		cursor := "  "
		line := fmt.Sprintf("%s = %v", id, entries[id])
		if n == m.cursor {
			cursor = style.Bold.Accent.Render(icon.Item.Raw()) + " "
			line = style.Bold.Base.Render(line)
		}
		lines = append(lines, cursor+line)
	}
	if m.inputting {
		label := i18n.T("tui.config.url_of", map[string]string{"entry": m.id})
		if m.adding && m.id == "" {
			label = i18n.T("tui.config.new_entry", nil)
		}
		lines = append(lines, "", style.Normal.Secondary.Render(label), s.form.View())
	}
	if s.err != "" {
		lines = append(lines, "", lipgloss.NewStyle().Foreground(color.Error).Width(max(20, s.size.Width)).Render(s.err))
	}
	return strings.Join(lines, "\n")
}

// serverDetails are when a change of the server's key applies, where it's stored, what
// overrides it.
func serverDetails(e core.ConfigEntry) []string {
	var out []string
	switch e.Applies {
	case "restart":
		out = append(out, i18n.T("tui.config.server_applies_restart", nil))
	case "reload":
		out = append(out, i18n.T("tui.config.server_applies_reload", nil))
	}
	switch e.Stored {
	case string(mconfig.StoredDB):
		out = append(out, i18n.T("tui.config.server_stored_db", nil))
	case mconfig.StoredUser:
		out = append(out, i18n.T("config.stored.user_tip", nil))
	default:
		out = append(out, i18n.T("tui.config.server_stored_file", nil))
	}
	if e.Source.Kind == "env" || e.Source.Kind == "flag" {
		out = append(out, style.Normal.Warning.Render(i18n.T("tui.config.server_overrides", map[string]string{"name": e.Source.Name})))
	}
	if e.Restart {
		out = append(out, style.Normal.Warning.Render(i18n.T("tui.config.server_changed_since_start", nil)))
	}
	return out
}

// storedLabel says where this machine's key is stored.
func storedLabel(e core.ConfigEntry) string {
	switch e.Stored {
	case string(mconfig.StoredDB):
		return i18n.T("tui.config.stored_db", nil)
	case mconfig.StoredUser:
		return i18n.T("config.stored.user_tip", nil)
	}
	return i18n.T("tui.config.stored_file", nil)
}
