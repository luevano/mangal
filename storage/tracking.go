package storage

import (
	"database/sql"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/luevano/libmangal/metadata"
)

// trackingTable: a row is a library manga a user tracks on a tracker (AniList, Kitsu,
// MyAnimeList), with the start date (YYYY-MM-DD, empty for none) and the chapters read.
// It's the history topic of the revisions; tracking_seeded is set once the mangas read
// before it were tracked (SeedTracking).
const trackingTable = `CREATE TABLE tracking (
	user     TEXT NOT NULL DEFAULT '',
	manga    INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	source   TEXT NOT NULL,
	started  TEXT NOT NULL DEFAULT '',
	progress INTEGER NOT NULL DEFAULT 0,
	updated  INTEGER NOT NULL,
	PRIMARY KEY (user, manga, source)
) WITHOUT ROWID;
CREATE INDEX tracking_manga ON tracking (manga);
CREATE TRIGGER rev_tracking_insert AFTER INSERT ON tracking BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_tracking_update AFTER UPDATE ON tracking BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_tracking_delete AFTER DELETE ON tracking BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
INSERT INTO settings_meta (name, value) VALUES ('tracking_seeded', 0)`

// trackingCheck: the rows the tracker was never asked about (5.29.2's seeding left them
// pending 0) get PendingCheck, so the next read of the manga sends them.
const trackingCheck = `UPDATE tracking SET pending = 8 WHERE pending = 0`

// trackingPending: pending is what the tracker doesn't have yet (Pending bits).
// tracking_sources are the rows of a provider's manga outside the library: once the source
// joins the library (a download, a move, an added source) they move to its library manga,
// the higher progress and the start date set first winning over the library manga's own.
const trackingPending = `ALTER TABLE tracking ADD COLUMN pending INTEGER NOT NULL DEFAULT 0;
CREATE TABLE tracking_sources (
	user     TEXT NOT NULL DEFAULT '',
	provider TEXT NOT NULL,
	manga_id TEXT NOT NULL,
	source   TEXT NOT NULL,
	started  TEXT NOT NULL DEFAULT '',
	progress INTEGER NOT NULL DEFAULT 0,
	pending  INTEGER NOT NULL DEFAULT 0,
	updated  INTEGER NOT NULL,
	PRIMARY KEY (user, provider, manga_id, source)
) WITHOUT ROWID;
CREATE TRIGGER rev_tracking_sources_insert AFTER INSERT ON tracking_sources BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_tracking_sources_update AFTER UPDATE ON tracking_sources BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_tracking_sources_delete AFTER DELETE ON tracking_sources BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER tracking_sources_join AFTER INSERT ON library_sources BEGIN ` + trackingJoin + ` END;
CREATE TRIGGER tracking_sources_rejoin AFTER UPDATE OF provider, manga_id, manga ON library_sources BEGIN ` + trackingJoin + ` END`

const trackingJoin = `INSERT INTO tracking (user, manga, source, started, progress, pending, updated)
	SELECT user, NEW.manga, source, started, progress, pending, updated FROM tracking_sources WHERE provider = NEW.provider AND manga_id = NEW.manga_id
	ON CONFLICT (user, manga, source) DO UPDATE SET progress = max(progress, excluded.progress),
		started = CASE WHEN started = '' THEN excluded.started ELSE started END, pending = pending | excluded.pending, updated = max(updated, excluded.updated);
DELETE FROM tracking_sources WHERE provider = NEW.provider AND manga_id = NEW.manga_id;`

// trackingIDs: a user's own id of the manga on the tracker (tracker_id, empty: the
// manga's binding), kept when its tracking moves (the library manga's own first).
var trackingIDs = `ALTER TABLE tracking ADD COLUMN tracker_id TEXT NOT NULL DEFAULT '';
ALTER TABLE tracking_sources ADD COLUMN tracker_id TEXT NOT NULL DEFAULT '';
DROP TRIGGER attach_source;
DROP TRIGGER attach_source_update;
DROP TRIGGER attach_download;
DROP TRIGGER attach_download_update;
DROP TRIGGER detach_manga;
` + identityTriggers(trackCopyV2)

