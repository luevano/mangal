package core

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/storage"
)

// Tracking is the ctx's user's (HistoryUser) tracking of their mangas: their reads sync to
// the trackers (AniList, Kitsu, MyAnimeList) a manga is tracked on, nothing is sent for the
// others. A manga is a library manga (key.Manga) or a provider's manga (key.Provider and
// key.MangaID): its library manga when the library has the source, else tracked by the
// source until it joins the library.
type Tracking interface {
	// Of is the manga's tracking, one per tracker; remote adds what the trackers have
	// (a request to each tracker it has an id on and the user is logged into).
	Of(ctx context.Context, key storage.TrackKey, remote bool) ([]Track, error)
	// Set tracks the manga on the tracker (anilist, kitsu, myanimelist) or changes it.
	Set(ctx context.Context, key storage.TrackKey, tracker string, req TrackReq) (Track, error)
	// Off stops tracking it there; nothing is sent to the tracker.
	Off(ctx context.Context, key storage.TrackKey, tracker string) error
	// Sync sends the manga's tracking now, checked against the trackers (a higher progress
	// or a start date there is taken), with the user's other pending rows; the zero key
	// sends only those.
	Sync(ctx context.Context, key storage.TrackKey) (TrackSync, error)
}

// Track is a manga's tracking on a tracker.
type Track struct {
	// Tracker is anilist, kitsu or myanimelist, Name its name.
	Tracker string `json:"tracker"`
	Name    string `json:"name"`
	// LibraryManga is the library manga tracked, 0 for a provider's manga outside it.
	LibraryManga int64 `json:"library_manga,omitempty"`
	// Enabled is the user's switch of it (their read.history.<tracker>): off, nothing of
	// theirs syncs there.
	Enabled bool `json:"enabled"`
	// Account is the user's account there, "" when they aren't logged in.
	Account string `json:"account,omitempty"`
	// ID is the manga's id there (a binding, else a library manga's own), "" when it isn't
	// linked; OwnID the user's own id of it there, used instead. Without either it can't be
	// tracked.
	ID      string `json:"id,omitempty"`
	OwnID   string `json:"own_id,omitempty"`
	Tracked bool   `json:"tracked"`
	// Started is the start date (YYYY-MM-DD), "" for none (the next read sets it).
	Started string `json:"started,omitempty"`
	// Progress is the chapters read, Suggestion the highest chapter in the read history.
	Progress   int `json:"progress"`
	Suggestion int `json:"suggestion"`
	// Pending is true while the tracker doesn't have the row yet (not logged in, a failed
	// send, the tracker off): it's sent on the next read, login or Sync.
	Pending bool      `json:"pending,omitempty"`
	Updated time.Time `json:"updated,omitzero"`
	// Remote is what the tracker has (Of with remote), RemoteError why it couldn't be read.
	Remote      *TrackerEntry `json:"remote,omitempty"`
	RemoteError string        `json:"remote_error,omitempty"`
	// Synced is true when Set sent it to the tracker, Error why that failed.
	Synced bool   `json:"synced,omitempty"`
	Error  string `json:"error,omitempty"`
}

// TrackerEntry is the user's list entry of a manga on a tracker.
type TrackerEntry struct {
	// Found is false when the manga isn't in their list there.
	Found    bool `json:"found"`
	Progress int  `json:"progress"`
	// Started is the start date (YYYY-MM-DD), "" for none.
	Started string `json:"started,omitempty"`
	// Status is the tracker's own (CURRENT, reading, current, ...).
	Status string `json:"status,omitempty"`
}

// TrackSync is what a Sync sent: rows sent, rows still pending and why.
type TrackSync struct {
	Sent    int    `json:"sent"`
	Pending int    `json:"pending"`
	Error   string `json:"error,omitempty"`
}

