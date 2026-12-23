package remote

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteVolumes are the server's volumes (core.Volumes).
type remoteVolumes struct{ c *Client }

var _ core.Volumes = remoteVolumes{}

func (r remoteVolumes) List(ctx context.Context, manga int64) (core.VolumeList, error) {
	resp, err := r.c.API.ListLibraryVolumesWithResponse(ctx, manga)
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) Tag(ctx context.Context, manga int64, chapters []core.VolumeChapterRef, volume *float32) (core.VolumeList, error) {
	resp, err := r.c.API.TagLibraryVolumesWithResponse(ctx, manga, apiv1.VolumeTagRequest{Chapters: chapters, Volume: volume})
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) PlanTag(ctx context.Context, manga int64, chapters []core.VolumeChapterRef, volume *float32) (core.VolumeTagPlan, error) {
	resp, err := r.c.API.PlanLibraryVolumeTagWithResponse(ctx, manga, apiv1.VolumeTagRequest{Chapters: chapters, Volume: volume})
	if err != nil {
		return core.VolumeTagPlan{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) Source(ctx context.Context, manga int64, from core.VolumeFrom) (core.VolumeSource, error) {
	resp, err := r.c.API.PreviewVolumeSourceWithResponse(ctx, manga, from)
	if err != nil {
		return core.VolumeSource{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) Lookup(ctx context.Context, manga int64, from core.VolumeFrom) (core.VolumeLookup, error) {
	resp, err := r.c.API.LookupLibraryVolumesWithResponse(ctx, manga, from)
	if err != nil {
		return core.VolumeLookup{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) ChapterSources(ctx context.Context, manga int64, chapters []core.VolumeChapterRef, check bool) (core.ChapterSources, error) {
	resp, err := r.c.API.ListChapterSourcesWithResponse(ctx, manga, apiv1.ListChapterSourcesJSONRequestBody{Chapters: chapters, Check: &check})
	if err != nil {
		return core.ChapterSources{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) Languages(ctx context.Context, manga int64, numbers []float32) ([]libmangal.ChapterLanguages, error) {
	resp, err := r.c.API.ListChapterLanguagesWithResponse(ctx, manga, &apiv1.ListChapterLanguagesParams{Number: numbers})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) Set(ctx context.Context, manga int64, v storage.VolumeInfo) (core.VolumeList, error) {
	resp, err := r.c.API.SetLibraryVolumeWithResponse(ctx, manga, v)
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) SetCover(ctx context.Context, manga, cover int64, tags core.CoverTags) (core.VolumeList, error) {
	resp, err := r.c.API.SetLibraryCoverVolumeWithResponse(ctx, manga, apiv1.CoverVolumeRequest{Cover: &cover, Volume: tags.Volume, Locale: tags.Locale, Kind: tags.Kind})
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) SetCovers(ctx context.Context, manga int64, covers []int64, tags core.CoverTags) (core.VolumeList, error) {
	resp, err := r.c.API.SetLibraryCoverVolumeWithResponse(ctx, manga, apiv1.CoverVolumeRequest{Covers: &covers, Volume: tags.Volume, Locale: tags.Locale, Kind: tags.Kind})
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteVolumes) FetchCovers(ctx context.Context, manga int64, volumes []float32) (core.CoverFetch, error) {
	resp, err := r.c.API.FetchVolumeCoversWithResponse(ctx, manga, apiv1.VolumeCoversRequest{Volumes: optList(volumes)})
	if err != nil {
		return core.CoverFetch{}, fmt.Errorf("mangal serve: %w", err)
	}
	res, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverFetchOf(manga, res), err
}

func (r remoteVolumes) SetLayout(ctx context.Context, manga int64, l *core.Layout) (core.VolumeList, error) {
	resp, err := r.c.API.SetLibraryLayoutWithResponse(ctx, manga, apiv1.LayoutSetting{Layout: l})
	if err != nil {
		return core.VolumeList{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}