// trackingEntries: the rest of the list entry, as the tracker has it or as typed in
// (pending): status (a metadata.ListStatus, empty unknown), score (the tracker's own
// scale, 0 none), finish date (YYYY-MM-DD, empty none) and private.
var trackingEntries = `ALTER TABLE tracking ADD COLUMN status TEXT NOT NULL DEFAULT '';
ALTER TABLE tracking ADD COLUMN score INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tracking ADD COLUMN finished TEXT NOT NULL DEFAULT '';
ALTER TABLE tracking ADD COLUMN private INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tracking_sources ADD COLUMN status TEXT NOT NULL DEFAULT '';
ALTER TABLE tracking_sources ADD COLUMN score INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tracking_sources ADD COLUMN finished TEXT NOT NULL DEFAULT '';
ALTER TABLE tracking_sources ADD COLUMN private INTEGER NOT NULL DEFAULT 0;
DROP TRIGGER attach_source;
DROP TRIGGER attach_source_update;
DROP TRIGGER attach_download;
DROP TRIGGER attach_download_update;
DROP TRIGGER detach_manga;
` + identityTriggers(trackCopyV3)

// Tracking is the mangas each user tracks, in the data database. User empty is the
// server's own, as in History.
type Tracking struct {
	DB   *DB
	User string
}

// Tracking is the server's own tracking, Of a user's.
func (s Storage) Tracking() Tracking { return Tracking{DB: s.Data} }

// Of is the user's tracking.
func (t Tracking) Of(user string) Tracking { return Tracking{DB: t.DB, User: user} }

// TrackKey is the manga a row tracks: a library manga, else (Manga 0) a provider's manga
// outside the library.
type TrackKey struct {
	Manga             int64
	Provider, MangaID string
}

func (k TrackKey) String() string {
	if k.Manga != 0 {
		return fmt.Sprintf("library manga %d", k.Manga)
	}
	return fmt.Sprintf("%s %q", k.Provider, k.MangaID)
}

// table is the key's table and its condition (after user = ?), with the arguments.
func (k TrackKey) table() (table, cond string, args []any) {
	if k.Manga != 0 {
		return "tracking", "manga = ?", []any{k.Manga}
	}
	return "tracking_sources", "provider = ? AND manga_id = ?", []any{k.Provider, k.MangaID}
}

// Pending is what of a row the tracker doesn't have yet.
type Pending int

const (
	// PendingRead is a read (or a tracking turned on): the tracker's progress isn't lowered
	// and its start date is kept when it has one.
	PendingRead Pending = 1 << iota
	// PendingProgress is chapters read typed in: set exactly, lower too.
	PendingProgress
	// PendingStarted is a start date typed in: set exactly.
	PendingStarted
	// PendingCheck is a row the tracker was never asked about (the upgrade's, from the read
	// history): the next read of the manga sends it (as PendingRead) even when the chapter
	// isn't past the progress. Alone it isn't sent.
	PendingCheck
	// PendingStatus, PendingScore, PendingFinished and PendingPrivate are typed in: set
	// exactly (an empty date clears it there, as PendingStarted's).
	PendingStatus
	PendingScore
	PendingFinished
	PendingPrivate
)

// sendable are the Pending bits sent on their own.
const sendable = PendingRead | PendingProgress | PendingStarted | PendingStatus | PendingScore | PendingFinished | PendingPrivate

// Track is a manga tracked on a tracker.
type Track struct {
	TrackKey
	Source metadata.IDCode
	// Started is the start date (YYYY-MM-DD), empty for none.
	Started string
	// Progress is the chapters read.
	Progress int
	Pending  Pending
	Updated  time.Time
	// ID is the user's own id of the manga there, "" for the manga's (its binding).
	ID string
	// Status is "" when unknown, Score in the tracker's scale (0 none), Finished the finish
	// date (YYYY-MM-DD, empty for none).
	Status   metadata.ListStatus
	Score    int
	Finished string
	Private  bool
}

