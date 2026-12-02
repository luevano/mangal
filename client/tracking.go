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
	"github.com/luevano/mangal/v5/client/internal/logins"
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

func init() {
	// a login sends what waited for it
	logins.OnLogin = func(ctx context.Context, user, history string) {
		for _, t := range TrackerSources {
			if TrackerKey(t.Code) != history || !TrackerEnabled(user, t.Code) {
				continue
			}
			sent, err := SyncPending(ctx, user, t.Code)
			if err != nil {
				log.Warn("send %s's pending tracking to %s: %s", user, t.Name, err)
			} else if len(sent) > 0 {
				log.Info("sent %s's pending tracking of %d mangas to %s", user, len(sent), t.Name)
			}
		}
	}
}

// TrackerEnabled is the user's switch of the tracker: their read.history.<tracker> (and
// the server's metadata.<tracker>.enabled, MyAnimeList's API client). Off, nothing of
// theirs syncs there.
func TrackerEnabled(user string, code metadata.IDCode) bool {
	switch code {
	case metadata.IDCodeAnilist:
		return UserSetting(user, config.UserReadAnilist)
	case metadata.IDCodeKitsu:
		// without the provider libmangal would fail the sync
		return config.Metadata.Kitsu.Enabled.Get() && UserSetting(user, config.UserReadKitsu)
	case metadata.IDCodeMyAnimeList:
		return config.Metadata.MyAnimeList.Enabled.Get() && myanimelist.Configured() && UserSetting(user, config.UserReadMyAnimeList)
	}
	return false
}

// TrackerAccount is the user's account on the tracker, "" when they aren't logged in.
func TrackerAccount(user string, code metadata.IDCode) (string, error) {
	return cache.AuthAccount(user, TrackerKey(code))
}

// TrackerID is the manga's id on the tracker, "" for none: a library manga's own id, else
// its sources' binding (the current one's first, Bindings.OfLibraryManga); a provider's
// manga outside the library, its binding.
func TrackerID(bindings storage.Bindings, key storage.TrackKey, code metadata.IDCode) (string, error) {
	var list []storage.Binding
	var err error
	if key.Manga != 0 {
		list, err = bindings.OfLibraryManga(key.Manga)
	} else {
		list, err = bindings.Get(key.Provider, key.MangaID)
	}
	if err != nil {
		return "", err
	}
	// the library manga's own id first, then its current source's
	for _, own := range []bool{true, false} {
		for _, b := range list {
			if b.Source == code && (b.Provider == "") == own {
				return b.ID, nil
			}
		}
	}
	return "", nil
}

