package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"time"
)

// StorageDay is a day's storage numbers in bytes, recorded once a day for the health
// page's trends.
type StorageDay struct {
	// Day is the UTC date, 2006-01-02.
	Day string `json:"day"`
	// Library is the size of the library's recorded files, Covers of the mangas' .covers/
	// (0 before it was recorded), Versions of the chapters' versions not in use (0 before
	// it was recorded), Data and Cache the databases (with their WALs), Logs the
	// log files, Trash and Backups those folders (the snapshots too).
	Library  int64 `json:"library"`
	Data     int64 `json:"data"`
	Cache    int64 `json:"cache"`
	Logs     int64 `json:"logs"`
	Trash    int64 `json:"trash"`
	Backups  int64 `json:"backups"`
	Covers   int64 `json:"covers"`
	Versions int64 `json:"versions"`
}

const storageDaysTable = `CREATE TABLE storage_days (
	day     TEXT PRIMARY KEY,
	library INTEGER NOT NULL,
	data    INTEGER NOT NULL,
	cache   INTEGER NOT NULL,
	logs    INTEGER NOT NULL,
	trash   INTEGER NOT NULL,
	backups INTEGER NOT NULL
) WITHOUT ROWID`

const storageDaysCovers = `ALTER TABLE storage_days ADD COLUMN covers INTEGER NOT NULL DEFAULT 0`

const storageDaysVersions = `ALTER TABLE storage_days ADD COLUMN versions INTEGER NOT NULL DEFAULT 0`

// StorageDays are the recorded storage numbers in the data database.
type StorageDays struct {
	DB *DB
}

// StorageDays are the recorded storage numbers.
func (s Storage) StorageDays() StorageDays { return StorageDays{DB: s.Data} }

