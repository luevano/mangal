package health

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	tuilibrary "github.com/luevano/mangal/v5/tui/state/library"
	"github.com/luevano/mangal/v5/tui/util"
)

// libMsg is a confirmed change to the library, run with Load by the State (as runMsg).
type libMsg struct {
	label string
	do    func(ctx context.Context, status func(string)) (string, error)
}

func libChange(label string, do func(ctx context.Context, status func(string)) (string, error)) tea.Cmd {
	return func() tea.Msg { return libMsg{label: label, do: do} }
}

func (s *state) runLib(ctx context.Context, msg libMsg) tea.Cmd {
	return base.LoadWithStatus(ctx, msg.label, func(ctx context.Context, status func(string)) (changedMsg, error) {
		notify, err := msg.do(ctx, status)
		return changedMsg{notify: notify, lib: true}, err
	}, func(msg changedMsg) tea.Msg { return msg })
}

// undoable ends the notification of a journaled change.
var undoable = " " + i18n.T("tui.health.undoable", map[string]string{"key": base.KeyUndo.Help().Key})

// fixMsg is a confirmed fix, applied by the core with Load by the State (as runMsg).
// watch is a fix of the watches (resume, watch it), applied the library manga a watch
// is added for.
type fixMsg struct {
	label   string
	f       health.Finding
	watch   bool
	applied int64
	// choice is the fix's choice (a pick's id), "" when it has none
	choice string
}

func fix(label string, f health.Finding, watch bool, applied int64) tea.Cmd {
	return func() tea.Msg { return fixMsg{label: label, f: f, watch: watch, applied: applied} }
}

// fixFinding plans the finding's fix (core.HealthFixReq), applies it with apply when
// there's something to do.
func fixFinding(ctx context.Context, f health.Finding, choice string, apply bool, status func(string)) (health.FixResult, error) {
	changes, err := base.Changes()
	if err != nil {
		return health.FixResult{}, err
	}
	if status != nil {
		ctx = base.WithStatus(ctx, status)
	} else {
		status = func(string) {}
	}
	plan, err := changes.Plan(ctx, core.HealthFixReq{Finding: f, Choice: choice})
	if err != nil {
		return health.FixResult{}, err
	}
	if !apply || plan.Nothing {
		return plan.Detail.(health.FixResult), nil
	}
	res, err := changes.ApplyPlan(ctx, plan, base.ApplyOpts(status))
	if err != nil {
		return health.FixResult{}, err
	}
	return res.Detail.(health.FixResult), nil
}

// runFix applies the fix, changedMsg after it.
func (s *state) runFix(ctx context.Context, msg fixMsg) tea.Cmd {
	return base.LoadWithStatus(ctx, msg.label, func(ctx context.Context, status func(string)) (changedMsg, error) {
		res, err := fixFinding(ctx, msg.f, msg.choice, true, status)
		if err != nil {
			return changedMsg{}, err
		}
		notify := res.Message
		if res.Snapshot != "" {
			notify += undoable
		}
		return changedMsg{notify: notify, applied: msg.applied, lib: !msg.watch}, nil
	}, func(msg changedMsg) tea.Msg { return msg })
}

// fixPlannedMsg is a finding's fix planned again, to confirm.
type fixPlannedMsg struct {
	f      health.Finding
	res    health.FixResult
	choice string
}

