package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// KindHealthFix is a health finding's fix.
const KindHealthFix Kind = "health-fix"

// HealthFixReq applies the fix of a health finding (its Fix.Action) as the change it maps
// to: a link or pick is a LinkReq (Choice: the id, when there are several), mark a
// MarkReq, forget a ForgetReq, rename a RenameReq of its paths (cached metadata), merge a
// MergeReq (Choice: the library manga to keep, the suggested one by default), empty-trash
// an EmptyTrashReq, backups links (journaled as a LinkReq) the backup ids still missing
// (a summary's: each item's); resume and watch change the watches. A scan isn't a change
// (*health.NotFixableError). Plan.Detail and OpResult.Detail are a health.FixResult.
type HealthFixReq struct {
	Finding health.Finding `json:"finding"`
	Choice  string         `json:"choice,omitempty"`
}

func (HealthFixReq) Kind() Kind { return KindHealthFix }

// gone is a fix with nothing to do any more.
func gone(f health.Finding, msg string) *prepared {
	res := health.FixResult{Key: f.Key, Kind: f.Fix.Action.Kind, Plan: []string{}, Nothing: true, Message: msg}
	return &prepared{plan: Plan{Lines: []string{msg}, Nothing: true, Detail: res}, tables: libraryTables}
}

func (r HealthFixReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	f := r.Finding
	a := f.Fix.Action
	if a == nil {
		return nil, &health.NotFixableError{Steps: f.Fix.Steps}
	}
	switch a.Kind {
	case health.ActionLink, health.ActionPick:
		return r.planLink(ctx, c)
	case health.ActionResume, health.ActionWatch, health.ActionHold:
		return r.planWatch(ctx, c)
	case health.ActionBackups:
		return r.planBackups(ctx, c)
	case health.ActionSources:
		return r.planSources(ctx, c)
	case health.ActionMark:
		return r.planMark(ctx, c)
	case health.ActionForget:
		return r.planForget(ctx, c)
	case health.ActionRename:
		return r.wrap(ctx, c, RenameReq{Paths: a.Paths, Cached: true}, "nothing to rename any more", func(res OpResult) string {
			renamed, _ := res.Detail.(RenameResult)
			msg := "renamed " + stringutil.Quantify(renamed.Folders, "folder", "folders")
			if renamed.Failed != 0 {
				msg += fmt.Sprintf(", %d skipped (the rename plan says why)", renamed.Failed)
			}
			return msg
		})
	case health.ActionMerge:
		return r.planMerge(ctx, c)
	case health.ActionEmptyTrash:
		return r.wrap(ctx, c, EmptyTrashReq{}, "the trash is empty", func(OpResult) string { return "trash emptied" })
	case health.ActionUseVersion:
		return r.planUseVersion(ctx, c)
	case health.ActionVersionFiles:
		m, ok, err := existing(c, a.Manga)
		if err != nil || !ok {
			if err != nil {
				return nil, err
			}
			return gone(f, fmt.Sprintf("library manga %d is gone", a.Manga)), nil
		}
		if r.Choice != "" && r.Choice != health.ChoiceDelete && r.Choice != health.ChoiceRestore {
			return nil, fmt.Errorf("%w: %s or %s", health.ErrChoice, health.ChoiceRestore, health.ChoiceDelete)
		}
		del := r.Choice == health.ChoiceDelete
		return r.wrap(ctx, c, VersionFilesReq{Manga: m.ID, Files: a.Paths, Delete: del}, nothingToDo, func(OpResult) string {
			if del {
				return "trashed the .versions/ files of " + m.Title
			}
			return "brought back the .versions/ files of " + m.Title
		})
	default:
		return nil, &health.NotFixableError{Kind: a.Kind, Steps: f.Fix.Steps}
	}
}

// planUseVersion makes one of the versions of a chapter whose file is gone take its
// place (the delete's takeover: the newest by default), or deletes them all ("all").
func (r HealthFixReq) planUseVersion(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	m, ok, err := existing(c, a.Manga)
	if err != nil {
		return nil, err
	}
	if !ok || len(a.Paths) == 0 {
		return gone(r.Finding, fmt.Sprintf("library manga %d is gone", a.Manga)), nil
	}
	dl, err := c.mangaDownload(m, a.Paths[0])
	if errors.Is(err, ErrNotFound) {
		return gone(r.Finding, "the chapter is gone"), nil
	} else if err != nil {
		return nil, err
	}
	if dl.Gone.IsZero() {
		return gone(r.Finding, "its file is back"), nil
	}
	req := DeleteReq{Manga: m.ID, Chapter: dl.Path}
	switch {
	case r.Choice == health.ChoiceAllVersions:
		req.AllVersions = true
	case r.Choice != "":
		if !slices.Contains(a.IDs, r.Choice) {
			return nil, fmt.Errorf("%w: one of %s, or %s", health.ErrChoice, strings.Join(a.IDs, ", "), health.ChoiceAllVersions)
		}
		req.Version, _ = strconv.ParseInt(r.Choice, 10, 64)
	}
	number := stringutil.FormatFloat32(dl.Chapter)
	return r.wrap(ctx, c, req, nothingToDo, func(OpResult) string {
		if req.AllVersions {
			return fmt.Sprintf("deleted chapter %s's versions", number)
		}
		return fmt.Sprintf("chapter %s has a file again", number)
	})
}

