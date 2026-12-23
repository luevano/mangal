package storage

import (
	"database/sql"
	"fmt"
	"time"
)

// coversTable: every cover a library manga has had, kept in its folder's .covers/ but the
// active one, its cover file (cover.jpg, cover.png, ...). cover_precedence is how a new one becomes active, "" for
// the server's default (MANGA-124).
const coversTable = `CREATE TABLE covers (
	id     INTEGER PRIMARY KEY,
	manga  INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	source TEXT NOT NULL,
	file   TEXT NOT NULL,
	hash   TEXT NOT NULL,
	phash  TEXT NOT NULL DEFAULT '',
	size   INTEGER NOT NULL,
	width  INTEGER NOT NULL DEFAULT 0,
	height INTEGER NOT NULL DEFAULT 0,
	added  INTEGER NOT NULL,
	active INTEGER NOT NULL DEFAULT 0,
	UNIQUE (manga, file)
);
ALTER TABLE library_mangas ADD COLUMN cover_precedence TEXT NOT NULL DEFAULT ''`

// Cover is a cover of a library manga, a file of its folder's .covers/.
type Cover struct {
	ID    int64 `json:"id"`
	Manga int64 `json:"manga"`
	// Source is where it came from: a provider id, a metadata source (anilist, ...),
	// "custom" (uploaded) or "file" (a cover file found in the folder).
	Source string `json:"source"`
	// File is its name in .covers/ (where the active one goes when another is used).
	File string `json:"file"`
	// Hash is the sha256 of its bytes, PHash its perceptual hash ("" when it couldn't be
	// decoded).
	Hash  string `json:"hash"`
	PHash string `json:"phash,omitempty"`
	Size  int64  `json:"size"`
	// Width and Height are 0 when it couldn't be decoded.
	Width  int       `json:"width,omitempty"`
	Height int       `json:"height,omitempty"`
	Added  time.Time `json:"added"`
	// Volume is the volume it's the cover of, 0 for the whole manga's; VolumeManual when
	// that was set by hand.
	Volume       float32 `json:"volume,omitempty"`
	VolumeManual bool    `json:"volume_manual,omitempty"`
	// Active is true for the one that is the manga's cover file.
	Active bool `json:"active,omitempty"`
}

// Covers are the library manga's covers, newest first.
func (l Library) Covers(manga int64) ([]Cover, error) {
	rows, err := l.DB.Query(`SELECT id, manga, source, file, hash, phash, size, width, height, added, active, volume, volume_manual
FROM covers WHERE manga = ? ORDER BY added DESC, id DESC`, manga)
	if err != nil {
		return nil, fmt.Errorf("covers of library manga %d: %w", manga, err)
	}
	defer rows.Close()
	var list []Cover
	for rows.Next() {
		var c Cover
		var added int64
		if err := rows.Scan(&c.ID, &c.Manga, &c.Source, &c.File, &c.Hash, &c.PHash, &c.Size, &c.Width, &c.Height, &added, &c.Active, &c.Volume, &c.VolumeManual); err != nil {
			return nil, fmt.Errorf("covers of library manga %d: %w", manga, err)
		}
		c.Added = time.Unix(added, 0).UTC()
		list = append(list, c)
	}
	return list, rows.Err()
}

// AddCover records a cover (its ID and Active are ignored) and returns it with its id.
func (l Library) AddCover(c Cover) (Cover, error) {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO covers (manga, source, file, hash, phash, size, width, height, added, volume) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.Manga, c.Source, c.File, c.Hash, c.PHash, c.Size, c.Width, c.Height, c.Added.Unix(), c.Volume)
		if err != nil {
			return err
		}
		c.ID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return c, fmt.Errorf("record cover %s of library manga %d: %w", c.File, c.Manga, err)
	}
	c.Active = false
	return c, nil
}

// SetActiveCover makes the cover with the id the manga's active one (0: none).
func (l Library) SetActiveCover(manga, id int64) error {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE covers SET active = (id = ?) WHERE manga = ?`, id, manga)
		return err
	})
	if err != nil {
		return fmt.Errorf("set the active cover of library manga %d: %w", manga, err)
	}
	return nil
}

// CoverPrecedence is the manga's own cover precedence, "" for the default.
func (l Library) CoverPrecedence(manga int64) (string, error) {
	var p string
	err := l.DB.QueryRow(`SELECT cover_precedence FROM library_mangas WHERE id = ?`, manga).Scan(&p)
	switch {
	case err == sql.ErrNoRows:
		return "", fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	case err != nil:
		return "", fmt.Errorf("cover precedence of library manga %d: %w", manga, err)
	}
	return p, nil
}

// SetCoverPrecedence sets the manga's own cover precedence ("" for the default).
func (l Library) SetCoverPrecedence(manga int64, p string) error {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE library_mangas SET cover_precedence = ? WHERE id = ?`, p, manga)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set the cover precedence of library manga %d: %w", manga, err)
	}
	return nil
}