const trackColumns = `source, started, progress, pending, updated, tracker_id, status, score, finished, private`

// trackSelect selects the rows of both tables (key columns first), the condition and order to add
const trackSelect = `SELECT * FROM (SELECT user, manga, '' AS provider, '' AS manga_id, ` + trackColumns + ` FROM tracking
UNION ALL SELECT user, 0, provider, manga_id, ` + trackColumns + ` FROM tracking_sources) `

// trackSet sets every column but source to the new row's
const trackSet = `started = excluded.started, progress = excluded.progress, pending = excluded.pending, updated = excluded.updated,
	tracker_id = excluded.tracker_id, status = excluded.status, score = excluded.score, finished = excluded.finished, private = excluded.private`

// List is the trackers the manga is tracked on.
func (t Tracking) List(key TrackKey) ([]Track, error) {
	table, cond, args := key.table()
	list, err := queryAll(t.DB, scanTrack, trackSelect+`WHERE user = ? AND `+cond+` ORDER BY source`, append([]any{t.User}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("tracking of %s (%s): %w", key, table, err)
	}
	return list, nil
}

// PendingRows are the user's rows the trackers don't have yet.
func (t Tracking) PendingRows() ([]Track, error) {
	list, err := queryAll(t.DB, scanTrack, trackSelect+`WHERE user = ? AND pending & ? != 0 ORDER BY source, manga, provider, manga_id`, t.User, sendable)
	if err != nil {
		return nil, fmt.Errorf("pending tracking: %w", err)
	}
	return list, nil
}

func scanTrack(rows *sql.Rows) (Track, error) {
	var tr Track
	var user string
	var updated int64
	err := rows.Scan(&user, &tr.Manga, &tr.Provider, &tr.MangaID, &tr.Source, &tr.Started, &tr.Progress, &tr.Pending, &updated, &tr.ID, &tr.Status, &tr.Score, &tr.Finished, &tr.Private)
	tr.Updated = time.Unix(updated, 0)
	return tr, err
}

// LibraryRows are the user's rows of library mangas.
func (t Tracking) LibraryRows() ([]Track, error) {
	list, err := queryAll(t.DB, scanTrack, trackSelect+`WHERE user = ? AND manga != 0 ORDER BY source, manga`, t.User)
	if err != nil {
		return nil, fmt.Errorf("library tracking: %w", err)
	}
	return list, nil
}

// Set tracks the manga on the tracker, or sets its row.
func (t Tracking) Set(tr Track) error {
	t.DB.touch()
	var err error
	if tr.Manga != 0 {
		_, err = t.DB.Exec(`INSERT INTO tracking (user, manga, `+trackColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (user, manga, source) DO UPDATE SET `+trackSet,
			t.User, tr.Manga, tr.Source, tr.Started, tr.Progress, tr.Pending, unix(time.Now()), tr.ID, tr.Status, tr.Score, tr.Finished, tr.Private)
	} else {
		_, err = t.DB.Exec(`INSERT INTO tracking_sources (user, provider, manga_id, `+trackColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (user, provider, manga_id, source) DO UPDATE SET `+trackSet,
			t.User, tr.Provider, tr.MangaID, tr.Source, tr.Started, tr.Progress, tr.Pending, unix(time.Now()), tr.ID, tr.Status, tr.Score, tr.Finished, tr.Private)
	}
	if err != nil {
		return fmt.Errorf("track %s on %s: %w", tr.TrackKey, tr.Source, err)
	}
	return nil
}

// Remove stops tracking the manga on the tracker.
func (t Tracking) Remove(key TrackKey, source metadata.IDCode) error {
	t.DB.touch()
	table, cond, args := key.table()
	if _, err := t.DB.Exec(`DELETE FROM `+table+` WHERE user = ? AND source = ? AND `+cond, append([]any{t.User, source}, args...)...); err != nil {
		return fmt.Errorf("untrack %s on %s: %w", key, source, err)
	}
	return nil
}

// Resend marks the manga's rows as a read the trackers don't have yet (PendingRead), so
// the next send checks them against the trackers.
func (t Tracking) Resend(key TrackKey) error {
	t.DB.touch()
	table, cond, args := key.table()
	if _, err := t.DB.Exec(`UPDATE `+table+` SET pending = pending | ? WHERE user = ? AND `+cond, append([]any{PendingRead, t.User}, args...)...); err != nil {
		return fmt.Errorf("resend the tracking of %s: %w", key, err)
	}
	return nil
}

// Sent is a row the tracker got (before, as read), with the values it has now (after):
// they're saved and it's not pending anymore. A row changed meanwhile is left pending as it
// is, false then.
func (t Tracking) Sent(before, after Track) (bool, error) {
	table, cond, args := before.table()
	var done bool
	err := t.DB.InTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE `+table+` SET started = ?, progress = ?, status = ?, score = ?, finished = ?, private = ?, pending = 0, updated = ?
WHERE user = ? AND source = ? AND started = ? AND progress = ? AND pending = ? AND status = ? AND score = ? AND finished = ? AND private = ? AND `+cond,
			append([]any{after.Started, after.Progress, after.Status, after.Score, after.Finished, after.Private, unix(time.Now()),
				t.User, before.Source, before.Started, before.Progress, before.Pending, before.Status, before.Score, before.Finished, before.Private}, args...)...)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		done = n > 0
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("tracking of %s on %s sent: %w", before.TrackKey, before.Source, err)
	}
	if done {
		t.DB.touch()
	}
	return done, nil
}

// TrackRead is a tracked manga's row after a read: Progress or Started moved.
type TrackRead struct {
	Track
	// Progressed is true when the progress went up, StartedNow when the start date was set.
	Progressed, StartedNow bool
}

// Read counts a read of the chapter on the trackers the manga is tracked on (all of them
// when sources is empty): the progress becomes the chapter (truncated) when it's higher,
// the start date today when there's none, and the row is pending (PendingRead). It's the
// rows that changed.
func (t Tracking) Read(key TrackKey, chapter float32, today string, sources ...metadata.IDCode) ([]TrackRead, error) {
	read := int(math.Trunc(float64(chapter)))
	table, cond, args := key.table()
	var changed []TrackRead
	err := t.DB.InTx(func(tx *sql.Tx) error {
		list, err := queryAll(tx, scanTrack, trackSelect+`WHERE user = ? AND `+cond+` ORDER BY source`, append([]any{t.User}, args...)...)
		if err != nil {
			return err
		}
		for _, tr := range list {
			if len(sources) > 0 && !slices.Contains(sources, tr.Source) {
				continue
			}
			c := TrackRead{Track: tr, Progressed: read > tr.Progress, StartedNow: tr.Started == ""}
			if !c.Progressed && !c.StartedNow && tr.Pending&PendingCheck == 0 {
				continue
			}
			c.Progress = max(read, tr.Progress)
			if c.StartedNow {
				c.Started = today
			}
			c.Pending |= PendingRead
			if _, err := tx.Exec(`UPDATE `+table+` SET started = ?, progress = ?, pending = ?, updated = ? WHERE user = ? AND source = ? AND `+cond,
				append([]any{c.Started, c.Progress, c.Pending, unix(time.Now()), t.User, tr.Source}, args...)...); err != nil {
				return err
			}
			changed = append(changed, c)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("count the read of %s: %w", key, err)
	}
	if len(changed) > 0 {
		t.DB.touch()
	}
	return changed, nil
}

// migrateTracking moves the tracking of an old provider id's mangas outside the library to
// the new id, a manga tracked under both keeps the new id's.
func migrateTracking(tx *sql.Tx, oldID, newID string) error {
	if _, err := tx.Exec(`DELETE FROM tracking_sources WHERE provider = ?1 AND EXISTS (SELECT 1 FROM tracking_sources n
	WHERE n.provider = ?2 AND n.user = tracking_sources.user AND n.manga_id = tracking_sources.manga_id AND n.source = tracking_sources.source)`, oldID, newID); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE tracking_sources SET provider = ? WHERE provider = ?`, newID, oldID)
	return err
}

// Suggestion is the chapters read the read history suggests for the manga: its highest
// chapter read (truncated), 0 for none.
func (h History) Suggestion(key TrackKey) (int, error) {
	var n sql.NullFloat64
	query, who, args := `SELECT max(chapter) FROM reads WHERE library_manga = ?`, "", []any(nil)
	if key.Manga != 0 {
		who, args = h.who(key.Manga)
	} else {
		query = `SELECT max(chapter) FROM reads WHERE provider = ? AND manga_id = ?`
		who, args = h.who(key.Provider, key.MangaID)
	}
	if err := h.DB.QueryRow(query+who, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("chapters read of %s: %w", key, err)
	}
	return int(math.Trunc(n.Float64)), nil
}

// SeedTracking tracks the library mangas each user read so far on their sources (the
// trackers their read.history turns on) that have an id for them (a binding or the
// manga's own, Bindings.OfLibraryManga): progress the highest chapter read, started the
// date of the first read. It runs once per database, it's how many were tracked.
func (s Storage) SeedTracking(sources func(user string) []metadata.IDCode) (int, error) {
	var done int
	if err := s.Data.QueryRow(`SELECT value FROM settings_meta WHERE name = 'tracking_seeded'`).Scan(&done); err != nil {
		return 0, fmt.Errorf("track the mangas read: %w", err)
	}
	if done != 0 {
		return 0, nil
	}
	type seed struct {
		user     string
		manga    int64
		progress int
		first    int64
	}
	seeds, err := queryAll(s.Data, func(rows *sql.Rows) (seed, error) {
		var sd seed
		var chapter float64
		err := rows.Scan(&sd.user, &sd.manga, &chapter, &sd.first)
		sd.progress = int(math.Trunc(chapter))
		return sd, err
	}, `SELECT user, library_manga, max(chapter), min(first_read) FROM reads WHERE library_manga IS NOT NULL GROUP BY user, library_manga`)
	if err != nil {
		return 0, fmt.Errorf("track the mangas read: %w", err)
	}
	// the ids and settings are looked up before the transaction: the process has one connection
	linked := map[int64][]metadata.IDCode{}
	on := map[string][]metadata.IDCode{}
	for _, sd := range seeds {
		if _, ok := on[sd.user]; !ok {
			on[sd.user] = sources(sd.user)
		}
		if _, ok := linked[sd.manga]; ok {
			continue
		}
		bindings, err := s.Bindings().OfLibraryManga(sd.manga)
		if err != nil {
			return 0, err
		}
		linked[sd.manga] = []metadata.IDCode{}
		for _, b := range bindings {
			if !slices.Contains(linked[sd.manga], b.Source) {
				linked[sd.manga] = append(linked[sd.manga], b.Source)
			}
		}
	}
	var n int
	err = s.Data.InTx(func(tx *sql.Tx) error {
		// another process may have seeded meanwhile
		res, err := tx.Exec(`UPDATE settings_meta SET value = 1 WHERE name = 'tracking_seeded' AND value = 0`)
		if err != nil {
			return err
		}
		if m, _ := res.RowsAffected(); m == 0 {
			return nil
		}
		now := unix(time.Now())
		for _, sd := range seeds {
			started := time.Unix(sd.first, 0).Format(time.DateOnly)
			for _, src := range linked[sd.manga] {
				if !slices.Contains(on[sd.user], src) {
					continue
				}
				res, err := tx.Exec(`INSERT OR IGNORE INTO tracking (user, manga, source, started, progress, pending, updated) VALUES (?, ?, ?, ?, ?, ?, ?)`,
					sd.user, sd.manga, src, started, sd.progress, PendingCheck, now)
				if err != nil {
					return err
				}
				m, _ := res.RowsAffected()
				n += int(m)
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("track the mangas read: %w", err)
	}
	return n, nil
}
