package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteTracking is the token's user's tracking on the server (core.Tracking).
type remoteTracking struct{ c *Client }

func (t remoteTracking) Of(ctx context.Context, manga int64) ([]core.Track, error) {
	r, err := t.c.API.ListLibraryTrackingWithResponse(ctx, manga)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return []core.Track(list), err
}

// trackerKey is the tracker's name in the API, from any of its names.
func trackerKey(tracker string) (string, error) {
	code, err := core.TrackerCode(tracker)
	return client.TrackerKey(code), err
}

func (t remoteTracking) Set(ctx context.Context, manga int64, tracker string, req core.TrackReq) (core.Track, error) {
	key, err := trackerKey(tracker)
	if err != nil {
		return core.Track{}, err
	}
	r, err := t.c.API.SetLibraryTrackingWithResponse(ctx, manga, apiv1.SetLibraryTrackingParamsTracker(key), req)
	if err != nil {
		return core.Track{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (t remoteTracking) Off(ctx context.Context, manga int64, tracker string) error {
	key, err := trackerKey(tracker)
	if err != nil {
		return err
	}
	r, err := t.c.API.RemoveLibraryTrackingWithResponse(ctx, manga, apiv1.RemoveLibraryTrackingParamsTracker(key))
	if err != nil {
		return fmt.Errorf("mangal serve: %w", err)
	}
	return done(r.StatusCode(), r.Body, r.JSONDefault)
}
