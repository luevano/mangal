package serve

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// What `confirm` has to say to apply an irreversible change, or to force an undo.
const (
	ConfirmEmptyTrash = "empty-trash"
	ConfirmForceUndo  = "force-undo"
)

// applyFields are the plan/apply fields of a change's body.
type applyFields struct {
	expect  *string
	force   *bool
	confirm *string
}

// change plans the change, or with apply applies it: expect (the hash of the plan
// confirmed) is needed, a plan that hashes otherwise now is a 409 plan_changed with the
// new plan; an irreversible plan or a forced undo needs confirm (428).
func (a *API) change(ctx context.Context, ch core.Change, apply bool, f applyFields) (apiv1.ChangeResponse, error) {
	c, err := a.services(ctx)
	if err != nil {
		return apiv1.ChangeResponse{}, err
	}
	if !apply {
		plan, err := c.Changes.Plan(ctx, ch)
		if err != nil {
			return apiv1.ChangeResponse{}, err
		}
		return apiv1.ChangeResponse{Applied: false, Plan: &plan}, nil
	}
	expect, force, confirm := deref(f.expect), deref(f.force), deref(f.confirm)
	if expect == "" {
		return apiv1.ChangeResponse{}, badRequest("expect: apply needs the hash of the plan confirmed (POST without apply plans it)")
	}
	if force && confirm != ConfirmForceUndo {
		return apiv1.ChangeResponse{}, &apiError{status: http.StatusPreconditionRequired, code: CodeConfirm, confirm: ConfirmForceUndo,
			err: fmt.Errorf(`force loses what the plan's blocked reasons say: it needs "confirm": %q`, ConfirmForceUndo)}
	}
	if mayBeIrreversible(ch) {
		plan, err := c.Changes.Plan(ctx, ch)
		if err != nil {
			return apiv1.ChangeResponse{}, err
		}
		if plan.Irreversible && confirm != ConfirmEmptyTrash {
			return apiv1.ChangeResponse{}, &apiError{status: http.StatusPreconditionRequired, code: CodeConfirm, confirm: ConfirmEmptyTrash, plan: &plan,
				err: fmt.Errorf(`this can't be undone: it needs "confirm": %q`, ConfirmEmptyTrash)}
		}
	}
	res, err := c.Changes.Apply(ctx, ch, core.ApplyOpts{Expect: expect, Force: force, NoWait: true})
	if err != nil {
		return apiv1.ChangeResponse{}, err
	}
	resp := apiv1.ChangeResponse{Applied: true, Result: &res}
	if res.OpID != 0 {
		undo := fmt.Sprintf("POST /api/v1/ops/%d/undo (mangal library undo %d)", res.OpID, res.OpID)
		resp.Undo = &undo
	}
	log.Info("%s applied through the API: %s", res.Kind, res.Summary)
	return resp, nil
}

// mayBeIrreversible are the changes whose plan can be irreversible.
func mayBeIrreversible(ch core.Change) bool {
	switch ch.Kind() {
	case core.KindEmptyTrash, core.KindHealthFix:
		return true
	}
	return false
}

func changeResponse(resp apiv1.ChangeResponse, err error) (apiv1.ChangeJSONResponse, error) {
	return apiv1.ChangeJSONResponse(resp), err
}

