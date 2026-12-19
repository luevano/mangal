// Package jobkinds is the Jobs screen: the maintenance jobs by kind (watch checks, source
// checks, source addresses, the library scan, the network health checks), their state,
// runs and settings ("mangal jobs"). The jobs run in the TUI's jobs (the Downloads screen
// lists them); mangal serve runs the schedules.
package jobkinds

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	tuijobs "github.com/luevano/mangal/v5/tui/jobs"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

// Kinds are the job kinds over the TUI's jobs, a remote server's own (swapped in tests).
var Kinds = func() (core.JobKinds, error) { return tuijobs.Service().Kinds("jobs") }

var _ base.State = (*state)(nil)

type item struct{ k core.JobKind }

func (i *item) ItemKey() string     { return i.k.Kind.String() }
func (i *item) FilterValue() string { return i.k.Title }

func (i *item) Title() string {
	k := i.k
	var mark string
	switch {
	case k.Running != nil || k.Busy != "":
		mark = icon.Progress.Colored()
	case k.Last != nil && k.Last.Error != "":
		mark = icon.Cross.Colored()
	case k.Last != nil:
		mark = icon.Check.Colored()
	default:
		mark = style.Normal.Secondary.Render("-")
	}
	return mark + " " + style.Bold.Accent.Render(k.Title) + " " + style.Normal.Secondary.Render(State(k))
}

func (i *item) Description() string { return Line(i.k) }

// State is the kind's state in a word.
func State(k core.JobKind) string {
	switch {
	case k.Running != nil:
		return i18n.T("tui.jobkinds.state.running", nil)
	case k.Busy != "":
		return i18n.T("tui.jobkinds.state.busy", nil)
	case k.Manual:
		return i18n.T("tui.jobkinds.state.manual", nil)
	case !k.Enabled:
		return i18n.T("tui.jobkinds.off", nil)
	case k.Paused:
		return i18n.T("tui.jobkinds.state.paused", nil)
	}
	return i18n.T("tui.jobkinds.on", nil)
}

const when = "2006-01-02 15:04"

// Line is what the kind does now, its last and next run.
func Line(k core.JobKind) string {
	if j := k.Running; j != nil {
		line := i18n.T("tui.jobkinds.running", map[string]string{"message": j.Message})
		if j.Total > 0 {
			line += fmt.Sprintf(" (%d/%d)", j.Done, j.Total)
		}
		return line
	}
	line := i18n.T("tui.jobkinds.last_never", nil)
	if k.Last != nil {
		at := k.Last.Finished
		if at.IsZero() {
			at = k.Last.Started
		}
		what := k.Last.Summary
		if k.Last.Error != "" {
			what = style.Normal.Error.Render(k.Last.Error)
		}
		line = i18n.T("tui.jobkinds.last", map[string]string{"at": display.Time(at).Format(when), "summary": what})
	}
	if k.Busy != "" {
		line = k.Busy + " · " + line
	}
	if !k.Next.IsZero() {
		line += " · " + i18n.T("tui.jobkinds.next", map[string]string{"at": display.Time(k.Next).Format(when)})
	} else if !k.Manual {
		line += " · " + k.NoNext
	}
	if k.Missing != nil {
		line += " · " + i18n.T("tui.jobkinds.missing", map[string]string{"n": strconv.Itoa(*k.Missing)})
	}
	return line
}

type state struct {
	list.Screen
	keys keyMap
}

type keyMap struct {
	open, runAll, runMissing, pause, edit key.Binding
}

type loadedMsg []_list.Item

// startedMsg is a job started.
type startedMsg struct{ notify string }

// New is the Jobs screen.
func New() base.State {
	s := &state{keys: keyMap{
		open:       util.Bind(i18n.T("tui.jobkinds.key.details", nil), "enter"),
		runAll:     base.KeyRunAll,
		runMissing: base.KeyRunMissing,
		pause:      base.KeyPause,
		edit:       base.KeyEdit,
	}}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.jobkinds.item_kind", 1, nil), i18n.N("tui.jobkinds.item_kind", 2, nil), []*item{}, func(i *item) _list.DefaultItem { return i }), s.keyMap)
	return s
}

func (s *state) keyMap() help.KeyMap {
	k := s.keys
	return util.KeyMap{Short: []key.Binding{k.open, k.runMissing, k.runAll, k.pause, k.edit}}
}

func (s *state) Key() string       { return "jobs" }
func (s *state) Title() base.Title { return base.Title{Text: i18n.T("tui.jobkinds.title", nil)} }