// existing is the library manga, false when it's gone.
func existing(c *Core, id int64) (storage.Manga, bool, error) {
	m, err := c.manga(id)
	if errors.Is(err, ErrNotFound) {
		return m, false, nil
	}
	return m, err == nil, err
}

func (r HealthFixReq) planLink(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	id := r.Choice
	switch {
	case id == "" && len(a.IDs) == 1:
		id = a.IDs[0]
	case id == "":
		return nil, fmt.Errorf("%w: choose one of %s", health.ErrChoice, strings.Join(a.IDs, ", "))
	case !slices.Contains(a.IDs, id):
		return nil, fmt.Errorf("%w: %s isn't one of %s", health.ErrChoice, id, strings.Join(a.IDs, ", "))
	}
	m, ok, err := existing(c, a.Manga)
	if err != nil {
		return nil, err
	}
	if !ok {
		return gone(r.Finding, fmt.Sprintf("library manga %d is gone", a.Manga)), nil
	}
	return r.wrap(ctx, c, LinkReq{Manga: m.ID, Links: library.Links{a.Source: id}}, "nothing to change", func(OpResult) string {
		return fmt.Sprintf("linked %s to %s %s", m.Title, client.SourceName(a.Source), id)
	})
}

func (r HealthFixReq) planMark(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	ids := a.Mangas
	if a.Manga != 0 {
		ids = []int64{a.Manga}
	}
	var have []int64
	var title string
	for _, id := range ids {
		m, ok, err := existing(c, id)
		if err != nil {
			return nil, err
		}
		if ok {
			have, title = append(have, id), m.Title
		}
	}
	if len(have) == 0 {
		return gone(r.Finding, "nothing to mark any more"), nil
	}
	return r.wrap(ctx, c, MarkReq{Mangas: have}, "nothing to mark any more", func(res OpResult) string {
		marked, _ := res.Detail.(library.MarkResult)
		if len(have) == 1 && len(marked.Marked) == 1 {
			return "marked " + title
		}
		return "marked " + stringutil.Quantify(len(marked.Marked), "folder", "folders")
	})
}

func (r HealthFixReq) planForget(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	m, ok, err := existing(c, a.Manga)
	if err != nil {
		return nil, err
	}
	if !ok {
		return gone(r.Finding, fmt.Sprintf("library manga %d is gone", a.Manga)), nil
	}
	return r.wrap(ctx, c, ForgetReq{Mangas: []int64{m.ID}}, nothingToDo, func(OpResult) string { return "forgot " + m.Title })
}

func (r HealthFixReq) planMerge(ctx context.Context, c *Core) (*prepared, error) {
	var mangas []storage.Manga
	for _, id := range r.Finding.Fix.Action.Mangas {
		m, ok, err := existing(c, id)
		if err != nil {
			return nil, err
		}
		if ok {
			mangas = append(mangas, m)
		}
	}
	if len(mangas) < 2 {
		return gone(r.Finding, "nothing to merge any more"), nil
	}
	keep := mangas[0]
	if r.Choice != "" {
		i := slices.IndexFunc(mangas, func(m storage.Manga) bool { return strconv.FormatInt(m.ID, 10) == r.Choice })
		if i < 0 {
			return nil, fmt.Errorf("%w: keep one of %s", health.ErrChoice, mangaIDs(mangas))
		}
		keep = mangas[i]
	}
	other := mangas[0]
	if other.ID == keep.ID {
		other = mangas[1]
	}
	return r.wrap(ctx, c, MergeReq{Keep: keep.ID, Other: other.ID}, nothingToDo, func(OpResult) string {
		return fmt.Sprintf("merged %s into %s", other.Title, keep.Title)
	})
}

const nothingToDo = "nothing to do any more"

