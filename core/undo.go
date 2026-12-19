package core

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
)

// UndoReq undoes the last library operation not undone, or the one with the ID once the
// newer ones are undone: its file changes reversed, the database restored from its
// snapshot. Planning it with nothing to undo is library.ErrNothingToUndo.
type UndoReq struct {
	ID int64 `json:"id,omitempty"`
}

func (UndoReq) Kind() Kind { return KindUndo }

// UndoDone is what an undo did.
type UndoDone struct {
	Plan   library.UndoPlan
	Result library.UndoResult
}

// Line is "undone 4 merge: 3 steps, the database restored from <snapshot>".
func (d UndoDone) Line() string {
	restored := "the database restored from " + d.Plan.Op.Snapshot
	if !d.Result.Restored {
		restored = "the database not restored (no snapshot), a library scan fixes the library"
	}
	return fmt.Sprintf("undone %d %s: %d steps, %s", d.Plan.Op.ID, d.Plan.Op.Kind, d.Result.Undone, restored)
}

func (r UndoReq) plan(_ context.Context, c *Core) (*prepared, error) {
	undoer := c.undoer()
	up, err := undoer.Plan(r.ID)
	if err != nil {
		return nil, err
	}
	p := Plan{Summary: i18n.T("plan.summary.undo", map[string]string{"summary": up.Op.Summary}), SummaryCode: "plan.summary.undo", SummaryArgs: map[string]string{"summary": up.Op.Summary}, Detail: up}
	var lines planTexts
	lines.msgs(up.Texts(c.rel)...)
	p.Lines, p.LineCodes = lines.en, lines.codes
	if err := up.Refusal(false); err != nil {
		p.Blocked = []string{err.Error()}
		// forced, the later changes are lost
		p.Forceable, p.Irreversible = up.Refusal(true) == nil, true
	}
	return &prepared{
		plan:   p,
		tables: append(append([]string{}, journalTables...), libraryTables...),
		refuse: up.Refusal,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			ur, snapshot, err := c.ops.Undo(ctx, undoer, up, opts.Force)
			res.Snapshot, res.Detail = snapshot, UndoDone{Plan: up, Result: ur}
			for _, s := range ur.Skipped {
				opts.lineMsg(res, nestTx("plan.line.undo.skipped", "step", s.Text(c.rel)), true)
			}
			for _, dir := range ur.Kept {
				opts.lineMsg(res, tx("plan.line.kept_not_empty", "path", c.rel(dir)), false)
			}
			return err
		},
	}, nil
}
