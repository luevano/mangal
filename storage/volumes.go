package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// volumeTables (MANGA-149): which volume a library manga's chapters are in, by number and
// not by file, so it outlives moving, deleting and downloading a chapter again. apart is 0,
// but for numbers that restart each volume: the volume its site said, telling them apart.
// covers.volume is the volume it's the cover of (0 the whole manga's); layout how the
// manga's files are laid out (core.Layout as JSON, "" for the default).
const volumeTables = `CREATE TABLE chapter_volumes (
	manga  INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	number REAL NOT NULL,
	apart  REAL NOT NULL DEFAULT 0,
	volume REAL NOT NULL,
	source TEXT NOT NULL,
	PRIMARY KEY (manga, number, apart)
) WITHOUT ROWID;
CREATE TABLE volumes (
	manga  INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	number REAL NOT NULL,
	title  TEXT NOT NULL DEFAULT '',
	cover  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (manga, number)
) WITHOUT ROWID;
CREATE TABLE volume_files (
	id      INTEGER PRIMARY KEY,
	manga   INTEGER NOT NULL REFERENCES library_mangas (id) ON DELETE CASCADE,
	volume  REAL NOT NULL,
	file    TEXT NOT NULL,
	cover   TEXT NOT NULL DEFAULT '',
	format  TEXT NOT NULL,
	packed  INTEGER NOT NULL DEFAULT 0,
	built   TEXT NOT NULL DEFAULT '',
	size    INTEGER NOT NULL DEFAULT 0,
	created INTEGER NOT NULL,
	UNIQUE (manga, volume)
);
ALTER TABLE covers ADD COLUMN volume REAL NOT NULL DEFAULT 0;
ALTER TABLE covers ADD COLUMN volume_manual INTEGER NOT NULL DEFAULT 0;
ALTER TABLE library_mangas ADD COLUMN layout TEXT NOT NULL DEFAULT '';
ALTER TABLE library_mangas ADD COLUMN volumes_checked INTEGER NOT NULL DEFAULT 0`

// volumeSites: what the last lookup said of each chapter, beside the volume set by hand, which
// "automatic" goes back to.
const volumeSites = `ALTER TABLE chapter_volumes ADD COLUMN site_volume REAL NOT NULL DEFAULT 0;
ALTER TABLE chapter_volumes ADD COLUMN site TEXT NOT NULL DEFAULT '';
UPDATE chapter_volumes SET site_volume = volume, site = source WHERE source != 'manual'`

// volumeMade: how the file was made (core.volumeMade as JSON), to make it again the same way.
const volumeMade = `ALTER TABLE volume_files ADD COLUMN made TEXT NOT NULL DEFAULT ''`

// volumeLanguages: the chapters the site only has in other languages (ChapterVolume.OtherLanguage).
const volumeLanguages = `ALTER TABLE chapter_volumes ADD COLUMN other_language INTEGER NOT NULL DEFAULT 0`

// volumeRows: the volumes only known by a site's cover of them outlive the cover (KnownVolumes).
const volumeRows = `INSERT OR IGNORE INTO volumes (manga, number)
	SELECT DISTINCT manga, volume FROM covers WHERE volume > 0 AND volume = CAST(volume AS INTEGER) AND source NOT IN ('custom', 'file', 'page')`

// VolumeManual is the ChapterVolume.Source of one set by hand: a lookup never changes it.
const VolumeManual = "manual"

// ChapterVolume is the volume a chapter number of a library manga is in, downloaded or not.
type ChapterVolume struct {
	Number float32 `json:"number"`
	// Apart is the volume its site has it in, for a number that restarts each volume.
	Apart float32 `json:"apart,omitempty"`
	// Volume is 0 for none (said by hand).
	Volume float32 `json:"volume"`
	// Source is VolumeManual or the provider that said so.
	Source string `json:"source"`
	// Site is the provider last looked up on, "" for none, and SiteVolume what it said: the
	// same as Volume, unless that was set by hand.
	Site       string  `json:"-"`
	SiteVolume float32 `json:"-"`
	// OtherLanguage is when Site only has it in languages other than the provider's.
	OtherLanguage bool `json:"-"`
}

