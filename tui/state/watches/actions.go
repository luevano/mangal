package watches

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/tui/base"
	tuijobs "github.com/luevano/mangal/v5/tui/jobs"
)

func (s *listState) updateKey(ctx context.Context, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	m := s.manager
	switch {
	case key.Matches(msg, s.keys.refresh):
		return s.reload(ctx, i18n.T("tui.watches.refreshing", nil)), true
	case key.Matches(msg, s.keys.runs):
		return func() tea.Msg { return newRunsState(m) }, true
	case key.Matches(msg, s.keys.nextProvider):
		s.provider = nextProvider(s.providers(), s.provider)
		return s.setItems(), true
	case key.Matches(msg, s.keys.group):
		s.byProvider = !s.byProvider
		return s.setItems(), true
	case key.Matches(msg, s.keys.missing):
		s.missing = !s.missing
		cmd := s.setItems()
		if s.missing && len(s.List.Items()) == 0 {
			cmd = tea.Batch(cmd, base.Notify(i18n.T("tui.watches.none_needs_relink", nil)))
		}
		return cmd, true
	case key.Matches(msg, s.keys.unlinked):
		s.unlinked = !s.unlinked
		cmd := s.setItems()
		if s.unlinked && len(s.List.Items()) == 0 {
			cmd = tea.Batch(cmd, base.Notify(i18n.T("tui.watches.all_in_library", nil)))
		}
		return cmd, true
	case key.Matches(msg, s.keys.running):
		return func() tea.Msg { return newLiveState(m, nil) }, true
	case key.Matches(msg, s.keys.checkDue):
		var due []int64
		var providers []string
		now := s.now()
		for _, i := range s.List.Items() {
			w := i.(*item).w
			if !w.Scheduled() || w.NextCheck.After(now) {
				continue
			}
			due = append(due, w.ID)
			providers = append(providers, w.Provider)
		}
		if len(due) == 0 {
			return base.Notify(i18n.T("tui.watches.none_due", nil)), true
		}
		return s.check(due, providers, watch.CheckOptions{}, i18n.N("tui.watches.n_due", len(due), nil)), true
	}
	i, ok := s.List.SelectedItem().(*item)
	if !ok {
		return nil, false
	}
	w := i.w
	switch {
	case key.Matches(msg, s.keys.details):
		backoff := s.backoff
		return func() tea.Msg { return newDetailsState(m, w, backoff) }, true
	case key.Matches(msg, s.keys.edit):
		return func() tea.Msg { return newEditState(m, w) }, true
	case key.Matches(msg, s.keys.relink):
		return func() tea.Msg { return newRelinkState(m, w) }, true
	case key.Matches(msg, s.keys.library):
		return libraryCmd(ctx, w), true
	case key.Matches(msg, s.keys.history):
		return func() tea.Msg { return newHistoryState(m, w.Provider) }, true
	case key.Matches(msg, s.keys.live):
		return func() tea.Msg { return newLiveState(m, &w) }, true
	case key.Matches(msg, s.keys.check):
		return s.check([]int64{w.ID}, []string{w.Provider}, watch.CheckOptions{}, w.Title), true
	case key.Matches(msg, s.keys.gaps):
		return s.check([]int64{w.ID}, []string{w.Provider}, watch.CheckOptions{Gaps: true, Kind: watch.KindGaps}, i18n.T("tui.watches.check_gaps", map[string]string{"title": w.Title})), true
	case key.Matches(msg, s.keys.checkProvider):
		s.started = s.now()
		// a new poll loop: the spinner's goes with the old one
		s.gen++
		s.spinning = false
		return tea.Batch(checkProviderCmd(ctx, m, w.Provider, s.Key()), s.tick(pollChecking), s.spin()), true
	case key.Matches(msg, s.keys.pause):
		if w.Hold != "" {
			return base.Notify(i18n.T("tui.watches.held_clears", map[string]string{"title": w.Title, "hold": markLabel(w.Hold), "key": s.keys.hold.Help().Key})), true
		}
		return pauseCmd(m, w), true
	case key.Matches(msg, s.keys.hold):
		AskHold(s.Confirm, s.View(), WatchHoldTarget(w), func(opts watch.HoldOptions) tea.Cmd {
			return holdCmd(m, opts, w.Title)
		})
		return nil, true
	case key.Matches(msg, s.keys.pauseProvider):
		return pauseProviderCmd(m, w), true
	case key.Matches(msg, s.keys.delete):
		message := i18n.T("tui.watches.ask_stop", map[string]string{"title": strconv.Quote(w.Title)})
		s.Confirm.AskDelete(i18n.T("plan.verb.stop_watching", nil), message, s.View(), func() tea.Msg {
			return actionMsg{label: i18n.T("tui.watches.removing", map[string]string{"title": w.Title}), do: func(ctx context.Context) (string, error) {
				undo := i18n.T("tui.watches.stopped", map[string]string{"title": w.Title, "key": base.KeyUndo.Help().Key})
				return undo, m.Remove(ctx, w.ID)
			}}
		})
		return nil, true
	}
	return nil, false
}