func (s *state) Subtitle() string {
	return i18n.T("tui.jobkinds.subtitle", map[string]string{"key": base.KeyDownloads.Help().Key})
}

func (s *state) Init(ctx context.Context) tea.Cmd { return s.reload(ctx) }

func (s *state) reload(ctx context.Context) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (loadedMsg, error) {
		kinds, err := Kinds()
		if err != nil {
			return nil, err
		}
		list, err := kinds.List(ctx)
		if err != nil {
			return nil, err
		}
		items := make(loadedMsg, len(list))
		for i, k := range list {
			items[i] = &item{k: k}
		}
		return items, nil
	}, func(items loadedMsg) tea.Msg { return items })
}

func (s *state) selected() (core.JobKind, bool) {
	i, ok := s.List.SelectedItem().(*item)
	if !ok {
		return core.JobKind{}, false
	}
	return i.k, true
}

func (s *state) updateKeys() {
	k, ok := s.selected()
	s.keys.open.SetEnabled(ok)
	s.keys.runAll.SetEnabled(ok && k.Running == nil)
	s.keys.runMissing.SetEnabled(ok && k.Running == nil && k.Missing != nil)
	s.keys.pause.SetEnabled(ok && !k.Manual)
	s.keys.edit.SetEnabled(ok && hasSettings(k))
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		cmd := s.List.SetItemsKeep(msg)
		s.updateKeys()
		return cmd
	case tuijobs.ChangedMsg, base.RestoredMsg:
		return s.reload(ctx)
	case savedMsg:
		return tea.Batch(s.reload(ctx), base.Notify(msg.notify))
	case startedMsg:
		return tea.Batch(s.reload(ctx), base.Notify(msg.notify))
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		k, ok := s.selected()
		if !ok {
			break
		}
		switch {
		case key.Matches(msg, s.keys.open):
			return func() tea.Msg { return newDetail(k) }
		case key.Matches(msg, s.keys.edit):
			return func() tea.Msg { return newSettings(k) }
		case key.Matches(msg, s.keys.runAll):
			return run(ctx, k, true)
		case key.Matches(msg, s.keys.runMissing):
			return run(ctx, k, false)
		case key.Matches(msg, s.keys.pause):
			return pause(ctx, k)
		}
	}
	cmd := s.List.Update(msg)
	s.updateKeys()
	return cmd
}

// run starts a job of the kind: all, or the missing ones.
func run(ctx context.Context, k core.JobKind, all bool) tea.Cmd {
	if base.Busy(ctx) {
		return nil
	}
	return base.Load(ctx, i18n.T("tui.jobkinds.starting", nil), func(ctx context.Context) (startedMsg, error) {
		kinds, err := Kinds()
		if err != nil {
			return startedMsg{}, err
		}
		job, err := kinds.Run(ctx, k.Kind, all)
		switch {
		case errors.Is(err, core.ErrNothingToDo):
			return startedMsg{notify: i18n.T("tui.jobkinds.nothing_to_do", map[string]string{"kind": k.Title})}, nil
		case errors.Is(err, core.ErrRefused):
			return startedMsg{notify: i18n.T("tui.jobkinds.runs_already", map[string]string{"kind": k.Title})}, nil
		case err != nil:
			return startedMsg{}, err
		}
		return startedMsg{notify: i18n.T("tui.jobkinds.started", map[string]string{"job": job.Title, "key": base.KeyDownloads.Help().Key})}, nil
	}, func(msg startedMsg) tea.Msg { return msg })
}

// pause pauses or resumes the kind's schedule.
func pause(ctx context.Context, k core.JobKind) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (savedMsg, error) {
		kinds, err := Kinds()
		if err != nil {
			return savedMsg{}, err
		}
		k, err := kinds.Pause(ctx, k.Kind, !k.Paused)
		if err != nil {
			return savedMsg{}, err
		}
		if k.Paused {
			return savedMsg{notify: i18n.T("tui.jobkinds.paused", map[string]string{"kind": k.Title})}, nil
		}
		return savedMsg{notify: i18n.T("tui.jobkinds.resumed", map[string]string{"kind": k.Title})}, nil
	}, func(msg savedMsg) tea.Msg { return msg })
}

// savedMsg is a kind's settings or pause changed.
type savedMsg struct{ notify string }

// next is a provider's next run, "-" without one.
func next(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return display.Time(t).Format(when)
}

// jobKind is the kind as it is now.
func jobKind(ctx context.Context, kind jobs.Kind) (core.JobKind, error) {
	kinds, err := Kinds()
	if err != nil {
		return core.JobKind{}, err
	}
	return kinds.Get(ctx, kind)
}
