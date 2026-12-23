// Package downloads is the Downloads screen: the background jobs (downloads, watch checks
// and the maintenance jobs) by provider, with their queues, and the finished ones; the
// Jobs screen (base.KeyJobs) has the maintenance jobs by kind.
package downloads

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	tuijobs "github.com/luevano/mangal/v5/tui/jobs"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/state/download"
	"github.com/luevano/mangal/v5/tui/state/jobkinds"
	"github.com/luevano/mangal/v5/tui/state/watches"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*state)(nil)

type item struct {
	job core.Job
	// group is the job's providers, the queue it's in
	group string
}

func (i *item) ItemKey() string     { return strconv.FormatInt(i.job.ID, 10) }
func (i *item) FilterValue() string { return i.group + " " + i.job.Title }

func (i *item) Title() string {
	j := i.job
	var mark string
	switch j.Status {
	case jobs.Queued:
		mark = icon.Queued.Colored()
	case jobs.Waiting:
		mark = icon.Timer.Colored()
	case jobs.Running:
		mark = icon.Progress.Colored()
	case jobs.Done:
		mark = icon.Check.Colored()
	case jobs.Failed:
		mark = icon.Cross.Colored()
	default:
		mark = style.Normal.Secondary.Render("-")
	}
	return mark + " " + style.Bold.Accent.Render(i.group) + " " + j.Title
}

func (i *item) Description() string {
	j := i.job
	switch j.Status {
	case jobs.Queued:
		return i18n.T("tui.downloads.queued", map[string]string{"kind": j.Kind.String(), "ahead": strconv.Itoa(j.Ahead), "behind": j.Behind})
	case jobs.Waiting:
		return j.Kind.String() + " · " + j.Message
	case jobs.Running:
		line := j.Kind.String() + " · " + j.Message
		if j.Total > 0 {
			line += fmt.Sprintf(" · %d/%d", j.Done, j.Total)
		}
		return line
	case jobs.Failed:
		return j.Kind.String() + " · " + style.Normal.Error.Render(j.Error)
	case jobs.Cancelled:
		return i18n.T("tui.downloads.cancelled", map[string]string{"kind": j.Kind.String(), "ago": util.Ago(j.Finished, time.Now())})
	}
	return j.Kind.String() + " · " + j.Message + " · " + util.Ago(j.Finished, time.Now())
}

type state struct {
	list.Screen
	keys keyMap
	// seen is the newest active job listed while shown: a newer one is selected when it's
	// shown (again), it's the one the user just started
	seen int64
}

// KeyOpen opens the selected job's view.
var KeyOpen = util.Bind(i18n.T("tui.downloads.key_open", nil), "enter")

type keyMap struct {
	// cancel is the remove key on a finished job (the same key)
	open, origin, cancel, retry, clearQueue, clearQueues, cancelAll, jobs key.Binding
}

// New is the Downloads screen.
func New() base.State {
	s := &state{keys: keyMap{
		open:        KeyOpen,
		origin:      base.KeyOrigin,
		cancel:      base.KeyCancel,
		retry:       base.KeyRetry,
		clearQueue:  base.KeyClearQueue,
		clearQueues: base.KeyClearQueues,
		cancelAll:   base.KeyCancelAll,
		jobs:        base.KeyJobs,
	}}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.downloads.items", 1, nil), i18n.N("tui.downloads.items", 2, nil), []*item{}, func(i *item) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = confirm.NewDialog(40, color.Warning)
	return s
}

func (s *state) keyMap() help.KeyMap {
	k := s.keys
	short := []key.Binding{k.open, k.cancel, k.origin, k.retry}
	return util.KeyMap{Short: append(short, k.jobs), Full: [][]key.Binding{short, {k.clearQueue, k.clearQueues, k.cancelAll, k.jobs}}}
}

func (s *state) Key() string       { return "downloads" }
func (s *state) Title() base.Title { return base.Title{Text: i18n.T("tui.downloads.title", nil)} }

func (s *state) Subtitle() string {
	running, queued := 0, map[string]int{}
	for _, i := range s.List.Items() {
		j := i.(*item)
		switch j.job.Status {
		case jobs.Running, jobs.Waiting:
			running++
		case jobs.Queued:
			queued[j.group]++
		}
	}
	parts := []string{i18n.T("tui.downloads.running", map[string]string{"n": strconv.Itoa(running)})}
	for _, g := range slices.Sorted(maps.Keys(queued)) {
		parts = append(parts, i18n.T("tui.downloads.group_queued", map[string]string{"group": g, "n": strconv.Itoa(queued[g])}))
	}
	return strings.Join(parts, " · ")
}

func (s *state) Init(ctx context.Context) tea.Cmd {
	return s.list(ctx, true)
}

// listedMsg is the jobs listed, for setItems.
type listedMsg struct {
	all       []core.Job
	selectNew bool
}

// list lists the jobs off Update.
func (s *state) list(ctx context.Context, selectNew bool) tea.Cmd {
	return s.do(ctx, func(context.Context, core.Jobs) (string, error) { return "", nil }, selectNew)
}

// do runs f with the jobs off Update: the notice it returns is shown, else (empty) the
// jobs are listed again.
func (s *state) do(ctx context.Context, f func(context.Context, core.Jobs) (string, error), selectNew bool) tea.Cmd {
	return func() tea.Msg {
		svc := tuijobs.Service()
		notice, err := f(ctx, svc)
		switch {
		case err != nil:
			return err
		case notice != "":
			return base.NotificationMsg{Message: notice}
		}
		all, err := svc.List(ctx)
		if err != nil {
			return err
		}
		return listedMsg{all: all, selectNew: selectNew}
	}
}

