package storage

import (
	"database/sql"
	"errors"
	"fmt"
)

// aheadColumn is how many of a library manga's next chapters are downloaded while someone
// reads it: NULL follows the server's default (download.ahead), 0 is none.
const aheadColumn = `ALTER TABLE library_mangas ADD COLUMN ahead INTEGER`

// Ahead is the manga's own number of chapters downloaded ahead, nil for the default.
func (l Library) Ahead(manga int64) (*int, error) {
	var n *int
	err := l.DB.QueryRow(`SELECT ahead FROM library_mangas WHERE id = ?`, manga).Scan(&n)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	case err != nil:
		return nil, fmt.Errorf("chapters downloaded ahead of library manga %d: %w", manga, err)
	}
	return n, nil
}

// SetAhead sets the manga's own number of chapters downloaded ahead (nil for the default).
func (l Library) SetAhead(manga int64, n *int) error {
	res, err := l.DB.Exec(`UPDATE library_mangas SET ahead = ? WHERE id = ?`, n, manga)
	if err != nil {
		return fmt.Errorf("set chapters downloaded ahead of library manga %d: %w", manga, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	}
	return nil
}
