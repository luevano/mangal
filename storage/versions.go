package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// versionsTable: the versions of a chapter file (MANGA-102). The active one is the
// download at its path, the others are files of the manga folder's .versions/ (file).
// download follows the download's path (renames, moves, merges) and goes with it.
// keep_original is a manga's own "keep the unprocessed original" when a repack becomes
// active: "" for the server's default, "on" or "off".
const versionsTable = `CREATE TABLE chapter_versions (
	id          INTEGER PRIMARY KEY,
	download    TEXT NOT NULL REFERENCES downloads (path) ON UPDATE CASCADE ON DELETE CASCADE,
	file        TEXT NOT NULL DEFAULT '',
	kind        TEXT NOT NULL,
	steps       TEXT NOT NULL DEFAULT '[]',
	provider    TEXT NOT NULL DEFAULT '',
	chapter_url TEXT NOT NULL DEFAULT '',
	format      TEXT NOT NULL,
	size        INTEGER NOT NULL DEFAULT 0,
	pages       INTEGER NOT NULL DEFAULT 0,
	created     INTEGER NOT NULL,
	active      INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX chapter_versions_download ON chapter_versions (download);
ALTER TABLE library_mangas ADD COLUMN keep_original TEXT NOT NULL DEFAULT ''`

// versionOrigin: where a version came from. A provider's (and the original's) manga and
// chapter as that provider names them, a repack's source version. The originals get
// their download's; an older provider version's titles aren't known.
const versionOrigin = `ALTER TABLE chapter_versions ADD COLUMN manga_id TEXT NOT NULL DEFAULT '';
ALTER TABLE chapter_versions ADD COLUMN manga_title TEXT NOT NULL DEFAULT '';
ALTER TABLE chapter_versions ADD COLUMN chapter_title TEXT NOT NULL DEFAULT '';
ALTER TABLE chapter_versions ADD COLUMN chapter REAL;
ALTER TABLE chapter_versions ADD COLUMN source INTEGER REFERENCES chapter_versions (id) ON DELETE SET NULL;
UPDATE chapter_versions SET manga_id = d.manga_id, manga_title = d.manga_title, chapter_title = d.chapter_title, chapter = d.chapter,
	provider = CASE chapter_versions.provider WHEN '' THEN d.provider ELSE chapter_versions.provider END,
	chapter_url = CASE chapter_versions.chapter_url WHEN '' THEN d.chapter_url ELSE chapter_versions.chapter_url END
	FROM downloads d WHERE d.path = chapter_versions.download AND chapter_versions.kind = 'original'`

// What a chapter version is (Version.Kind).
const (
	// VersionOriginal is the chapter as it was downloaded (or found).
	VersionOriginal = "original"
	// VersionRepack is a repack of another version (Version.Steps says what it did).
	VersionRepack = "repack"
	// VersionProvider is the same chapter downloaded from another provider.
	VersionProvider = "provider"
)

// Version is a version of a chapter file.
type Version struct {
	ID int64 `json:"id"`
	// Download is the path of the chapter's download: where the active version is.
	Download string `json:"download"`
	// File is its name in the manga folder's .versions/, "" while it's the active one.
	File string `json:"file,omitempty"`
	Kind string `json:"kind"`
	// Steps are what a repack did, in order ("removed pages 3, 4", "split spreads", ...).
	Steps []string `json:"steps,omitempty"`
	// Provider and ChapterURL are where it was downloaded from, "" when unknown (a
	// repack: its Source's).
	Provider   string `json:"provider,omitempty"`
	ChapterURL string `json:"chapter_url,omitempty"`
	// MangaID, MangaTitle, ChapterTitle and Chapter (its number) are the manga and chapter
	// as Provider names them ("Chainsaw Man (Official Colored)"), "" and nil when unknown.
	MangaID      string   `json:"manga_id,omitempty"`
	MangaTitle   string   `json:"manga_title,omitempty"`
	ChapterTitle string   `json:"chapter_title,omitempty"`
	Chapter      *float32 `json:"chapter,omitempty"`
	// Source is the version a repack was made from, 0 when unknown or gone.
	Source int64  `json:"source,omitempty"`
	Format string `json:"format"`
	Size   int64  `json:"size"`
	// Pages is 0 when unknown.
	Pages   int       `json:"pages,omitempty"`
	Created time.Time `json:"created"`
	Active  bool      `json:"active,omitempty"`
	// Info is what its file is made of, nil when unknown; the active one's is its
	// download's (Library.ChapterInfo).
	Info *ChapterInfo `json:"info,omitempty"`
	// PageFormat is what its pages are (pages.PageFormat: webp, jpeg, ..., mixed), "" when
	// unknown; not stored, the versions list fills it.
	PageFormat string `json:"page_format,omitempty"`
}

