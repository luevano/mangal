package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteVersions are the server's chapter versions (core.Versions).
type remoteVersions struct{ c *Client }

var _ core.Versions = remoteVersions{}

func (r remoteVersions) List(ctx context.Context, manga int64) (core.VersionList, error) {
	resp, err := r.c.API.ListChapterVersionsWithResponse(ctx, manga)
	if err != nil {
		return core.VersionList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.VersionListOf(list), err
}

func (r remoteVersions) SetKeepOriginal(ctx context.Context, manga int64, keep string) (core.VersionList, error) {
	resp, err := r.c.API.SetKeepOriginalWithResponse(ctx, manga, apiv1.KeepOriginalRequest{Keep: keep})
	if err != nil {
		return core.VersionList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.VersionListOf(list), err
}

func (r remoteVersions) SetProcessing(ctx context.Context, manga int64, p *core.Processing) (core.VersionList, error) {
	resp, err := r.c.API.SetMangaProcessingWithResponse(ctx, manga, apiv1.ProcessingRequest{Processing: apiconv.Processing(p)})
	if err != nil {
		return core.VersionList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.VersionListOf(list), err
}

func (r remoteVersions) ProcessingInfo(ctx context.Context) (core.ProcessingInfo, error) {
	resp, err := r.c.API.GetProcessingInfoWithResponse(ctx)
	if err != nil {
		return core.ProcessingInfo{}, fmt.Errorf("mangal serve: %w", err)
	}
	info, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.ProcessingInfoOf(info), err
}

func (r remoteVersions) Info(ctx context.Context, manga int64, path string) (core.ChapterDetails, error) {
	resp, err := r.c.API.GetChapterInfoWithResponse(ctx, manga, &apiv1.GetChapterInfoParams{Path: path})
	if err != nil {
		return core.ChapterDetails{}, fmt.Errorf("mangal serve: %w", err)
	}
	d, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.ChapterDetailsOf(d), err
}
