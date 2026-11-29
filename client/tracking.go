package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// TrackerSources are the metadata sources a library manga can be tracked on (their reading
// progress synced): AniList, Kitsu and MyAnimeList.
var TrackerSources = MetadataSources[:3]

// ErrNoTrackerID is a library manga without an id of the tracker: it can't be tracked
// there until it's linked or bound.
var ErrNoTrackerID = errors.New("no id of the tracker")

// TrackerKey is the tracker's name in the logins and the API (anilist, kitsu,
// myanimelist), "" for a source that isn't one.
func TrackerKey(code metadata.IDCode) string {
	switch code {
	case metadata.IDCodeAnilist:
		return cache.AnilistAuthHistory
	case metadata.IDCodeKitsu:
		return cache.KitsuAuthHistory
	case metadata.IDCodeMyAnimeList:
		return cache.MyAnimeListAuthHistory
	}
	return ""
}

// TrackerEnabled is the tracker's master switch: read.history.<tracker> (and its
// metadata.<tracker>.enabled, MyAnimeList's API client). Off, nothing syncs there.
func TrackerEnabled(code metadata.IDCode) bool {
	o := config.ReadOptions()
	switch code {
	case metadata.IDCodeAnilist:
		return o.SaveAnilist
	case metadata.IDCodeKitsu:
		return o.SaveKitsu
	case metadata.IDCodeMyAnimeList:
		return o.SaveMyAnimeList && myanimelist.Configured()
	}
	return false
}

// TrackerAccount is the user's account on the tracker, "" when they aren't logged in.
func TrackerAccount(user string, code metadata.IDCode) (string, error) {
	return cache.AuthAccount(user, TrackerKey(code))
}

// TrackerID is the library manga's id on the tracker: its sources' binding, else its own
// id (Bindings.OfLibraryManga), "" for none.
func TrackerID(bindings storage.Bindings, manga int64, code metadata.IDCode) (string, error) {
	list, err := bindings.OfLibraryManga(manga)
	if err != nil {
		return "", err
	}
	for _, b := range list {
		if b.Source == code {
			return b.ID, nil
		}
	}
	return "", nil
}

// trackerAPI is what tracking needs of a tracker's provider.
type trackerAPI interface {
	SetMangaProgressContext(ctx context.Context, id, chapterNumber int) error
	SetListEntryContext(ctx context.Context, id int, entry metadata.ListEntry) error
}

// trackerFor is the tracker as the user is logged in there, nil when they aren't: this
// process' login for the local user, an instance of the account's for another
// (ForAccount). Swapped in tests.
var trackerFor = func(ctx context.Context, user string, code metadata.IDCode) (trackerAPI, error) {
	local, err := cache.LocalUser()
	if err != nil {
		return nil, err
	}
	if user == local {
		ensure, get := anilist.EnsureLogin, anilist.Anilist
		switch code {
		case metadata.IDCodeKitsu:
			ensure, get = kitsu.EnsureLogin, kitsu.Kitsu
		case metadata.IDCodeMyAnimeList:
			ensure, get = myanimelist.EnsureLogin, myanimelist.MyAnimeList
		}
		if !loggedIn(ctx, ensure, get) {
			return nil, nil
		}
		return get()
	}
	account, err := TrackerAccount(user, code)
	if err != nil || account == "" {
		return nil, err
	}
	forAccount := anilist.ForAccount
	switch code {
	case metadata.IDCodeKitsu:
		forAccount = kitsu.ForAccount
	case metadata.IDCodeMyAnimeList:
		forAccount = myanimelist.ForAccount
	}
	return forAccount(ctx, account)
}

// trackerName is the tracker's display name.
func trackerName(code metadata.IDCode) string {
	src, _ := MetadataSourceOf(code)
	return src.Name
}

// TrackRead counts a read of the library manga's chapter by the user on the trackers it's
// tracked on, enabled (TrackerEnabled) and logged in: the chapters read go up to it, the
// start date is set to today when there's none, and that's set on the tracker (whose
// progress a read never lowers). Untracked, nothing is sent. It's the trackers synced.
func TrackRead(ctx context.Context, user string, manga int64, chapter float32) ([]string, error) {
	var on []metadata.IDCode
	for _, t := range TrackerSources {
		if TrackerEnabled(t.Code) {
			on = append(on, t.Code)
		}
	}
	return trackRead(ctx, user, manga, chapter, on)
}