// VolumeInfo is what's set of a volume of a library manga.
type VolumeInfo struct {
	Number float32 `json:"number"`
	Title  string  `json:"title,omitempty"`
	// Cover is the id of its main cover, 0 for its oldest.
	Cover int64 `json:"cover,omitempty"`
}

// VolumeFile is a file with a whole volume, in the manga's folder.
type VolumeFile struct {
	ID     int64   `json:"id"`
	Manga  int64   `json:"manga"`
	Volume float32 `json:"volume"`
	File   string  `json:"file"`
	// Cover is the image written next to it, "" for none.
	Cover  string `json:"cover,omitempty"`
	Format string `json:"format"`
	// Packed is when its chapters are only in it, not kept as files.
	Packed bool `json:"packed,omitempty"`
	// Built is what it was built from: another now, it's out of date.
	Built string `json:"-"`
	// Made is how it was made (core's), "" for one a scan found.
	Made    string    `json:"-"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

// ChapterVolumes are the manga's chapters' volumes, by number.
func (l Library) ChapterVolumes(manga int64) ([]ChapterVolume, error) {
	list, err := queryAll(l.DB, func(rows *sql.Rows) (ChapterVolume, error) {
		var v ChapterVolume
		return v, rows.Scan(&v.Number, &v.Apart, &v.Volume, &v.Source, &v.Site, &v.SiteVolume, &v.OtherLanguage)
	}, `SELECT number, apart, volume, source, site, site_volume, other_language FROM chapter_volumes WHERE manga = ? ORDER BY number, apart`, manga)
	if err != nil {
		return nil, fmt.Errorf("chapter volumes of library manga %d: %w", manga, err)
	}
	return list, nil
}

// SetChapterVolumes sets the volumes of the chapters by hand.
func (l Library) SetChapterVolumes(manga int64, set []ChapterVolume) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		for _, v := range set {
			if _, err := tx.Exec(`INSERT INTO chapter_volumes (manga, number, apart, volume, source) VALUES (?, ?, ?, ?, ?)
ON CONFLICT DO UPDATE SET volume = excluded.volume, source = excluded.source`,
				manga, v.Number, v.Apart, v.Volume, VolumeManual); err != nil {
				return err
			}
		}
		return nil
	})
}

// ClearChapterVolumes forgets the volumes set by hand of the chapters: what the last lookup
// said counts again.
func (l Library) ClearChapterVolumes(manga int64, chapters []ChapterVolume) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		for _, v := range chapters {
			for _, q := range []string{`UPDATE chapter_volumes SET volume = site_volume, source = site`, `DELETE FROM chapter_volumes`} {
				if _, err := tx.Exec(q+` WHERE manga = ? AND number = ? AND apart = ? AND (site != '') = ?`, manga, v.Number, v.Apart, q[0] == 'U'); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// LookedUpVolumes replaces the volumes looked up before by found (from source), keeping the
// ones set by hand, and records the lookup's time.
func (l Library) LookedUpVolumes(manga int64, source string, found []ChapterVolume, misplaced []Misplaced, at time.Time) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		// nothing found doesn't drop what an earlier lookup knew
		if len(found) != 0 {
			for _, q := range []string{`DELETE FROM chapter_volumes WHERE manga = ? AND source != ?`,
				`UPDATE chapter_volumes SET site_volume = 0, site = '', other_language = 0 WHERE manga = ? AND source = ?`} {
				if _, err := tx.Exec(q, manga, VolumeManual); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`DELETE FROM volume_strays WHERE manga = ?`, manga); err != nil {
				return err
			}
			for _, s := range misplaced {
				if _, err := tx.Exec(`INSERT OR REPLACE INTO volume_strays (manga, number, volume, belongs, site) VALUES (?, ?, ?, ?, ?)`,
					manga, s.Number, s.Volume, s.Belongs, source); err != nil {
					return err
				}
			}
		}
		for _, v := range found {
			if _, err := tx.Exec(`INSERT INTO chapter_volumes (manga, number, apart, volume, source, site, site_volume, other_language) VALUES (?1, ?2, ?3, ?4, ?5, ?5, ?4, ?6)
ON CONFLICT DO UPDATE SET site = excluded.site, site_volume = excluded.site_volume, other_language = excluded.other_language`,
				manga, v.Number, v.Apart, v.Volume, source, v.OtherLanguage); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`UPDATE library_mangas SET volumes_checked = ? WHERE id = ?`, at.Unix(), manga)
		return err
	})
}

// VolumesChecked is when the manga's volumes were last looked up, zero for never.
func (l Library) VolumesChecked(manga int64) (time.Time, error) {
	var at int64
	if err := l.DB.QueryRow(`SELECT volumes_checked FROM library_mangas WHERE id = ?`, manga).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("volumes of library manga %d: %w", manga, err)
	}
	return fromUnix(at), nil
}

// Volumes is what's set of the manga's volumes.
func (l Library) Volumes(manga int64) ([]VolumeInfo, error) {
	list, err := queryAll(l.DB, func(rows *sql.Rows) (VolumeInfo, error) {
		var v VolumeInfo
		return v, rows.Scan(&v.Number, &v.Title, &v.Cover)
	}, `SELECT number, title, cover FROM volumes WHERE manga = ? ORDER BY number`, manga)
	if err != nil {
		return nil, fmt.Errorf("volumes of library manga %d: %w", manga, err)
	}
	return list, nil
}

// KnownVolumes records the volumes a site has of the manga, so they're listed with nothing of
// them: in place of another site's, unless something was set of those.
func (l Library) KnownVolumes(manga int64, numbers []float32) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM volumes WHERE manga = ? AND title = '' AND cover = 0`, manga); err != nil {
			return err
		}
		for _, n := range numbers {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO volumes (manga, number) VALUES (?, ?)`, manga, n); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetVolume sets a volume's title and main cover.
func (l Library) SetVolume(manga int64, v VolumeInfo) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO volumes (manga, number, title, cover) VALUES (?, ?, ?, ?)`, manga, v.Number, v.Title, v.Cover)
		return err
	})
}

