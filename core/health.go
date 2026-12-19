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
	"github.com/luevano/mangal/v5/i18n"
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
func gone(f health.Finding, code string, args map[string]string) *prepared {
	msg := Text{Code: code, Args: args}
	res := health.FixResult{Key: f.Key, Kind: f.Fix.Action.Kind, Plan: []string{}, Nothing: true, Message: msg.String(), MessageCode: code, MessageArgs: args}
	return &prepared{plan: Plan{Lines: []string{msg.String()}, LineCodes: []Text{msg}, Nothing: true, Detail: res}, tables: libraryTables}
}

func (r HealthFixReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	p, err := r.planFix(ctx, c)
	if err != nil {
		return nil, err
	}
	// the fix's plan lines as the plan's codes
	if fix, ok := p.plan.Detail.(health.FixResult); ok && fix.PlanCodes == nil && len(fix.Plan) != 0 && len(p.plan.LineCodes) == len(fix.Plan) {
		for _, l := range p.plan.LineCodes {
			fix.PlanCodes = append(fix.PlanCodes, i18n.Msg(l))
		}
		p.plan.Detail = fix
	}
	return p, nil
}

func (r HealthFixReq) planFix(ctx context.Context, c *Core) (*prepared, error) {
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
		return r.wrap(ctx, c, RenameReq{Paths: a.Paths, Cached: true}, "health.nothing.rename", func(res OpResult) Text {
			renamed, _ := res.Detail.(RenameResult)
			if renamed.Failed != 0 {
				return Text{"health.done.renamed_skipped", map[string]string{"n": strconv.Itoa(renamed.Folders), "skipped": strconv.Itoa(renamed.Failed)}}
			}
			return Text{"health.done.renamed", map[string]string{"n": strconv.Itoa(renamed.Folders)}}
		})
	case health.ActionMerge:
		return r.planMerge(ctx, c)
	case health.ActionEmptyTrash:
		return r.wrap(ctx, c, EmptyTrashReq{}, "health.nothing.trash_empty", func(OpResult) Text { return Text{Code: "health.done.trash_emptied"} })
	case health.ActionUseVersion:
		return r.planUseVersion(ctx, c)
	case health.ActionVersionFiles:
		m, ok, err := existing(c, a.Manga)
		if err != nil || !ok {
			if err != nil {
				return nil, err
			}
			return gone(f, "health.nothing.manga_gone", map[string]string{"manga": strconv.FormatInt(a.Manga, 10)}), nil
		}
		if r.Choice != "" && r.Choice != health.ChoiceDelete && r.Choice != health.ChoiceRestore {
			return nil, fmt.Errorf("%w: %s or %s", health.ErrChoice, health.ChoiceRestore, health.ChoiceDelete)
		}
		del := r.Choice == health.ChoiceDelete
		return r.wrap(ctx, c, VersionFilesReq{Manga: m.ID, Files: a.Paths, Delete: del}, "health.nothing.any", func(OpResult) Text {
			if del {
				return Text{"health.done.versions_trashed", map[string]string{"title": m.Title}}
			}
			return Text{"health.done.versions_restored", map[string]string{"title": m.Title}}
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
		return gone(r.Finding, "health.nothing.manga_gone", map[string]string{"manga": strconv.FormatInt(a.Manga, 10)}), nil
	}
	dl, err := c.mangaDownload(m, a.Paths[0])
	if errors.Is(err, ErrNotFound) {
		return gone(r.Finding, "health.nothing.chapter_gone", nil), nil
	} else if err != nil {
		return nil, err
	}
	if dl.Gone.IsZero() {
		return gone(r.Finding, "health.nothing.file_back", nil), nil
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
	return r.wrap(ctx, c, req, "health.nothing.any", func(OpResult) Text {
		if req.AllVersions {
			return Text{"health.done.versions_deleted", map[string]string{"chapter": number}}
		}
		return Text{"health.done.file_again", map[string]string{"chapter": number}}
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
		return gone(r.Finding, "health.nothing.manga_gone", map[string]string{"manga": strconv.FormatInt(a.Manga, 10)}), nil
	}
	return r.wrap(ctx, c, LinkReq{Manga: m.ID, Links: library.Links{a.Source: id}}, "health.nothing.change", func(OpResult) Text {
		return Text{"health.done.bound", map[string]string{"title": m.Title, "site": client.SourceName(a.Source), "id": id}}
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
		return gone(r.Finding, "health.nothing.mark", nil), nil
	}
	return r.wrap(ctx, c, MarkReq{Mangas: have}, "health.nothing.mark", func(res OpResult) Text {
		marked, _ := res.Detail.(library.MarkResult)
		if len(have) == 1 && len(marked.Marked) == 1 {
			return Text{"health.done.marker_one", map[string]string{"title": title}}
		}
		return Text{"health.done.markers", map[string]string{"n": strconv.Itoa(len(marked.Marked))}}
	})
}

func (r HealthFixReq) planForget(ctx context.Context, c *Core) (*prepared, error) {
	a := r.Finding.Fix.Action
	m, ok, err := existing(c, a.Manga)
	if err != nil {
		return nil, err
	}
	if !ok {
		return gone(r.Finding, "health.nothing.manga_gone", map[string]string{"manga": strconv.FormatInt(a.Manga, 10)}), nil
	}
	return r.wrap(ctx, c, ForgetReq{Mangas: []int64{m.ID}}, "health.nothing.any", func(OpResult) Text {
		return Text{"health.done.forgot", map[string]string{"title": m.Title}}
	})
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
		return gone(r.Finding, "health.nothing.merge", nil), nil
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
	return r.wrap(ctx, c, MergeReq{Keep: keep.ID, Other: other.ID}, "health.nothing.any", func(OpResult) Text {
		return Text{"health.done.merged", map[string]string{"other": other.Title, "keep": keep.Title}}
	})
}

// wrap plans inner as the finding's fix: nothing is the code of the plan's message when
// there's nothing to do, done the message of the fix applied.
func (r HealthFixReq) wrap(ctx context.Context, c *Core, inner Change, nothing string, done func(res OpResult) Text) (*prepared, error) {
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
		fix.Message, fix.MessageCode = i18n.T(nothing, nil), nothing
	}
	wrapped := *p
	wrapped.plan.Detail = fix
	if p.apply != nil {
		wrapped.apply = func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			if err := p.apply(ctx, opts, res); err != nil {
				return err
			}
			msg := done(*res)
			fix.Applied, fix.Message, fix.MessageCode, fix.MessageArgs, fix.Snapshot = true, msg.String(), msg.Code, msg.Args, res.Snapshot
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
		return gone(r.Finding, "health.nothing.have_provider", nil), nil
	}
	return r.wrap(ctx, c, req, "health.nothing.link", func(res OpResult) Text {
		n, _ := res.Detail.(int)
		return Text{"health.done.linked_mangadex", map[string]string{"n": strconv.Itoa(n)}}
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
	var lines planTexts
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
			lines.msgs(lp.Texts()...)
		}
	}
	detail, err := json.Marshal(details)
	if err != nil {
		return nil, err
	}
	fix := health.FixResult{Key: f.Key, Kind: health.ActionBackups, Plan: lines.en, Change: string(KindLink), Detail: detail}
	if len(plans) == 0 {
		return gone(f, "health.nothing.set", nil), nil
	}
	sum := Text{"plan.summary.backups", map[string]string{"n": strconv.Itoa(len(plans))}}
	if len(plans) == 1 {
		sum = Text{"plan.summary.backups_one", map[string]string{"manga": strconv.FormatInt(plans[0].Manga().ID, 10), "title": plans[0].Manga().Title}}
	}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: fix},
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
			msg := Text{"health.done.set", map[string]string{"summary_code": sum.Code}}
			for k, v := range sum.Args {
				msg.Args[k] = v
			}
			fix.Applied, fix.Message, fix.MessageCode, fix.MessageArgs, fix.Snapshot = true, msg.String(), msg.Code, msg.Args, res.Snapshot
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
	var line Text
	var apply func(ctx context.Context) (Text, error)
	switch a.Kind {
	case health.ActionResume:
		w, err := m.Get(ctx, a.Watch)
		if err != nil {
			return nil, err
		}
		if w.Enabled {
			msg := Text{Code: "health.nothing.watch_enabled", Args: map[string]string{"watch": strconv.FormatInt(w.ID, 10)}}
			fix.Plan, fix.Nothing, fix.Message, fix.MessageCode, fix.MessageArgs = []string{}, true, msg.String(), msg.Code, msg.Args
			return &prepared{plan: Plan{Lines: []string{fix.Message}, LineCodes: []Text{msg}, Nothing: true, Detail: fix}, tables: watchTables, nolock: true}, nil
		}
		fix.Watch = &health.FixWatch{ID: w.ID, Title: w.Title, Provider: w.Provider, MangaID: w.MangaID, Hold: w.Hold}
		line = Text{"health.watch_fix.resume", wargs(w)}
		apply = func(ctx context.Context) (Text, error) {
			if _, err := m.SetEnabled(ctx, w.ID, true); err != nil {
				return Text{}, err
			}
			return Text{"health.done.resumed", map[string]string{"title": w.Title}}, nil
		}
	case health.ActionHold:
		w, err := m.Get(ctx, a.Watch)
		if err != nil {
			return nil, err
		}
		fix.Watch = &health.FixWatch{ID: w.ID, Title: w.Title, Provider: w.Provider, MangaID: w.MangaID, Mark: a.Mark, Hold: w.Hold}
		args := wargs(w)
		args["hold"] = a.Mark
		switch a.Mark {
		case "":
			line = Text{"health.watch_fix.clear", args}
		case watch.MarkProvider:
			line = Text{"health.watch_fix.needs_provider", args}
		case w.Hold:
			line = Text{"health.watch_fix.keep_hold", args}
		default:
			line = Text{"health.watch_fix.hold", args}
		}
		apply = func(ctx context.Context) (Text, error) {
			// one on hold already got its last chapters
			res, err := m.Hold(ctx, watch.HoldOptions{Watch: w.ID, Mark: a.Mark, Reason: a.Reason, NoCheck: w.Hold != ""})
			if err != nil {
				return Text{}, err
			}
			// shortcut: the check's outcome is a {more} arg glued from its own messages
			// (as A2's), whole messages per variant if a language needs them
			var more string
			if res.Check != nil && res.Check.NewChapters > 0 {
				more = i18n.N("health.done.part.got_first", res.Check.NewChapters, nil)
			}
			if res.CheckError != "" {
				more += i18n.T("health.done.part.check_failed", map[string]string{"error": res.CheckError})
			}
			msg := Text{"health.done.cleared", map[string]string{"title": w.Title, "hold": a.Mark, "more": more}}
			switch a.Mark {
			case "":
			case watch.MarkProvider:
				msg.Code = "health.done.needs_provider"
			default:
				msg.Code = "health.done.hold"
			}
			return msg, nil
		}
	default:
		fix.Watch = &health.FixWatch{Title: f.Subject.Name, Provider: a.Provider, MangaID: a.MangaID}
		line = Text{"health.watch_fix.watch", map[string]string{"title": f.Subject.Name, "provider": a.Provider, "id": a.MangaID}}
		apply = func(ctx context.Context) (Text, error) {
			w, err := m.Add(ctx, watch.AddOptions{Provider: a.Provider, MangaID: a.MangaID})
			if err != nil {
				return Text{}, err
			}
			return Text{"health.done.watching", wargs(w)}, nil
		}
	}
	fix.Plan = []string{line.String()}
	return &prepared{
		plan:   Plan{Summary: fix.Plan[0], SummaryCode: line.Code, SummaryArgs: line.Args, Lines: fix.Plan, LineCodes: []Text{line}, Detail: fix},
		tables: watchTables,
		nolock: true,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			msg, err := apply(ctx)
			if err != nil {
				return err
			}
			fix.Applied, fix.Message, fix.MessageCode, fix.MessageArgs = true, msg.String(), msg.Code, msg.Args
			res.Detail = fix
			return nil
		},
	}, nil
}

// wargs are a watch fix's line args.
func wargs(w watch.Watch) map[string]string {
	return map[string]string{"watch": strconv.FormatInt(w.ID, 10), "title": w.Title, "provider": w.Provider}
}
