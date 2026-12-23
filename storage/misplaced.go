package storage

import (
	"database/sql"
	"fmt"
)

// volumeStrays (MANGA-149): the chapters the last lookup's site also lists in a volume they
// don't fit, left out of it (volumes.AssignAll).
const volumeStrays = `CREATE TABLE volume_strays (
	manga   INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	number  REAL NOT NULL,
	volume  REAL NOT NULL,
	belongs REAL NOT NULL DEFAULT 0,
	site    TEXT NOT NULL,
	PRIMARY KEY (manga, number, volume)
) WITHOUT ROWID`

// Misplaced is a chapter a site lists in a volume it doesn't fit.
type Misplaced struct {
	Manga  int64   `json:"-"`
	Number float32 `json:"number"`
	// Volume is where the site also lists it, Belongs the one it seems to be of (0: unknown).
	Volume  float32 `json:"volume"`
	Belongs float32 `json:"belongs,omitempty"`
	Site    string  `json:"site"`
}

// Misplaced are the manga's misplaced chapters (every manga's for 0), but those whose volume
// is set by hand: that's decided.
func (l Library) Misplaced(manga int64) ([]Misplaced, error) {
	list, err := queryAll(l.DB, func(rows *sql.Rows) (Misplaced, error) {
		var m Misplaced
		return m, rows.Scan(&m.Manga, &m.Number, &m.Volume, &m.Belongs, &m.Site)
	}, `SELECT s.manga, s.number, s.volume, s.belongs, s.site FROM volume_strays s
WHERE (?1 = 0 OR s.manga = ?1) AND NOT EXISTS (SELECT 1 FROM chapter_volumes t WHERE t.manga = s.manga AND t.number = s.number AND t.source = ?2)
ORDER BY s.manga, s.volume, s.number`, manga, VolumeManual)
	if err != nil {
		return nil, fmt.Errorf("misplaced chapters: %w", err)
	}
	return list, nil
}
