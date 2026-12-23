package storage

import (
	"database/sql"
	"fmt"

	"github.com/luevano/libmangal/metadata"
)

// trackerReadsTables: tracker_reads is the chapters read a tracker had when they were last
// applied to the read history (only a higher count is applied again, so what was marked
// unread since stays so), by the tracker's id of the manga; tracker_reads_off are the
// library mangas a user left out of it.
// shortcut: a merge of library mangas forgets the merged one's rows, move them like
// tracking's if a merged manga gets marked again.
const trackerReadsTables = `CREATE TABLE tracker_reads (
	user       TEXT NOT NULL,
	manga      INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	source     TEXT NOT NULL,
	tracker_id TEXT NOT NULL,
	progress   INTEGER NOT NULL,
	PRIMARY KEY (user, manga, source)
) WITHOUT ROWID;
CREATE TABLE tracker_reads_off (
	user  TEXT NOT NULL,
	manga INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	PRIMARY KEY (user, manga)
) WITHOUT ROWID`

// TrackerReads is what was applied of a user's trackers to their read history, in the data
// database.
type TrackerReads struct {
	DB   *DB
	User string
}

// TrackerReads are the user's.
func (s Storage) TrackerReads(user string) TrackerReads { return TrackerReads{DB: s.Data, User: user} }

// TrackerRead is a manga's entry (ID) on a tracker.
type TrackerRead struct {
	Manga  int64
	Source metadata.IDCode
	ID     string
}

// Applied are the chapters read applied, by entry.
func (t TrackerReads) Applied() (map[TrackerRead]int, error) {
	out := map[TrackerRead]int{}
	_, err := queryAll(t.DB, func(rows *sql.Rows) (r TrackerRead, err error) {
		var n int
		if err := rows.Scan(&r.Manga, &r.Source, &r.ID, &n); err != nil {
			return r, err
		}
		out[r] = n
		return r, nil
	}, `SELECT manga, source, tracker_id, progress FROM tracker_reads WHERE user = ?`, t.User)
	if err != nil {
		return nil, fmt.Errorf("applied tracker reads: %w", err)
	}
	return out, nil
}

// SetApplied records the chapters read as applied.
func (t TrackerReads) SetApplied(r TrackerRead, progress int) error {
	t.DB.touch()
	_, err := t.DB.Exec(`INSERT INTO tracker_reads (user, manga, source, tracker_id, progress) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (user, manga, source) DO UPDATE SET tracker_id = excluded.tracker_id, progress = excluded.progress`, t.User, r.Manga, r.Source, r.ID, progress)
	if err != nil {
		return fmt.Errorf("record the tracker read of library manga %d: %w", r.Manga, err)
	}
	return nil
}

// Off are the library mangas left out.
func (t TrackerReads) Off() (map[int64]bool, error) {
	ids, err := queryAll(t.DB, func(rows *sql.Rows) (id int64, err error) {
		return id, rows.Scan(&id)
	}, `SELECT manga FROM tracker_reads_off WHERE user = ?`, t.User)
	if err != nil {
		return nil, fmt.Errorf("mangas left out of the tracker reads: %w", err)
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// SetOff leaves the library manga out, or back in.
func (t TrackerReads) SetOff(manga int64, off bool) error {
	t.DB.touch()
	query := `DELETE FROM tracker_reads_off WHERE user = ? AND manga = ?`
	if off {
		query = `INSERT OR IGNORE INTO tracker_reads_off (user, manga) VALUES (?, ?)`
	}
	if _, err := t.DB.Exec(query, t.User, manga); err != nil {
		return fmt.Errorf("leave library manga %d out of the tracker reads: %w", manga, err)
	}
	return nil
}
