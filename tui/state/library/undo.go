package library

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
)

// undoNotice ends the notification of an undoable change.
func undoNotice(notify string) string {
	return notify + " " + i18n.T("tui.library.undo.notice", map[string]string{"key": base.KeyUndo.Help().Key})
}

type undoPlannedMsg struct {
	plan core.Plan
	err  error
}

// undo plans undoing the last library operation, askUndo asks to go ahead.
func (s *mangasState) undo(ctx context.Context) tea.Cmd {
	if base.Busy(ctx) {
		return nil
	}
	return base.LoadWithStatus(ctx, i18n.T("tui.library.undo.planning", nil), func(ctx context.Context, status func(string)) (undoPlannedMsg, error) {
		changes, err := base.Changes()
		if err != nil {
			return undoPlannedMsg{}, err
		}
		plan, err := changes.Plan(base.WithStatus(ctx, status), core.UndoReq{})
		return undoPlannedMsg{plan: plan, err: err}, nil
	}, func(msg undoPlannedMsg) tea.Msg { return msg })
}

func (s *mangasState) askUndo(msg undoPlannedMsg) tea.Cmd {
	if msg.err != nil {
		return undoErr(msg.err)
	}
	plan := msg.plan
	lines := plan.Lines
	if len(plan.Blocked) != 0 {
		report := strings.Join(lines, "\n") + "\n\n" + i18n.T("tui.library.undo.blocked", map[string]string{"reasons": strings.Join(plan.Blocked, "; ")})
		return base.Viewport(i18n.T("common.undo", nil), report, color.Warning)
	}
	op := plan.Detail.(library.UndoPlan).Op
	s.Confirm.Ask(i18n.T("common.undo", nil), strings.Join(lines, "\n"), s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.undo.undoing", map[string]string{"kind": op.Kind}), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			res, err := base.ApplyPlan(ctx, plan, status)
			if err != nil {
				return reloadMsg{}, err
			}
			notify := i18n.T("tui.library.undo.done", map[string]string{"summary": op.Summary})
			if kept := res.Detail.(core.UndoDone).Result.Kept; len(kept) != 0 {
				notify += " " + i18n.N("tui.library.undo.kept", len(kept), nil)
			}
			return reloadMsg{notify: notify}, nil
		}}
	})
	return nil
}

// undoErr is a nothing-to-undo plan as a notification.
func undoErr(err error) tea.Cmd {
	if errors.Is(err, library.ErrNothingToUndo) {
		return base.Notify(i18n.T("tui.library.undo.nothing", nil))
	}
	return func() tea.Msg { return err }
}
