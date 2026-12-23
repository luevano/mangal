package remote

import (
	"bytes"
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteCovers are the server's library covers (core.Covers).
type remoteCovers struct{ c *Client }

var _ core.Covers = remoteCovers{}

func (r remoteCovers) List(ctx context.Context, manga int64) (core.CoverList, error) {
	resp, err := r.c.API.ListLibraryCoversWithResponse(ctx, manga)
	if err != nil {
		return core.CoverList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverListOf(list), err
}

func (r remoteCovers) Image(ctx context.Context, manga, cover int64) ([]byte, error) {
	resp, err := r.c.API.GetLibraryCoverFileWithResponse(ctx, manga, cover)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	if resp.StatusCode() >= 300 {
		return nil, errorOf(resp.StatusCode(), resp.Body, resp.JSONDefault)
	}
	return resp.Body, nil
}

func (r remoteCovers) Fetch(ctx context.Context, manga int64) (core.CoverFetch, error) {
	resp, err := r.c.API.FetchLibraryCoversWithResponse(ctx, manga)
	if err != nil {
		return core.CoverFetch{}, fmt.Errorf("mangal serve: %w", err)
	}
	res, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverFetchOf(manga, res), err
}

func (r remoteCovers) Add(ctx context.Context, manga int64, data []byte, as core.CoverUpload) (storage.Cover, error) {
	resp, err := r.c.API.AddLibraryCoverWithBodyWithResponse(ctx, manga, &apiv1.AddLibraryCoverParams{Volume: opt(as.Volume), Page: opt(as.Page)}, "application/octet-stream", bytes.NewReader(data))
	if err != nil {
		return storage.Cover{}, fmt.Errorf("mangal serve: %w", err)
	}
	cv, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverOf(manga, cv), err
}

func (r remoteCovers) AddFrom(ctx context.Context, manga int64, from core.CoverFrom) (core.CoverFetch, error) {
	resp, err := r.c.API.AddLibraryCoverFromWithResponse(ctx, manga, apiv1.CoverFromRequest{Source: from.Source, Id: from.ID, Query: &from.Query, Covers: &from.Covers})
	if err != nil {
		return core.CoverFetch{}, fmt.Errorf("mangal serve: %w", err)
	}
	res, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverFetchOf(manga, res), err
}

func (r remoteCovers) SetPrecedence(ctx context.Context, manga int64, precedence string) (core.CoverList, error) {
	resp, err := r.c.API.SetLibraryCoverPrecedenceWithResponse(ctx, manga, apiv1.CoverPrecedenceRequest{Precedence: precedence})
	if err != nil {
		return core.CoverList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
	return apiconv.CoverListOf(list), err
}
