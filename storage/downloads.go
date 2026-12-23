package storage

import (
	"database/sql"
	"fmt"
	"time"
)

// Download is a downloaded chapter file.
type Download struct {
	// Path of the chapter file (or directory, for the images format).
	Path string
	// ChapterID is the library chapter, set when recorded; LibraryManga its manga (read only,
	// from the chapter).
	ChapterID    int64
	LibraryManga int64

	Provider   string
	MangaID    string
	MangaTitle string

	Volume       float32
	Chapter      float32
	ChapterTitle string
	ChapterURL   string
	// ByVolume, when recording, is for a chapter whose number restarts each volume: it's a
	// chapter of its own, not another volume's with the number. Not read back.
	ByVolume bool `json:"-"`

	Format string
	// Pages is 0 if unknown (e.g. it was already there when first recorded).
	Pages      int
	Downloaded time.Time

	// TitleProvider and TitleMangaID are the provider's manga ChapterTitle is from when it
	// isn't Provider's own (a fill, a retitle), TitleChanged when it got it.
	TitleProvider string
	TitleMangaID  string
	TitleChanged  time.Time

	// PageFormat is what its pages are by their names: webp, jpeg, png..., mixed, empty for
	// unknown (a PDF). PageFormatMTime is the file's modification time it was read at, a
	// scan only reads it again when that changes.
	PageFormat      string
	PageFormatMTime int64

	// Writer is the app and version that recorded it ("mangal 5.30.0"; "mangal <5.30.0"
	// for the ones recorded before), Recorded how: RecordedDownload (written by Writer) or
	// RecordedScan (a file found, adopted), "" when unknown (before 5.30.0).
	Writer   string
	Recorded string
	// MetaSchema is the chapter metadata schema its files were written with (ChapterSchema
	// then), 0 for before it was recorded.
	MetaSchema int
	// Hash is the file's content hash (sha256, hex; a directory's: of its files in order),
	// empty until a scan (or the download) reads it; Size and MTime are the file's when
	// hashed, Changed when a scan found its content changed since.
	Hash    string
	Size    int64
	MTime   int64
	Changed time.Time
	// OriginNote is how its provider manga is known when not from the download: OriginSet
	// (set after it), OriginGone (its site no longer has it), "" from the download.
	OriginNote string
	// Gone is when a scan found its file gone while the chapter still has other versions
	// (kept, MANGA-102): zero while its file is there.
	Gone time.Time
}

// ChapterSchema is the chapter metadata schema mangal writes and records now: it goes up
// whenever a chapter's files or rows get a field (or a field changes meaning), so an
// upgrade knows what an older chapter lacks (library.Upgrade). 1 (5.30.0): the download
// rows' provider manga, content hash, writer.
const ChapterSchema = 1

// How a download's provider manga is known (Download.OriginNote), when not from the download.
const (
	// OriginSet: set after the download (library origin, library ids); only informative,
	// BackfillSources never makes it a source
	OriginSet = "set"
	// OriginGone: its site no longer has the chapter (library ids found none), so it can't
	// get one (MANGA-107)
	OriginGone = "gone"
)

// How a download was recorded (Download.Recorded).
const (
	RecordedDownload = "download"
	RecordedScan     = "scan"
)

// downloadRecord (5.30.0): who recorded each download and how, its content hash.
const downloadRecord = `ALTER TABLE downloads ADD COLUMN writer TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN recorded TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN meta_schema INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN hash TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN size INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN mtime INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN changed INTEGER NOT NULL DEFAULT 0;
UPDATE downloads SET writer = 'mangal <5.30.0'`

// downloadTitles (migration 24): where a download's title is from, when not its provider.
const downloadTitles = `ALTER TABLE downloads ADD COLUMN title_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN title_manga_id TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN title_changed INTEGER NOT NULL DEFAULT 0`