const versionColumns = `v.id, v.download, v.file, v.kind, v.steps, v.provider, v.chapter_url, v.format, v.size, v.pages, v.created, v.active, v.info,
	v.manga_id, v.manga_title, v.chapter_title, v.chapter, coalesce(v.source, 0)`

func scanVersion(rows *sql.Rows) (Version, error) {
	var v Version
	var steps, info string
	var created int64
	var chapter sql.NullFloat64
	if err := rows.Scan(&v.ID, &v.Download, &v.File, &v.Kind, &steps, &v.Provider, &v.ChapterURL, &v.Format, &v.Size, &v.Pages, &created, &v.Active, &info,
		&v.MangaID, &v.MangaTitle, &v.ChapterTitle, &chapter, &v.Source); err != nil {
		return v, err
	}
	if chapter.Valid {
		v.Chapter = new(float32(chapter.Float64))
	}
	var err error
	if v.Info, err = unmarshalInfo(info); err != nil {
		return v, fmt.Errorf("info of version %d: %w", v.ID, err)
	}
	v.Created = time.Unix(created, 0).UTC()
	if err := json.Unmarshal([]byte(steps), &v.Steps); err != nil {
		return v, fmt.Errorf("steps of version %d: %w", v.ID, err)
	}
	return v, nil
}

// Versions are the versions of the library manga's chapters, by download (path), the
// active one first, then newest first.
func (l Library) Versions(manga int64) ([]Version, error) {
	list, err := queryAll(l.DB, scanVersion, `SELECT `+versionColumns+` FROM chapter_versions v JOIN downloads d ON d.path = v.download
JOIN library_chapters c ON c.id = d.chapter_id WHERE c.manga = ? ORDER BY c.number, v.download, v.active DESC, v.created DESC, v.id DESC`, manga)
	if err != nil {
		return nil, fmt.Errorf("chapter versions of library manga %d: %w", manga, err)
	}
	return list, nil
}

// DownloadVersions are the versions of a download (path), the active one first.
func (l Library) DownloadVersions(path string) ([]Version, error) {
	list, err := queryAll(l.DB, scanVersion, `SELECT `+versionColumns+` FROM chapter_versions v WHERE v.download = ?
ORDER BY v.active DESC, v.created DESC, v.id DESC`, path)
	if err != nil {
		return nil, fmt.Errorf("versions of %s: %w", path, err)
	}
	return list, nil
}

// Version is the version with the id, ok false when there's none.
func (l Library) Version(id int64) (Version, bool, error) {
	list, err := queryAll(l.DB, scanVersion, `SELECT `+versionColumns+` FROM chapter_versions v WHERE v.id = ?`, id)
	if err != nil || len(list) == 0 {
		return Version{}, false, err
	}
	return list[0], true, nil
}

// AddVersion records a version (its ID ignored) and returns it with its id. An active
// one replaces the active flag of the download's others.
func (l Library) AddVersion(v Version) (Version, error) {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		var err error
		v, err = addVersion(tx, v)
		return err
	})
	if err != nil {
		return v, fmt.Errorf("record a version of %s: %w", v.Download, err)
	}
	return v, nil
}

func addVersion(tx *sql.Tx, v Version) (Version, error) {
	steps, err := json.Marshal(v.Steps)
	if err != nil {
		return v, err
	}
	if v.Steps == nil {
		steps = []byte("[]")
	}
	info, err := marshalInfo(v.Info)
	if err != nil {
		return v, err
	}
	if v.Active {
		v.File = ""
		if _, err := tx.Exec(`UPDATE chapter_versions SET active = 0 WHERE download = ?`, v.Download); err != nil {
			return v, err
		}
	}
	res, err := tx.Exec(`INSERT INTO chapter_versions (download, file, kind, steps, provider, chapter_url, format, size, pages, created, active, info,
	manga_id, manga_title, chapter_title, chapter, source) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Download, v.File, v.Kind, string(steps), v.Provider, v.ChapterURL, v.Format, v.Size, v.Pages, v.Created.Unix(), v.Active, info,
		v.MangaID, v.MangaTitle, v.ChapterTitle, v.Chapter, sql.NullInt64{Int64: v.Source, Valid: v.Source != 0})
	if err != nil {
		return v, err
	}
	v.ID, err = res.LastInsertId()
	return v, err
}

// SetVersionFile records where a version is kept now (a merge moved it).
func (l Library) SetVersionFile(id int64, file string) error {
	if _, err := l.DB.Exec(`UPDATE chapter_versions SET file = ? WHERE id = ?`, file, id); err != nil {
		return fmt.Errorf("version %d: %w", id, err)
	}
	return nil
}

// RemoveVersion forgets a version (its file went to the trash).
func (l Library) RemoveVersion(id int64) error {
	if _, err := l.DB.Exec(`DELETE FROM chapter_versions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("forget version %d: %w", id, err)
	}
	return nil
}

