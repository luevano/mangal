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

// Tracking is the library mangas each user tracks, in the data database. User empty is
// the server's own, as in History.
type Tracking struct {
	DB   *DB
	User string
}

// Tracking is the server's own tracking, Of a user's.
func (s Storage) Tracking() Tracking { return Tracking{DB: s.Data} }

// Of is the user's tracking.
func (t Tracking) Of(user string) Tracking { return Tracking{DB: t.DB, User: user} }

// Track is a library manga tracked on a tracker.
type Track struct {
	Manga  int64
	Source metadata.IDCode
	// Started is the start date (YYYY-MM-DD), empty for none.
	Started string
	// Progress is the chapters read.
	Progress int
	Updated  time.Time
}

// List is the trackers the manga is tracked on.
func (t Tracking) List(manga int64) ([]Track, error) {
	list, err := queryAll(t.DB, scanTrack, `SELECT manga, source, started, progress, updated FROM tracking WHERE user = ? AND manga = ? ORDER BY source`, t.User, manga)
	if err != nil {
		return nil, fmt.Errorf("tracking of library manga %d: %w", manga, err)
	}
	return list, nil
}

func scanTrack(rows *sql.Rows) (Track, error) {
	var tr Track
	var updated int64
	err := rows.Scan(&tr.Manga, &tr.Source, &tr.Started, &tr.Progress, &updated)
	tr.Updated = time.Unix(updated, 0)
	return tr, err
}

// Set tracks the manga on the tracker, or sets its row.
func (t Tracking) Set(tr Track) error {
	t.DB.touch()
	_, err := t.DB.Exec(`INSERT INTO tracking (user, manga, source, started, progress, updated) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (user, manga, source) DO UPDATE SET started = excluded.started, progress = excluded.progress, updated = excluded.updated`,
		t.User, tr.Manga, tr.Source, tr.Started, tr.Progress, unix(time.Now()))
	if err != nil {
		return fmt.Errorf("track library manga %d on %s: %w", tr.Manga, tr.Source, err)
	}
	return nil
}

// Remove stops tracking the manga on the tracker.
func (t Tracking) Remove(manga int64, source metadata.IDCode) error {
	t.DB.touch()
	if _, err := t.DB.Exec(`DELETE FROM tracking WHERE user = ? AND manga = ? AND source = ?`, t.User, manga, source); err != nil {
		return fmt.Errorf("untrack library manga %d on %s: %w", manga, source, err)
	}
	return nil
}

// TrackRead is a tracked manga's row after a read: Progress or Started moved.
type TrackRead struct {
	Track
	// Progressed is true when the progress went up, StartedNow when the start date was set.
	Progressed, StartedNow bool
}

// Read counts a read of the chapter on the trackers the manga is tracked on (all of them
// when sources is empty): the progress becomes the chapter (truncated) when it's higher,
// the start date today when there's none. It's the rows that changed.
func (t Tracking) Read(manga int64, chapter float32, today string, sources ...metadata.IDCode) ([]TrackRead, error) {
	read := int(math.Trunc(float64(chapter)))
	var changed []TrackRead
	err := t.DB.InTx(func(tx *sql.Tx) error {
		list, err := queryAll(tx, scanTrack, `SELECT manga, source, started, progress, updated FROM tracking WHERE user = ? AND manga = ? ORDER BY source`, t.User, manga)
		if err != nil {
			return err
		}
		for _, tr := range list {
			if len(sources) > 0 && !slices.Contains(sources, tr.Source) {
				continue
			}
			c := TrackRead{Track: tr, Progressed: read > tr.Progress, StartedNow: tr.Started == ""}
			if !c.Progressed && !c.StartedNow {
				continue
			}
			c.Progress = max(read, tr.Progress)
			if c.StartedNow {
				c.Started = today
			}
			if _, err := tx.Exec(`UPDATE tracking SET started = ?, progress = ?, updated = ? WHERE user = ? AND manga = ? AND source = ?`,
				c.Started, c.Progress, unix(time.Now()), t.User, manga, tr.Source); err != nil {
				return err
			}
			changed = append(changed, c)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("count the read of library manga %d: %w", manga, err)
	}
	if len(changed) > 0 {
		t.DB.touch()
	}
	return changed, nil
}

// Suggestion is the chapters read the read history suggests for the library manga: its
// highest chapter read (truncated), 0 for none.
func (h History) Suggestion(manga int64) (int, error) {
	var n sql.NullFloat64
	who, args := h.who(manga)
	if err := h.DB.QueryRow(`SELECT max(chapter) FROM reads WHERE library_manga = ?`+who, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("chapters read of library manga %d: %w", manga, err)
	}
	return int(math.Trunc(n.Float64)), nil
}

// SeedTracking tracks the library mangas each user read so far on the sources (the
// trackers whose read.history key is on) that have an id for them (a binding or the
// manga's own, Bindings.OfLibraryManga): progress the highest chapter read, started the
// date of the first read. It runs once per database, it's how many were tracked.
func (s Storage) SeedTracking(sources []metadata.IDCode) (int, error) {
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
	// the ids are looked up before the transaction: the process has one connection
	linked := map[int64][]metadata.IDCode{}
	for _, sd := range seeds {
		if _, ok := linked[sd.manga]; ok {
			continue
		}
		bindings, err := s.Bindings().OfLibraryManga(sd.manga)
		if err != nil {
			return 0, err
		}
		linked[sd.manga] = []metadata.IDCode{}
		for _, b := range bindings {
			if slices.Contains(sources, b.Source) && !slices.Contains(linked[sd.manga], b.Source) {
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
				res, err := tx.Exec(`INSERT OR IGNORE INTO tracking (user, manga, source, started, progress, updated) VALUES (?, ?, ?, ?, ?, ?)`,
					sd.user, sd.manga, src, started, sd.progress, now)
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
