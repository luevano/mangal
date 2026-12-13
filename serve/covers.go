package serve

import (
	"bytes"
	"context"
	"github.com/luevano/mangal/v5/log"
	"io"
	"net/http"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// coverCache is how long the browser keeps one of a manga's covers: its file never changes.
const coverCache = "private, max-age=31536000, immutable"

// ListLibraryCovers implements apiv1.StrictServerInterface.
func (a *API) ListLibraryCovers(ctx context.Context, request apiv1.ListLibraryCoversRequestObject) (apiv1.ListLibraryCoversResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Covers.List(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return apiv1.ListLibraryCovers200JSONResponse(apiconv.CoverList(list)), nil
}

// AddLibraryCover implements apiv1.StrictServerInterface. The body is read up to
// core.MaxCoverUpload; core checks it's an image it can decode.
func (a *API) AddLibraryCover(ctx context.Context, request apiv1.AddLibraryCoverRequestObject) (apiv1.AddLibraryCoverResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(request.Body, core.MaxCoverUpload+1))
	switch {
	case err != nil:
		return nil, badRequest("read the cover: %s", err)
	case len(data) == 0:
		return nil, badRequest("no cover: the body is the image")
	case len(data) > core.MaxCoverUpload:
		return nil, newAPIError(http.StatusRequestEntityTooLarge, CodeInvalid, "the cover is bigger than %d MB", core.MaxCoverUpload>>20)
	}
	cv, err := c.Covers.Add(ctx, request.Id, data)
	if err != nil {
		return nil, err
	}
	return apiv1.AddLibraryCover200JSONResponse(apiconv.Cover(cv)), nil
}

// GetLibraryCoverFile implements apiv1.StrictServerInterface.
func (a *API) GetLibraryCoverFile(ctx context.Context, request apiv1.GetLibraryCoverFileRequestObject) (apiv1.GetLibraryCoverFileResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	data, err := c.Covers.Image(ctx, request.Id, request.Cover)
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibraryCoverFile200ImageResponse{Body: bytes.NewReader(data), ContentType: http.DetectContentType(data),
		ContentLength: int64(len(data)), Headers: apiv1.GetLibraryCoverFile200ResponseHeaders{CacheControl: new(coverCache)}}, nil
}

// FetchLibraryCovers implements apiv1.StrictServerInterface.
func (a *API) FetchLibraryCovers(ctx context.Context, request apiv1.FetchLibraryCoversRequestObject) (apiv1.FetchLibraryCoversResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Covers.Fetch(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return apiv1.FetchLibraryCovers200JSONResponse(apiconv.CoverFetch(res)), nil
}

// SetLibraryCoverPrecedence implements apiv1.StrictServerInterface.
func (a *API) SetLibraryCoverPrecedence(ctx context.Context, request apiv1.SetLibraryCoverPrecedenceRequestObject) (apiv1.SetLibraryCoverPrecedenceResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Covers.SetPrecedence(ctx, request.Id, deref(request.Body).Precedence)
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryCoverPrecedence200JSONResponse(apiconv.CoverList(list)), nil
}

// UseLibraryCover implements apiv1.StrictServerInterface.
func (a *API) UseLibraryCover(ctx context.Context, request apiv1.UseLibraryCoverRequestObject) (apiv1.UseLibraryCoverResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.UseCoverReq{Manga: request.Id, Cover: b.Cover}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.UseLibraryCover200JSONResponse{ChangeJSONResponse: resp}, nil
}

// ListChapterVersions implements apiv1.StrictServerInterface.
func (a *API) ListChapterVersions(ctx context.Context, request apiv1.ListChapterVersionsRequestObject) (apiv1.ListChapterVersionsResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Versions.List(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	list.Upscalers = upscalersFor(ctx, list.Upscalers)
	return apiv1.ListChapterVersions200JSONResponse(apiconv.VersionList(list)), nil
}

// SetKeepOriginal implements apiv1.StrictServerInterface.
func (a *API) SetKeepOriginal(ctx context.Context, request apiv1.SetKeepOriginalRequestObject) (apiv1.SetKeepOriginalResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Versions.SetKeepOriginal(ctx, request.Id, deref(request.Body).Keep)
	if err != nil {
		return nil, err
	}
	list.Upscalers = upscalersFor(ctx, list.Upscalers)
	return apiv1.SetKeepOriginal200JSONResponse(apiconv.VersionList(list)), nil
}

// SetMangaProcessing implements apiv1.StrictServerInterface.
func (a *API) SetMangaProcessing(ctx context.Context, request apiv1.SetMangaProcessingRequestObject) (apiv1.SetMangaProcessingResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Versions.SetProcessing(ctx, request.Id, apiconv.ProcessingOf(deref(request.Body).Processing))
	if err != nil {
		return nil, err
	}
	list.Upscalers = upscalersFor(ctx, list.Upscalers)
	return apiv1.SetMangaProcessing200JSONResponse(apiconv.VersionList(list)), nil
}

// GetProcessingInfo implements apiv1.StrictServerInterface.
func (a *API) GetProcessingInfo(ctx context.Context, _ apiv1.GetProcessingInfoRequestObject) (apiv1.GetProcessingInfoResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	info, err := c.Versions.ProcessingInfo(ctx)
	if err != nil {
		return nil, err
	}
	info.Upscalers = upscalersFor(ctx, info.Upscalers)
	return apiv1.GetProcessingInfo200JSONResponse(apiconv.ProcessingInfo(info)), nil
}

// UseChapterVersion implements apiv1.StrictServerInterface.
func (a *API) UseChapterVersion(ctx context.Context, request apiv1.UseChapterVersionRequestObject) (apiv1.UseChapterVersionResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.UseVersionReq{Manga: request.Id, Version: b.Version}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.UseChapterVersion200JSONResponse{ChangeJSONResponse: resp}, nil
}

// GetChapterInfo implements apiv1.StrictServerInterface.
func (a *API) GetChapterInfo(ctx context.Context, request apiv1.GetChapterInfoRequestObject) (apiv1.GetChapterInfoResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	d, err := c.Versions.Info(ctx, request.Id, libraryPath(request.Params.Path))
	if err != nil {
		return nil, err
	}
	return apiv1.GetChapterInfo200JSONResponse(apiconv.ChapterDetails(d)), nil
}

// RepackChapters implements apiv1.StrictServerInterface: applied, a job does it.
func (a *API) RepackChapters(ctx context.Context, request apiv1.RepackChaptersRequestObject) (apiv1.RepackChaptersResponseObject, error) {
	b := deref(request.Body)
	req := core.RepackReq{Manga: request.Id, Inactive: deref(b.Inactive),
		Processing: core.Processing{Split: deref(b.Split), SplitMode: deref(b.SplitMode), Format: deref(b.Format), Direction: deref(b.Direction), WebP: deref(b.Webp), Quality: deref(b.Quality), Upscale: apiconv.UpscaleOf(b.Upscale)}}
	for _, ch := range b.Chapters {
		req.Chapters = append(req.Chapters, core.RepackChapter{Path: ch.Path, Remove: deref(ch.Remove)})
	}
	if !deref(request.Params.Apply) {
		resp, err := changeResponse(a.change(ctx, req, false, applyFields{}))
		if err != nil {
			return nil, err
		}
		return apiv1.RepackChapters200JSONResponse{ChangeJSONResponse: resp}, nil
	}
	expect := deref(b.Expect)
	if expect == "" {
		return nil, badRequest("expect: apply needs the hash of the plan confirmed (POST without apply plans it)")
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	// refused now rather than in the job
	plan, err := c.Changes.Plan(ctx, req)
	if err != nil {
		return nil, err
	}
	if plan.Hash != expect {
		return nil, &core.PlanChangedError{Plan: plan}
	}
	if len(plan.Blocked) != 0 {
		return nil, &core.RefusedError{Reasons: plan.Blocked}
	}
	m, err := a.jobs()
	if err != nil {
		return nil, err
	}
	spec := c.RepackJob(req, expect, jobOrigin(ctx))
	spec.User = core.RequestUser(ctx)
	job := m.Add(spec)
	log.Info("repack %d (asked through the API): %s", job.ID, job.Title)
	j := apiconv.Job(core.JobOf(job))
	return apiv1.RepackChapters200JSONResponse{ChangeJSONResponse: apiv1.ChangeJSONResponse{Applied: true, Job: &j,
		Result: &core.OpResult{Kind: core.KindRepack, Summary: "queued: " + job.Title}}}, nil
}

// upscalersFor are the upscalers as the login may see them: their programs' paths only
// for an admin (the tools.* keys are risky).
func upscalersFor(ctx context.Context, list []core.UpscalerInfo) []core.UpscalerInfo {
	if seesRisky(ctx) {
		return list
	}
	out := make([]core.UpscalerInfo, len(list))
	for i, u := range list {
		out[i] = u.Public()
	}
	return out
}
