package remote

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// freshOf are the providers the server asks again: all of the request's without cached.
func freshOf(cached bool, fresh []string, all ...string) []string {
	if cached {
		return fresh
	}
	return all
}

func (c *Client) fill(ctx context.Context, req core.FillReq, apply bool) (apiv1.FillPlan, error) {
	body := apiv1.FillRequest{MangaId: opt(req.MangaID), Query: opt(req.Query), From: req.From.Provider, FromMangaId: opt(req.From.MangaID),
		FromQuery: opt(req.From.Query), Selector: opt(req.From.Selector), Chapters: opt(req.Chapters), ByVolume: req.ByVolume, Fresh: optList(freshOf(req.Cached, req.Fresh, req.Provider, req.From.Provider))}
	if req.Missing != nil {
		body.Missing = &req.Missing
	}
	if req.FromTitles != nil {
		body.FromTitles = &req.FromTitles
	}
	r, err := c.API.FillProviderMangaWithResponse(ctx, req.Provider, &apiv1.FillProviderMangaParams{Apply: &apply}, body)
	if err != nil {
		return apiv1.FillPlan{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

// PlanFill plans getting the manga's unavailable chapters from the other provider's manga
// on the server. The plan only says what would be done: ApplyFill does it.
func (c *Client) PlanFill(ctx context.Context, req core.FillReq) (core.FillPlan, error) {
	p, err := c.fill(ctx, req, false)
	if err != nil {
		return core.FillPlan{}, err
	}
	return core.FillPlan{Provider: libmangal.ProviderInfo{ID: p.Provider}, From: libmangal.ProviderInfo{ID: deref(p.From)},
		Manga:     mangadata.MangaInfo{ID: p.MangaId, Title: p.MangaTitle},
		FromManga: mangadata.MangaInfo{ID: deref(p.FromMangaId), Title: deref(p.FromMangaTitle)},
		Folder:    p.Folder, Found: apiconv.FillChaptersOf(p.Found), NotFound: apiconv.FillChaptersOf(p.NotFound), Downloaded: apiconv.FillChaptersOf(p.Downloaded), Extra: apiconv.FillChaptersOf(deref(p.Extra)), ByVolume: deref(p.ByVolume)}, nil
}

// ApplyFill plans the fill again and starts its download job on the server.
func (c *Client) ApplyFill(ctx context.Context, req core.FillReq, origin string) error {
	p, err := c.fill(ctx, req, true)
	if err != nil || p.Job == nil {
		return err
	}
	j := c.Jobs()
	j.mu.Lock()
	j.origins[p.Job.Id] = origin
	j.mu.Unlock()
	j.keep(apiconv.JobOf(*p.Job), false)
	return nil
}

func (c *Client) versionFetch(ctx context.Context, req core.VersionFetchReq, apply bool) (apiv1.FillPlan, error) {
	body := apiv1.VersionFetchRequest{From: req.From.Provider, FromMangaId: opt(req.From.MangaID), FromQuery: opt(req.From.Query),
		Selector: opt(req.From.Selector), Chapters: optList(req.Chapters), Format: opt(req.Format), Processing: apiconv.Processing(req.Processing), Fresh: optList(freshOf(req.Cached, req.Fresh, req.From.Provider))}
	r, err := c.API.FetchChapterVersionsWithResponse(ctx, req.Manga, &apiv1.FetchChapterVersionsParams{Apply: &apply}, body)
	if err != nil {
		return apiv1.FillPlan{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

// PlanVersionFetch plans getting a library manga's chapters from another provider as
// versions on the server; ApplyVersionFetch starts its job there.
func (c *Client) PlanVersionFetch(ctx context.Context, req core.VersionFetchReq) (core.VersionFetchPlan, error) {
	p, err := c.versionFetch(ctx, req, false)
	if err != nil {
		return core.VersionFetchPlan{}, err
	}
	return core.VersionFetchPlan{FillPlan: core.FillPlan{Provider: libmangal.ProviderInfo{ID: p.Provider}, From: libmangal.ProviderInfo{ID: deref(p.From)},
		Manga:     mangadata.MangaInfo{ID: p.MangaId, Title: p.MangaTitle},
		FromManga: mangadata.MangaInfo{ID: deref(p.FromMangaId), Title: deref(p.FromMangaTitle)},
		Folder:    p.Folder, Found: apiconv.FillChaptersOf(p.Found), NotFound: apiconv.FillChaptersOf(p.NotFound), Format: p.Format},
		Warnings: deref(p.Warnings), Processing: apiconv.ProcessingOf(p.Processing), ProcessingProfile: deref(p.ProcessingProfile), NoPages: deref(p.NoPages),
		Memory: p.Memory, Blocked: deref(p.Blocked)}, nil
}

// ApplyVersionFetch plans the fetch again and starts its download job on the server.
func (c *Client) ApplyVersionFetch(ctx context.Context, req core.VersionFetchReq, origin string) error {
	p, err := c.versionFetch(ctx, req, true)
	if err != nil || p.Job == nil {
		return err
	}
	j := c.Jobs()
	j.mu.Lock()
	j.origins[p.Job.Id] = origin
	j.mu.Unlock()
	j.keep(apiconv.JobOf(*p.Job), false)
	return nil
}
