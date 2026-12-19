package library

import (
	"context"

	tea "charm.land/bubbletea/v2"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/state/watches"
)

// actionMsg is a confirmed change to the library (a delete, a merge), run with Load by
// the State. It's a msg and not the dialog's cmd: a Load counts as busy from when it's
// made, the dialog's cmd may never run.
type actionMsg struct {
	label string
	// do may tell its status, the label follows it; ctx is done when the screen is left
	do func(ctx context.Context, status func(string)) (reloadMsg, error)
}

// applyChange applies a change through the core, applyVariant a variant of a plan.
// Swapped in tests.
var (
	applyChange  = base.ApplyChange
	applyVariant = base.ApplyVariant
)

// change is a confirmed change, planned again and applied by the core (the screen's
// question said what it does), notify the notification.
func change(label string, ch core.Change, notify string) tea.Cmd {
	return func() tea.Msg {
		return actionMsg{label: label, do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			if _, err := applyChange(ctx, ch, status); err != nil {
				return reloadMsg{}, err
			}
			return reloadMsg{notify: undoNotice(notify)}, nil
		}}
	}
}

// holdCmd asks which mark the manga gets (tui watches.AskHold) and sets it through the
// watches' manager.
func holdCmd(d *confirm.Dialog, behind string, m storage.Manga, ws []watch.Watch) {
	t := watches.MangaHoldTarget(m)
	for _, w := range ws {
		t.Provider = t.Provider || w.NeedsRelink && w.RelinkKind == storage.RelinkProvider
		if wt := watches.WatchHoldTarget(w); t.Suggested == "" && wt.Suggested != "" {
			t.Suggested, t.Why, t.Reason = wt.Suggested, wt.Why, wt.Reason
		}
	}
	watches.AskHold(d, behind, t, func(opts watch.HoldOptions) tea.Cmd {
		return func() tea.Msg {
			return actionMsg{label: watches.HoldLabel(opts, m.Title), do: func(ctx context.Context, _ func(string)) (reloadMsg, error) {
				notify, err := watches.Hold(ctx, opts, m.Title)
				return reloadMsg{notify: notify}, err
			}}
		}
	})
}

// reloadMsg asks the State to reload, after an action.
type reloadMsg struct {
	notify string
	// merged clears the merge's keep mark
	merged bool
}

// busyNotice refuses a change while the screen's work (a scan, another change) runs: it
// would change the library under it.
var busyNotice = i18n.T("tui.library.busy", nil)

func (msg actionMsg) run(ctx context.Context) tea.Cmd {
	if base.Busy(ctx) {
		return base.Notify(busyNotice)
	}
	return base.LoadWithStatus(ctx, msg.label, func(ctx context.Context, status func(string)) (reloadMsg, error) {
		return msg.do(ctx, status)
	}, func(msg reloadMsg) tea.Msg { return msg })
}

func newDialog() *confirm.Dialog {
	return confirm.NewDialog(40, color.Warning)
}

// withNotify adds the notification of a reload, if any.
func withNotify(cmd tea.Cmd, notify string) tea.Cmd {
	if notify == "" {
		return cmd
	}
	return tea.Batch(cmd, base.Notify(notify))
}

func init() {
	// the watches' screens open a watch's library manga, that package can't import this one
	watches.LibraryScreen = NewManga
}

// NewManga is the screen of a library manga: its chapters.
func NewManga(m storage.Manga) (base.State, error) {
	return newMangaState(m), nil
}

// NewLinks is the links screen of a library manga, planning the links right away (then
// asking) when there are some.
func NewLinks(m storage.Manga, links library.Links) base.State {
	s := newLinksState(m)
	s.autoLinks = links
	return s
}

// NewLinksPick is the links screen of a library manga asking right away which id of its
// link pick of the source to link.
func NewLinksPick(m storage.Manga, source lmmeta.IDCode) base.State {
	s := newLinksState(m)
	s.autoPick = source
	return s
}

// NewMerge is the library's duplicates with keep marked, planning the merge of other into
// it right away (then asking).
func NewMerge(keep, other int64) base.State {
	s := New().(*mangasState)
	s.keep, s.duplicates, s.pendingMerge = keep, true, other
	return s
}

// NewTrash is the trash screen.
func NewTrash() (base.State, error) {
	return newTrashState(), nil
}