// SetCoverVolume sets the volume a cover is of (0: the whole manga's). By hand, a site's
// answer later doesn't change it.
func (l Library) SetCoverVolume(manga, cover int64, volume float32, manual bool) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE covers SET volume = ?, volume_manual = ? WHERE manga = ? AND id = ? AND (? OR NOT volume_manual)`, volume, manual, manga, cover, manual)
		return err
	})
}

// VolumeFiles are the manga's volume files, by volume.
func (l Library) VolumeFiles(manga int64) ([]VolumeFile, error) {
	list, err := queryAll(l.DB, func(rows *sql.Rows) (VolumeFile, error) {
		var v VolumeFile
		var created int64
		err := rows.Scan(&v.ID, &v.Manga, &v.Volume, &v.File, &v.Cover, &v.Format, &v.Packed, &v.Built, &v.Made, &v.Size, &created)
		v.Created = fromUnix(created)
		return v, err
	}, `SELECT id, manga, volume, file, cover, format, packed, built, made, size, created FROM volume_files WHERE manga = ? ORDER BY volume`, manga)
	if err != nil {
		return nil, fmt.Errorf("volume files of library manga %d: %w", manga, err)
	}
	return list, nil
}

// SetVolumeFile records a volume's file, in place of the one it had.
func (l Library) SetVolumeFile(v VolumeFile) error {
	return l.volumesTx(v.Manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT OR REPLACE INTO volume_files (manga, volume, file, cover, format, packed, built, made, size, created) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			v.Manga, v.Volume, v.File, v.Cover, v.Format, v.Packed, v.Built, v.Made, v.Size, v.Created.Unix())
		return err
	})
}

// RemoveVolumeFile forgets a volume's file.
func (l Library) RemoveVolumeFile(manga int64, volume float32) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM volume_files WHERE manga = ? AND volume = ?`, manga, volume)
		return err
	})
}

