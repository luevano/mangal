package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteTracking is the token's user's tracking on the server (core.Tracking).
type remoteTracking struct{ c *Client }

func (t remoteTracking) Of(ctx context.Context, key storage.TrackKey, remote bool) ([]core.Track, error) {
	if key.Manga != 0 {
		r, err := t.c.API.ListLibraryTrackingWithResponse(ctx, key.Manga, &apiv1.ListLibraryTrackingParams{Remote: &remote})
		if err != nil {
			return nil, fmt.Errorf("mangal serve: %w", err)
		}
		return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	}
	r, err := t.c.API.ListProviderTrackingWithResponse(ctx, key.Provider, &apiv1.ListProviderTrackingParams{MangaId: key.MangaID, Remote: &remote})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

// trackerKey is the tracker's name in the API, from any of its names.
func trackerKey(tracker string) (string, error) {
	code, err := core.TrackerCode(tracker)
	return client.TrackerKey(code), err
}

func (t remoteTracking) Set(ctx context.Context, key storage.TrackKey, tracker string, req core.TrackReq) (core.Track, error) {
	name, err := trackerKey(tracker)
	if err != nil {
		return core.Track{}, err
	}
	if key.Manga != 0 {
		r, err := t.c.API.SetLibraryTrackingWithResponse(ctx, key.Manga, apiv1.SetLibraryTrackingParamsTracker(name), req)
		if err != nil {
			return core.Track{}, fmt.Errorf("mangal serve: %w", err)
		}
		return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	}
	r, err := t.c.API.SetProviderTrackingWithResponse(ctx, key.Provider, apiv1.SetProviderTrackingParamsTracker(name), &apiv1.SetProviderTrackingParams{MangaId: key.MangaID}, req)
	if err != nil {
		return core.Track{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (t remoteTracking) Off(ctx context.Context, key storage.TrackKey, tracker string, onTracker bool) error {
	name, err := trackerKey(tracker)
	if err != nil {
		return err
	}
	if key.Manga != 0 {
		r, err := t.c.API.RemoveLibraryTrackingWithResponse(ctx, key.Manga, apiv1.RemoveLibraryTrackingParamsTracker(name), &apiv1.RemoveLibraryTrackingParams{OnTracker: &onTracker})
		if err != nil {
			return fmt.Errorf("mangal serve: %w", err)
		}
		return done(r.StatusCode(), r.Body, r.JSONDefault)
	}
	r, err := t.c.API.RemoveProviderTrackingWithResponse(ctx, key.Provider, apiv1.RemoveProviderTrackingParamsTracker(name), &apiv1.RemoveProviderTrackingParams{MangaId: key.MangaID, OnTracker: &onTracker})
	if err != nil {
		return fmt.Errorf("mangal serve: %w", err)
	}
	return done(r.StatusCode(), r.Body, r.JSONDefault)
}

func (t remoteTracking) Sync(ctx context.Context, key storage.TrackKey) (core.TrackSync, error) {
	switch {
	case key.Manga != 0:
		r, err := t.c.API.SyncLibraryTrackingWithResponse(ctx, key.Manga)
		if err != nil {
			return core.TrackSync{}, fmt.Errorf("mangal serve: %w", err)
		}
		return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	case key.MangaID != "":
		r, err := t.c.API.SyncProviderTrackingWithResponse(ctx, key.Provider, &apiv1.SyncProviderTrackingParams{MangaId: key.MangaID})
		if err != nil {
			return core.TrackSync{}, fmt.Errorf("mangal serve: %w", err)
		}
		return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	}
	r, err := t.c.API.SyncMyTrackingWithResponse(ctx)
	if err != nil {
		return core.TrackSync{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (t remoteTracking) Reads(ctx context.Context, manga int64) (core.TrackerReads, error) {
	params := &apiv1.GetMyTrackerReadsParams{}
	if manga != 0 {
		params.Manga = &manga
	}
	r, err := t.c.API.GetMyTrackerReadsWithResponse(ctx, params)
	if err != nil {
		return core.TrackerReads{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (t remoteTracking) SetReads(ctx context.Context, manga int64, off bool) (core.TrackerReads, error) {
	r, err := t.c.API.SetMyTrackerReadsWithResponse(ctx, manga, apiv1.SetMyTrackerReadsJSONRequestBody{Off: off})
	if err != nil {
		return core.TrackerReads{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (t remoteTracking) SyncReads(ctx context.Context, opts core.TrackerReadOptions) (core.TrackerReadSync, error) {
	r, err := t.c.API.SyncMyTrackerReadsWithResponse(ctx, opts)
	if err != nil {
		return core.TrackerReadSync{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}