// setItems shows the jobs: the active ones by queue (providers, in the order their first
// job came; the running one first, then the queue in order), then the finished ones, the
// latest first. selectNew selects the newest active job if it's newer than the ones seen.
func (s *state) setItems(all []core.Job, selectNew bool) tea.Cmd {
	order := map[string]int{}
	var active, finished []*item
	for _, j := range all {
		i := &item{job: j, group: strings.Join(j.Providers, ", ")}
		if !j.Status.Active() {
			finished = append(finished, i)
			continue
		}
		if _, ok := order[i.group]; !ok {
			order[i.group] = len(order)
		}
		active = append(active, i)
	}
	slices.SortStableFunc(active, func(a, b *item) int {
		return cmp.Or(
			cmp.Compare(order[a.group], order[b.group]),
			cmp.Compare(queuedRank(a.job), queuedRank(b.job)),
			cmp.Compare(a.job.Ahead, b.job.Ahead),
		)
	})
	slices.SortStableFunc(finished, func(a, b *item) int { return b.job.Finished.Compare(a.job.Finished) })
	items := make([]_list.Item, 0, len(all))
	for _, i := range append(active, finished...) {
		items = append(items, i)
	}
	cmd := s.List.SetItemsKeep(items)
	var newest int64
	for _, j := range all {
		if j.Status.Active() {
			newest = max(newest, j.ID)
		}
	}
	if selectNew && newest > s.seen {
		s.List.SelectFunc(func(i _list.Item) bool { return i.(*item).job.ID == newest })
	}
	s.seen = max(s.seen, newest)
	s.updateKeys()
	return cmd
}

// queuedRank puts the running (and waiting) job before the queued ones.
func queuedRank(j core.Job) int {
	if j.Status == jobs.Queued {
		return 1
	}
	return 0
}

func (s *state) selected() (core.Job, bool) {
	i, ok := s.List.SelectedItem().(*item)
	if !ok {
		return core.Job{}, false
	}
	return i.job, true
}

func (s *state) updateKeys() {
	j, ok := s.selected()
	active := ok && j.Status.Active()
	s.keys.open.SetEnabled(ok)
	s.keys.origin.SetEnabled(ok && j.Origin != "")
	s.keys.cancel = base.KeyCancel
	if ok && !active {
		s.keys.cancel = base.KeyRemove
	}
	s.keys.cancel.SetEnabled(ok)
	s.keys.retry.SetEnabled(ok && j.Retryable())
	s.keys.clearQueue.SetEnabled(active)
}

// cancelAllMsg is cancelling every job, confirmed.
type cancelAllMsg struct{}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case listedMsg:
		return s.setItems(msg.all, msg.selectNew)
	case tuijobs.ChangedMsg:
		return s.list(ctx, false)
	case base.RestoredMsg:
		return s.list(ctx, true)
	case cancelAllMsg:
		return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
			n, err := svc.CancelAll(ctx)
			if err != nil {
				return "", err
			}
			return i18n.N("tui.downloads.cancelled_jobs", n, nil), nil
		}, false)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		k := s.keys
		switch {
		case key.Matches(msg, k.jobs):
			return func() tea.Msg { return jobkinds.New() }
		case key.Matches(msg, k.cancelAll):
			active := 0
			for _, i := range s.List.Items() {
				if i.(*item).job.Status.Active() {
					active++
				}
			}
			if active == 0 {
				return base.Notify(i18n.T("tui.downloads.nothing_to_cancel", nil))
			}
			s.Confirm.Ask(i18n.T("tui.downloads.cancel_all", nil), i18n.N("tui.downloads.ask_cancel_all", active, nil), s.View(), func() tea.Msg { return cancelAllMsg{} })
			return nil
		case key.Matches(msg, k.clearQueues):
			return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
				n, err := svc.ClearQueue(ctx, "")
				if err != nil {
					return "", err
				}
				return i18n.N("tui.downloads.cleared", n, nil), nil
			}, false)
		}
		j, ok := s.selected()
		if !ok {
			break
		}
		switch {
		case key.Matches(msg, k.open):
			switch j.Kind {
			case jobs.KindCheck:
				return func() tea.Msg { return watches.NewLiveLog() }
			case jobs.KindScan, jobs.KindSourceURLs, jobs.KindSourceCheck, jobs.KindReaders, jobs.KindTrackers, jobs.KindHealth:
				return func() tea.Msg { return jobkinds.New() }
			}
			return func() tea.Msg { return download.New(j.ID) }
		case key.Matches(msg, k.origin):
			return base.JumpTo(j.Origin)
		case key.Matches(msg, k.cancel) && !j.Status.Active():
			return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
				_, err := svc.Remove(ctx, j.ID)
				return "", err
			}, false)
		case key.Matches(msg, k.cancel):
			return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
				if ok, err := svc.Cancel(ctx, j.ID); err != nil || !ok {
					return "", err
				}
				return i18n.T("tui.downloads.cancelling", map[string]string{"title": j.Title}), nil
			}, false)
		case key.Matches(msg, k.retry):
			return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
				_, err := svc.Retry(ctx, j.ID)
				return "", err
			}, false)
		case key.Matches(msg, k.clearQueue):
			return s.do(ctx, func(ctx context.Context, svc core.Jobs) (string, error) {
				var cleared int
				for _, p := range j.Providers {
					n, err := svc.ClearQueue(ctx, p)
					if err != nil {
						return "", err
					}
					cleared += n
				}
				return i18n.N("tui.downloads.cleared_of", cleared, map[string]string{"providers": strings.Join(j.Providers, ", ")}), nil
			}, false)
		}
	}
	cmd := s.List.Update(msg)
	s.updateKeys()
	return cmd
}