// TrackReq is how Set tracks a manga: values given are set exactly on the tracker (lower
// ones too); a manga tracked anew without them gets the read history's suggestion (or the
// tracker's progress when higher, and its start date), sent as a read (never lowering
// the tracker's).
type TrackReq struct {
	// Progress is the chapters read, nil keeps it.
	Progress *int `json:"progress,omitempty"`
	// Started is the start date (YYYY-MM-DD), nil keeps it, "" clears it here.
	Started *string `json:"started,omitempty"`
	// ID is the user's own id of the manga there (used instead of the manga's, sent anew),
	// nil keeps it, "" goes back to the manga's.
	ID *string `json:"id,omitempty"`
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

// key is the stored key of the manga: a provider's manga is its library manga when the
// library has it.
func (t *localTracking) key(key storage.TrackKey) (storage.TrackKey, error) {
	if key.Manga != 0 {
		_, err := t.core.manga(key.Manga)
		return storage.TrackKey{Manga: key.Manga}, err
	}
	return t.core.env.Resolve(key)
}

func (t *localTracking) Of(ctx context.Context, key storage.TrackKey, remote bool) ([]Track, error) {
	key, err := t.key(key)
	if err != nil {
		return nil, err
	}
	st := t.core.env.Storage
	user := HistoryUser(ctx)
	rows, err := st.Tracking().Of(user).List(key)
	if err != nil {
		return nil, err
	}
	suggestion, err := st.History().Of(user).Suggestion(key)
	if err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(client.TrackerSources))
	for _, src := range client.TrackerSources {
		tr := Track{Tracker: client.TrackerKey(src.Code), Name: src.Name, LibraryManga: key.Manga, Enabled: client.TrackerEnabled(user, src.Code), Suggestion: suggestion}
		if tr.Account, err = client.TrackerAccount(user, src.Code); err != nil {
			return nil, err
		}
		if tr.ID, err = client.TrackerID(st.Bindings(), key, src.Code); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Source == src.Code {
				tr.Tracked, tr.Started, tr.Progress, tr.Pending, tr.Updated, tr.OwnID = true, r.Started, r.Progress, r.Pending&^storage.PendingCheck != 0, r.Updated, r.ID
			}
		}
		if remote && tr.Enabled && tr.Account != "" && (tr.ID != "" || tr.OwnID != "") {
			e, found, err := client.TrackerEntry(ctx, st, user, key, src.Code, tr.OwnID)
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				tr.RemoteError = err.Error()
			} else {
				tr.Remote = &TrackerEntry{Found: found, Progress: e.Progress, Status: e.Status}
				if !e.StartDate.IsZero() {
					tr.Remote.Started = e.StartDate.Format(time.DateOnly)
				}
			}
		}
		out = append(out, tr)
	}
	return out, nil
}

func (t *localTracking) Set(ctx context.Context, key storage.TrackKey, tracker string, req TrackReq) (Track, error) {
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
	if key, err = t.key(key); err != nil {
		return Track{}, err
	}
	if req.ID != nil && *req.ID != "" {
		if n, err := strconv.Atoi(*req.ID); err != nil || n <= 0 {
			return Track{}, invalid("id %q isn't a positive integer", *req.ID)
		}
	}
	synced, syncErr, err := client.SetTrack(ctx, t.core.env.Storage, HistoryUser(ctx), key, code, req.Progress, req.Started, req.ID)
	if errors.Is(err, client.ErrNoTrackerID) {
		src, _ := client.MetadataSourceOf(code)
		how := "link it first (TUI A, mangal library bind)"
		if key.Manga == 0 {
			how = "bind it first (mangal bind)"
		}
		return Track{}, invalid("%s has no %s id: %s, or pick your own", key, src.Name, how)
	}
	if err != nil {
		return Track{}, err
	}
	list, err := t.Of(ctx, key, false)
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
	return Track{}, fmt.Errorf("tracking of %s on %s is gone", key, code)
}

func (t *localTracking) Off(ctx context.Context, key storage.TrackKey, tracker string) error {
	code, err := TrackerCode(tracker)
	if err != nil {
		return err
	}
	if key, err = t.key(key); err != nil {
		return err
	}
	return t.core.env.Storage.Tracking().Of(HistoryUser(ctx)).Remove(key, code)
}

func (t *localTracking) Sync(ctx context.Context, key storage.TrackKey) (TrackSync, error) {
	tracking := t.core.env.Storage.Tracking().Of(HistoryUser(ctx))
	if key != (storage.TrackKey{}) {
		var err error
		if key, err = t.key(key); err != nil {
			return TrackSync{}, err
		}
		if err := tracking.Resend(key); err != nil {
			return TrackSync{}, err
		}
	}
	sent, syncErr := client.SyncPending(ctx, HistoryUser(ctx))
	if ctx.Err() != nil {
		return TrackSync{}, ctx.Err()
	}
	left, err := tracking.PendingRows()
	if err != nil {
		return TrackSync{}, err
	}
	out := TrackSync{Sent: len(sent), Pending: len(left)}
	if syncErr != nil {
		out.Error = syncErr.Error()
	}
	return out, nil
}

// Ahead is the tracker's chapters read when they're more than the read history's (Of with
// remote), else 0: what MarkTrackedReq marks read.
func (t Track) Ahead() int {
	if t.Remote != nil && t.Remote.Found && t.Remote.Progress > t.Suggestion {
		return t.Remote.Progress
	}
	return 0
}

// MarkTrackedReq marks every chapter of the manga numbered up to the tracker's progress
// read, not sent to the trackers (the tracker has them).
func MarkTrackedReq(key storage.TrackKey, progress int) MarkReadReq {
	return MarkReadReq{LibraryManga: key.Manga, Provider: key.Provider, MangaID: key.MangaID, Chapters: fmt.Sprintf("-%d", progress), NoSync: true}
}
