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

// coverTags: the language of a cover's edition as its site writes it ("ja", "pt-br") and its
// type, free text ("special", "deluxe"); either may be "".
const coverTags = `ALTER TABLE covers ADD COLUMN locale TEXT NOT NULL DEFAULT '';
ALTER TABLE covers ADD COLUMN kind TEXT NOT NULL DEFAULT ''`

// coverIDs: a cover's id is never given again. The browsers keep its image, and the volumes made
// by hand their covers, by it: after a delete the next covers showed as the deleted ones.
const coverIDs = `CREATE TEMP TABLE covers_old AS SELECT * FROM covers;
DROP TABLE covers;
CREATE TABLE covers (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	manga         INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	source        TEXT NOT NULL,
	file          TEXT NOT NULL,
	hash          TEXT NOT NULL,
	phash         TEXT NOT NULL DEFAULT '',
	size          INTEGER NOT NULL,
	width         INTEGER NOT NULL DEFAULT 0,
	height        INTEGER NOT NULL DEFAULT 0,
	added         INTEGER NOT NULL,
	active        INTEGER NOT NULL DEFAULT 0,
	volume        REAL NOT NULL DEFAULT 0,
	volume_manual INTEGER NOT NULL DEFAULT 0,
	locale        TEXT NOT NULL DEFAULT '',
	kind          TEXT NOT NULL DEFAULT '',
	UNIQUE (manga, file)
);
INSERT INTO covers (id, manga, source, file, hash, phash, size, width, height, added, active, volume, volume_manual, locale, kind)
	SELECT id, manga, source, file, hash, phash, size, width, height, added, active, volume, volume_manual, locale, kind FROM covers_old;
DROP TABLE covers_old;
DELETE FROM sqlite_sequence WHERE name = 'covers';
INSERT INTO sqlite_sequence (name, seq)
	SELECT 'covers', max((SELECT coalesce(max(id), 0) FROM covers), (SELECT coalesce(max(abs(cover)), 0) FROM volumes))`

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
	Locale       string  `json:"locale,omitempty"`
	Kind         string  `json:"kind,omitempty"`
	// Active is true for the one that is the manga's cover file.
	Active bool `json:"active,omitempty"`
}

// Covers are the library manga's covers, newest first.
func (l Library) Covers(manga int64) ([]Cover, error) {
	rows, err := l.DB.Query(`SELECT id, manga, source, file, hash, phash, size, width, height, added, active, volume, volume_manual, locale, kind
FROM covers WHERE manga = ? ORDER BY added DESC, id DESC`, manga)
	if err != nil {
		return nil, fmt.Errorf("covers of library manga %d: %w", manga, err)
	}
	defer rows.Close()
	var list []Cover
	for rows.Next() {
		var c Cover
		var added int64
		if err := rows.Scan(&c.ID, &c.Manga, &c.Source, &c.File, &c.Hash, &c.PHash, &c.Size, &c.Width, &c.Height, &added, &c.Active, &c.Volume, &c.VolumeManual, &c.Locale, &c.Kind); err != nil {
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
		res, err := tx.Exec(`INSERT INTO covers (manga, source, file, hash, phash, size, width, height, added, volume, locale, kind) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.Manga, c.Source, c.File, c.Hash, c.PHash, c.Size, c.Width, c.Height, c.Added.Unix(), c.Volume, c.Locale, c.Kind)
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

// SetCoverTags sets a cover's language and type, nil leaves one as it is.
func (l Library) SetCoverTags(manga, cover int64, locale, kind *string) error {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE covers SET locale = coalesce(?, locale), kind = coalesce(?, kind) WHERE manga = ? AND id = ?`, locale, kind, manga, cover)
		return err
	})
	if err != nil {
		return fmt.Errorf("set the language and type of cover %d: %w", cover, err)
	}
	return nil
}

// SetCoverSource sets where a cover is from.
func (l Library) SetCoverSource(manga, cover int64, source string) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE covers SET source = ? WHERE manga = ? AND id = ?`, source, manga, cover)
		return err
	})
}

// CoverTagValues are the languages and types the covers of any library manga have, sorted.
func (l Library) CoverTagValues() (locales, kinds []string, err error) {
	read := func(column string) ([]string, error) {
		rows, err := l.DB.Query(`SELECT DISTINCT ` + column + ` FROM covers WHERE ` + column + ` != '' ORDER BY 1`)
		if err != nil {
			return nil, fmt.Errorf("cover %ss: %w", column, err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, fmt.Errorf("cover %ss: %w", column, err)
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}
	if locales, err = read("locale"); err != nil {
		return nil, nil, err
	}
	kinds, err = read("kind")
	return locales, kinds, err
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

// RemoveCovers forgets covers of the manga. A volume's chosen main cover among them is kept
// negated, so it matches none until an undo brings the cover back
// (carryBack): the volumes table outlives undos.
func (l Library) RemoveCovers(manga int64, ids []int64) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE volumes SET cover = -cover WHERE manga = ? AND cover = ?`, manga, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM covers WHERE manga = ? AND id = ?`, manga, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// TagCovers sets the volume (by hand, 0 the whole manga's), language and type of covers of
// the manga at once, nil leaves one as it is.
func (l Library) TagCovers(manga int64, ids []int64, volume *float32, locale, kind *string) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE covers SET volume = coalesce(?1, volume), volume_manual = volume_manual OR ?1 IS NOT NULL,
locale = coalesce(?2, locale), kind = coalesce(?3, kind) WHERE manga = ?4 AND id = ?5`, volume, locale, kind, manga, id); err != nil {
				return err
			}
		}
		return nil
	})
}
