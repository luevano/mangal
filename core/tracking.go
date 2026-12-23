package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/storage"
)

// Tracking is the ctx's user's (HistoryUser) tracking of their mangas: their reads sync to
// the trackers (AniList, Kitsu, MyAnimeList, MangaUpdates) a manga is tracked on, nothing is sent for the
// others. A manga is a library manga (key.Manga) or a provider's manga (key.Provider and
// key.MangaID): its library manga when the library has the source, else tracked by the
// source until it joins the library.
type Tracking interface {
	// Of is the manga's tracking, one per tracker; remote adds what the trackers have
	// (a request to each tracker it has an id on and the user is logged into).
	Of(ctx context.Context, key storage.TrackKey, remote bool) ([]Track, error)
	// Set tracks the manga on the tracker (anilist, kitsu, myanimelist, mangaupdates) or changes it.
	Set(ctx context.Context, key storage.TrackKey, tracker string, req TrackReq) (Track, error)
	// Off stops tracking it there; onTracker removes it from the user's list there too
	// (else nothing is sent to the tracker).
	Off(ctx context.Context, key storage.TrackKey, tracker string, onTracker bool) error
	// Sync sends the manga's tracking now, checked against the trackers (a higher progress
	// or a start date there is taken), with the user's other pending rows; the zero key
	// sends only those.
	Sync(ctx context.Context, key storage.TrackKey) (TrackSync, error)
	// Reads is the state of marking read what the trackers say (read.from_trackers), with a
	// library manga's own switch when manga isn't 0.
	Reads(ctx context.Context, manga int64) (TrackerReads, error)
	// SetReads leaves a library manga out of it (off), or back in.
	SetReads(ctx context.Context, manga int64, off bool) (TrackerReads, error)
	// SyncReads asks the trackers for the user's lists and marks read what they have more of.
	SyncReads(ctx context.Context, opts TrackerReadOptions) (TrackerReadSync, error)
}

// Track is a manga's tracking on a tracker.
type Track struct {
	// Tracker is anilist, kitsu, myanimelist or mangaupdates, Name its name.
	Tracker string `json:"tracker"`
	Name    string `json:"name"`
	// LibraryManga is the library manga tracked, 0 for a provider's manga outside it.
	LibraryManga int64 `json:"library_manga,omitempty"`
	// Enabled is the user's switch of it (their read.history.<tracker>): off, nothing of
	// theirs syncs there.
	Enabled bool `json:"enabled"`
	// Off is why it isn't Enabled (client.TrackerOff*), "" when it is.
	Off string `json:"off,omitempty"`
	// Account is the user's account there, "" when they aren't logged in.
	Account string `json:"account,omitempty"`
	// ID is the manga's id there (a binding, else a library manga's own), "" when it isn't
	// linked; OwnID the user's own id of it there, used instead. Without either it can't be
	// tracked.
	ID      string `json:"id,omitempty"`
	OwnID   string `json:"own_id,omitempty"`
	Tracked bool   `json:"tracked"`
	// Started is the start date (YYYY-MM-DD), "" for none (the next read sets it);
	// Finished the finish date.
	Started  string `json:"started,omitempty"`
	Finished string `json:"finished,omitempty"`
	// Progress is the chapters read, Suggestion the highest chapter in the read history.
	Progress   int `json:"progress"`
	Suggestion int `json:"suggestion"`
	// NumbersRestart is when the library has a number in several volumes: a tracker's count
	// doesn't say which of them are read.
	NumbersRestart bool `json:"numbers_restart,omitempty"`
	// Status is "" until known (the tracker's after a send, or typed in).
	Status metadata.ListStatus `json:"status,omitempty"`
	// Score is in the tracker's own scale (0 none), ScoreLabel its choice in the user's
	// format.
	Score      int    `json:"score"`
	ScoreLabel string `json:"score_label"`
	Private    bool   `json:"private,omitempty"`
	// Statuses are the tracker's, Scores the choices of the user's ScoreFormat there;
	// HasPrivate is true when it has private entries.
	Statuses    []metadata.ListStatus  `json:"statuses"`
	ScoreFormat metadata.ScoreFormat   `json:"score_format"`
	Scores      []metadata.ScoreChoice `json:"scores"`
	HasPrivate  bool                   `json:"has_private,omitempty"`
	// NoDates is true when it has no start and finish dates: the row's are mangal's own.
	NoDates bool `json:"no_dates,omitempty"`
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
	// Started and Finished are the start and finish dates (YYYY-MM-DD), "" for none.
	Started  string `json:"started,omitempty"`
	Finished string `json:"finished,omitempty"`
	// Status is the tracker's own (CURRENT, reading, current, ...), ListStatus as a
	// metadata.ListStatus ("" for one it doesn't know).
	Status     string              `json:"status,omitempty"`
	ListStatus metadata.ListStatus `json:"list_status,omitempty"`
	Score      int                 `json:"score"`
	Private    bool                `json:"private,omitempty"`
	// Chapters is the manga's chapters there, 0 unknown.
	Chapters int `json:"chapters,omitempty"`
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
	// Started and Finished are the start and finish dates (YYYY-MM-DD), nil keeps them, ""
	// clears them (on the tracker too).
	Started  *string `json:"started,omitempty"`
	Finished *string `json:"finished,omitempty"`
	// Status is one of the tracker's (Track.Statuses), nil keeps it.
	Status *metadata.ListStatus `json:"status,omitempty"`
	// Score is in the tracker's own scale (Track.Scores' raw), 0 none, nil keeps it.
	Score *int `json:"score,omitempty"`
	// Private hides it from others there (Track.HasPrivate), nil keeps it.
	Private *bool `json:"private,omitempty"`
	// ID is the user's own id of the manga there (used instead of the manga's, sent anew),
	// nil keeps it, "" goes back to the manga's.
	ID *string `json:"id,omitempty"`
}