// wrap plans inner as the finding's fix: nothing is the plan's message when there's
// nothing to do, done the message of the fix applied.
func (r HealthFixReq) wrap(ctx context.Context, c *Core, inner Change, nothing string, done func(res OpResult) string) (*prepared, error) {
	f := r.Finding
	p, err := inner.plan(ctx, c)
	if err != nil {
		return nil, err
	}
	detail, err := json.Marshal(p.plan.Detail)
	if err != nil {
		return nil, err
	}
	fix := health.FixResult{Key: f.Key, Kind: f.Fix.Action.Kind, Plan: p.plan.Lines, Nothing: p.plan.Nothing, Change: string(inner.Kind()), Detail: detail}
	if fix.Plan == nil {
		fix.Plan = []string{}
	}
	if fix.Nothing {
		fix.Message = nothing
	}
	wrapped := *p
	wrapped.plan.Detail = fix
	if p.apply != nil {
		wrapped.apply = func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			if err := p.apply(ctx, opts, res); err != nil {
				return err
			}
			fix.Applied, fix.Message, fix.Snapshot = true, done(*res), res.Snapshot
			res.Detail = fix
			return nil
		}
	}
	return &wrapped, nil
}

// planSources links the library manga (a pick's: the candidate chosen), or the
// summary's, to its MangaDex manga by AniList id: a SourcesReq of those still without a
// source.
func (r HealthFixReq) planSources(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	ids := a.Mangas
	if a.Manga != 0 {
		ids = []int64{a.Manga}
	}
	req := SourcesReq{}
	if len(a.IDs) != 0 {
		req.Choice = r.Choice
		switch {
		case req.Choice == "" && len(a.IDs) == 1:
			req.Choice = a.IDs[0]
		case req.Choice == "":
			return nil, fmt.Errorf("%w: choose one of %s", health.ErrChoice, strings.Join(a.IDs, ", "))
		case !slices.Contains(a.IDs, req.Choice):
			return nil, fmt.Errorf("%w: %s isn't one of %s", health.ErrChoice, req.Choice, strings.Join(a.IDs, ", "))
		}
	}
	for _, id := range ids {
		m, ok, err := existing(c, id)
		if err != nil {
			return nil, err
		}
		if ok && len(m.Sources) == 0 {
			req.Mangas = append(req.Mangas, id)
		}
	}
	if len(req.Mangas) == 0 {
		return gone(r.Finding, "they have a source already, or are gone"), nil
	}
	return r.wrap(ctx, c, req, "nothing to link any more", func(res OpResult) string {
		n, _ := res.Detail.(int)
		return "linked " + stringutil.Quantify(n, "manga", "mangas") + " to MangaDex"
	})
}

// planBackups gives the library manga, or each of the summary's items, the backup links
// it still has no id of: one journaled link.
func (r HealthFixReq) planBackups(ctx context.Context, c *Core) (*prepared, error) {
	f := r.Finding
	todo := []health.Action{*f.Fix.Action}
	if len(f.Items) != 0 {
		todo = nil
		for _, item := range f.Items {
			if a := item.Fix.Action; a != nil && a.Kind == health.ActionBackups && a.Manga != 0 {
				todo = append(todo, *a)
			}
		}
	}
	linker, err := c.linker(ctx)
	if err != nil {
		return nil, err
	}
	var plans []library.LinkPlan
	var details []LinkDetail
	var lines []string
	for _, a := range todo {
		m, err := c.manga(a.Manga)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		info, err := linker.LinkInfo(m)
		if err != nil {
			return nil, err
		}
		links := library.Links{}
		for code, id := range a.Links {
			// one linked meanwhile keeps its id
			if id != "" && !info.Source(code).Linked() {
				links[code] = id
			}
		}
		if len(links) == 0 {
			continue
		}
		lp, err := linker.PlanLinks(ctx, m, links, library.PlanOptions{NoImplied: true})
		if err != nil {
			return nil, err
		}
		if len(lp.Changes) != 0 {
			plans = append(plans, lp)
			details = append(details, LinkDetail{Plan: lp})
			lines = append(lines, lp.Lines()...)
		}
	}
	detail, err := json.Marshal(details)
	if err != nil {
		return nil, err
	}
	fix := health.FixResult{Key: f.Key, Kind: health.ActionBackups, Plan: lines, Change: string(KindLink), Detail: detail}
	if len(plans) == 0 {
		return gone(f, "nothing to set any more"), nil
	}
	sum := Text{"plan.summary.backups", map[string]string{"n": strconv.Itoa(len(plans))}}
	if len(plans) == 1 {
		sum = Text{"plan.summary.backups_one", map[string]string{"manga": strconv.FormatInt(plans[0].Manga().ID, 10), "title": plans[0].Manga().Title}}
	}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Detail: fix},
		tables: libraryTables,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			err := c.journaled(ctx, "link", summary, res, func(j library.Journal) error {
				linker.Journal = j
				for i, lp := range plans {
					report(ctx, library.Progress{Message: "linking", Done: i + 1, Total: len(plans), Item: lp.Manga().Title})
					if err := linker.ApplyLinksContext(ctx, lp, library.LinkOptions{}); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
			fix.Applied, fix.Message, fix.Snapshot = true, "set the "+summary, res.Snapshot
			res.Detail = fix
			return nil
		},
	}, nil
}

