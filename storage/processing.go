package storage

import (
	"database/sql"
	"errors"
	"fmt"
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