// MergeLibraryMangas implements apiv1.StrictServerInterface.
func (a *API) MergeLibraryMangas(ctx context.Context, request apiv1.MergeLibraryMangasRequestObject) (apiv1.MergeLibraryMangasResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.MergeReq{Keep: b.Keep, Other: b.Other, Others: deref(b.Others)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.MergeLibraryMangas200JSONResponse{ChangeJSONResponse: resp}, nil
}

// MoveLibraryManga implements apiv1.StrictServerInterface: the provider's manga is found
// by its id (or a search), as `mangal library move` does.
func (a *API) MoveLibraryManga(ctx context.Context, request apiv1.MoveLibraryMangaRequestObject) (apiv1.MoveLibraryMangaResponseObject, error) {
	b := deref(request.Body)
	if deref(b.MangaId) == "" && deref(b.Query) == "" {
		return nil, badRequest("manga_id or query is needed")
	}
	loader, err := a.loader(b.Provider)
	if err != nil {
		return nil, err
	}
	cl, release, err := client.Hold(ctx, loader)
	if err != nil {
		return nil, err
	}
	defer release()
	to, err := selector.Find(ctx, client.Searcher(cl), deref(b.MangaId), deref(b.Query), deref(b.Selector))
	if err != nil {
		return nil, unprocessable(err)
	}
	resp, err := changeResponse(a.change(ctx, core.MoveReq{Manga: b.Manga, Provider: cl.Info(), To: to, Full: deref(b.Full), SourceOnly: deref(b.SourceOnly)},
		deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.MoveLibraryManga200JSONResponse{ChangeJSONResponse: resp}, nil
}

// RetitleLibraryManga implements apiv1.StrictServerInterface: the titles are found as
// `mangal library retitle` finds them.
func (a *API) RetitleLibraryManga(ctx context.Context, request apiv1.RetitleLibraryMangaRequestObject) (apiv1.RetitleLibraryMangaResponseObject, error) {
	b := deref(request.Body)
	if p := deref(b.Provider); p != "" {
		if _, err := a.loader(p); err != nil {
			return nil, err
		}
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	req, err := c.RetitleSource(ctx, request.Id, core.RetitleFrom{Provider: deref(b.Provider), MangaID: deref(b.MangaId), Query: deref(b.Query), Selector: deref(b.Selector)})
	if err != nil {
		if !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrInvalid) {
			err = unprocessable(err)
		}
		return nil, err
	}
	fields := applyFields{b.Expect, b.Force, b.Confirm}
	if b.Paths != nil {
		if req, fields.expect, err = pickedRetitle(ctx, c, req, *b.Paths, deref(b.Expect)); err != nil {
			return nil, err
		}
	}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), fields))
	if err != nil {
		return nil, err
	}
	return apiv1.RetitleLibraryManga200JSONResponse{ChangeJSONResponse: resp}, nil
}

// pickedRetitle is the retitle of only the paths and the hash it applies with: chapters are
// picked in the plan of all of them, so that plan's hash confirms them too. Any other hash
// leaves the whole one, refused with its plan now.
func pickedRetitle(ctx context.Context, c *core.Core, req core.RetitleReq, paths []string, expect string) (core.RetitleReq, *string, error) {
	picked := req
	picked.Paths = paths
	plan, err := c.Changes.Plan(ctx, picked)
	if err != nil || expect == "" || plan.Hash == expect {
		return picked, &expect, err
	}
	all, err := c.Changes.Plan(ctx, req)
	if err != nil || all.Hash != expect {
		return req, &expect, err
	}
	return picked, &plan.Hash, nil
}

// SetLibraryChapterOrigin implements apiv1.StrictServerInterface.
func (a *API) SetLibraryChapterOrigin(ctx context.Context, request apiv1.SetLibraryChapterOriginRequestObject) (apiv1.SetLibraryChapterOriginResponseObject, error) {
	b := deref(request.Body)
	req := core.OriginReq{Manga: request.Id, Provider: b.Provider, MangaID: deref(b.MangaId), Title: deref(b.Title), Query: deref(b.Query),
		Selector: deref(b.Selector), Chapters: deref(b.Chapters), Paths: deref(b.Paths)}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryChapterOrigin200JSONResponse{ChangeJSONResponse: resp}, nil
}

