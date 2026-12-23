package serve

import (
	"context"
	"errors"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// FillProviderManga implements apiv1.StrictServerInterface: planned as `mangal library
// fill` plans it, applied it's a download job of the other provider.
func (a *API) FillProviderManga(ctx context.Context, request apiv1.FillProviderMangaRequestObject) (apiv1.FillProviderMangaResponseObject, error) {
	b := deref(request.Body)
	for _, p := range []string{request.Provider, b.From} {
		if _, err := a.loader(p); err != nil {
			return nil, err
		}
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := c.PlanFill(ctx, core.FillReq{
		Provider: request.Provider, MangaID: deref(b.MangaId), Query: deref(b.Query), Chapters: deref(b.Chapters), FromTitles: deref(b.FromTitles), Cached: true, Fresh: deref(b.Fresh), ByVolume: b.ByVolume,
		From:    core.RetitleFrom{Provider: b.From, MangaID: deref(b.FromMangaId), Query: deref(b.FromQuery), Selector: deref(b.Selector)},
		Missing: deref(b.Missing),
	})
	if err != nil {
		if !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrInvalid) {
			err = unprocessable(err)
		}
		return nil, err
	}
	resp := apiv1.FillPlan{
		Provider: plan.Provider.ID, MangaId: plan.Manga.ID, MangaTitle: plan.Manga.Title, Folder: plan.Folder, LibraryPath: apiconv.LibraryPath(c.Env().Root(), plan.Folder), Lines: plan.Lines(), LineCodes: new(plan.Texts()),
		Found: apiconv.FillChapters(plan.Found), NotFound: apiconv.FillChapters(plan.NotFound), Downloaded: apiconv.FillChapters(plan.Downloaded), Format: plan.Format, Listed: apiconv.Listings(plan.Listed),
	}
	if plan.ByVolume {
		resp.ByVolume = new(true)
	}
	if len(plan.Extra) != 0 {
		resp.Extra = new(apiconv.FillChapters(plan.Extra))
	}
	if plan.From.ID != "" {
		resp.From, resp.FromMangaId, resp.FromMangaTitle = new(plan.From.ID), new(plan.FromManga.ID), new(plan.FromManga.Title)
	}
	if deref(request.Params.Apply) && !plan.Nothing() {
		m, err := a.jobs()
		if err != nil {
			return nil, err
		}
		job := m.Add(plan.Job(jobOrigin(ctx)))
		log.Info("download %d (asked through the API): %s", job.ID, job.Title)
		go a.logDownload(m, job.ID)
		resp.Job = new(apiconv.Job(core.JobOf(job)))
	}
	return apiv1.FillProviderManga200JSONResponse(resp), nil
}

// FetchChapterVersions implements apiv1.StrictServerInterface.
func (a *API) FetchChapterVersions(ctx context.Context, request apiv1.FetchChapterVersionsRequestObject) (apiv1.FetchChapterVersionsResponseObject, error) {
	b := deref(request.Body)
	if _, err := a.loader(b.From); err != nil {
		return nil, err
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := c.PlanVersionFetch(ctx, core.VersionFetchReq{Manga: request.Id, Chapters: deref(b.Chapters),
		From:   core.RetitleFrom{Provider: b.From, MangaID: deref(b.FromMangaId), Query: deref(b.FromQuery), Selector: deref(b.Selector)},
		Format: deref(b.Format), Processing: apiconv.ProcessingOf(b.Processing), Preview: deref(b.Preview), Cached: true, Fresh: deref(b.Fresh)})
	if err != nil {
		if !errors.Is(err, core.ErrNotFound) && !errors.Is(err, core.ErrInvalid) {
			err = unprocessable(err)
		}
		return nil, err
	}
	resp := apiv1.FillPlan{
		Provider: plan.Provider.ID, MangaId: plan.Manga.ID, MangaTitle: plan.Manga.Title, Folder: plan.Folder, LibraryPath: apiconv.LibraryPath(c.Env().Root(), plan.Folder), Lines: plan.Lines(), LineCodes: new(plan.Texts()),
		Found: apiconv.FillChapters(plan.Found), NotFound: apiconv.FillChapters(plan.NotFound), Downloaded: apiconv.FillChapters(plan.Downloaded), Format: plan.Format, Listed: apiconv.Listings(plan.Listed),
		From: new(plan.From.ID), FromMangaId: new(plan.FromManga.ID), FromMangaTitle: new(plan.FromManga.Title),
	}
	if len(plan.Warnings) != 0 {
		resp.Warnings, resp.WarningCodes = &plan.Warnings, &plan.WarningCodes
	}
	resp.Processing = apiconv.Processing(plan.Processing)
	if plan.ProcessingProfile != "" {
		resp.ProcessingProfile = &plan.ProcessingProfile
	}
	if plan.NoPages {
		resp.NoPages = &plan.NoPages
	}
	resp.Memory = plan.Memory
	if len(plan.Blocked) != 0 {
		resp.Blocked, resp.BlockedCodes = &plan.Blocked, &plan.BlockedCodes
	}
	if deref(request.Params.Apply) && !plan.Nothing() {
		if len(plan.Blocked) != 0 {
			return nil, &core.RefusedError{Reasons: plan.Blocked}
		}
		m, err := a.jobs()
		if err != nil {
			return nil, err
		}
		if plan.Preview {
			plan.PreviewID = core.NewPreviewID()
			resp.Preview = &plan.PreviewID
			c.ReservePreview(ctx, plan.PreviewID, request.Id, "")
		}
		job := m.Add(plan.Job(jobOrigin(ctx)))
		log.Info("download %d (asked through the API): %s", job.ID, job.Title)
		go a.logDownload(m, job.ID)
		resp.Job = new(apiconv.Job(core.JobOf(job)))
	}
	return apiv1.FetchChapterVersions200JSONResponse(resp), nil
}
