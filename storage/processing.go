package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// processingColumn is a library manga's own processing of new chapter downloads
// (MANGA-102, MANGA-52): "" follows the server's default (download.process.*), else the
// steps as JSON (core.Processing; "{}" for none).
const processingColumn = `ALTER TABLE library_mangas ADD COLUMN processing TEXT NOT NULL DEFAULT ''`

// Processing is the manga's own processing of new chapters, "" for the default.
func (l Library) Processing(manga int64) (string, error) {
	var v string
	err := l.DB.QueryRow(`SELECT processing FROM library_mangas WHERE id = ?`, manga).Scan(&v)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	case err != nil:
		return "", fmt.Errorf("processing of library manga %d: %w", manga, err)
	}
	return v, nil
}

// SetProcessing sets the manga's own processing of new chapters ("" for the default).
func (l Library) SetProcessing(manga int64, v string) error {
	res, err := l.DB.Exec(`UPDATE library_mangas SET processing = ? WHERE id = ?`, v, manga)
	if err != nil {
		return fmt.Errorf("set processing of library manga %d: %w", manga, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	}
	return nil
}

// DownloadManga is the library manga the download at path is a chapter of, false when
// the path isn't a recorded download (or has no library chapter).
func (l Library) DownloadManga(path string) (int64, bool, error) {
	var id int64
	err := l.DB.QueryRow(`SELECT c.manga FROM downloads d JOIN library_chapters c ON c.id = d.chapter_id WHERE d.path = ?`, path).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("library manga of %s: %w", path, err)
	}
	return id, true, nil
}

// ProcessingValues are the mangas' own processings, each once.
func (l Library) ProcessingValues() ([]string, error) {
	out, err := queryAll(l.DB, func(rows *sql.Rows) (string, error) {
		var v string
		return v, rows.Scan(&v)
	}, `SELECT DISTINCT processing FROM library_mangas WHERE processing != ''`)
	if err != nil {
		return nil, fmt.Errorf("processings: %w", err)
	}
	return out, nil
}

// processPending (MANGA-102) is when a chapter download's processing failed for its
// unavailable upscaler (unix), 0 for none: it runs once when the upscaler is back.
const processPending = `ALTER TABLE downloads ADD COLUMN process_pending INTEGER NOT NULL DEFAULT 0`

// SetProcessPending marks the downloads at paths as waiting for their processing.
func (l Library) SetProcessPending(paths []string, at time.Time) error {
	for _, p := range paths {
		if _, err := l.DB.Exec(`UPDATE downloads SET process_pending = ? WHERE path = ?`, at.Unix(), p); err != nil {
			return fmt.Errorf("mark %s pending: %w", p, err)
		}
	}
	return nil
}

// ProcessPending are the paths of the downloads waiting for their processing, by library
// manga, in chapter order.
func (l Library) ProcessPending() (map[int64][]string, error) {
	type row struct {
		manga int64
		path  string
	}
	rows, err := queryAll(l.DB, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.manga, &r.path)
	}, `SELECT c.manga, d.path FROM downloads d JOIN library_chapters c ON c.id = d.chapter_id
WHERE d.process_pending != 0 ORDER BY c.manga, c.number, d.path`)
	if err != nil {
		return nil, fmt.Errorf("pending processing: %w", err)
	}
	out := map[int64][]string{}
	for _, r := range rows {
		out[r.manga] = append(out[r.manga], r.path)
	}
	return out, nil
}

// ClaimProcessPending clears the mark of the downloads at paths: the ones it cleared,
// none another process claimed first.
func (l Library) ClaimProcessPending(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		res, err := l.DB.Exec(`UPDATE downloads SET process_pending = 0 WHERE path = ? AND process_pending != 0`, p)
		if err != nil {
			return out, fmt.Errorf("claim pending %s: %w", p, err)
		}
		if n, _ := res.RowsAffected(); n != 0 {
			out = append(out, p)
		}
	}
	return out, nil
}