// DayOf is t's day as StorageDay.Day.
func DayOf(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// Has is true when the day is recorded.
func (s StorageDays) Has(day string) (bool, error) {
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM storage_days WHERE day = ?`, day).Scan(&n); err != nil {
		return false, fmt.Errorf("storage days: %w", err)
	}
	return n != 0, nil
}

// Record records the day, unless it already is: the first numbers of a day stay.
func (s StorageDays) Record(d StorageDay) error {
	s.DB.touch()
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO storage_days (day, library, data, cache, logs, trash, backups, covers, versions) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Day, d.Library, d.Data, d.Cache, d.Logs, d.Trash, d.Backups, d.Covers, d.Versions)
	if err != nil {
		return fmt.Errorf("record storage of %s: %w", d.Day, err)
	}
	return nil
}

// Since are the days recorded from the day on, oldest first.
func (s StorageDays) Since(day string) ([]StorageDay, error) {
	rows, err := s.DB.Query(`SELECT day, library, data, cache, logs, trash, backups, covers, versions FROM storage_days WHERE day >= ? ORDER BY day`, day)
	if err != nil {
		return nil, fmt.Errorf("storage days: %w", err)
	}
	defer rows.Close()
	var out []StorageDay
	for rows.Next() {
		var d StorageDay
		if err := rows.Scan(&d.Day, &d.Library, &d.Data, &d.Cache, &d.Logs, &d.Trash, &d.Backups, &d.Covers, &d.Versions); err != nil {
			return nil, fmt.Errorf("storage days: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LibraryStats are the library's numbers.
type LibraryStats struct {
	Mangas, Chapters int
	// Added are the mangas added before any download (StateAdded).
	Added int
	// Files are the recorded chapter files, Bytes their size.
	Files int
	Bytes int64
	// NoMetadata are the mangas with no metadata id, of their own or bound to a source.
	NoMetadata int
	// Unapproved are the automatic bindings of library sources nobody approved, by their
	// score in whole percents.
	Unapproved map[int]int
	// Covers are the files of the mangas' .covers/, CoverBytes their size, CoversOldest
	// when the oldest was added (zero without one).
	Covers       int
	CoverBytes   int64
	CoversOldest time.Time
	// VersionFiles are the chapters' versions not in use that have a file (in .versions/).
	VersionFiles int
}

// Stats are the library's numbers.
func (l Library) Stats() (LibraryStats, error) {
	var s LibraryStats
	var oldest sql.NullInt64
	err := l.DB.QueryRow(`SELECT
	(SELECT count(*) FROM library_mangas),
	(SELECT count(*) FROM library_mangas WHERE state = ?),
	(SELECT count(*) FROM library_chapters),
	(SELECT count(*) FROM downloads WHERE chapter_id IS NOT NULL),
	(SELECT coalesce(sum(size), 0) FROM downloads WHERE chapter_id IS NOT NULL),
	(SELECT count(*) FROM library_mangas m WHERE m.metadata_ids = '[]' AND NOT EXISTS (
		SELECT 1 FROM library_sources s JOIN metadata_bindings b ON b.provider = s.provider AND b.manga_id = s.manga_id WHERE s.manga = m.id)),
	(SELECT count(*) FROM covers WHERE NOT active), (SELECT coalesce(sum(size), 0) FROM covers WHERE NOT active), (SELECT min(added) FROM covers WHERE NOT active),
	(SELECT count(*) FROM chapter_versions v JOIN downloads d ON d.path = v.download WHERE NOT v.active AND v.file != '' AND d.chapter_id IS NOT NULL)`, StateAdded).
		Scan(&s.Mangas, &s.Added, &s.Chapters, &s.Files, &s.Bytes, &s.NoMetadata, &s.Covers, &s.CoverBytes, &oldest, &s.VersionFiles)
	if err != nil {
		return s, fmt.Errorf("library stats: %w", err)
	}
	if oldest.Valid {
		s.CoversOldest = time.Unix(oldest.Int64, 0).UTC()
	}
	rows, err := l.DB.Query(`SELECT b.score FROM metadata_bindings b JOIN library_sources s ON b.provider = s.provider AND b.manga_id = s.manga_id
WHERE b.origin = ? AND b.approved = 0 AND b.score IS NOT NULL`, OriginAutomatic)
	if err != nil {
		return s, fmt.Errorf("library stats: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var score float64
		if err := rows.Scan(&score); err != nil {
			return s, fmt.Errorf("library stats: %w", err)
		}
		if s.Unapproved == nil {
			s.Unapproved = map[int]int{}
		}
		s.Unapproved[int(math.Round(score*100))]++
	}
	return s, rows.Err()
}

// RunOutcome is a watch check's provider, result and when.
type RunOutcome struct {
	Provider, Status, Error string
	Started                 time.Time
}

// Outcomes are the watch checks started from since on.
func (s Watches) Outcomes(since time.Time) ([]RunOutcome, error) {
	rows, err := s.DB.Query(`SELECT provider, status, error, started FROM watch_runs WHERE started >= ?`, unix(since))
	if err != nil {
		return nil, fmt.Errorf("watch outcomes: %w", err)
	}
	defer rows.Close()
	var out []RunOutcome
	for rows.Next() {
		var o RunOutcome
		var started int64
		if err := rows.Scan(&o.Provider, &o.Status, &o.Error, &started); err != nil {
			return nil, fmt.Errorf("watch outcomes: %w", err)
		}
		o.Started = fromUnix(started)
		out = append(out, o)
	}
	return out, rows.Err()
}

// WAL is the database's write-ahead log: its file's size and how much of it a checkpoint
// can't write back yet (a reader keeps it, or it's being written), in bytes. It runs a
// passive checkpoint, as SQLite does by itself after commits.
func (db *DB) WAL() (size, backlog int64, err error) {
	info, err := os.Stat(db.Path + "-wal")
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return 0, 0, err
	default:
		size = info.Size()
	}
	var busy, frames, done, page int64
	if err := db.QueryRow(`PRAGMA wal_checkpoint(PASSIVE)`).Scan(&busy, &frames, &done); err != nil {
		return size, 0, fmt.Errorf("checkpoint %s: %w", db.Path, err)
	}
	if err := db.QueryRow(`PRAGMA page_size`).Scan(&page); err != nil {
		return size, 0, err
	}
	// -1 when not in WAL mode
	return size, max(frames-done, 0) * page, nil
}