// Layout is the manga's own layout (JSON), "" for the default.
func (l Library) Layout(manga int64) (string, error) {
	var v string
	err := l.DB.QueryRow(`SELECT layout FROM library_mangas WHERE id = ?`, manga).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("library manga %d: %w", manga, ErrMangaNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("layout of library manga %d: %w", manga, err)
	}
	return v, nil
}

// SetLayout sets the manga's own layout (JSON, "" for the default).
func (l Library) SetLayout(manga int64, v string) error {
	return l.volumesTx(manga, func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE library_mangas SET layout = ? WHERE id = ?`, v, manga)
		return err
	})
}

func (l Library) volumesTx(manga int64, fn func(tx *sql.Tx) error) error {
	err := l.DB.InTx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM library_mangas WHERE id = ?`, manga).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrMangaNotFound
		}
		return fn(tx)
	})
	if err != nil {
		return fmt.Errorf("volumes of library manga %d: %w", manga, err)
	}
	return nil
}

// mergeVolumes gives keep what's set of other's volumes, where it has nothing.
func mergeVolumes(tx *sql.Tx, keep, other int64) error {
	for _, q := range []string{
		`UPDATE OR IGNORE chapter_volumes SET manga = ? WHERE manga = ?`,
		`UPDATE OR IGNORE volume_strays SET manga = ? WHERE manga = ?`,
		`UPDATE OR IGNORE volumes SET manga = ?, cover = 0 WHERE manga = ?`,
	} {
		if _, err := tx.Exec(q, keep, other); err != nil {
			return err
		}
	}
	return nil
}

// VolumeTags answers which volume a manga's downloads are in.
type VolumeTags struct {
	tags map[[2]float32]ChapterVolume
	// own is when the downloads' own volumes mean something: sites without volumes say 1
	// for every chapter
	own bool
	// restarts are the numbers in several volumes
	restarts map[float32]bool
}

// NewVolumeTags are the tags for the manga's downloads.
func NewVolumeTags(tags []ChapterVolume, downloads []Download) VolumeTags {
	t := VolumeTags{tags: make(map[[2]float32]ChapterVolume, len(tags)), restarts: ApartNumbers(downloads)}
	for _, v := range tags {
		t.tags[[2]float32{v.Number, v.Apart}] = v
	}
	t.own = slices.ContainsFunc(downloads, func(d Download) bool { return d.Volume > 1 })
	return t
}

// Tag is the tag of a chapter number its site has in volume own, false when it has none.
func (t VolumeTags) Tag(number, own float32) (ChapterVolume, bool) {
	if own != 0 {
		if v, ok := t.tags[[2]float32{number, own}]; ok {
			return v, true
		}
	}
	v, ok := t.tags[[2]float32{number, 0}]
	return v, ok
}

// Of is the volume the download is in: its tag's, else its site's, 0 for none known.
func (t VolumeTags) Of(d Download) float32 {
	if v, ok := t.Tag(d.Chapter, d.Volume); ok {
		return v.Volume
	}
	if t.own && t.fits(d.Chapter, d.Volume) {
		return d.Volume
	}
	return 0
}

// In is the volume a chapter its site has in volume own goes in, downloaded or not.
func (t VolumeTags) In(number, own float32) float32 {
	if v, ok := t.Tag(number, own); ok {
		return v.Volume
	}
	if t.fits(number, own) {
		return own
	}
	return 0
}

// fits is whether the volume agrees with the tags: a site with every chapter in volume 1
// has 17 there while 8 is in 2.
func (t VolumeTags) fits(number, volume float32) bool {
	for _, v := range t.tags {
		if v.Apart != 0 {
			return true // the numbers restart each volume
		}
	}
	for _, v := range t.tags {
		if v.Volume != 0 && (v.Number < number && v.Volume > volume || v.Number > number && v.Volume < volume) {
			return false
		}
	}
	return true
}

// Apart is the download's part of its tag's key: the volume its site has it in when the
// manga's numbers restart each volume, 0 otherwise.
func (t VolumeTags) Apart(d Download) float32 {
	if tag, ok := t.Tag(d.Chapter, d.Volume); ok {
		return tag.Apart
	}
	if t.restarts[d.Chapter] {
		return d.Volume
	}
	return 0
}