// TrackerCode is the tracker's source code (anilist/al, kitsu/kt, myanimelist/mal,
// mangaupdates/mu), an ErrInvalid error for anything else.
func TrackerCode(tracker string) (metadata.IDCode, error) {
	src, err := client.ParseMetadataSource(tracker)
	if err != nil || client.TrackerKey(src.Code) == "" {
		return "", invalid("%q isn't a tracker: anilist (al), kitsu (kt), myanimelist (mal) or mangaupdates (mu)", tracker)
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
	restart := false
	if key.Manga != 0 {
		downloads, err := st.Library().Downloads(key.Manga)
		if err != nil {
			return nil, err
		}
		restart = len(storage.ApartNumbers(downloads)) != 0
	}
	out := make([]Track, 0, len(client.TrackerSources))
	for _, src := range client.TrackerSources {
		format := client.TrackerScoreFormat(user, src.Code)
		tr := Track{Tracker: client.TrackerKey(src.Code), Name: src.Name, LibraryManga: key.Manga, Off: client.TrackerOff(user, src.Code), Suggestion: suggestion, NumbersRestart: restart,
			Statuses: client.TrackerStatuses(src.Code), Scores: format.Scores(), HasPrivate: client.TrackerPrivate(src.Code), NoDates: !client.TrackerDates(src.Code)}
		tr.Enabled = tr.Off == ""
		if tr.Account, err = client.TrackerAccount(user, src.Code); err != nil {
			return nil, err
		}
		if tr.ID, err = client.TrackerID(st.Bindings(), key, src.Code); err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Source == src.Code {
				tr.Tracked, tr.Started, tr.Progress, tr.Pending, tr.Updated, tr.OwnID = true, r.Started, r.Progress, r.Pending&^storage.PendingCheck != 0, r.Updated, r.ID
				tr.Finished, tr.Status, tr.Score, tr.Private = r.Finished, r.Status, r.Score, r.Private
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
				tr.Remote = &TrackerEntry{Found: found, Progress: e.Progress, Status: e.Status, ListStatus: e.ListStatus, Score: e.Score, Private: e.Private, Chapters: e.Chapters}
				if !e.StartDate.IsZero() {
					tr.Remote.Started = e.StartDate.Format(time.DateOnly)
				}
				if !e.FinishDate.IsZero() {
					tr.Remote.Finished = e.FinishDate.Format(time.DateOnly)
				}
				// the request may have brought the user's format
				format = client.TrackerScoreFormat(user, src.Code)
				tr.Scores = format.Scores()
			}
		}
		tr.ScoreFormat, tr.ScoreLabel = format, format.Label(tr.Score)
		if tr.Scores == nil {
			tr.Scores = []metadata.ScoreChoice{}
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
	edit := client.TrackEdit{Progress: req.Progress, Started: req.Started, Finished: req.Finished, Status: req.Status, Score: req.Score, Private: req.Private, ID: req.ID}
	if err := edit.Validate(code); err != nil {
		return Track{}, invalid("%s", err)
	}
	if key, err = t.key(key); err != nil {
		return Track{}, err
	}
	synced, syncErr, err := client.SetTrack(ctx, t.core.env.Storage, HistoryUser(ctx), key, code, edit)
	if errors.Is(err, client.ErrNoTrackerID) {
		src, _ := client.MetadataSourceOf(code)
		how := "link it first"
		if key.Manga == 0 {
			how = "bind it first"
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

func (t *localTracking) Off(ctx context.Context, key storage.TrackKey, tracker string, onTracker bool) error {
	code, err := TrackerCode(tracker)
	if err != nil {
		return err
	}
	if key, err = t.key(key); err != nil {
		return err
	}
	err = client.RemoveTrack(ctx, t.core.env.Storage, HistoryUser(ctx), key, code, onTracker)
	if errors.Is(err, client.ErrNoTrackerID) || errors.Is(err, client.ErrNotLoggedIn) {
		return invalid("%s", err)
	}
	return err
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
	sent, syncErr := client.SyncPending(ctx, t.core.env.Storage, HistoryUser(ctx))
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
	if !t.NumbersRestart && t.Remote != nil && t.Remote.Found && t.Remote.Progress > t.Suggestion {
		return t.Remote.Progress
	}
	return 0
}

// MarkTrackedReq marks every chapter of the manga numbered up to the tracker's progress
// read, not sent to the trackers (the tracker has them).
func MarkTrackedReq(key storage.TrackKey, progress int) MarkReadReq {
	return MarkReadReq{LibraryManga: key.Manga, Provider: key.Provider, MangaID: key.MangaID, Chapters: fmt.Sprintf("-%d", progress), NoSync: true}
}
