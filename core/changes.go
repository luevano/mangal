package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// Kind is a kind of change.
type Kind string

// The kinds of change.
const (
	KindMerge        Kind = "merge"
	KindMove         Kind = "move"
	KindLink         Kind = "link"
	KindBackups      Kind = "backups"
	KindMark         Kind = "mark"
	KindRename       Kind = "rename"
	KindForget       Kind = "forget"
	KindDelete       Kind = "delete"
	KindEmptyTrash   Kind = "empty-trash"
	KindMigrate      Kind = "migrate"
	KindHistoryClear Kind = "history-clear"
	KindUndo         Kind = "undo"
	KindBind         Kind = "bind"
	KindUnbind       Kind = "unbind"
	KindApprove      Kind = "approve"
	KindUpgrade      Kind = "upgrade"
	KindSources      Kind = "sources"
	KindIDLookup     Kind = "id-lookup"
)

// Kinds are every kind of change.
var Kinds = []Kind{KindMerge, KindMove, KindLink, KindBackups, KindMark, KindRename, KindForget, KindDelete,
	KindEmptyTrash, KindMigrate, KindHistoryClear, KindUndo, KindBind, KindUnbind, KindApprove, KindHealthFix, KindDismissPick, KindRetitle, KindUpgrade, KindSources, KindIDLookup, KindOrigin, KindRewriteMetadata, KindCover, KindCoverDelete, KindAdd, KindVersion, KindRepack, KindLayout}

// Change is a typed request for a change (MergeReq, MoveReq, ...).
type Change interface {
	Kind() Kind
	plan(ctx context.Context, c *Core) (*prepared, error)
}