// VolumeTags are the manga's, for its downloads.
func (l Library) VolumeTags(manga int64, downloads []Download) (VolumeTags, error) {
	list, err := l.ChapterVolumes(manga)
	return NewVolumeTags(list, downloads), err
}

// what's set by hand of the volumes outlives an undo: the snapshot would take it back
// silently, or refuse the undo. For the mangas there before and after it.
var carryOver = []string{
	`CREATE TEMP TABLE carry_mangas AS SELECT id, volumes_checked FROM main.library_mangas`,
	`CREATE TEMP TABLE carry_tags AS SELECT * FROM main.chapter_volumes`,
	`CREATE TEMP TABLE carry_strays AS SELECT * FROM main.volume_strays`,
	`CREATE TEMP TABLE carry_volumes AS SELECT * FROM main.volumes`,
	`CREATE TEMP TABLE carry_covers AS SELECT * FROM main.covers`,
}

var carryBack = []string{
	`DELETE FROM main.chapter_volumes WHERE manga IN (SELECT id FROM temp.carry_mangas)`,
	`DELETE FROM main.volume_strays WHERE manga IN (SELECT id FROM temp.carry_mangas)`,
	`INSERT INTO main.volume_strays SELECT * FROM temp.carry_strays WHERE manga IN (SELECT id FROM main.library_mangas)`,
	`DELETE FROM main.volumes WHERE manga IN (SELECT id FROM temp.carry_mangas)`,
	`INSERT INTO main.chapter_volumes SELECT * FROM temp.carry_tags WHERE manga IN (SELECT id FROM main.library_mangas)`,
	`INSERT INTO main.volumes SELECT * FROM temp.carry_volumes WHERE manga IN (SELECT id FROM main.library_mangas)`,
	`UPDATE main.covers SET (volume, volume_manual, locale, kind) = (SELECT c.volume, c.volume_manual, c.locale, c.kind FROM temp.carry_covers c WHERE c.manga = covers.manga AND c.file = covers.file)
WHERE EXISTS (SELECT 1 FROM temp.carry_covers c WHERE c.manga = covers.manga AND c.file = covers.file)`,
	// covers added since are still in .covers/, a scan would find them without their volume and id
	`INSERT OR IGNORE INTO main.covers SELECT * FROM temp.carry_covers c WHERE c.manga IN (SELECT id FROM main.library_mangas) AND c.id NOT IN (SELECT id FROM main.covers)`,
	`UPDATE main.covers SET active = 0 WHERE active AND id NOT IN (SELECT id FROM snap.covers) AND manga IN (SELECT manga FROM snap.covers WHERE active)`,
	`UPDATE main.library_mangas SET volumes_checked = (SELECT c.volumes_checked FROM temp.carry_mangas c WHERE c.id = library_mangas.id)
WHERE id IN (SELECT id FROM temp.carry_mangas)`,
	// a deleted cover undone is a volume's main one again (RemoveCovers)
	`UPDATE main.volumes SET cover = -cover WHERE cover < 0 AND EXISTS (SELECT 1 FROM main.covers c WHERE c.manga = volumes.manga AND c.id = -volumes.cover)`,
	`DROP TABLE temp.carry_mangas`, `DROP TABLE temp.carry_strays`, `DROP TABLE temp.carry_tags`, `DROP TABLE temp.carry_volumes`, `DROP TABLE temp.carry_covers`,
}

// BuiltJSON is v as VolumeFile.Built keeps it.
func BuiltJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// RepathDownload records a chapter's new file: put into its volume's file, or taken out.
func (l Library) RepathDownload(from, to, format, hash string, size, mtime int64) error {
	if _, err := l.DB.Exec(`UPDATE downloads SET path = ?, format = ?, hash = ?, size = ?, mtime = ?, page_format_mtime = 0 WHERE path = ?`,
		to, format, hash, size, mtime, from); err != nil {
		return fmt.Errorf("move download %s: %w", from, err)
	}
	return nil
}