// applyLibrary asks to apply a library fix (mark, forget, scan, rename, backups, empty the trash),
// false when the action isn't one. The Fixer applies them but the scan and emptying the
// trash, it refuses those.
func (s *state) applyLibrary(ctx context.Context, f health.Finding) (tea.Cmd, bool) {
	a := f.Fix.Action
	switch a.Kind {
	case health.ActionMark:
		n := len(a.Mangas)
		if a.Manga != 0 {
			n = 1
		}
		message := i18n.T("tui.health.mark_ask", map[string]string{"title": f.Subject.Name})
		if n != 1 {
			message = i18n.T("tui.health.mark_ask_folders", map[string]string{"count": strconv.Itoa(n)})
		}
		s.Confirm.Ask(i18n.T("health.fix.mark", nil), message, s.View(), fix(i18n.T("tui.health.marking", nil), f, false, 0))
	case health.ActionForget:
		s.Confirm.Choose(i18n.T("tui.health.forget_title", nil), i18n.T("tui.health.forget_ask", map[string]string{"subject": f.Subject.String(), "message": f.Message}), s.View(),
			confirm.Choice{Key: "u", Label: i18n.T("tui.health.choice.scan", nil), Cmd: libChange(i18n.T("tui.health.scanning", nil), scanLibrary)},
			confirm.Choice{Key: "d", Label: i18n.T("tui.health.choice.forget", nil), Cmd: fix(i18n.T("tui.health.forgetting", map[string]string{"title": f.Subject.Name}), f, false, 0)})
	case health.ActionScan:
		s.Confirm.Ask(i18n.T("health.fix.scan", nil), i18n.T("tui.health.scan_ask", nil), s.View(),
			libChange(i18n.T("tui.health.scanning", nil), scanLibrary))
	case health.ActionBackups:
		return base.Load(ctx, i18n.T("tui.health.planning_links", nil), func(ctx context.Context) (fixPlannedMsg, error) {
			res, err := fixFinding(ctx, f, "", false, nil)
			return fixPlannedMsg{f: f, res: res}, err
		}, func(msg fixPlannedMsg) tea.Msg { return msg }), true
	case health.ActionRename:
		return base.Load(ctx, i18n.T("tui.health.planning_renames", nil), func(ctx context.Context) (fixPlannedMsg, error) {
			res, err := fixFinding(ctx, f, "", false, nil)
			return fixPlannedMsg{f: f, res: res}, err
		}, func(msg fixPlannedMsg) tea.Msg { return msg }), true
	case health.ActionSources:
		plan := func(choice string) tea.Cmd {
			return base.Load(ctx, i18n.T("tui.health.searching_mangadex", nil), func(ctx context.Context) (fixPlannedMsg, error) {
				res, err := fixFinding(ctx, f, choice, false, nil)
				return fixPlannedMsg{f: f, res: res, choice: choice}, err
			}, func(msg fixPlannedMsg) tea.Msg { return msg })
		}
		if len(a.IDs) < 2 {
			return plan(""), true
		}
		var choices []confirm.Choice
		for i, id := range a.IDs[:min(len(a.IDs), maxChoices)] {
			label := id
			if i < len(f.Details) {
				label = f.Details[i]
			}
			choices = append(choices, confirm.Choice{Key: strconv.Itoa(i + 1), Label: label, Cmd: plan(id)})
		}
		s.Confirm.Choose(i18n.T("tui.health.pick_title", nil), f.Message+"\n\n"+i18n.T("tui.health.pick_ask", nil), s.View(), choices...)
	case health.ActionUseVersion, health.ActionVersionFiles:
		plan := func(choice string) tea.Cmd {
			return base.Load(ctx, i18n.T("tui.health.planning", nil), func(ctx context.Context) (fixPlannedMsg, error) {
				res, err := fixFinding(ctx, f, choice, false, nil)
				return fixPlannedMsg{f: f, res: res, choice: choice}, err
			}, func(msg fixPlannedMsg) tea.Msg { return msg })
		}
		if a.Kind == health.ActionVersionFiles {
			s.Confirm.Choose(i18n.T("health.step.version_files", nil), f.Message+"\n\n"+i18n.T("tui.health.version_files_ask", nil), s.View(),
				confirm.Choice{Key: "u", Label: i18n.T("tui.health.choice.bring_back", nil), Cmd: plan(health.ChoiceRestore)},
				confirm.Choice{Key: "d", Label: i18n.T("health.fix.delete", nil), Cmd: plan(health.ChoiceDelete)})
			return nil, true
		}
		var choices []confirm.Choice
		for i, id := range a.IDs[:min(len(a.IDs), maxChoices-1)] {
			label := i18n.T("health.fix.use_version_id", map[string]string{"id": id})
			if i == 0 {
				label = i18n.T("health.fix.use_version_newest", map[string]string{"id": id})
			}
			choices = append(choices, confirm.Choice{Key: strconv.Itoa(i + 1), Label: label, Cmd: plan(id)})
		}
		choices = append(choices, confirm.Choice{Key: "d", Label: i18n.T("health.fix.delete_all_versions", nil), Cmd: plan(health.ChoiceAllVersions)})
		s.Confirm.Choose(i18n.T("health.fix.use_version", nil), f.Message+"\n\n"+i18n.T("tui.health.use_version_ask", nil), s.View(), choices...)
	case health.ActionEmptyTrash:
		message := f.Message
		return base.PlanChange(ctx, i18n.T("tui.health.checking_undos", nil), core.EmptyTrashReq{}, func(p core.Plan) tea.Msg {
			return trashCheckedMsg{message: message, plan: p}
		}), true
	default:
		return nil, false
	}
	return nil, true
}

// trashCheckedMsg is a finding's message and emptying the trash planned, to confirm.
type trashCheckedMsg struct {
	message string
	plan    core.Plan
}

// askEmptyTrash asks to empty the trash.
func (s *state) askEmptyTrash(msg trashCheckedMsg) tea.Cmd {
	if msg.plan.Nothing {
		return base.Notify(i18n.T("tui.health.trash_empty", nil))
	}
	question := tuilibrary.EmptyTrashQuestion(i18n.T("tui.health.empty_trash_ask", nil), tuilibrary.TrashCheckedMsg{Plan: msg.plan})
	plan := msg.plan
	s.Confirm.AskDelete(i18n.T("health.fix.empty_trash", nil), msg.message+"\n\n"+question, s.View(),
		libChange(i18n.T("tui.health.emptying_trash", nil), func(ctx context.Context, status func(string)) (string, error) {
			return tuilibrary.EmptyTrash(ctx, plan, status)
		}))
	return nil
}