func trackRead(ctx context.Context, user string, manga int64, chapter float32, sources []metadata.IDCode) ([]string, error) {
	if manga == 0 || len(sources) == 0 {
		return nil, nil
	}
	st, err := cache.Storage()
	if err != nil {
		return nil, err
	}
	tracking := st.Tracking().Of(user)
	rows, err := tracking.List(manga)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	var ready []metadata.IDCode
	apis := map[metadata.IDCode]trackerAPI{}
	var errs []error
	for _, r := range rows {
		if !slices.Contains(sources, r.Source) {
			continue
		}
		api, err := trackerFor(ctx, user, r.Source)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", trackerName(r.Source), err))
		case api == nil:
			log.Info("%s isn't logged into %s, the read of library manga %d isn't synced there", user, trackerName(r.Source), manga)
		default:
			ready = append(ready, r.Source)
			apis[r.Source] = api
		}
	}
	if len(ready) == 0 {
		return nil, errors.Join(errs...)
	}
	changed, err := tracking.Read(manga, chapter, time.Now().Format(time.DateOnly), ready...)
	if err != nil {
		return nil, errors.Join(append(errs, err)...)
	}
	var synced []string
	for _, c := range changed {
		name := trackerName(c.Source)
		err := func() error {
			id, err := trackerIntID(st.Bindings(), manga, c.Source)
			if err != nil {
				return err
			}
			if c.Progressed {
				if err := apis[c.Source].SetMangaProgressContext(ctx, id, c.Progress); err != nil {
					return err
				}
			}
			if c.StartedNow {
				started, _ := time.ParseInLocation(time.DateOnly, c.Started, time.Local)
				return apis[c.Source].SetListEntryContext(ctx, id, metadata.ListEntry{StartDate: started})
			}
			return nil
		}()
		if err != nil {
			log.Warn("sync %s's read of library manga %d to %s: %s", user, manga, name, err)
			errs = append(errs, fmt.Errorf("set progress on %s: %w", name, err))
			continue
		}
		log.Info("%s: %s's progress of library manga %d is %d (started %s)", name, user, manga, c.Progress, c.Started)
		synced = append(synced, name)
	}
	return synced, errors.Join(errs...)
}

// trackerIntID is TrackerID as the tracker's integer id, ErrNoTrackerID without one.
func trackerIntID(bindings storage.Bindings, manga int64, code metadata.IDCode) (int, error) {
	raw, err := TrackerID(bindings, manga, code)
	if err != nil {
		return 0, err
	}
	if raw == "" {
		return 0, fmt.Errorf("library manga %d: %w", manga, ErrNoTrackerID)
	}
	id, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("id %q isn't an integer", raw)
	}
	return id, nil
}

// SetTrack tracks the library manga on the tracker for the user, or changes its row:
// progress nil keeps the row's (a new row's is the read history's suggestion), started
// nil keeps it and "" clears it. Explicit values are set exactly on the tracker (lower ones
// too); a new row without them is synced as a read, never lowering the tracker's. It's
// ErrNoTrackerID when the manga has no id there.
//
// Saved, the row stays even when the sync fails: synced says whether it was sent (false
// when the tracker is off or the user isn't logged in), syncErr why it failed.
func SetTrack(ctx context.Context, user string, manga int64, code metadata.IDCode, progress *int, started *string) (synced bool, syncErr, err error) {
	if TrackerKey(code) == "" {
		return false, nil, fmt.Errorf("%q isn't a tracker", code)
	}
	if progress != nil && *progress < 0 {
		return false, nil, fmt.Errorf("chapters read %d is negative", *progress)
	}
	var startDate time.Time
	if started != nil && *started != "" {
		if startDate, err = time.ParseInLocation(time.DateOnly, *started, time.Local); err != nil {
			return false, nil, fmt.Errorf("start date %q isn't YYYY-MM-DD", *started)
		}
	}
	st, err := cache.Storage()
	if err != nil {
		return false, nil, err
	}
	id, err := trackerIntID(st.Bindings(), manga, code)
	if err != nil {
		return false, nil, err
	}
	tracking := st.Tracking().Of(user)
	rows, err := tracking.List(manga)
	if err != nil {
		return false, nil, err
	}
	row := storage.Track{Manga: manga, Source: code}
	isNew := true
	for _, r := range rows {
		if r.Source == code {
			row, isNew = r, false
		}
	}
	if isNew && progress == nil {
		if row.Progress, err = st.History().Of(user).Suggestion(manga); err != nil {
			return false, nil, err
		}
	}
	if progress != nil {
		row.Progress = *progress
	}
	if started != nil {
		row.Started = *started
	}
	if err := tracking.Set(row); err != nil {
		return false, nil, err
	}

	exact := metadata.ListEntry{Progress: progress, StartDate: startDate}
	if exact.Progress == nil && exact.StartDate.IsZero() && !isNew {
		return false, nil, nil
	}
	if !TrackerEnabled(code) {
		log.Info("%s is off (read.history), %s's tracking of library manga %d isn't synced", trackerName(code), user, manga)
		return false, nil, nil
	}
	api, err := trackerFor(ctx, user, code)
	if err != nil || api == nil {
		return false, err, nil
	}
	if exact.Progress == nil && exact.StartDate.IsZero() {
		syncErr = api.SetMangaProgressContext(ctx, id, row.Progress)
	} else {
		syncErr = api.SetListEntryContext(ctx, id, exact)
	}
	if syncErr != nil {
		log.Warn("sync %s's tracking of library manga %d to %s: %s", user, manga, trackerName(code), syncErr)
		return false, syncErr, nil
	}
	return true, nil, nil
}
