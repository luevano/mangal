package serve

import (
	"context"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// ListLibraryVolumes implements apiv1.StrictServerInterface.
func (a *API) ListLibraryVolumes(ctx context.Context, request apiv1.ListLibraryVolumesRequestObject) (apiv1.ListLibraryVolumesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Volumes.List(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return apiv1.ListLibraryVolumes200JSONResponse(list), nil
}

// TagLibraryVolumes implements apiv1.StrictServerInterface.
func (a *API) TagLibraryVolumes(ctx context.Context, request apiv1.TagLibraryVolumesRequestObject) (apiv1.TagLibraryVolumesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	list, err := c.Volumes.Tag(ctx, request.Id, b.Chapters, b.Volume)
	if err != nil {
		return nil, err
	}
	return apiv1.TagLibraryVolumes200JSONResponse(list), nil
}

// PlanLibraryVolumeTag implements apiv1.StrictServerInterface.
func (a *API) PlanLibraryVolumeTag(ctx context.Context, request apiv1.PlanLibraryVolumeTagRequestObject) (apiv1.PlanLibraryVolumeTagResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	plan, err := c.Volumes.PlanTag(ctx, request.Id, b.Chapters, b.Volume)
	if err != nil {
		return nil, err
	}
	return apiv1.PlanLibraryVolumeTag200JSONResponse(plan), nil
}

// PreviewVolumeSource implements apiv1.StrictServerInterface.
func (a *API) PreviewVolumeSource(ctx context.Context, request apiv1.PreviewVolumeSourceRequestObject) (apiv1.PreviewVolumeSourceResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Volumes.Source(ctx, request.Id, deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.PreviewVolumeSource200JSONResponse(res), nil
}

// LookupLibraryVolumes implements apiv1.StrictServerInterface.
func (a *API) LookupLibraryVolumes(ctx context.Context, request apiv1.LookupLibraryVolumesRequestObject) (apiv1.LookupLibraryVolumesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Volumes.Lookup(ctx, request.Id, deref(request.Body))
	if err != nil {
		return nil, err
	}
	if res.FilesDue {
		m, err := a.jobs()
		if err != nil {
			return nil, err
		}
		s := c.LayoutJob(core.LayoutReq{Mangas: []int64{request.Id}}, "", jobOrigin(ctx))
		s.User = core.RequestUser(ctx)
		res.Job = m.Add(s).ID
	}
	return apiv1.LookupLibraryVolumes200JSONResponse(res), nil
}

// SetLibraryVolume implements apiv1.StrictServerInterface.
func (a *API) SetLibraryVolume(ctx context.Context, request apiv1.SetLibraryVolumeRequestObject) (apiv1.SetLibraryVolumeResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Volumes.Set(ctx, request.Id, deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryVolume200JSONResponse(list), nil
}

// SetLibraryCoverVolume implements apiv1.StrictServerInterface.
func (a *API) SetLibraryCoverVolume(ctx context.Context, request apiv1.SetLibraryCoverVolumeRequestObject) (apiv1.SetLibraryCoverVolumeResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	covers := deref(b.Covers)
	if b.Cover != nil {
		covers = append(covers, *b.Cover)
	}
	list, err := c.Volumes.SetCovers(ctx, request.Id, covers, core.CoverTags{Volume: b.Volume, Locale: b.Locale, Kind: b.Kind})
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryCoverVolume200JSONResponse(list), nil
}

// FetchVolumeCovers implements apiv1.StrictServerInterface.
func (a *API) FetchVolumeCovers(ctx context.Context, request apiv1.FetchVolumeCoversRequestObject) (apiv1.FetchVolumeCoversResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Volumes.FetchCovers(ctx, request.Id, deref(deref(request.Body).Volumes))
	if err != nil {
		return nil, err
	}
	return apiv1.FetchVolumeCovers200JSONResponse(apiconv.CoverFetch(res)), nil
}

// SetLibraryLayout implements apiv1.StrictServerInterface.
func (a *API) SetLibraryLayout(ctx context.Context, request apiv1.SetLibraryLayoutRequestObject) (apiv1.SetLibraryLayoutResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Volumes.SetLayout(ctx, request.Id, deref(request.Body).Layout)
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryLayout200JSONResponse(list), nil
}

// ApplyLayout implements apiv1.StrictServerInterface: applied, a job does it.
func (a *API) ApplyLayout(ctx context.Context, request apiv1.ApplyLayoutRequestObject) (apiv1.ApplyLayoutResponseObject, error) {
	b := deref(request.Body)
	req := core.LayoutReq{Mangas: b.Mangas, Layout: b.Layout, Save: deref(b.Save), Volumes: deref(b.Volumes), Incomplete: deref(b.Incomplete), Make: b.Make}
	resp, err := a.changeAsJob(ctx, req, deref(request.Params.Apply), deref(b.Expect), func(c *core.Core, expect string) jobs.Spec {
		return c.LayoutJob(req, expect, jobOrigin(ctx))
	})
	if err != nil {
		return nil, err
	}
	return apiv1.ApplyLayout200JSONResponse{ChangeJSONResponse: resp}, nil
}

// changeAsJob plans the change or, applied, queues the job that does it, refused now rather
// than in the job.
func (a *API) changeAsJob(ctx context.Context, req core.Change, apply bool, expect string, spec func(c *core.Core, expect string) jobs.Spec) (apiv1.ChangeJSONResponse, error) {
	if !apply {
		return changeResponse(a.change(ctx, req, false, applyFields{}))
	}
	var none apiv1.ChangeJSONResponse
	if expect == "" {
		return none, badRequest("expect: apply needs the hash of the plan confirmed (POST without apply plans it)")
	}
	c, err := a.services(ctx)
	if err != nil {
		return none, err
	}
	plan, err := c.Changes.Plan(ctx, req)
	if err != nil {
		return none, err
	}
	if plan.Hash != expect {
		return none, &core.PlanChangedError{Plan: plan}
	}
	if len(plan.Blocked) != 0 {
		return none, &core.RefusedError{Reasons: plan.Blocked}
	}
	m, err := a.jobs()
	if err != nil {
		return none, err
	}
	s := spec(c, expect)
	s.User = core.RequestUser(ctx)
	job := m.Add(s)
	log.Info("%s %d (asked through the API): %s", req.Kind(), job.ID, job.Title)
	j := apiconv.Job(core.JobOf(job))
	return apiv1.ChangeJSONResponse{Applied: true, Job: &j, Result: &core.OpResult{Kind: req.Kind(), Summary: "queued: " + job.Title}}, nil
}

// ListChapterSources implements apiv1.StrictServerInterface.
func (a *API) ListChapterSources(ctx context.Context, request apiv1.ListChapterSourcesRequestObject) (apiv1.ListChapterSourcesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	sources, err := c.Volumes.ChapterSources(ctx, request.Id, b.Chapters, deref(b.Check))
	if err != nil {
		return nil, err
	}
	return apiv1.ListChapterSources200JSONResponse(sources), nil
}

// ListChapterLanguages implements apiv1.StrictServerInterface.
func (a *API) ListChapterLanguages(ctx context.Context, request apiv1.ListChapterLanguagesRequestObject) (apiv1.ListChapterLanguagesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Volumes.Languages(ctx, request.Id, request.Params.Number)
	if err != nil {
		return nil, err
	}
	return apiv1.ListChapterLanguages200JSONResponse(list), nil
}