// trackerAPI is what tracking needs of a tracker's provider.
type trackerAPI interface {
	GetListEntryContext(ctx context.Context, id int) (metadata.ListEntryState, bool, error)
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

// enabledTrackers are the trackers the user's switch is on of (TrackerEnabled).
func enabledTrackers(user string) []metadata.IDCode {
	var on []metadata.IDCode
	for _, t := range TrackerSources {
		if TrackerEnabled(user, t.Code) {
			on = append(on, t.Code)
		}
	}
	return on
}

// TrackRead counts a read of the manga's chapter by the user on the trackers it's tracked
// on and enabled (TrackerEnabled): the chapters read go up to it, the start date is set to
// today when there's none, and the row is pending until the tracker has it. Then the
// user's pending rows are sent (SyncPending). Untracked, nothing is sent. It's the trackers
// something was sent to.
func TrackRead(ctx context.Context, user string, key storage.TrackKey, chapter float32) ([]string, error) {
	return trackRead(ctx, user, key, chapter, enabledTrackers(user))
}

func trackRead(ctx context.Context, user string, key storage.TrackKey, chapter float32, sources []metadata.IDCode) ([]string, error) {
	if (key.Manga == 0 && key.MangaID == "") || len(sources) == 0 {
		return nil, nil
	}
	st, err := cache.Storage()
	if err != nil {
		return nil, err
	}
	if _, err := st.Tracking().Of(user).Read(key, chapter, time.Now().Format(time.DateOnly), sources...); err != nil {
		return nil, err
	}
	sent, err := SyncPending(ctx, user)
	return trackerNames(sent), err
}

// trackerNames are the rows' trackers, once each.
func trackerNames(rows []storage.Track) []string {
	var names []string
	for _, r := range rows {
		if name := trackerName(r.Source); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// SyncPending sends the user's pending rows (all their mangas) to the trackers given (the
// enabled ones when none) where they're logged in, and is the rows sent. A tracker that
// fails keeps the rest of its rows for the next time, a row without an id there waits for
// one.
func SyncPending(ctx context.Context, user string, codes ...metadata.IDCode) ([]storage.Track, error) {
	enabled := enabledTrackers(user)
	if len(codes) == 0 {
		codes = enabled
	}
	st, err := cache.Storage()
	if err != nil {
		return nil, err
	}
	tracking := st.Tracking().Of(user)
	rows, err := tracking.PendingRows()
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	apis := map[metadata.IDCode]trackerAPI{}
	skip := map[metadata.IDCode]bool{}
	var sent []storage.Track
	var errs []error
	for _, r := range rows {
		if !slices.Contains(codes, r.Source) || !slices.Contains(enabled, r.Source) || skip[r.Source] {
			continue
		}
		name := trackerName(r.Source)
		api := apis[r.Source]
		if api == nil {
			if api, err = trackerFor(ctx, user, r.Source); err != nil || api == nil {
				if err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", name, err))
				} else {
					log.Info("%s isn't logged into %s, its tracking waits", user, name)
				}
				skip[r.Source] = true
				continue
			}
			apis[r.Source] = api
		}
		err := send(ctx, tracking, st.Bindings(), api, r)
		switch {
		case errors.Is(err, ErrNoTrackerID):
			log.Info("%s: %s, its tracking waits for one", name, err)
		case err != nil:
			log.Warn("send %s's tracking of %s to %s: %s", user, r.TrackKey, name, err)
			errs = append(errs, fmt.Errorf("send to %s: %w", name, err))
			skip[r.Source] = true
		default:
			sent = append(sent, r)
		}
	}
	return sent, errors.Join(errs...)
}

// send sends the pending row to the tracker and saves what the tracker has after (see
// storage.Pending): typed values are set exactly; a read never lowers the tracker's
// progress (a higher one there is taken here), and the tracker's start date is kept (and
// taken here) when it has one.
func send(ctx context.Context, tracking storage.Tracking, bindings storage.Bindings, api trackerAPI, row storage.Track) error {
	id, err := trackerIntID(bindings, row.TrackKey, row.Source, row.ID)
	if err != nil {
		return err
	}
	after := row
	var entry metadata.ListEntry
	write := true
	if row.Pending&storage.PendingProgress != 0 {
		entry.Progress = &after.Progress
	}
	if row.Pending&storage.PendingStarted != 0 && row.Started != "" {
		entry.StartDate = localDate(row.Started)
	}
	if row.Pending&storage.PendingRead != 0 {
		remote, found, err := api.GetListEntryContext(ctx, id)
		if err != nil {
			return err
		}
		if row.Pending&storage.PendingStarted == 0 {
			switch {
			case found && !remote.StartDate.IsZero():
				after.Started = remote.StartDate.Format(time.DateOnly)
			case row.Started != "":
				entry.StartDate = localDate(row.Started)
			}
		}
		if entry.Progress == nil {
			after.Progress = max(row.Progress, remote.Progress)
			if !found || after.Progress > remote.Progress {
				entry.Progress = &after.Progress
			}
		}
		write = !found || entry.Progress != nil || !entry.StartDate.IsZero()
	}
	if write {
		if err := api.SetListEntryContext(ctx, id, entry); err != nil {
			return err
		}
	}
	log.Info("%s: %s %s, %d chapters read (started %s)", trackerName(row.Source), tracking.User, row.TrackKey, after.Progress, after.Started)
	_, err = tracking.Sent(row, after)
	return err
}

// localDate is the YYYY-MM-DD date (valid) as a local time.
func localDate(date string) time.Time {
	d, _ := time.ParseInLocation(time.DateOnly, date, time.Local)
	return d
}

// trackerIntID is the user's own id (own, a row's ID), else TrackerID, as the tracker's
// integer id; ErrNoTrackerID without one.
func trackerIntID(bindings storage.Bindings, key storage.TrackKey, code metadata.IDCode, own string) (int, error) {
	raw, err := own, error(nil)
	if raw == "" {
		if raw, err = TrackerID(bindings, key, code); err != nil {
			return 0, err
		}
	}
	if raw == "" {
		return 0, fmt.Errorf("%s: %w", key, ErrNoTrackerID)
	}
	id, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("id %q isn't an integer", raw)
	}
	return id, nil
}

// TrackerEntry is the user's list entry of the manga on the tracker, as the tracker has
// it (found false when it's not in their list), by their own id (own) or the manga's.
func TrackerEntry(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, code metadata.IDCode, own string) (metadata.ListEntryState, bool, error) {
	id, err := trackerIntID(st.Bindings(), key, code, own)
	if err != nil {
		return metadata.ListEntryState{}, false, err
	}
	api, err := trackerFor(ctx, user, code)
	if err != nil {
		return metadata.ListEntryState{}, false, err
	}
	if api == nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("not logged into %s", trackerName(code))
	}
	return api.GetListEntryContext(ctx, id)
}

