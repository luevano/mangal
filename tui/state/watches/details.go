package watches

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*detailsState)(nil)

// detailsState is a watch: its settings and the history of its checks.
type detailsState struct {
	list.Screen
	// manager is nil until connected, when opened from another screen
	manager watch.Manager
	connect connector
	w       watch.Watch
	status  watch.Status
	backoff int
	size    base.Size
	now     func() time.Time

	open, edit, pause, refresh, library, history, live, relink, hold key.Binding
	remove                                                           *runRemover
}

type detailsMsg struct {
	manager watch.Manager
	w       watch.Watch
	runs    []watch.CheckRun
	status  watch.Status
}

func newDetailsState(m watch.Manager, w watch.Watch, backoff int) *detailsState {
	s := &detailsState{
		manager: m,
		connect: Connect,
		w:       w,
		backoff: backoff,
		now:     time.Now,
		open:    util.Bind(i18n.T("tui.watches.key_details", nil), "enter"),
		edit:    base.KeyEdit,
		pause:   base.KeyPause,
		refresh: base.KeyRefresh,
		library: base.KeyLibraryManga,
		history: base.KeyProviderHistory,
		live:    base.KeyLiveLog,
		relink:  base.KeyRelink,
		hold:    base.KeyHold,
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.watches.checks", 1, nil), i18n.N("tui.watches.checks", 2, nil), []*runItem{}, func(i *runItem) _list.DefaultItem { return i }), s.keyMap)
	s.remove = newRunRemover(&s.Screen)
	return s
}

func (s *detailsState) keyMap() help.KeyMap {
	short := []key.Binding{s.open, s.live, s.edit, s.pause, s.library, s.history}
	return util.KeyMap{Short: short, Full: [][]key.Binding{append(short, s.relink, s.hold, s.refresh, s.remove.key)}}
}

func (s *detailsState) Key() string       { return fmt.Sprintf("watch/%d", s.w.ID) }
func (s *detailsState) Title() base.Title { return base.Title{Text: s.w.Title} }

func (s *detailsState) header() string {
	header := settings(s.w, s.backoff, s.now())
	if ps, ok := s.status.Provider(s.w.Provider); ok {
		line := i18n.T("tui.watches.provider_checked_since", map[string]string{"provider": s.w.Provider, "since": ago(ps.Since, s.now())})
		if ps.Watch == s.w.ID {
			args := map[string]string{"state": ps.State, "key": s.live.Help().Key}
			line = i18n.T("tui.watches.checking_now", args)
			if ps.State != "" && ps.State != "checking" {
				line = i18n.T("tui.watches.checking_now_state", args)
			}
		}
		header += "\n" + style.Normal.Accent.Render(line)
	}
	return header + "\n"
}

func (s *detailsState) Resize(size base.Size) tea.Cmd {
	s.size = size
	size.Height = max(1, size.Height-lipgloss.Height(s.header())-1)
	cmd := s.Screen.Resize(size)
	// the dialog is over the whole screen, the header too
	s.Confirm.Resize(s.size)
	return cmd
}

func (s *detailsState) Init(ctx context.Context) tea.Cmd {
	return s.reload(ctx, i18n.T("tui.watches.loading_checks", nil))
}

func (s *detailsState) reload(ctx context.Context, label string) tea.Cmd {
	m, connect, id := s.manager, s.connect, s.w.ID
	return base.Load(ctx, label, func(ctx context.Context) (detailsMsg, error) {
		var err error
		if m == nil {
			if m, err = connect(ctx); err != nil {
				return detailsMsg{}, err
			}
		}
		w, err := m.Get(ctx, id)
		if err != nil {
			return detailsMsg{}, err
		}
		runs, err := m.Runs(ctx, watch.RunFilter{Watch: id, Limit: maxRuns})
		if err != nil {
			return detailsMsg{}, err
		}
		st, err := m.Status(ctx)
		return detailsMsg{manager: m, w: w, runs: runs, status: st}, err
	}, func(msg detailsMsg) tea.Msg { return msg })
}

// historyItems are the watch's checks in the runs, latest first.
func historyItems(id int64, runs []watch.CheckRun) []_list.Item {
	var items []_list.Item
	for _, run := range runs {
		for _, r := range run.Results {
			if r.Watch == id {
				items = append(items, &runItem{r: r, kind: run.Kind, started: true})
			}
		}
	}
	return items
}

func (s *detailsState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.remove.update(ctx, msg, s.List, s.manager, s.View, func(bool) tea.Cmd { return s.reload(ctx, "") }); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case detailsMsg:
		s.manager, s.w, s.status = msg.manager, msg.w, msg.status
		return tea.Batch(s.List.SetItemsKeep(historyItems(s.w.ID, msg.runs)), s.Resize(s.size))
	case base.RestoredMsg:
		return s.reload(ctx, "")
	case actionMsg:
		return base.Load(ctx, msg.label, msg.do, func(notify string) tea.Msg { return changedMsg{notify: notify} })
	case changedMsg:
		return tea.Batch(s.reload(ctx, ""), base.Notify(msg.notify))
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		m, w := s.manager, s.w
		switch {
		case key.Matches(msg, s.refresh):
			return s.reload(ctx, i18n.T("tui.watches.refreshing", nil))
		case key.Matches(msg, s.library):
			return libraryCmd(ctx, w)
		case m == nil:
			// still connecting, the keys below need the manager
		case key.Matches(msg, s.history):
			return func() tea.Msg { return newHistoryState(m, w.Provider) }
		case key.Matches(msg, s.live):
			return func() tea.Msg { return newLiveState(m, &w) }
		case key.Matches(msg, s.edit):
			return func() tea.Msg { return newEditState(m, w) }
		case key.Matches(msg, s.relink):
			return func() tea.Msg { return newRelinkState(m, w) }
		case key.Matches(msg, s.pause):
			if w.Hold != "" {
				return base.Notify(i18n.T("tui.watches.held_clears", map[string]string{"title": w.Title, "hold": markLabel(w.Hold), "key": s.hold.Help().Key}))
			}
			return pauseCmd(m, w)
		case key.Matches(msg, s.hold):
			AskHold(s.Confirm, s.View(), WatchHoldTarget(w), func(opts watch.HoldOptions) tea.Cmd {
				return holdCmd(m, opts, w.Title)
			})
			return nil
		case key.Matches(msg, s.open):
			if i, ok := s.List.SelectedItem().(*runItem); ok {
				return showRun(i.r)
			}
			return nil
		}
	}
	return s.List.Update(msg)
}

func (s *detailsState) View() string {
	return s.Host.View(func() string { return strings.Join([]string{s.header(), s.List.View()}, "\n") })
}