// downloadOriginNote: how a download's provider manga is known when not from the download
// (Download.OriginNote; MANGA-109, MANGA-107).
const downloadOriginNote = `ALTER TABLE downloads ADD COLUMN origin_note TEXT NOT NULL DEFAULT ''`

// downloadPageFormat (migration 30): what a chapter's pages are underneath.
const downloadPageFormat = `ALTER TABLE downloads ADD COLUMN page_format TEXT NOT NULL DEFAULT '';
ALTER TABLE downloads ADD COLUMN page_format_mtime INTEGER NOT NULL DEFAULT 0`

// downloadGone: a chapter whose file is gone but has other versions is kept (Download.Gone).
const downloadGone = `ALTER TABLE downloads ADD COLUMN gone INTEGER NOT NULL DEFAULT 0`

// SetGone records the chapter file at path gone since t, or back (zero).
func (l Library) SetGone(path string, t time.Time) error {
	if _, err := l.DB.Exec(`UPDATE downloads SET gone = ? WHERE path = ?`, unix(t), path); err != nil {
		return fmt.Errorf("gone of %s: %w", path, err)
	}
	return nil
}

// GoneDownloads are the downloads whose file is gone (Download.Gone), by library manga.
func (l Library) GoneDownloads() (map[int64][]Download, error) {
	list, err := queryDownloads(l.DB, `WHERE d.gone != 0 ORDER BY c.manga, c.number, d.path`)
	if err != nil {
		return nil, err
	}
	mangas := map[int64]int64{}
	rows, err := l.DB.Query(`SELECT d.chapter_id, c.manga FROM downloads d JOIN library_chapters c ON c.id = d.chapter_id WHERE d.gone != 0`)
	if err != nil {
		return nil, fmt.Errorf("gone downloads: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var chapter, manga int64
		if err := rows.Scan(&chapter, &manga); err != nil {
			return nil, err
		}
		mangas[chapter] = manga
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[int64][]Download{}
	for _, dl := range list {
		out[mangas[dl.ChapterID]] = append(out[mangas[dl.ChapterID]], dl)
	}
	return out, nil
}

func recordDownload(tx *sql.Tx, dl Download) error {
	_, err := tx.Exec(`INSERT INTO downloads (path, chapter_id, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, format, pages, downloaded,
	title_provider, title_manga_id, title_changed, page_format, page_format_mtime, writer, recorded, meta_schema, hash, size, mtime, changed)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (path) DO UPDATE SET chapter_id = excluded.chapter_id, provider = excluded.provider, manga_id = excluded.manga_id,
	manga_title = excluded.manga_title, volume = excluded.volume, chapter = excluded.chapter, chapter_title = excluded.chapter_title,
	chapter_url = excluded.chapter_url, format = excluded.format,
	pages = CASE excluded.pages WHEN 0 THEN pages ELSE excluded.pages END, downloaded = excluded.downloaded,
	title_provider = excluded.title_provider, title_manga_id = excluded.title_manga_id, title_changed = excluded.title_changed,
	page_format = excluded.page_format, page_format_mtime = excluded.page_format_mtime, writer = excluded.writer, recorded = excluded.recorded,
	meta_schema = excluded.meta_schema, hash = excluded.hash, size = excluded.size, mtime = excluded.mtime, changed = excluded.changed,
	origin_note = CASE WHEN excluded.provider = provider AND excluded.manga_id = manga_id THEN origin_note ELSE '' END, process_pending = 0, gone = 0`,
		dl.Path, dl.ChapterID, dl.Provider, dl.MangaID, dl.MangaTitle, dl.Volume, dl.Chapter, dl.ChapterTitle, dl.ChapterURL,
		dl.Format, dl.Pages, dl.Downloaded.Unix(), dl.TitleProvider, dl.TitleMangaID, unix(dl.TitleChanged), dl.PageFormat, dl.PageFormatMTime,
		dl.Writer, dl.Recorded, dl.MetaSchema, dl.Hash, dl.Size, dl.MTime, unix(dl.Changed))
	return err
}

// SetPageFormat records what the pages of a chapter file are, read at its modification time.
func (l Library) SetPageFormat(path, format string, mtime int64) error {
	if _, err := l.DB.Exec(`UPDATE downloads SET page_format = ?, page_format_mtime = ? WHERE path = ?`, format, mtime, path); err != nil {
		return fmt.Errorf("page format of %s: %w", path, err)
	}
	return nil
}

// SetHash records the content hash of a chapter file with its size and modification time
// then; changed marks its content changed since it was last hashed.
func (l Library) SetHash(path, hash string, size, mtime int64, changed time.Time) error {
	if _, err := l.DB.Exec(`UPDATE downloads SET hash = ?, size = ?, mtime = ?, changed = CASE WHEN ? = 0 THEN changed ELSE ? END WHERE path = ?`,
		hash, size, mtime, unix(changed), unix(changed), path); err != nil {
		return fmt.Errorf("hash of %s: %w", path, err)
	}
	if _, err := l.DB.Exec(`UPDATE chapter_versions SET size = ? WHERE download = ? AND active AND size != ?`, size, path, size); err != nil {
		return fmt.Errorf("size of %s: %w", path, err)
	}
	return nil
}

// ListDownloads lists the downloads of a provider and manga, empty for any, ordered by manga
// and chapter.
func (l Library) ListDownloads(provider, mangaID string) ([]Download, error) {
	return queryDownloads(l.DB, `WHERE (?1 = '' OR d.provider = ?1) AND (?2 = '' OR d.manga_id = ?2)
ORDER BY d.manga_title, d.provider, d.manga_id, d.volume, d.chapter, d.format`, provider, mangaID)
}

func queryDownloads(db *DB, where string, args ...any) ([]Download, error) {
	downloads, err := queryAll(db, func(rows *sql.Rows) (Download, error) {
		var dl Download
		var downloaded, titleChanged, changed, gone int64
		err := rows.Scan(&dl.Path, &dl.ChapterID, &dl.LibraryManga, &dl.Provider, &dl.MangaID, &dl.MangaTitle, &dl.Volume, &dl.Chapter,
			&dl.ChapterTitle, &dl.ChapterURL, &dl.Format, &dl.Pages, &downloaded, &dl.TitleProvider, &dl.TitleMangaID, &titleChanged, &dl.PageFormat, &dl.PageFormatMTime,
			&dl.Writer, &dl.Recorded, &dl.MetaSchema, &dl.Hash, &dl.Size, &dl.MTime, &changed, &dl.OriginNote, &gone)
		dl.Downloaded, dl.TitleChanged, dl.Changed = time.Unix(downloaded, 0), fromUnix(titleChanged), fromUnix(changed)
		dl.Gone = fromUnix(gone)
		return dl, err
	}, `SELECT d.path, coalesce(d.chapter_id, 0), coalesce(c.manga, 0), d.provider, d.manga_id, d.manga_title, d.volume, d.chapter,
	d.chapter_title, d.chapter_url, d.format, d.pages, d.downloaded, d.title_provider, d.title_manga_id, d.title_changed, d.page_format, d.page_format_mtime,
	d.writer, d.recorded, d.meta_schema, d.hash, d.size, d.mtime, d.changed, d.origin_note, d.gone
FROM downloads d LEFT JOIN library_chapters c ON c.id = d.chapter_id `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("list downloads: %w", err)
	}
	return downloads, nil
}

// ApartNumbers are the numbers the downloads (of one manga, read from the library) keep in
// several chapters: they restart each volume.
func ApartNumbers(downloads []Download) map[float32]bool {
	chapter := map[float32]int64{}
	apart := map[float32]bool{}
	for _, d := range downloads {
		if id, ok := chapter[d.Chapter]; ok && id != d.ChapterID {
			apart[d.Chapter] = true
		}
		chapter[d.Chapter] = d.ChapterID
	}
	return apart
}