// SetTrack tracks the manga on the tracker for the user, or changes its row: progress nil
// keeps the row's (a new row's is the read history's suggestion, or the tracker's when
// it's higher), started nil keeps it (a new row's is the tracker's) and "" clears it here.
// Explicit values are set exactly on the tracker (lower ones too); a new row is sent as a
// read (never lowering the tracker's). id nil keeps the user's own id of the manga there,
// "" goes back to the manga's (its binding), another is theirs from now on: the row is
// sent as a read again, to that id. It's ErrNoTrackerID when there's no id.
//
// Saved, the row stays even when the send fails, pending until the tracker has it: synced
// says whether it was sent (false when the tracker is off or the user isn't logged in),
// syncErr why it failed.
func SetTrack(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, code metadata.IDCode, progress *int, started, id *string) (synced bool, syncErr, err error) {
	if TrackerKey(code) == "" {
		return false, nil, fmt.Errorf("%q isn't a tracker", code)
	}
	if progress != nil && *progress < 0 {
		return false, nil, fmt.Errorf("chapters read %d is negative", *progress)
	}
	if started != nil && *started != "" {
		if _, err := time.ParseInLocation(time.DateOnly, *started, time.Local); err != nil {
			return false, nil, fmt.Errorf("start date %q isn't YYYY-MM-DD", *started)
		}
	}
	if id != nil && *id != "" {
		if n, err := strconv.Atoi(*id); err != nil || n <= 0 {
			return false, nil, fmt.Errorf("id %q isn't a positive integer", *id)
		}
	}
	tracking := st.Tracking().Of(user)
	rows, err := tracking.List(key)
	if err != nil {
		return false, nil, err
	}
	row := storage.Track{TrackKey: key, Source: code}
	isNew := true
	for _, r := range rows {
		if r.Source == code {
			row, isNew = r, false
		}
	}
	newID := false
	if id != nil {
		// the manga's own id is followed, not copied: a new binding moves it
		own := *id
		if bound, err := TrackerID(st.Bindings(), key, code); err != nil {
			return false, nil, err
		} else if own == bound {
			own = ""
		}
		newID, row.ID = own != row.ID, own
	}
	if _, err := trackerIntID(st.Bindings(), key, code, row.ID); err != nil {
		return false, nil, err
	}
	if newID && !isNew {
		row.Pending |= storage.PendingRead
	}
	if isNew || row.Pending&storage.PendingCheck != 0 {
		row.Pending |= storage.PendingRead
		if progress == nil {
			if row.Progress, err = st.History().Of(user).Suggestion(key); err != nil {
				return false, nil, err
			}
		}
	}
	if progress != nil {
		row.Progress = *progress
		row.Pending |= storage.PendingProgress
	}
	if started != nil {
		row.Started = *started
		if *started != "" {
			row.Pending |= storage.PendingStarted
		}
	}
	if err := tracking.Set(row); err != nil {
		return false, nil, err
	}
	if row.Pending == 0 {
		return false, nil, nil
	}
	if !TrackerEnabled(user, code) {
		log.Info("%s is off (read.history), %s's tracking of %s waits", trackerName(code), user, key)
		return false, nil, nil
	}
	api, err := trackerFor(ctx, user, code)
	if err != nil || api == nil {
		return false, err, nil
	}
	if syncErr = send(ctx, tracking, st.Bindings(), api, row); syncErr != nil {
		log.Warn("send %s's tracking of %s to %s: %s", user, key, trackerName(code), syncErr)
		return false, syncErr, nil
	}
	return true, nil, nil
}
