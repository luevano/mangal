package base

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/util"
)

// windows are the open windows: the history, the shown one, the ones ahead.
func (m *model) windows() []State {
	all := slices.Clone(m.history.states)
	all = append(all, m.state)
	return append(all, m.forward...)
}

// current is the index of the shown window in windows.
func (m *model) current() int { return m.history.Size() }

// dropForward closes the windows ahead, it's how many.
func (m *model) dropForward() int {
	n := len(m.forward)
	for _, s := range m.forward {
		destroy(s)
	}
	m.forward = nil
	return n
}

// jump shows the window at index i of windows, the ones over it stay as windows ahead.
// It gets a RestoredMsg of request.
func (m *model) jump(i int, request State) tea.Cmd {
	all := m.windows()
	if i != m.current() {
		m.history.states = slices.Clone(all[:i])
		m.state = all[i]
		m.forward = slices.Clone(all[i+1:])
		log.Debug("tui: jump to %q", m.state.Title().Text)
	}
	return m.restore(request)
}

// closeAbove closes every window over the one at index i of windows, it's shown if one of
// them was.
func (m *model) closeAbove(i int) tea.Cmd {
	all := m.windows()
	cur := m.current()
	for _, s := range all[i+1:] {
		destroy(s)
	}
	if i >= cur {
		m.forward = slices.Clone(all[cur+1 : i+1])
		return nil
	}
	m.history.states = slices.Clone(all[:i])
	m.state = all[i]
	m.forward = nil
	log.Debug("tui: closed the windows over %q", m.state.Title().Text)
	return m.restore(nil)
}

// jumpMsg shows the open window with the key.
type jumpMsg struct{ key string }

// JumpTo shows the open window with the key (in the history or ahead), the ones over it
// stay; a notification says so when it isn't open.
func JumpTo(key string) tea.Cmd {
	return func() tea.Msg { return jumpMsg{key: key} }
}

func (m *model) jumpToKey(key string) tea.Cmd {
	if m.inViewport {
		m.hideViewport()
	}
	for i, s := range m.windows() {
		if key != "" && keyOf(s) == key {
			return m.jump(i, nil)
		}
	}
	return Notify(i18n.T("tui.base.screen_gone", nil))
}

// switcher lists the windows to jump to one or close the ones over it.
type switcher struct {
	selected int
}

var switcherKeys = struct {
	up, down, jump, closeAbove, close key.Binding
}{
	up:         util.BindNamedKey("↑/k", i18n.T("tui.key.up", nil), "up", "k", "left", "h"),
	down:       util.BindNamedKey("↓/j", i18n.T("tui.key.down", nil), "down", "j", "right", "l"),
	jump:       util.Bind(i18n.T("tui.key.go", nil), "enter"),
	closeAbove: util.Bind(i18n.T("tui.key.close_the_ones_over_it", nil), "d"),
	close:      util.BindNamedKey("esc", i18n.T("tui.key.close", nil), "esc", "ctrl+w"),
}

func (m *model) openSwitcher() {
	m.switcher = &switcher{selected: m.current()}
}

func (m *model) updateSwitcher(msg tea.KeyPressMsg) tea.Cmd {
	k, sw := switcherKeys, m.switcher
	last := len(m.windows()) - 1
	switch {
	case key.Matches(msg, m.keyMap.quit):
		m.switcher = nil
		return m.quit()
	case key.Matches(msg, k.up):
		sw.selected = max(0, sw.selected-1)
	case key.Matches(msg, k.down):
		sw.selected = min(last, sw.selected+1)
	case key.Matches(msg, k.jump):
		m.switcher = nil
		return m.jump(sw.selected, nil)
	case key.Matches(msg, k.closeAbove):
		if sw.selected == last {
			return Notify(i18n.T("tui.base.nothing_over", nil))
		}
		n := last - sw.selected
		cmd := m.closeAbove(sw.selected)
		return tea.Batch(cmd, Notify(i18n.N("tui.base.closed", n, nil)))
	case key.Matches(msg, k.close):
		m.switcher = nil
	}
	return nil
}

func (m *model) switcherKeyMap() help.KeyMap {
	k := switcherKeys
	return util.KeyMap{Short: []key.Binding{k.up, k.down, k.jump, k.closeAbove, k.close}}
}

func (m *model) viewSwitcher(behind string) string {
	all := m.windows()
	cur, sel := m.current(), m.switcher.selected
	// the lines around the selected one that fit
	height := max(3, m.stateSize().Height-4)
	from := max(0, min(sel-height/2, len(all)-height))
	to := min(len(all), from+height)

	var b strings.Builder
	b.WriteString(style.Bold.Accent.Render(i18n.T("tui.base.windows", nil)))
	for i := from; i < to; i++ {
		line := strings.Repeat("  ", i) + all[i].Title().Text
		switch {
		case i == cur:
			line = i18n.T("tui.base.shown", map[string]string{"title": line})
		case i > cur:
			line = style.Normal.Secondary.Render(i18n.T("tui.base.ahead_window", map[string]string{"title": line}))
		}
		prefix := "  "
		if i == sel {
			prefix = style.Bold.Accent.Render("> ")
		}
		b.WriteString("\n")
		b.WriteString(prefix)
		b.WriteString(line)
	}
	return m.dialog(b.String(), color.Accent, behind)
}

var (
	aheadYes = key.NewBinding(key.WithKeys("y"), key.WithHelp("y", i18n.T("tui.key.close_them", nil)))
	aheadNo  = key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", i18n.T("tui.key.cancel", nil)))
)

func (m *model) answerAhead(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keyMap.quit):
		return m.quit()
	case key.Matches(msg, aheadYes):
		state := m.aheadAsk
		m.aheadAsk = nil
		return m.pushNew(state)
	case key.Matches(msg, aheadNo):
		destroy(m.aheadAsk)
		m.aheadAsk = nil
	}
	return nil
}

func (m *model) viewAheadAsk(behind string) string {
	n := len(m.forward)
	text := style.Bold.Accent.Render(i18n.N("tui.base.close_ahead_title", n, nil)) +
		"\n" + i18n.T("tui.base.opens_over", map[string]string{"title": m.aheadAsk.Title().Text, "over": m.state.Title().Text}) +
		"\n\n" + aheadYes.Help().Key + " " + i18n.T("tui.base.close_them_open", nil) + " · " + aheadNo.Help().Key + " " + i18n.T("tui.key.cancel", nil)
	return m.dialog(text, color.Warning, behind)
}