// VersionSwitch is a version becoming the active one of its download.
type VersionSwitch struct {
	// To is the version made active, From the active one (ID 0: it had no row yet, one
	// is recorded), Parked its name in .versions/ now; "" when From's file was deleted:
	// its row goes.
	To, From Version
	Parked   string
	// Path is the download's path now (another format, another extension), with its
	// file's hash, size and modification time.
	Path              string
	Hash              string
	Size, MTime       int64
	PageFormat        string
	PageFormatModTime int64
}

// SwitchVersion records a version becoming the active one: the download takes its path,
// format, pages and hash, the old active one is kept as Parked.
func (l Library) SwitchVersion(s VersionSwitch) error {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		// the info of the chapter's file goes with it to .versions/, the version's comes
		var outgoing, incoming string
		if err := tx.QueryRow(`SELECT coalesce((SELECT info FROM chapter_info WHERE download = ?), '')`, s.From.Download).Scan(&outgoing); err != nil {
			return err
		}
		if err := tx.QueryRow(`SELECT coalesce((SELECT info FROM chapter_versions WHERE id = ?), '')`, s.To.ID).Scan(&incoming); err != nil {
			return err
		}
		from := s.From
		from.Active, from.File = false, s.Parked
		if s.Parked == "" {
			if _, err := tx.Exec(`DELETE FROM chapter_versions WHERE id = ?`, from.ID); err != nil {
				return err
			}
		} else if from.ID == 0 {
			var err error
			if from.Info, err = unmarshalInfo(outgoing); err != nil {
				return err
			}
			if _, err := addVersion(tx, from); err != nil {
				return err
			}
		} else if _, err := tx.Exec(`UPDATE chapter_versions SET active = 0, file = ?, info = ? WHERE id = ?`, s.Parked, outgoing, from.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM chapter_info WHERE download = ?`, s.From.Download); err != nil {
			return err
		}
		if incoming != "" {
			if _, err := tx.Exec(`INSERT INTO chapter_info (download, info) VALUES (?, ?)`, s.From.Download, incoming); err != nil {
				return err
			}
		}
		res, err := tx.Exec(`UPDATE downloads SET path = ?, format = ?, pages = CASE ? WHEN 0 THEN pages ELSE ? END, hash = ?, size = ?, mtime = ?,
	page_format = ?, page_format_mtime = ?, changed = 0, gone = 0 WHERE path = ?`,
			s.Path, s.To.Format, s.To.Pages, s.To.Pages, s.Hash, s.Size, s.MTime, s.PageFormat, s.PageFormatModTime, s.From.Download)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("no download %s", s.From.Download)
		}
		// the versions followed the download's path (ON UPDATE CASCADE)
		_, err = tx.Exec(`UPDATE chapter_versions SET active = (id = ?), file = CASE id WHEN ? THEN '' ELSE file END,
	info = CASE id WHEN ? THEN '' ELSE info END WHERE download = ?`, s.To.ID, s.To.ID, s.To.ID, s.Path)
		return err
	})
	if err != nil {
		return fmt.Errorf("switch the version of %s: %w", s.From.Download, err)
	}
	return nil
}

// The values of a manga's keep_original (KeepOriginal).
const (
	KeepOriginalOn  = "on"
	KeepOriginalOff = "off"
)

// KeepOriginal is the manga's own "keep the unprocessed original", "" for the default.
func (l Library) KeepOriginal(manga int64) (string, error) {
	var v string
	err := l.DB.QueryRow(`SELECT keep_original FROM library_mangas WHERE id = ?`, manga).Scan(&v)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	case err != nil:
		return "", fmt.Errorf("keep original of library manga %d: %w", manga, err)
	}
	return v, nil
}

// SetKeepOriginal sets the manga's own "keep the unprocessed original" ("" for the
// default, KeepOriginalOn, KeepOriginalOff).
func (l Library) SetKeepOriginal(manga int64, v string) error {
	if v != "" && v != KeepOriginalOn && v != KeepOriginalOff {
		return fmt.Errorf("keep original %q: not on, off or empty", v)
	}
	res, err := l.DB.Exec(`UPDATE library_mangas SET keep_original = ? WHERE id = ?`, v, manga)
	if err != nil {
		return fmt.Errorf("set keep original of library manga %d: %w", manga, err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	}
	return nil
}
