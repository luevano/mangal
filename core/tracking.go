package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
)

// Tracking is the ctx's user's (HistoryUser) tracking of the library mangas: their reads
// sync to the trackers (AniList, Kitsu, MyAnimeList) a manga is tracked on, nothing is sent
// for the others.
type Tracking interface {
	// Of is the manga's tracking, one per tracker.
	Of(ctx context.Context, manga int64) ([]Track, error)
	// Set tracks the manga on the tracker (anilist, kitsu, myanimelist) or changes it.
	Set(ctx context.Context, manga int64, tracker string, req TrackReq) (Track, error)
	// Off stops tracking it there; nothing is sent to the tracker.
	Off(ctx context.Context, manga int64, tracker string) error
}

// Track is a library manga's tracking on a tracker.
type Track struct {
	// Tracker is anilist, kitsu or myanimelist, Name its name.
	Tracker string `json:"tracker"`
	Name    string `json:"name"`
	// Enabled is its master switch (read.history.<tracker>): off, nothing syncs there.
	Enabled bool `json:"enabled"`
	// Account is the user's account there, "" when they aren't logged in.
	Account string `json:"account,omitempty"`
	// ID is the manga's id there (a binding, else its own), "" when it isn't linked: it
	// can't be tracked then.
	ID      string `json:"id,omitempty"`
	Tracked bool   `json:"tracked"`
	// Started is the start date (YYYY-MM-DD), "" for none (the next read sets it).
	Started string `json:"started,omitempty"`
	// Progress is the chapters read, Suggestion the highest chapter in the read history.
	Progress   int       `json:"progress"`
	Suggestion int       `json:"suggestion"`
	Updated    time.Time `json:"updated,omitzero"`
	// Synced is true when Set sent it to the tracker, Error why that failed.
	Synced bool   `json:"synced,omitempty"`
	Error  string `json:"error,omitempty"`
}

// TrackReq is how Set tracks a manga: values given are set exactly on the tracker (lower
// ones too); a manga tracked anew without them gets the read history's suggestion, synced
// as a read (never lowering the tracker's).
type TrackReq struct {
	// Progress is the chapters read, nil keeps it.
	Progress *int `json:"progress,omitempty"`
	// Started is the start date (YYYY-MM-DD), nil keeps it, "" clears it here.
	Started *string `json:"started,omitempty"`
}

// TrackerCode is the tracker's source code (anilist/al, kitsu/kt, myanimelist/mal), an
// ErrInvalid error for anything else.
func TrackerCode(tracker string) (metadata.IDCode, error) {
	src, err := client.ParseMetadataSource(tracker)
	if err != nil || client.TrackerKey(src.Code) == "" {
		return "", invalid("%q isn't a tracker: anilist (al), kitsu (kt) or myanimelist (mal)", tracker)
	}
	return src.Code, nil
}

type localTracking struct {
	core *Core
}

func (t *localTracking) Of(ctx context.Context, manga int64) ([]Track, error) {
	if _, err := t.core.manga(manga); err != nil {
		return nil, err
	}
	st := t.core.env.Storage
	user := HistoryUser(ctx)
	rows, err := st.Tracking().Of(user).List(manga)
	if err != nil {
		return nil, err
	}
	suggestion, err := st.History().Of(user).Suggestion(manga)
	if err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(client.TrackerSources))
	for _, src := range client.TrackerSources {
		tr := Track{Tracker: client.TrackerKey(src.Code), Name: src.Name, Enabled: client.TrackerEnabled(src.Code), Suggestion: suggestion}
		if tr.Account, err = client.TrackerAccount(user, src.Code); err != nil {
			return nil, err
		}
		if tr.ID, err = client.TrackerID(st.Bindings(), manga, src.Code); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Source == src.Code {
				tr.Tracked, tr.Started, tr.Progress, tr.Updated = true, r.Started, r.Progress, r.Updated
			}
		}
		out = append(out, tr)
	}
	return out, nil
}

func (t *localTracking) Set(ctx context.Context, manga int64, tracker string, req TrackReq) (Track, error) {
	code, err := TrackerCode(tracker)
	if err != nil {
		return Track{}, err
	}
	if req.Progress != nil && *req.Progress < 0 {
		return Track{}, invalid("chapters read %d is negative", *req.Progress)
	}
	if req.Started != nil && *req.Started != "" {
		if _, err := time.Parse(time.DateOnly, *req.Started); err != nil {
			return Track{}, invalid("start date %q isn't YYYY-MM-DD", *req.Started)
		}
	}
	if _, err := t.core.manga(manga); err != nil {
		return Track{}, err
	}
	synced, syncErr, err := client.SetTrack(ctx, t.core.env.Storage, HistoryUser(ctx), manga, code, req.Progress, req.Started)
	if errors.Is(err, client.ErrNoTrackerID) {
		src, _ := client.MetadataSourceOf(code)
		return Track{}, invalid("library manga %d has no %s id: link it first (TUI A, mangal library bind)", manga, src.Name)
	}
	if err != nil {
		return Track{}, err
	}
	list, err := t.Of(ctx, manga)
	if err != nil {
		return Track{}, err
	}
	for _, tr := range list {
		if tr.Tracker == client.TrackerKey(code) {
			tr.Synced = synced
			if syncErr != nil {
				tr.Error = syncErr.Error()
			}
			return tr, nil
		}
	}
	return Track{}, fmt.Errorf("tracking of library manga %d on %s is gone", manga, code)
}

func (t *localTracking) Off(ctx context.Context, manga int64, tracker string) error {
	code, err := TrackerCode(tracker)
	if err != nil {
		return err
	}
	if _, err := t.core.manga(manga); err != nil {
		return err
	}
	return t.core.env.Storage.Tracking().Of(HistoryUser(ctx)).Remove(manga, code)
}