// pauseCmd pauses or resumes the watch.
func pauseCmd(m watch.Manager, w watch.Watch) tea.Cmd {
	args := map[string]string{"title": w.Title}
	label, done := i18n.T("tui.watches.pausing", args), i18n.T("tui.watches.paused", args)
	if !w.Enabled {
		label, done = i18n.T("tui.watches.resuming", args), i18n.T("tui.watches.resumed", args)
	}
	return func() tea.Msg {
		return actionMsg{label: label, do: func(ctx context.Context) (string, error) {
			_, err := m.SetEnabled(ctx, w.ID, !w.Enabled)
			return done, err
		}}
	}
}

// holdCmd marks the watch (or its library manga).
func holdCmd(m watch.Manager, opts watch.HoldOptions, title string) tea.Cmd {
	return func() tea.Msg {
		return actionMsg{label: HoldLabel(opts, title), do: func(ctx context.Context) (string, error) {
			return hold(ctx, m, opts, title)
		}}
	}
}

// pauseProviderCmd pauses every watch of w's provider, or resumes them when w is paused
// (e.g. while the site is broken).
func pauseProviderCmd(m watch.Manager, w watch.Watch) tea.Cmd {
	resume := !w.Enabled
	args := map[string]string{"provider": w.Provider}
	label := i18n.T("tui.watches.pausing_provider", args)
	if resume {
		label = i18n.T("tui.watches.resuming_provider", args)
	}
	return func() tea.Msg {
		return actionMsg{label: label, do: func(ctx context.Context) (string, error) {
			all, err := m.List(ctx)
			if err != nil {
				return "", err
			}
			n := 0
			for _, other := range all {
				if other.Provider != w.Provider || other.Enabled == resume || resume && other.Hold != "" {
					continue
				}
				if _, err := m.SetEnabled(ctx, other.ID, resume); err != nil {
					return "", err
				}
				n++
			}
			args["n"] = strconv.Itoa(n)
			if resume {
				return i18n.T("tui.watches.resumed_provider", args), nil
			}
			return i18n.T("tui.watches.paused_provider", args), nil
		}}
	}
}

// check queues a check of the watches (of the providers) as a background job (tui/jobs):
// it waits for the jobs and other mangals that have its providers, keeps running on other
// screens, its summary is a notification wherever the user is.
func (s *listState) check(ids []int64, providers []string, opts watch.CheckOptions, what string) tea.Cmd {
	s.started = s.now()
	// polls faster from now, the loop in place could be waiting its slow tick
	s.gen++
	s.spinning = false
	queueCheck(s.manager, ids, providers, opts, what, s.Key())
	return tea.Batch(s.tick(pollChecking), s.spin())
}

func queueCheck(m watch.Manager, ids []int64, providers []string, opts watch.CheckOptions, what, origin string) {
	if _, err := tuijobs.Check(m, ids, providers, opts, what, origin, summary); err != nil {
		log.Warn("tui: check %s: %s", what, err)
	}
}

// checkProviderCmd queues a check of every enabled watch of the provider.
func checkProviderCmd(ctx context.Context, m watch.Manager, provider, origin string) tea.Cmd {
	return base.Load(ctx, i18n.T("tui.watches.listing_provider", map[string]string{"provider": provider}), func(ctx context.Context) (tea.Msg, error) {
		all, err := m.List(ctx)
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", provider, err)
		}
		var ids []int64
		for _, w := range all {
			if w.Provider == provider && w.Scheduled() {
				ids = append(ids, w.ID)
			}
		}
		if len(ids) == 0 {
			return base.NotificationMsg{Message: i18n.T("tui.watches.provider_none_enabled", map[string]string{"provider": provider})}, nil
		}
		queueCheck(m, ids, []string{provider}, watch.CheckOptions{}, i18n.T("tui.watches.every_watch_of", map[string]string{"provider": provider}), origin)
		return nil, nil
	}, func(msg tea.Msg) tea.Msg { return msg })
}

// summary is a check's report in one line.
func summary(r watch.Report) string {
	args := map[string]string{"watches": i18n.N("tui.watches.n_watches", r.Watches, nil), "chapters": i18n.N("tui.watches.n_new_chapters", r.NewChapters, nil),
		"errors": i18n.N("tui.watches.n_errors", r.Errors, nil)}
	s := i18n.T("tui.watches.checked", args)
	if r.Errors > 0 {
		s = i18n.T("tui.watches.checked_errors", args)
	}
	if len(r.Busy) > 0 {
		s = i18n.T("tui.watches.busy_skipped", map[string]string{"summary": s, "providers": strings.Join(r.Busy, ", ")})
	}
	return s
}
