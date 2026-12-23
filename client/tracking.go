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
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// TrackerSources are the metadata sources a library manga can be tracked on (their reading
// progress synced): AniList, Kitsu, MyAnimeList and MangaUpdates.
var TrackerSources = MetadataSources[:4]

// ErrNoTrackerID is a library manga without an id of the tracker: it can't be tracked
// there until it's linked or bound.
var ErrNoTrackerID = errors.New("no id of the tracker")

// ErrNotLoggedIn is a tracker the user isn't logged into, for what can't wait for a login.
var ErrNotLoggedIn = errors.New("not logged in")

// TrackerKey is the tracker's name in the logins and the API (anilist, kitsu,
// myanimelist, mangaupdates), "" for a source that isn't one.
func TrackerKey(code metadata.IDCode) string {
	switch code {
	case metadata.IDCodeAnilist:
		return cache.AnilistAuthHistory
	case metadata.IDCodeKitsu:
		return cache.KitsuAuthHistory
	case metadata.IDCodeMyAnimeList:
		return cache.MyAnimeListAuthHistory
	case metadata.IDCodeMangaUpdates:
		return cache.MangaUpdatesAuthHistory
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
			st, err := Stores()
			if err != nil {
				log.Warn("send %s's pending tracking to %s: %s", user, t.Name, err)
				return
			}
			sent, err := SyncPending(ctx, st, user, t.Code)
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
func TrackerEnabled(user string, code metadata.IDCode) bool { return TrackerOff(user, code) == "" }

// Why a tracker is off for a user (TrackerOff).
const (
	// TrackerOffServer: the server turned the metadata site off (metadata.<site>.enabled)
	TrackerOffServer = "server"
	// TrackerOffNotSetUp: the server has no client for it (MyAnimeList's client id)
	TrackerOffNotSetUp = "not_set_up"
	// TrackerOffUser: the user's own read.history.<tracker>
	TrackerOffUser = "user"
)

// TrackerOff is why the tracker is off for the user (TrackerOff*), "" when it's on.
func TrackerOff(user string, code metadata.IDCode) string {
	var setting config.UserSetting
	switch code {
	case metadata.IDCodeAnilist:
		setting = config.UserReadAnilist
	case metadata.IDCodeKitsu:
		// without the provider libmangal would fail the sync
		if !config.Metadata.Kitsu.Enabled.Get() {
			return TrackerOffServer
		}
		setting = config.UserReadKitsu
	case metadata.IDCodeMyAnimeList:
		if !config.Metadata.MyAnimeList.Enabled.Get() {
			return TrackerOffServer
		}
		if !myanimelist.Configured() {
			return TrackerOffNotSetUp
		}
		setting = config.UserReadMyAnimeList
	case metadata.IDCodeMangaUpdates:
		if !config.Metadata.MangaUpdates.Enabled.Get() {
			return TrackerOffServer
		}
		setting = config.UserReadMangaUpdates
	default:
		return TrackerOffServer
	}
	if !UserSetting(user, setting) {
		return TrackerOffUser
	}
	return ""
}

// TrackerAccount is the user's account on the tracker, "" when they aren't logged in.
func TrackerAccount(user string, code metadata.IDCode) (string, error) {
	return auth().AuthAccount(user, TrackerKey(code))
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
	RemoveListEntryContext(ctx context.Context, id int) error
	GetListProgressContext(ctx context.Context) (map[int]int, error)
	User() metadata.User
}

// refused is true for a tracker's answer sending again won't change (no such manga, an
// invalid value): the edit is dropped, not left pending.
func refused(err error) bool {
	return errors.Is(err, metadata.ErrNotFound) || errors.Is(err, metadata.ErrRejected)
}

// tracker is trackerFor, saving the user's score format there (TrackerScoreFormat).
func tracker(ctx context.Context, user string, code metadata.IDCode) (trackerAPI, error) {
	api, err := trackerFor(ctx, user, code)
	if err != nil || api == nil {
		return api, err
	}
	if code == metadata.IDCodeMangaUpdates {
		api = expiring{api, user}
	}
	if f, ok := api.User().(metadata.ScoreFormatter); ok {
		if saved, err := auth().ScoreFormat(user, TrackerKey(code)); err == nil && saved != f.ScoreFormat() {
			if err := auth().SetScoreFormat(user, TrackerKey(code), f.ScoreFormat()); err != nil {
				log.Warn("save %s's score format on %s: %s", user, trackerName(code), err)
			}
		}
	}
	return api, nil
}

// expiring is MangaUpdates' API: its sessions have no expiry to check, one rejected while
// in use marks the saved login expired.
type expiring struct {
	trackerAPI
	user string
}

func (e expiring) check(ctx context.Context, err error) error {
	if errors.Is(err, metadata.ErrUnauthorized) {
		account, aerr := TrackerAccount(e.user, metadata.IDCodeMangaUpdates)
		if aerr == nil && account != "" {
			aerr = mangaupdates.Expire(ctx, account)
		}
		if aerr != nil {
			log.Warn("mark %s's MangaUpdates login expired: %s", e.user, aerr)
		}
	}
	return err
}

func (e expiring) GetListEntryContext(ctx context.Context, id int) (metadata.ListEntryState, bool, error) {
	state, found, err := e.trackerAPI.GetListEntryContext(ctx, id)
	return state, found, e.check(ctx, err)
}

func (e expiring) SetListEntryContext(ctx context.Context, id int, entry metadata.ListEntry) error {
	return e.check(ctx, e.trackerAPI.SetListEntryContext(ctx, id, entry))
}

func (e expiring) RemoveListEntryContext(ctx context.Context, id int) error {
	return e.check(ctx, e.trackerAPI.RemoveListEntryContext(ctx, id))
}

func (e expiring) GetListProgressContext(ctx context.Context) (map[int]int, error) {
	list, err := e.trackerAPI.GetListProgressContext(ctx)
	return list, e.check(ctx, err)
}

// ListProgress is the chapters read of the user's whole list on the tracker, by its ids,
// nil when they have no account there.
func ListProgress(ctx context.Context, user string, code metadata.IDCode) (map[int]int, error) {
	account, err := TrackerAccount(user, code)
	if err != nil || account == "" {
		return nil, err
	}
	api, err := tracker(ctx, user, code)
	if err != nil {
		return nil, err
	}
	if api == nil {
		return nil, fmt.Errorf("%w: log in again", ErrNotLoggedIn)
	}
	return api.GetListProgressContext(ctx)
}

// TrackerScoreFormat is the user's score format on the tracker, as their account there had
// it the last time it was used; before that the one showing the tracker's raw score
// (AniList POINT_100, Kitsu advanced).
func TrackerScoreFormat(user string, code metadata.IDCode) metadata.ScoreFormat {
	if f, err := auth().ScoreFormat(user, TrackerKey(code)); err == nil && f.Scores() != nil {
		return f
	}
	switch code {
	case metadata.IDCodeKitsu:
		return metadata.ScoreKitsuAdvanced
	case metadata.IDCodeMyAnimeList:
		return metadata.ScoreMyAnimeList
	case metadata.IDCodeMangaUpdates:
		return metadata.ScoreMangaUpdates
	}
	return metadata.ScoreAnilist100
}

// TrackerStatuses are the list statuses of the tracker: every tracker has them all (Kitsu's
// rereading is reading again, reconsuming; MangaUpdates has no list for it, see its
// SetListEntry).
func TrackerStatuses(metadata.IDCode) []metadata.ListStatus {
	return metadata.ListStatuses
}

// TrackerPrivate is true when the tracker has private entries (not MyAnimeList nor
// MangaUpdates).
func TrackerPrivate(code metadata.IDCode) bool {
	return code != metadata.IDCodeMyAnimeList && code != metadata.IDCodeMangaUpdates
}

// TrackerDates is true when the tracker has start and finish dates (not MangaUpdates):
// without them the ones here are mangal's own.
func TrackerDates(code metadata.IDCode) bool {
	return code != metadata.IDCodeMangaUpdates
}

// maxScore is the tracker's highest raw score.
func maxScore(code metadata.IDCode) int {
	switch code {
	case metadata.IDCodeKitsu:
		return 20
	case metadata.IDCodeMyAnimeList:
		return 10
	}
	return 100
}

// trackerFor is the tracker as the user is logged in there, nil when they aren't: this
// process' login for the local user, an instance of the account's for another
// (ForAccount). Swapped in tests.
var trackerFor = func(ctx context.Context, user string, code metadata.IDCode) (trackerAPI, error) {
	local, err := localUser()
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
		case metadata.IDCodeMangaUpdates:
			ensure, get = mangaupdates.EnsureLogin, mangaupdates.MangaUpdates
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
	case metadata.IDCodeMangaUpdates:
		forAccount = mangaupdates.ForAccount
	}
	return forAccount(ctx, account)
}

// trackerName is the tracker's display name.
func trackerName(code metadata.IDCode) string {
	src, _ := MetadataSourceOf(code)
	return src.Name
}

// EnabledTrackers are the trackers the user's switch is on of (TrackerEnabled).
func EnabledTrackers(user string) []metadata.IDCode {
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
// at's day when there's none, and the row is pending until the tracker has it. Then the
// user's pending rows are sent (SyncPending). Untracked, nothing is sent. It's the trackers
// something was sent to.
func TrackRead(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, chapter float32, at time.Time) ([]string, error) {
	return trackRead(ctx, st, user, key, chapter, at, EnabledTrackers(user))
}

func trackRead(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, chapter float32, at time.Time, sources []metadata.IDCode) ([]string, error) {
	if (key.Manga == 0 && key.MangaID == "") || len(sources) == 0 {
		return nil, nil
	}
	if _, err := st.Tracking().Of(user).Read(key, chapter, at.Local().Format(time.DateOnly), sources...); err != nil {
		return nil, err
	}
	sent, err := SyncPending(ctx, st, user)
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
// one, a row the tracker refuses (refused) is dropped.
func SyncPending(ctx context.Context, st storage.Storage, user string, codes ...metadata.IDCode) ([]storage.Track, error) {
	enabled := EnabledTrackers(user)
	if len(codes) == 0 {
		codes = enabled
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
			if api, err = tracker(ctx, user, r.Source); err != nil || api == nil {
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
		err := send(ctx, st, tracking, api, r)
		switch {
		case errors.Is(err, ErrNoTrackerID):
			log.Info("%s: %s, its tracking waits for one", name, err)
		case refused(err):
			// nothing to retry: no longer pending, the tracker's other rows still go
			log.Warn("%s refused %s's tracking of %s, dropped: %s", name, user, r.TrackKey, err)
			errs = append(errs, fmt.Errorf("%s refused %s: %w", name, r.TrackKey, err))
			r.Pending = 0
			if err := tracking.Set(r); err != nil {
				errs = append(errs, err)
			}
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
// storage.Pending): typed values are set exactly (an empty date clears it there); a read
// never lowers the tracker's progress (a higher one there is taken here), the tracker's
// start date is kept (and taken here) when it has one, and moving the progress forward
// sets the status (applyRead).
func send(ctx context.Context, st storage.Storage, tracking storage.Tracking, api trackerAPI, row storage.Track) error {
	id, err := trackerIntID(st.Bindings(), row.TrackKey, row.Source, row.ID)
	if err != nil {
		return err
	}
	after := row
	var entry metadata.ListEntry
	write := true
	if row.Pending&storage.PendingProgress != 0 {
		entry.Progress = &after.Progress
	}
	if row.Pending&storage.PendingStarted != 0 {
		entry.StartDate, entry.ClearStartDate = localDate(row.Started), row.Started == ""
	}
	if row.Pending&storage.PendingFinished != 0 {
		entry.FinishDate, entry.ClearFinishDate = localDate(row.Finished), row.Finished == ""
	}
	if row.Pending&storage.PendingStatus != 0 {
		entry.Status = row.Status
	}
	if row.Pending&storage.PendingScore != 0 {
		entry.Score = &after.Score
	}
	if row.Pending&storage.PendingPrivate != 0 {
		entry.Private = &after.Private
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
		if found {
			// what wasn't typed in is the tracker's
			if row.Pending&storage.PendingStatus == 0 {
				after.Status = remote.ListStatus
			}
			if row.Pending&storage.PendingScore == 0 {
				after.Score = remote.Score
			}
			if row.Pending&storage.PendingFinished == 0 && TrackerDates(row.Source) {
				after.Finished = ""
				if !remote.FinishDate.IsZero() {
					after.Finished = remote.FinishDate.Format(time.DateOnly)
				}
			}
			if row.Pending&storage.PendingPrivate == 0 {
				after.Private = remote.Private
			}
		}
		if entry.Progress == nil {
			after.Progress = max(row.Progress, remote.Progress)
			if !found || after.Progress > remote.Progress {
				entry.Progress = &after.Progress
			}
		}
		if !found || after.Progress > remote.Progress {
			applyRead(&after, &entry, row, remote.Chapters, !found, finishedOn(st, tracking.User, row.TrackKey, after.Progress))
		}
		write = !found || entry != (metadata.ListEntry{})
	}
	if write {
		if err := api.SetListEntryContext(ctx, id, entry); err != nil {
			return err
		}
	}
	log.Info("%s: %s %s, %d chapters read (started %s, %s)", trackerName(row.Source), tracking.User, row.TrackKey, after.Progress, after.Started, after.Status)
	_, err = tracking.Sent(row, after)
	return err
}

// finishedOn is the day the chapter the progress is at was read (a reader's books come in
// long after), today when the read history doesn't have it.
func finishedOn(st storage.Storage, user string, key storage.TrackKey, progress int) string {
	reads, err := st.History().Of(user).ReadSet(key)
	if err != nil {
		log.Warn("when %s was finished: %s", key, err)
	}
	var last time.Time
	for number, list := range reads {
		for _, r := range list {
			if int(number) >= progress && r.Last.After(last) {
				last = r.Last
			}
		}
	}
	if last.IsZero() {
		last = time.Now()
	}
	return last.Local().Format(time.DateOnly)
}

// applyRead is what moving the progress forward (a read, or a new entry: isNew) changes
// on the tracker, unless typed in: a completed entry stays completed; the last chapter
// (chapters known) completes it, on the finish date; a rereading entry stays rereading;
// else it's being read (a new entry without chapters read is planned).
func applyRead(after *storage.Track, entry *metadata.ListEntry, row storage.Track, chapters int, isNew bool, finished string) {
	if row.Pending&storage.PendingStatus != 0 {
		return
	}
	status := after.Status
	switch {
	case status == metadata.ListCompleted:
	case chapters > 0 && after.Progress >= chapters:
		status = metadata.ListCompleted
		if row.Pending&storage.PendingFinished == 0 {
			after.Finished = finished
			entry.FinishDate = localDate(after.Finished)
		}
	case status == metadata.ListRereading:
	case isNew && after.Progress == 0:
		status = metadata.ListPlanToRead
	default:
		status = metadata.ListReading
	}
	if status != after.Status || isNew {
		after.Status, entry.Status = status, status
	}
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
	api, err := tracker(ctx, user, code)
	if err != nil {
		return metadata.ListEntryState{}, false, err
	}
	if api == nil {
		return metadata.ListEntryState{}, false, fmt.Errorf("not logged into %s", trackerName(code))
	}
	return api.GetListEntryContext(ctx, id)
}

// TrackEdit is what SetTrack changes of a tracking, nil keeps it.
type TrackEdit struct {
	// Progress is the chapters read.
	Progress *int
	// Started and Finished are the start and finish dates (YYYY-MM-DD), "" clears them
	// (on the tracker too).
	Started, Finished *string
	Status            *metadata.ListStatus
	// Score is in the tracker's own scale (TrackerScoreFormat), 0 none.
	Score   *int
	Private *bool
	// ID is the user's own id of the manga there, "" goes back to the manga's.
	ID *string
}

// Validate checks the edit's values for the tracker.
func (e TrackEdit) Validate(code metadata.IDCode) error {
	if e.Progress != nil && *e.Progress < 0 {
		return fmt.Errorf("chapters read %d is negative", *e.Progress)
	}
	for what, date := range map[string]*string{"start": e.Started, "finish": e.Finished} {
		if date != nil && *date != "" {
			if _, err := time.ParseInLocation(time.DateOnly, *date, time.Local); err != nil {
				return fmt.Errorf("%s date %q isn't YYYY-MM-DD", what, *date)
			}
		}
	}
	if e.ID != nil && *e.ID != "" {
		if n, err := strconv.Atoi(*e.ID); err != nil || n <= 0 {
			return fmt.Errorf("id %q isn't a positive integer", *e.ID)
		}
	}
	if !TrackerDates(code) && (e.Started != nil && *e.Started != "" || e.Finished != nil && *e.Finished != "") {
		return fmt.Errorf("%s has no start or finish dates", trackerName(code))
	}
	if e.Status != nil && !slices.Contains(TrackerStatuses(code), *e.Status) {
		return fmt.Errorf("%s has no status %q", trackerName(code), *e.Status)
	}
	if e.Score != nil && (*e.Score < 0 || *e.Score > maxScore(code) || (code == metadata.IDCodeKitsu && *e.Score == 1) ||
		(code == metadata.IDCodeMangaUpdates && *e.Score > 0 && *e.Score < 10)) {
		return fmt.Errorf("score %d isn't one of %s's", *e.Score, trackerName(code))
	}
	if e.Private != nil && !TrackerPrivate(code) {
		return fmt.Errorf("%s has no private entries", trackerName(code))
	}
	return nil
}

// SetTrack tracks the manga on the tracker for the user, or changes its row (the edit's
// values, nil keeps one): a new row's progress is the read history's suggestion (or the
// tracker's when it's higher), its start date the tracker's. Values given are set exactly
// on the tracker (lower ones too, an empty date clears it there); a new row is sent as a
// read (never lowering the tracker's). A new own id (edit.ID) is the user's from now on:
// the row is sent as a read again, to that id. It's ErrNoTrackerID when there's no id.
//
// Saved, the row stays even when the send fails, pending until the tracker has it: synced
// says whether it was sent (false when the tracker is off or the user isn't logged in),
// syncErr why it failed.
func SetTrack(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, code metadata.IDCode, edit TrackEdit) (synced bool, syncErr, err error) {
	if TrackerKey(code) == "" {
		return false, nil, fmt.Errorf("%q isn't a tracker", code)
	}
	// MangaUpdates' ids are also given as its pages have them (base 36)
	if src, _ := MetadataSourceOf(code); code == metadata.IDCodeMangaUpdates && edit.ID != nil && *edit.ID != "" {
		id, err := src.ParseID(*edit.ID)
		if err != nil {
			return false, nil, err
		}
		edit.ID = &id
	}
	if err := edit.Validate(code); err != nil {
		return false, nil, err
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
	before := row
	newID := false
	if id := edit.ID; id != nil {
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
		if edit.Progress == nil {
			if row.Progress, err = st.History().Of(user).Suggestion(key); err != nil {
				return false, nil, err
			}
		}
	}
	if edit.Progress != nil {
		row.Progress = *edit.Progress
		row.Pending |= storage.PendingProgress
	}
	if edit.Started != nil {
		row.Started = *edit.Started
		row.Pending |= storage.PendingStarted
	}
	if edit.Finished != nil {
		row.Finished = *edit.Finished
		row.Pending |= storage.PendingFinished
	}
	if edit.Status != nil {
		row.Status = *edit.Status
		row.Pending |= storage.PendingStatus
	}
	if edit.Score != nil {
		row.Score = *edit.Score
		row.Pending |= storage.PendingScore
	}
	if edit.Private != nil {
		row.Private = *edit.Private
		row.Pending |= storage.PendingPrivate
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
	api, err := tracker(ctx, user, code)
	if err != nil || api == nil {
		return false, err, nil
	}
	if syncErr = send(ctx, st, tracking, api, row); syncErr != nil {
		if refused(syncErr) {
			// nothing to retry: the edit isn't kept
			undo := tracking.Set(before)
			if isNew {
				undo = tracking.Remove(key, code)
			}
			if undo != nil {
				log.Warn("undo %s's refused tracking of %s: %s", user, key, undo)
			}
			return false, nil, fmt.Errorf("%s refused it: %w", trackerName(code), syncErr)
		}
		log.Warn("send %s's tracking of %s to %s: %s", user, key, trackerName(code), syncErr)
		return false, syncErr, nil
	}
	return true, nil, nil
}

// RemoveTrack stops tracking the manga on the tracker for the user; onTracker removes it
// from their list there too first (the tracking stays when that fails).
func RemoveTrack(ctx context.Context, st storage.Storage, user string, key storage.TrackKey, code metadata.IDCode, onTracker bool) error {
	tracking := st.Tracking().Of(user)
	if onTracker {
		rows, err := tracking.List(key)
		if err != nil {
			return err
		}
		own := ""
		for _, r := range rows {
			if r.Source == code {
				own = r.ID
			}
		}
		id, err := trackerIntID(st.Bindings(), key, code, own)
		if err != nil {
			return err
		}
		api, err := tracker(ctx, user, code)
		if err != nil {
			return err
		}
		if api == nil {
			return fmt.Errorf("%s: %w", trackerName(code), ErrNotLoggedIn)
		}
		if err := api.RemoveListEntryContext(ctx, id); err != nil {
			return fmt.Errorf("remove from %s: %w", trackerName(code), err)
		}
		log.Info("%s: %s removed %s from their list", trackerName(code), user, key)
	}
	return tracking.Remove(key, code)
}
