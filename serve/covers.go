package serve

import (
	"bytes"
	"context"
	"github.com/luevano/mangal/v5/log"
	"io"
	"net/http"
	"slices"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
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
	cv, err := c.Covers.Add(ctx, request.Id, data, core.CoverUpload{Volume: deref(request.Params.Volume), Page: deref(request.Params.Page)})
	if err != nil {
		return nil, err
	}
	return apiv1.AddLibraryCover200JSONResponse(apiconv.Cover(cv)), nil
}

// AddLibraryCoverFrom implements apiv1.StrictServerInterface.
func (a *API) AddLibraryCoverFrom(ctx context.Context, request apiv1.AddLibraryCoverFromRequestObject) (apiv1.AddLibraryCoverFromResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	res, err := c.Covers.AddFrom(ctx, request.Id, core.CoverFrom{Source: b.Source, ID: b.Id, Query: deref(b.Query), Covers: deref(b.Covers)})
	if err != nil {
		return nil, err
	}
	return apiv1.AddLibraryCoverFrom200JSONResponse(apiconv.CoverFetch(res)), nil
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

// DeleteLibraryCovers implements apiv1.StrictServerInterface.
func (a *API) DeleteLibraryCovers(ctx context.Context, request apiv1.DeleteLibraryCoversRequestObject) (apiv1.DeleteLibraryCoversResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.DeleteCoversReq{Manga: request.Id, Covers: b.Covers}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.DeleteLibraryCovers200JSONResponse{ChangeJSONResponse: resp}, nil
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

// DeleteChapterVersion implements apiv1.StrictServerInterface.
func (a *API) DeleteChapterVersion(ctx context.Context, request apiv1.DeleteChapterVersionRequestObject) (apiv1.DeleteChapterVersionResponseObject, error) {
	b := deref(request.Body)
	resp, err := changeResponse(a.change(ctx, core.DeleteVersionReq{Manga: request.Id, Version: b.Version}, deref(request.Params.Apply), applyFields{b.Expect, b.Force, b.Confirm}))
	if err != nil {
		return nil, err
	}
	return apiv1.DeleteChapterVersion200JSONResponse{ChangeJSONResponse: resp}, nil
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
	out := apiconv.ChapterDetails(d)
	out.Download = apiconv.LibraryDownload(d.Download, c.Env().OldSite(d.Download))
	return apiv1.GetChapterInfo200JSONResponse(out), nil
}

// RepackChapters implements apiv1.StrictServerInterface: applied, a job does it.
func (a *API) RepackChapters(ctx context.Context, request apiv1.RepackChaptersRequestObject) (apiv1.RepackChaptersResponseObject, error) {
	b := deref(request.Body)
	req := core.RepackReq{Manga: request.Id, Inactive: deref(b.Inactive), Preview: deref(b.Preview),
		Processing: core.Processing{Profile: deref(b.Profile), Split: deref(b.Split), SplitMode: deref(b.SplitMode), Format: deref(b.Format), Direction: deref(b.Direction), WebP: deref(b.Webp), Quality: deref(b.Quality), Upscale: apiconv.UpscaleOf(b.Upscale)}}
	for _, ch := range b.Chapters {
		req.Chapters = append(req.Chapters, core.RepackChapter{Path: ch.Path, Remove: deref(ch.Remove), Version: deref(ch.Version), Insert: deref(ch.Insert)})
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
	var preview *string
	if req.Preview {
		// the job's ctx has no login: the preview is reserved for this one now
		req.PreviewID = core.NewPreviewID()
		preview = &req.PreviewID
		c.ReservePreview(ctx, req.PreviewID, req.Manga, req.Chapters[0].Path)
	}
	spec := c.RepackJob(req, expect, jobOrigin(ctx))
	spec.User = core.RequestUser(ctx)
	job := m.Add(spec)
	log.Info("repack %d (asked through the API): %s", job.ID, job.Title)
	j := apiconv.Job(core.JobOf(job))
	return apiv1.RepackChapters200JSONResponse{ChangeJSONResponse: apiv1.ChangeJSONResponse{Applied: true, Job: &j, Preview: preview,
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

// ListProcessingProfiles implements apiv1.StrictServerInterface.
func (a *API) ListProcessingProfiles(ctx context.Context, _ apiv1.ListProcessingProfilesRequestObject) (apiv1.ListProcessingProfilesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Versions.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	out := make(apiv1.ListProcessingProfiles200JSONResponse, len(list))
	for i, p := range list {
		out[i] = apiconv.ProcessingProfile(p)
	}
	return out, nil
}

// globalProfiles refuses a change of a global processing profile to whoever may not
// change the server's settings (the default processing is one).
func globalProfiles(ctx context.Context) error {
	if who, _ := identityOf(ctx); !who.admin() {
		return newAPIError(http.StatusForbidden, CodeForbidden, "a global processing profile is changed by an admin (as the server's settings), %s isn't one: make it your own", who)
	}
	return nil
}

// AddProcessingProfile implements apiv1.StrictServerInterface.
func (a *API) AddProcessingProfile(ctx context.Context, request apiv1.AddProcessingProfileRequestObject) (apiv1.AddProcessingProfileResponseObject, error) {
	b := deref(request.Body)
	if b.Owner != nil {
		return nil, badRequest("owner is only for changing a profile: add it, then give it to them")
	}
	if deref(b.Global) {
		if err := globalProfiles(ctx); err != nil {
			return nil, err
		}
	} else if who, _ := identityOf(ctx); who.nobodys() {
		// a profile is its maker's user's: a token of nobody has none
		return nil, badRequest("%s has no owner: it makes only global profiles", who)
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p, err := c.Versions.AddProfile(ctx, core.ProcessingProfile{Name: b.Name, Global: deref(b.Global), Processing: *apiconv.ProcessingOf(&b.Processing)})
	if err != nil {
		return nil, err
	}
	return apiv1.AddProcessingProfile200JSONResponse(apiconv.ProcessingProfile(p)), nil
}

// profileChange is the services for changing the processing profile: refused for a global
// one to a non-admin, not found for one they can't see.
func (a *API) profileChange(ctx context.Context, id int64) (*core.Core, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Versions.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(list, func(p core.ProcessingProfile) bool { return p.ID == id }); i >= 0 && list[i].Global {
		if err := globalProfiles(ctx); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// SetProcessingProfile implements apiv1.StrictServerInterface.
func (a *API) SetProcessingProfile(ctx context.Context, request apiv1.SetProcessingProfileRequestObject) (apiv1.SetProcessingProfileResponseObject, error) {
	c, err := a.profileChange(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	var owner *string
	switch {
	case deref(b.Global) && b.Owner != nil:
		return nil, badRequest("global or owner, not both")
	case deref(b.Global):
		if err := globalProfiles(ctx); err != nil {
			return nil, err
		}
		owner = new("")
	case b.Owner != nil:
		if *b.Owner == "" {
			return nil, badRequest("owner: a user's name (global: true makes it global)")
		}
		owner = b.Owner
	}
	p, err := c.Versions.SetProfile(ctx, request.Id, b.Name, *apiconv.ProcessingOf(&b.Processing), owner)
	if err != nil {
		return nil, err
	}
	return apiv1.SetProcessingProfile200JSONResponse(apiconv.ProcessingProfile(p)), nil
}

// RemoveProcessingProfile implements apiv1.StrictServerInterface.
func (a *API) RemoveProcessingProfile(ctx context.Context, request apiv1.RemoveProcessingProfileRequestObject) (apiv1.RemoveProcessingProfileResponseObject, error) {
	c, err := a.profileChange(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	if err := c.Versions.RemoveProfile(ctx, request.Id); err != nil {
		return nil, err
	}
	return apiv1.RemoveProcessingProfile204Response{}, nil
}

// GetDownloadProcessing implements apiv1.StrictServerInterface.
func (a *API) GetDownloadProcessing(ctx context.Context, request apiv1.GetDownloadProcessingRequestObject) (apiv1.GetDownloadProcessingResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	d, err := c.Env().DownloadProcessing(storage.TrackKey{Manga: deref(p.LibraryManga), Provider: deref(p.Provider), MangaID: deref(p.MangaId)})
	if err != nil {
		return nil, err
	}
	return apiv1.GetDownloadProcessing200JSONResponse(apiconv.DownloadProcessing(d)), nil
}