// idsPlannedMsg is the id lookup planned (L12), to confirm.
type idsPlannedMsg struct{ plan core.Plan }

// askIDs asks to look up the manga ids of the chapters without a source.
func (s *state) askIDs(plan core.Plan) tea.Cmd {
	if plan.Nothing {
		return base.Notify(tuilibrary.NoIDsToLookUp(plan))
	}
	s.Confirm.Ask(i18n.T("tui.health.look_up_title", nil), tuilibrary.IDsQuestion(plan), s.View(), libChange(i18n.T("tui.health.looking_up_ids", nil), tuilibrary.ApplyIDs(plan)))
	return nil
}

// askPlanned asks to apply the planned fix (the renames, the backup links).
func (s *state) askPlanned(msg fixPlannedMsg) tea.Cmd {
	if msg.res.Nothing {
		return base.Notify(util.Capitalize(msg.res.Message))
	}
	title, question, label := i18n.T("health.fix.rename", nil), i18n.T("tui.health.rename_ask", nil), i18n.T("tui.health.renaming", nil)
	switch msg.res.Kind {
	case health.ActionBackups:
		title, question, label = i18n.T("tui.health.link_title", nil), i18n.T("tui.health.backups_ask", nil), i18n.T("tui.health.linking", nil)
	case health.ActionSources:
		title, question, label = i18n.T("tui.health.link_title", nil), i18n.T("tui.health.sources_ask", nil), i18n.T("tui.health.linking", nil)
	}
	apply := func() tea.Msg { return fixMsg{label: label, f: msg.f, choice: msg.choice} }
	s.Confirm.Ask(title, strings.Join(append(msg.res.Plan, "", question), "\n"), s.View(), apply)
	return nil
}

// scanLibrary scans the library, the notification says what it found.
func scanLibrary(ctx context.Context, status func(string)) (string, error) {
	c, err := base.Services()
	if err != nil {
		return "", err
	}
	rep, err := c.Library.Scan(base.WithStatus(ctx, status), core.ScanOptions{})
	if err != nil {
		return "", err
	}
	res := rep.Result
	notify := i18n.T("tui.health.scanned", map[string]string{"added": strconv.Itoa(res.Added), "removed": strconv.Itoa(res.Removed), "new": strconv.Itoa(res.New), "moved": strconv.Itoa(res.Relocated)})
	if n := len(res.Missing); n != 0 {
		notify += ", " + i18n.T("tui.health.still_missing", map[string]string{"count": strconv.Itoa(n)})
		if rep.OtherRoot != "" {
			notify += " " + i18n.T("tui.health.other_root", map[string]string{"path": rep.OtherRoot})
		}
	}
	return notify, nil
}

// dismissedMsg is a finding dismissed (or brought back).
type dismissedMsg struct {
	key       string
	dismissed bool
}

// dismiss dismisses the finding (fine as it is), or brings a dismissed one back.
func (s *state) dismiss(ctx context.Context, f health.Finding) tea.Cmd {
	if f.Key == "" {
		return base.Notify(i18n.T("tui.health.cant_dismiss", nil))
	}
	return base.Load(ctx, "", func(ctx context.Context) (dismissedMsg, error) {
		c, err := base.Services()
		if err != nil {
			return dismissedMsg{}, err
		}
		if f.Dismissed {
			// already back is fine
			if err := c.Health.Undismiss(ctx, f.Key); err != nil && !errors.Is(err, core.ErrNotFound) {
				return dismissedMsg{}, err
			}
			return dismissedMsg{key: f.Key}, nil
		}
		_, err = c.Health.Dismiss(ctx, core.DismissReq{Keys: []string{f.Key}, Known: []health.Finding{f}})
		return dismissedMsg{key: f.Key, dismissed: true}, err
	}, func(msg dismissedMsg) tea.Msg { return msg })
}

// onDismissed reloads (a summary updates its items), then notifies.
func (s *state) onDismissed(ctx context.Context, msg dismissedMsg) tea.Cmd {
	notify := i18n.T("tui.health.dismissed", map[string]string{"finding": msg.key, "key": s.keys.showAll.Help().Key})
	if !msg.dismissed {
		notify = i18n.T("tui.health.brought_back", map[string]string{"finding": msg.key})
	}
	if s.summary == nil {
		return tea.Batch(s.load(ctx, false), base.Notify(notify))
	}
	for i, f := range s.report.Findings {
		if f.Key == msg.key {
			s.report.Findings[i].Dismissed = msg.dismissed
		}
	}
	if msg.dismissed {
		s.report.Findings = slices.DeleteFunc(s.report.Findings, func(f health.Finding) bool { return f.Key == msg.key })
	}
	return tea.Batch(s.setItems(), base.Notify(notify))
}