// LinkLibraryManga implements apiv1.StrictServerInterface.
func (a *API) LinkLibraryManga(ctx context.Context, request apiv1.LinkLibraryMangaRequestObject) (apiv1.LinkLibraryMangaResponseObject, error) {
	b := deref(request.Body)
	links := library.Links{}
	for code, id := range b.Links {
		links[lmmeta.IDCode(code)] = id
	}
	resp, err := changeResponse(a.change(ctx, core.LinkReq{Manga: b.Manga, Links: links, Rename: deref(b.Rename), Watches: deref(b.Watches), Primary: lmmeta.IDCode(deref(b.Primary))},
		deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.LinkLibraryManga200JSONResponse{ChangeJSONResponse: resp}, nil
}

// DismissLinkPick implements apiv1.StrictServerInterface.
func (a *API) DismissLinkPick(ctx context.Context, request apiv1.DismissLinkPickRequestObject) (apiv1.DismissLinkPickResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.DismissPickReq{Manga: b.Manga, Source: lmmeta.IDCode(b.Source)},
		deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.DismissLinkPick200JSONResponse{ChangeJSONResponse: resp}, nil
}

// LinkLibrarySources implements apiv1.StrictServerInterface.
func (a *API) LinkLibrarySources(ctx context.Context, request apiv1.LinkLibrarySourcesRequestObject) (apiv1.LinkLibrarySourcesResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.SourcesReq{Mangas: deref(b.Mangas), Choice: deref(b.Choice)},
		deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.LinkLibrarySources200JSONResponse{ChangeJSONResponse: resp}, nil
}

// FillBackupLinks implements apiv1.StrictServerInterface.
func (a *API) FillBackupLinks(ctx context.Context, request apiv1.FillBackupLinksRequestObject) (apiv1.FillBackupLinksResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.BackupsReq{Mangas: deref(b.Mangas), Replace: deref(b.Replace), ReplaceAll: deref(b.ReplaceAll)},
		deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.FillBackupLinks200JSONResponse{ChangeJSONResponse: resp}, nil
}

// MarkLibraryMangas implements apiv1.StrictServerInterface.
func (a *API) MarkLibraryMangas(ctx context.Context, request apiv1.MarkLibraryMangasRequestObject) (apiv1.MarkLibraryMangasResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.MarkReq{Mangas: deref(b.Mangas)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.MarkLibraryMangas200JSONResponse{ChangeJSONResponse: resp}, nil
}

// RewriteLibraryMetadata implements apiv1.StrictServerInterface.
func (a *API) RewriteLibraryMetadata(ctx context.Context, request apiv1.RewriteLibraryMetadataRequestObject) (apiv1.RewriteLibraryMetadataResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.RewriteMetadataReq{Mangas: b.Mangas, Keep: deref(b.Keep)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.RewriteLibraryMetadata200JSONResponse{ChangeJSONResponse: resp}, nil
}

// RenameLibrary implements apiv1.StrictServerInterface.
func (a *API) RenameLibrary(ctx context.Context, request apiv1.RenameLibraryRequestObject) (apiv1.RenameLibraryResponseObject, error) {
	b := deref(request.Body)
	req := core.RenameReq{Refresh: deref(b.Refresh), Chapters: deref(b.Chapters), Fallback: deref(b.Fallback), Cached: deref(b.Cached),
		Paths: deref(b.Paths), Only: deref(b.Only)}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.RenameLibrary200JSONResponse{ChangeJSONResponse: resp}, nil
}

// PreviewLibraryRename implements apiv1.StrictServerInterface.
func (a *API) PreviewLibraryRename(ctx context.Context, request apiv1.PreviewLibraryRenameRequestObject) (apiv1.PreviewLibraryRenameResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	p, err := c.PreviewRename(ctx, deref(b.MangaTemplate), deref(b.FallbackTemplate))
	if err != nil {
		return nil, err
	}
	return apiv1.PreviewLibraryRename200JSONResponse(p), nil
}

// GetRenameReference implements apiv1.StrictServerInterface.
func (a *API) GetRenameReference(context.Context, apiv1.GetRenameReferenceRequestObject) (apiv1.GetRenameReferenceResponseObject, error) {
	return apiv1.GetRenameReference200JSONResponse(core.RenameReference()), nil
}

// ForgetLibraryMangas implements apiv1.StrictServerInterface.
func (a *API) ForgetLibraryMangas(ctx context.Context, request apiv1.ForgetLibraryMangasRequestObject) (apiv1.ForgetLibraryMangasResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.ForgetReq{Mangas: b.Mangas}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.ForgetLibraryMangas200JSONResponse{ChangeJSONResponse: resp}, nil
}

// DeleteLibraryManga implements apiv1.StrictServerInterface.
func (a *API) DeleteLibraryManga(ctx context.Context, request apiv1.DeleteLibraryMangaRequestObject) (apiv1.DeleteLibraryMangaResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.DeleteReq{Manga: b.Manga, Chapter: deref(b.Chapter), Version: deref(b.Version), AllVersions: deref(b.AllVersions)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.DeleteLibraryManga200JSONResponse{ChangeJSONResponse: resp}, nil
}

// EmptyTrash implements apiv1.StrictServerInterface.
func (a *API) EmptyTrash(ctx context.Context, request apiv1.EmptyTrashRequestObject) (apiv1.EmptyTrashResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.EmptyTrashReq{}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.EmptyTrash200JSONResponse{ChangeJSONResponse: resp}, nil
}

// MigrateLibrary implements apiv1.StrictServerInterface.
func (a *API) MigrateLibrary(ctx context.Context, request apiv1.MigrateLibraryRequestObject) (apiv1.MigrateLibraryResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.MigrateReq{}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.MigrateLibrary200JSONResponse{ChangeJSONResponse: resp}, nil
}

// UpgradeLibrary implements apiv1.StrictServerInterface.
func (a *API) UpgradeLibrary(ctx context.Context, request apiv1.UpgradeLibraryRequestObject) (apiv1.UpgradeLibraryResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.UpgradeReq{Manga: deref(b.Manga)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.UpgradeLibrary200JSONResponse{ChangeJSONResponse: resp}, nil
}

// LookupLibraryIDs implements apiv1.StrictServerInterface.
func (a *API) LookupLibraryIDs(ctx context.Context, request apiv1.LookupLibraryIDsRequestObject) (apiv1.LookupLibraryIDsResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.IDLookupReq{Manga: deref(b.Manga), Providers: deref(b.Providers)}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.LookupLibraryIDs200JSONResponse{ChangeJSONResponse: resp}, nil
}

// UndoOp implements apiv1.StrictServerInterface.
func (a *API) UndoOp(ctx context.Context, request apiv1.UndoOpRequestObject) (apiv1.UndoOpResponseObject, error) {
	if err := a.canUndo(ctx, request.Id); err != nil {
		return nil, err
	}
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.UndoReq{ID: request.Id}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.UndoOp200JSONResponse{ChangeJSONResponse: resp}, nil
}

// SetBinding implements apiv1.StrictServerInterface.
func (a *API) SetBinding(ctx context.Context, request apiv1.SetBindingRequestObject) (apiv1.SetBindingResponseObject, error) {
	b := deref(request.Body)
	req := core.BindReq{Provider: b.Provider, MangaID: b.MangaId, Code: lmmeta.IDCode(b.Source), ID: b.Id, Primary: deref(b.Primary)}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.SetBinding200JSONResponse{ChangeJSONResponse: resp}, nil
}

// ApproveBinding implements apiv1.StrictServerInterface.
func (a *API) ApproveBinding(ctx context.Context, request apiv1.ApproveBindingRequestObject) (apiv1.ApproveBindingResponseObject, error) {
	b := deref(request.Body)
	req := core.ApproveReq{Provider: deref(b.Provider), MangaID: deref(b.MangaId), Manga: deref(b.Manga), Code: lmmeta.IDCode(b.Source)}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.ApproveBinding200JSONResponse{ChangeJSONResponse: resp}, nil
}

// AddLibraryManga implements apiv1.StrictServerInterface: an applied add's download
// (download) is queued as a job after it, its id in the result's detail.
func (a *API) AddLibraryManga(ctx context.Context, request apiv1.AddLibraryMangaRequestObject) (apiv1.AddLibraryMangaResponseObject, error) {
	b := deref(request.Body)
	req := apiconv.AddRequestOf(b)
	apply := deref(request.Params.Apply)
	if who, _ := identityOf(ctx); req.Download != "" && apply && !who.has(ScopeDownload) {
		return nil, newAPIError(http.StatusForbidden, CodeForbidden, "download needs the download permission, %s has %s", who, strings.Join(who.Scopes, ", "))
	}
	resp, err := changeResponse(a.change(ctx, req, apply, applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	if res := resp.Result; res != nil && req.Download != "" {
		detail, _ := res.Detail.(core.AddResult)
		svc, err := a.jobService(ctx)
		if err == nil {
			var j core.Job
			j, err = svc.Download(ctx, core.DownloadReq{Provider: req.Provider, MangaID: req.MangaID, Chapters: req.Download, Origin: jobOrigin(ctx)})
			detail.Job = j.ID
		}
		if err != nil {
			res.Lines = append(res.Lines, core.Line{Text: "download: " + err.Error(), Warn: true})
		}
		res.Detail = detail
	}
	return apiv1.AddLibraryManga200JSONResponse{ChangeJSONResponse: resp}, nil
}

// RemoveBinding implements apiv1.StrictServerInterface.
func (a *API) RemoveBinding(ctx context.Context, request apiv1.RemoveBindingRequestObject) (apiv1.RemoveBindingResponseObject, error) {
	p := request.Params
	req := core.UnbindReq{Provider: p.Provider, MangaID: p.MangaId, Code: lmmeta.IDCode(p.Source)}
	resp, err := changeResponse(a.change(ctx, req, deref(p.Apply), applyFields{expect: p.Expect}))
	if err != nil {
		return nil, err
	}
	return apiv1.RemoveBinding200JSONResponse{ChangeJSONResponse: resp}, nil
}

// ClearHistory implements apiv1.StrictServerInterface.
func (a *API) ClearHistory(ctx context.Context, request apiv1.ClearHistoryRequestObject) (apiv1.ClearHistoryResponseObject, error) {
	b := deref(request.Body)
	req := core.HistoryClearReq{Provider: deref(b.Provider), MangaID: deref(b.MangaId)}
	resp, err := changeResponse(a.change(ctx, req, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.ClearHistory200JSONResponse{ChangeJSONResponse: resp}, nil
}

// loader is the installed provider with the id (or an old id of it), a
// *client.DisabledError for one in providers.disabled.
func (a *API) loader(id string) (libmangal.ProviderLoader, error) {
	l, err := a.installed(id)
	if err != nil {
		return nil, err
	}
	if err := client.CheckEnabled(l.Info()); err != nil {
		return nil, err
	}
	return l, nil
}

// installed is the installed provider with the id (or an old id of it), disabled or not.
func (a *API) installed(id string) (libmangal.ProviderLoader, error) {
	loaders, err := a.loaders()
	if err != nil {
		return nil, err
	}
	loader, _, ok := libmangal.FindLoader(loaders, id)
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", id, core.ErrNotFound)
	}
	return loader, nil
}

// browserLoaders are the browser's providers, swapped in tests.
var browserLoaders = (*web.Server).Loaders

// loaders are the installed providers: the browser's, else the core's.
func (a *API) loaders() ([]libmangal.ProviderLoader, error) {
	if a.Browser != nil {
		return browserLoaders(a.Browser), nil
	}
	c, err := a.services(context.Background())
	if err != nil {
		return nil, err
	}
	return c.Env().Loaders()
}

// manageKinds are the operations manage may undo: one manga at a time. The rest (rename,
// migrate, empty trash, clear history, settings, ...) need admin.
var manageKinds = []core.Kind{core.KindMerge, core.KindMove, core.KindLink, core.KindBackups, core.KindMark,
	core.KindForget, core.KindDelete, core.KindRetitle, core.KindHealthFix, core.KindBind, core.KindUnbind, core.KindApprove,
	core.KindDismissPick, core.KindUpgrade, core.KindSources, core.KindIDLookup, core.KindOrigin, core.KindRewriteMetadata, core.KindCover, core.KindCoverDelete, core.KindVersion, core.KindRepack, core.KindLayout, "scan"}

// canUndo refuses undoing an operation that isn't manage's to whoever isn't an admin.
func (a *API) canUndo(ctx context.Context, id int64) error {
	if id < 1 {
		// 0 would be the last operation, whatever its kind
		return badRequest("id: an operation's id (1 or more)")
	}
	if who, ok := identityOf(ctx); !ok || who.admin() {
		return nil
	}
	c, err := a.services(ctx)
	if err != nil {
		return err
	}
	ops, err := c.Journal.Ops(ctx, 0)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(ops, func(op storage.Op) bool { return op.ID == id })
	if i >= 0 && !slices.Contains(manageKinds, core.Kind(ops[i].Kind)) {
		return newAPIError(http.StatusForbidden, CodeForbidden, "undoing a %s needs the admin permission", ops[i].Kind)
	}
	return nil
}