// Plan is what a change would do: its lines as the CLI lists them and a hash of them and
// of what they were planned from (the library's tables), so a stale plan is never applied.
type Plan struct {
	Kind Kind `json:"kind"`
	// Summary is the operation's, as the journal says it: SummaryCode's English.
	Summary string `json:"summary,omitempty"`
	// SummaryCode and SummaryArgs are the summary as a code of the wording dictionary
	// (i18n/en.json), "" when it has none.
	SummaryCode string            `json:"summary_code,omitempty"`
	SummaryArgs map[string]string `json:"summary_args,omitempty"`
	// SummaryRefs are the library mangas its args name (manga, keep, other), for frontends
	// to show as references.
	SummaryRefs []storage.MangaRef `json:"summary_refs,omitempty"`
	Lines       []string           `json:"lines"`
	// LineCodes are Lines as codes, in their order (an empty code where there's only the
	// English).
	LineCodes []Text   `json:"line_codes,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	// WarningCodes are Warnings as codes, in their order (an empty code where there's
	// only the English).
	WarningCodes []Text `json:"warning_codes,omitempty"`
	// Blocked are why it's refused; Force applies it anyway when Forceable.
	Blocked []string `json:"blocked,omitempty"`
	// BlockedCodes are Blocked as codes, as WarningCodes.
	BlockedCodes []Text `json:"blocked_codes,omitempty"`
	// Refs are the library mangas the lines', warnings' and blocked reasons' args name
	// (manga, keep, other), as SummaryRefs.
	Refs      []storage.MangaRef `json:"refs,omitempty"`
	Forceable bool               `json:"forceable,omitempty"`
	// Nothing is true when there's nothing to do.
	Nothing bool `json:"nothing,omitempty"`
	// Irreversible changes can't be undone (emptying the trash).
	Irreversible bool   `json:"irreversible,omitempty"`
	Hash         string `json:"hash"`
	// Change is the request planned.
	Change Change `json:"-"`
	// Detail is the kind's own plan (library.MergePlan, library.MovePlan, ...), for the
	// UIs that show more than the lines (decoded by kind from the API's JSON).
	Detail any `json:"detail,omitempty"`

	prep *prepared
	// fp is the fingerprint of the tables it was planned from
	fp string
}

// Line is a line of what an apply did, Warn for a skip or a failure.
type Line struct {
	Text string `json:"text"`
	// Code and Args are Text as a code of the dictionary, "" when it has none.
	Code string            `json:"code,omitempty"`
	Args map[string]string `json:"args,omitempty"`
	Warn bool              `json:"warn,omitempty"`
}

// ApplyOpts are how a change is applied.
type ApplyOpts struct {
	// Expect is the hash of the plan that was confirmed: a plan that hashes otherwise now
	// is refused with a *PlanChangedError. Empty applies whatever the plan is now (Apply).
	Expect string
	// Force applies a Forceable plan with Blocked reasons.
	Force bool
	// NoWait gets an ErrBusy when the library's lock is held, instead of waiting for it
	// (OnWait, which may be nil, is told once).
	NoWait bool
	OnWait func(client.LibraryBusy)
	// OnLine, if set, is told each line as it's done.
	OnLine func(Line)
}

// OpResult is what an apply did.
type OpResult struct {
	Kind Kind `json:"kind"`
	// OpID is the journal's operation ("mangal library undo" undoes it), 0 when none.
	OpID int64 `json:"op,omitempty"`
	// Snapshot is the database snapshot taken before it, "" when none.
	Snapshot string `json:"snapshot,omitempty"`
	Summary  string `json:"summary,omitempty"`
	// SummaryCode, SummaryArgs and SummaryRefs are the plan's (Plan.SummaryCode), none when
	// the journal says otherwise.
	SummaryCode string             `json:"summary_code,omitempty"`
	SummaryArgs map[string]string  `json:"summary_args,omitempty"`
	SummaryRefs []storage.MangaRef `json:"summary_refs,omitempty"`
	Lines       []Line             `json:"lines,omitempty"`
	// Refs are the library mangas the lines' args name.
	Refs []storage.MangaRef `json:"refs,omitempty"`
	// Detail is the kind's own result (library.MarkResult, RenameResult, ...).
	Detail any `json:"detail,omitempty"`
}

// Changes plans and applies the destructive changes of the library.
type Changes interface {
	// Plan is what the change would do now.
	Plan(ctx context.Context, ch Change) (Plan, error)
	// Apply plans the change again holding the library's lock and applies it, refused
	// when opts.Expect is set and the plan's hash isn't it any more.
	Apply(ctx context.Context, ch Change, opts ApplyOpts) (OpResult, error)
	// ApplyPlan applies a plan: unless the library changed since it was made (then it's
	// planned again, refused when the new plan differs), the plan is applied as it is.
	ApplyPlan(ctx context.Context, p Plan, opts ApplyOpts) (OpResult, error)
	// Variant is the plan of ch, p's change with other choices (a link's rename, the
	// backups to replace, the renames selected), made from what p was made from: applied
	// with ApplyPlan, it's refused when the library changed since p and the variant
	// differs now. A ch that isn't a variant of p is planned anew.
	Variant(ctx context.Context, p Plan, ch Change) (Plan, error)
}

var (
	// ErrPlanChanged is a plan that isn't what was confirmed any more (*PlanChangedError).
	ErrPlanChanged = errors.New("the plan changed")
	// ErrRefused is a plan with reasons not to apply it (*RefusedError).
	ErrRefused = errors.New("refused")
	// ErrNothingToDo is applying a plan with nothing to do.
	ErrNothingToDo = errors.New("nothing to do")
	// ErrBusy is the library's lock held by someone else (ApplyOpts.NoWait).
	ErrBusy = client.ErrLibraryBusy
	// ErrNotFound is a library manga, download or operation that isn't there.
	ErrNotFound = errors.New("not found")
	// ErrInvalid is an invalid request.
	ErrInvalid = errors.New("invalid")
)

// PlanChangedError is a plan that changed since it was confirmed, Plan is the new one.
type PlanChangedError struct {
	Plan Plan
}

func (e *PlanChangedError) Error() string {
	return "the library changed since the plan, look at it again"
}

func (e *PlanChangedError) Is(target error) bool { return target == ErrPlanChanged }

// RefusedError is a plan refused for its Reasons.
type RefusedError struct {
	Reasons []string
	err     error
}

func (e *RefusedError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return strings.Join(e.Reasons, "; ")
}

func (e *RefusedError) Is(target error) bool { return target == ErrRefused }

func (e *RefusedError) Unwrap() error { return e.err }

// NotFoundError is something that isn't there, it matches ErrNotFound.
type NotFoundError struct {
	What string
}

func (e *NotFoundError) Error() string { return e.What }

func (e *NotFoundError) Is(target error) bool { return target == ErrNotFound }

// invalid is an ErrInvalid with the message.
func invalid(format string, a ...any) error {
	return &invalidError{msg: fmt.Sprintf(format, a...)}
}

type invalidError struct{ msg string }

func (e *invalidError) Error() string        { return e.msg }
func (e *invalidError) Is(target error) bool { return target == ErrInvalid }

// prepared is a change planned: the plan, the tables it was planned from and how to
// apply it.
type prepared struct {
	plan Plan
	// tables are those the plan was made from: a change in them makes it stale
	tables []string
	// lock is false for changes outside the library (watches)
	nolock bool
	// refuse is why it can't be applied (with force), nil: the Blocked reasons
	refuse func(force bool) error
	apply  func(ctx context.Context, opts ApplyOpts, res *OpResult) error
	// vary prepares a variant of the change from what this was planned from, false
	// when ch isn't one (nil: no variants)
	vary func(ch Change) (*prepared, bool)
}

// Tables a library change is planned from.
var (
	libraryTables = []string{"library_mangas", "library_sources", "library_chapters", "downloads", "metadata_bindings"}
	watchTables   = []string{"watches"}
	readTables    = []string{"reads"}
	journalTables = []string{"journal", "journal_steps"}
)

type changes struct {
	core *Core
}

func (c *changes) Plan(ctx context.Context, ch Change) (Plan, error) {
	p, err := c.prepare(ctx, ch)
	if err != nil {
		return Plan{}, err
	}
	return p.plan, nil
}

func (c *changes) prepare(ctx context.Context, ch Change) (*prepared, error) {
	if ch == nil {
		return nil, invalid("no change")
	}
	p, err := ch.plan(ctx, c.core)
	if err != nil {
		return nil, err
	}
	fp, err := c.core.env.Storage.Data.Fingerprint(p.tables...)
	if err != nil {
		return nil, err
	}
	if p.plan.SummaryRefs, err = c.core.refsOf(p.plan.SummaryArgs); err != nil {
		return nil, err
	}
	var texts []Text
	for _, ts := range [][]Text{p.plan.LineCodes, p.plan.WarningCodes, p.plan.BlockedCodes} {
		texts = append(texts, ts...)
	}
	if p.plan.Refs, err = c.core.refsOfTexts(texts); err != nil {
		return nil, err
	}
	return p, finish(ch, p, fp)
}

// finish makes p the plan of ch made from the tables as fp says they were.
func finish(ch Change, p *prepared, fp string) error {
	p.plan.Kind, p.plan.Change, p.plan.prep, p.plan.fp = ch.Kind(), ch, p, fp
	if p.plan.Lines == nil {
		p.plan.Lines = []string{}
	}
	var err error
	p.plan.Hash, err = hashPlan(p.plan)
	return err
}

func (c *changes) Variant(ctx context.Context, p Plan, ch Change) (Plan, error) {
	if ch == nil {
		return Plan{}, invalid("no change")
	}
	if p.prep != nil && p.prep.vary != nil && ch.Kind() == p.Kind {
		if v, ok := p.prep.vary(ch); ok {
			if !slices.Equal(v.tables, p.prep.tables) {
				return Plan{}, fmt.Errorf("%s variant: planned from other tables", ch.Kind())
			}
			// the variant holds while the library is as p was made from
			if err := finish(ch, v, p.fp); err != nil {
				return Plan{}, err
			}
			return v.plan, nil
		}
	}
	return c.Plan(ctx, ch)
}

// hashPlan hashes what the plan says and what it was planned from.
func hashPlan(p Plan) (string, error) {
	data, err := json.Marshal(struct {
		Kind         Kind
		Summary      string
		Lines        []string
		Warnings     []string
		Blocked      []string
		Nothing      bool
		Irreversible bool
		From         string
	}{p.Kind, p.Summary, p.Lines, p.Warnings, p.Blocked, p.Nothing, p.Irreversible, p.fp})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (c *changes) Apply(ctx context.Context, ch Change, opts ApplyOpts) (OpResult, error) {
	if ch == nil {
		return OpResult{}, invalid("no change")
	}
	res, err := c.apply(ctx, ch, nil, opts)
	c.core.notifyApplied(ctx, ch.Kind(), res, err)
	return res, err
}

func (c *changes) ApplyPlan(ctx context.Context, p Plan, opts ApplyOpts) (OpResult, error) {
	if p.Change == nil {
		return OpResult{}, invalid("a plan without its change")
	}
	if opts.Expect == "" {
		opts.Expect = p.Hash
	}
	res, err := c.apply(ctx, p.Change, p.prep, opts)
	c.core.notifyApplied(ctx, p.Change.Kind(), res, err)
	return res, err
}

// apply locks the library, checks the plan (prep, nil to plan now) is still the one
// expected, and applies it.
func (c *changes) apply(ctx context.Context, ch Change, prep *prepared, opts ApplyOpts) (OpResult, error) {
	if prep == nil || !prep.nolock {
		var unlock func()
		var err error
		ctx, unlock, err = c.core.ops.Lock(ctx, string(ch.Kind()), !opts.NoWait, opts.OnWait)
		if err != nil {
			return OpResult{}, err
		}
		defer unlock()
	}
	if prep != nil {
		// the library as it was planned from: the plan holds
		fp, err := c.core.env.Storage.Data.Fingerprint(prep.tables...)
		if err != nil {
			return OpResult{}, err
		}
		if fp != prep.plan.fp {
			prep = nil
		}
	}
	if prep == nil {
		if f, ok := ch.(interface{ forApply() Change }); ok {
			ch = f.forApply()
		}
		var err error
		if prep, err = c.prepare(ctx, ch); err != nil {
			return OpResult{}, err
		}
	}
	p := prep.plan
	if opts.Expect != "" && p.Hash != opts.Expect {
		return OpResult{}, &PlanChangedError{Plan: p}
	}
	if p.Nothing {
		return OpResult{}, ErrNothingToDo
	}
	if prep.refuse != nil {
		if err := prep.refuse(opts.Force); err != nil {
			return OpResult{}, &RefusedError{Reasons: p.Blocked, err: err}
		}
	} else if len(p.Blocked) != 0 && !(opts.Force && p.Forceable) {
		return OpResult{}, &RefusedError{Reasons: p.Blocked}
	}
	res := OpResult{Kind: p.Kind, Summary: p.Summary, SummaryCode: p.SummaryCode, SummaryArgs: p.SummaryArgs, SummaryRefs: p.SummaryRefs}
	err := prep.apply(ctx, opts, &res)
	texts := make([]Text, 0, len(res.Lines))
	for _, l := range res.Lines {
		texts = append(texts, Text{l.Code, l.Args})
	}
	if refs, rerr := c.core.refsOfTexts(texts); rerr == nil {
		res.Refs = refs
	}
	return res, err
}

// journaled runs do as one library operation of the journal kind ("mangal library undo"
// undoes it), filling res's operation and snapshot.
func (c *Core) journaled(ctx context.Context, kind, summary string, res *OpResult, do func(library.Journal) error) error {
	// the plan's summary keeps its code in the journal
	var code Text
	if summary == res.Summary {
		code = Text{res.SummaryCode, res.SummaryArgs}
	}
	return c.journaledText(ctx, kind, summary, code, res, do)
}

// journaledText is journaled with the summary's code ("" none).
func (c *Core) journaledText(ctx context.Context, kind, summary string, code Text, res *OpResult, do func(library.Journal) error) error {
	info, err := c.ops.RunText(ctx, kind, summary, code, func(j library.Journal) error {
		err := do(j)
		// the journal says what was done (SetSummary), so does the result
		if op, ok := j.(*storage.Op); ok && op.Summary != res.Summary {
			res.Summary, res.SummaryCode, res.SummaryArgs, res.SummaryRefs = op.Summary, op.SummaryCode, op.SummaryArgs, nil
			if refs, err := c.refsOf(op.SummaryArgs); err == nil {
				res.SummaryRefs = refs
			}
		}
		return err
	})
	res.OpID, res.Snapshot = info.ID, info.Snapshot
	return err
}

// line tells opts and res a line done.
func (o ApplyOpts) line(res *OpResult, text string, warn bool) {
	o.lineOf(res, Line{Text: text, Warn: warn})
}

// lineMsg tells opts and res a line done, as a code.
func (o ApplyOpts) lineMsg(res *OpResult, m i18n.Msg, warn bool) {
	o.lineOf(res, Line{Text: m.String(), Code: m.Code, Args: m.Args, Warn: warn})
}

func (o ApplyOpts) lineOf(res *OpResult, l Line) {
	res.Lines = append(res.Lines, l)
	if o.OnLine != nil {
		o.OnLine(l)
	}
}

// report reports p to the ctx (progress.Report).
func report(ctx context.Context, p library.Progress) { progress.Report(ctx, p) }

// Text is a text as a code of the wording dictionary (i18n/en.json): Code and Args ("n"
// the plural count).
type Text struct {
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

func (t Text) String() string { return i18n.Text(t.Code, t.Args) }

// say sets the plan's summary.
func (p *Plan) say(t Text) {
	p.Summary, p.SummaryCode, p.SummaryArgs = t.String(), t.Code, t.Args
}

// planTexts are a plan's warnings or blocked reasons, in English and as codes.
type planTexts struct {
	en    []string
	codes []Text
}

func (ts *planTexts) add(code string, args map[string]string) {
	t := Text{code, args}
	ts.en, ts.codes = append(ts.en, t.String()), append(ts.codes, t)
}

// msgs adds texts that are codes already (a library plan's Texts).
func (ts *planTexts) msgs(ms ...i18n.Msg) {
	for _, m := range ms {
		ts.add(m.Code, m.Args)
	}
}

// plain is a text that has no code (an error's).
func (ts *planTexts) plain(s string) {
	ts.en, ts.codes = append(ts.en, s), append(ts.codes, Text{})
}

// refArgs are the args of a text that name a library manga by its id.
var refArgs = []string{"manga", "keep", "other"}

// refsOf are the references of the library mangas args name (refArgs), the ones there.
func (c *Core) refsOf(args map[string]string) ([]storage.MangaRef, error) {
	var out []storage.MangaRef
	for _, k := range refArgs {
		// the id, or a reference as it prints ("#11 slug")
		v, _, _ := strings.Cut(strings.TrimPrefix(args[k], "#"), " ")
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			continue
		}
		m, ok, err := c.env.Storage.Library().MangaByID(id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, m.Ref())
		}
	}
	return out, nil
}

// SummaryRefs are the references of the library mangas a summary's args name (refArgs),
// none when they can't be read.
func (c *Core) SummaryRefs(args map[string]string) []storage.MangaRef {
	refs, _ := c.refsOf(args)
	return refs
}

// refsOfTexts are the references of the library mangas the texts' args name, each once.
func (c *Core) refsOfTexts(ts []Text) ([]storage.MangaRef, error) {
	var out []storage.MangaRef
	seen := map[int64]bool{}
	for _, t := range ts {
		refs, err := c.refsOf(t.Args)
		if err != nil {
			return nil, err
		}
		for _, r := range refs {
			if !seen[r.ID] {
				seen[r.ID] = true
				out = append(out, r)
			}
		}
	}
	return out, nil
}
