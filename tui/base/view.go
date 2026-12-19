package base

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/util"

	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/util/sanitize"
)

const newline = "\n"

// View implements tea.Model: the full TUI is on the alt screen with the mouse wheel
// (viewports scroll), a standalone screen inline without the mouse.
func (m *model) View() tea.View {
	var v tea.View
	if !m.standalone {
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
	}
	// clears the inline standalone view
	if m.quitting && m.standalone {
		return v
	}
	header := m.viewHeader()
	state := m.viewState()
	footer := m.viewFooter()

	// provider titles, groups and errors are everywhere in it: only the styles' sequences
	// reach the terminal
	v.SetContent(sanitize.Styled(lipgloss.JoinVertical(lipgloss.Left, header, state, footer)))
	return v
}

func (m *model) viewBreadcrumb() string {
	var bc strings.Builder
	bc.Grow(100)
	sep := m.styles.breadcrumb.sepStyle.Render(m.styles.breadcrumb.sep)
	for _, s := range m.history.states {
		bc.WriteString(m.styles.breadcrumb.state.Render(s.Title().Text))
		bc.WriteString(sep)
	}
	if n := len(m.forward); n > 0 {
		bc.WriteString(m.styles.breadcrumb.state.Render(i18n.T("tui.base.ahead", map[string]string{"n": strconv.Itoa(n), "key": m.keyMap.windows.Help().Key})))
	}
	return bc.String()
}

func (m *model) viewHeader() string {
	var header strings.Builder
	header.Grow(200)

	if m.showBreadcrumbs() {
		header.WriteString(m.viewBreadcrumb())
		header.WriteString("\n")
	}

	title := m.state.Title()
	if m.inViewport {
		title = Title{
			Text:       m.viewport.Title(),
			Background: m.viewport.Color(),
		}
	}
	titleStyle := m.styles.title

	if title.Background != nil {
		titleStyle = titleStyle.Background(title.Background)
	}
	if title.Foreground != nil {
		titleStyle = titleStyle.Foreground(title.Foreground)
	}
	header.WriteString(titleStyle.MaxWidth(m.size.Width / 2).Render(title.Text))

	status := m.state.Status()
	if m.inViewport {
		status = m.viewport.Status()
	}
	if status != "" {
		header.WriteString(m.styles.status.Render(status))
	}

	if m.notification != "" {
		// the rest of this line (the breadcrumb is above it), inside the header's padding
		h := header.String()
		width := m.size.Width - m.styles.header.GetHorizontalPadding() - lipgloss.Width(h[strings.LastIndexByte(h, '\n')+1:])
		header.WriteString(m.styles.notification.MaxWidth(width).Render(m.notificationHeader()))
	}

	if m.inViewport {
		return m.styles.header.PaddingBottom(0).Render(header.String())
	}

	header.WriteString(newline)
	if r := CurrentRemote; r != nil {
		header.WriteString(style.Normal.Secondary.Render(r.Header()) + "  ")
	} else if LocalHeader {
		header.WriteString(style.Normal.Secondary.Render(i18n.T("tui.base.local", nil)) + "  ")
	}
	label := m.loadingLabel()
	if label != "" {
		header.WriteString(m.spinner.View())
		header.WriteString(m.styles.loading.message.Render(label))
	}
	if activity := m.activityStatus(); activity != "" {
		if label != "" {
			header.WriteString("  ")
		}
		header.WriteString(m.styles.loading.message.Render(activity))
	}
	if restart := restartNotice(); restart != "" {
		if label != "" || m.activityStatus() != "" {
			header.WriteString("  ")
		}
		header.WriteString(style.Normal.Warning.Render(restart))
	}

	header.WriteString(newline)
	if subtitle := m.state.Subtitle(); subtitle != "" {
		header.WriteString(m.styles.subtitle.Render(subtitle))
	}

	return m.styles.header.Render(header.String())
}

func (m *model) viewState() string {
	if m.inViewport {
		return m.styles.state.Render(m.viewport.View())
	}
	if m.standalone {
		return m.styles.state.Render(m.state.View())
	}
	size := m.stateSize()
	view := lipgloss.Place(
		size.Width,
		size.Height,
		lipgloss.Left,
		lipgloss.Top,
		m.styles.state.Render(m.state.View()),
	)
	switch {
	case m.quitAsk != nil:
		return m.viewQuitAsk(view)
	case m.aheadAsk != nil:
		return m.viewAheadAsk(view)
	case m.switcher != nil:
		return m.viewSwitcher(view)
	}
	return view
}

func (m *model) viewFooter() string {
	switch {
	case m.quitAsk != nil:
		return m.styles.footer.Render(m.help.View(util.KeyMap{Short: []key.Binding{quitYes, quitNo}}))
	case m.aheadAsk != nil:
		return m.styles.footer.Render(m.help.View(util.KeyMap{Short: []key.Binding{aheadYes, aheadNo}}))
	case m.switcher != nil:
		return m.styles.footer.Render(m.help.View(m.switcherKeyMap()))
	}
	if m.inViewport {
		return m.styles.footer.Render(m.help.View(CombinedKeyMap(m.viewport.KeyMap, m.keyMap)))
	}
	keys := m.state.KeyMap()
	if r := CurrentRemote; r != nil {
		keys = gatedKeyMap{keys: keys, screen: keyOf(m.state), r: r}
	}
	return m.styles.footer.Render(m.help.View(CombinedKeyMap(keys, m.keyMap)))
}

// restartNotice says which settings changed since mangal started that it reads only then,
// until it restarts; "" for none.
func restartNotice() string {
	keys := config.RestartNeeded()
	if len(keys) == 0 {
		return ""
	}
	return i18n.T("tui.base.restart_needed", map[string]string{"keys": strings.Join(keys, ", ")})
}