func mangaIDs(mangas []storage.Manga) string {
	ids := make([]string, len(mangas))
	for i, m := range mangas {
		ids[i] = strconv.FormatInt(m.ID, 10)
	}
	return strings.Join(ids, ", ")
}

// planWatch is a resume or a watch: changes of the watches, not the library.
func (r HealthFixReq) planWatch(ctx context.Context, c *Core) (*prepared, error) {
	f := r.Finding
	a := f.Fix.Action
	m, err := c.env.Watches(ctx)
	if err != nil {
		return nil, err
	}
	fix := health.FixResult{Key: f.Key, Kind: a.Kind}
	var apply func(ctx context.Context) (string, error)
	switch a.Kind {
	case health.ActionResume:
		w, err := m.Get(ctx, a.Watch)
		if err != nil {
			return nil, err
		}
		if w.Enabled {
			fix.Plan, fix.Nothing, fix.Message = []string{}, true, fmt.Sprintf("watch %d is enabled", w.ID)
			return &prepared{plan: Plan{Lines: []string{fix.Message}, Nothing: true, Detail: fix}, tables: watchTables, nolock: true}, nil
		}
		fix.Watch = &health.FixWatch{ID: w.ID, Title: w.Title, Provider: w.Provider, MangaID: w.MangaID, Hold: w.Hold}
		fix.Plan = []string{fmt.Sprintf("resume watch %d %s (%s)", w.ID, w.Title, w.Provider)}
		apply = func(ctx context.Context) (string, error) {
			if _, err := m.SetEnabled(ctx, w.ID, true); err != nil {
				return "", err
			}
			return "resumed " + w.Title, nil
		}
	case health.ActionHold:
		w, err := m.Get(ctx, a.Watch)
		if err != nil {
			return nil, err
		}
		fix.Watch = &health.FixWatch{ID: w.ID, Title: w.Title, Provider: w.Provider, MangaID: w.MangaID, Mark: a.Mark, Hold: w.Hold}
		switch a.Mark {
		case "":
			fix.Plan = []string{fmt.Sprintf("clear the marks of watch %d %s (%s): it resumes", w.ID, w.Title, w.Provider)}
		case watch.MarkProvider:
			fix.Plan = []string{fmt.Sprintf("mark watch %d %s (%s) as needing a new provider: not checked until re-linked", w.ID, w.Title, w.Provider)}
		case w.Hold:
			fix.Plan = []string{fmt.Sprintf("keep watch %d %s (%s) on hold (%s): its own hold is cleared", w.ID, w.Title, w.Provider, a.Mark)}
		default:
			fix.Plan = []string{fmt.Sprintf("put watch %d %s (%s) on hold (%s): checked once more, then paused", w.ID, w.Title, w.Provider, a.Mark)}
		}
		apply = func(ctx context.Context) (string, error) {
			// one on hold already got its last chapters
			res, err := m.Hold(ctx, watch.HoldOptions{Watch: w.ID, Mark: a.Mark, Reason: a.Reason, NoCheck: w.Hold != ""})
			if err != nil {
				return "", err
			}
			msg := "cleared the marks of " + w.Title
			switch a.Mark {
			case "":
			case watch.MarkProvider:
				msg = w.Title + " needs a new provider"
			default:
				msg = fmt.Sprintf("%s is on hold (%s)", w.Title, a.Mark)
			}
			if res.Check != nil && res.Check.NewChapters > 0 {
				msg += fmt.Sprintf(", got %s first", stringutil.Quantify(res.Check.NewChapters, "new chapter", "new chapters"))
			}
			if res.CheckError != "" {
				msg += " (the check before failed: " + res.CheckError + ")"
			}
			return msg, nil
		}
	default:
		fix.Watch = &health.FixWatch{Title: f.Subject.Name, Provider: a.Provider, MangaID: a.MangaID}
		fix.Plan = []string{fmt.Sprintf("watch %s on %s (id %s): its first check downloads the chapters after the library's last", f.Subject.Name, a.Provider, a.MangaID)}
		apply = func(ctx context.Context) (string, error) {
			w, err := m.Add(ctx, watch.AddOptions{Provider: a.Provider, MangaID: a.MangaID})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("watching %s on %s (watch %d)", w.Title, w.Provider, w.ID), nil
		}
	}
	return &prepared{
		plan:   Plan{Summary: fix.Plan[0], Lines: fix.Plan, Detail: fix},
		tables: watchTables,
		nolock: true,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			msg, err := apply(ctx)
			if err != nil {
				return err
			}
			fix.Applied, fix.Message = true, msg
			res.Detail = fix
			return nil
		},
	}, nil
}
