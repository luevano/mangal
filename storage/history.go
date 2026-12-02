package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// History is the chapters read, in the data database.
//
// A chapter is one row per user, manga, chapter number and volume: the library manga's,
// else (outside the library) the provider manga's. A read whose volume isn't known
// counts for the chapter in every volume (AnyVolume). Opening it again
// counts it and moves its last read. Each user of `mangal
// serve` has their own; User empty is the server's own (its admins, the CLI, the TUI).
type History struct {
	DB   *DB
	User string
	// all is every user's reads (Everyone): what clearing the history clears.
	all bool
}

// Of is the user's history.
func (h History) Of(user string) History { return History{DB: h.DB, User: user} }

// Everyone is every user's history: List and Clear go over all of them.
func (h History) Everyone() History { return History{DB: h.DB, all: true} }

// who is the end of a query's WHERE for the user (none for everyone) and its args after
// args.
func (h History) who(args ...any) (string, []any) {
	if h.all {
		return ``, args
	}
	return ` AND user = ?`, append(args, h.User)
}

// Read is a chapter read.
type Read struct {
	Provider   string
	MangaID    string
	MangaTitle string

	Volume       float32
	Chapter      float32
	ChapterTitle string
	ChapterURL   string

	// LibraryManga is the manga read, when the library has it; else (0) it's the provider's
	// manga, Provider and MangaID. With a library manga, they're where it was read from
	// (empty for a chapter of an adopted folder without a source).
	LibraryManga int64

	// AnyVolume is a read that counts for the chapter in every volume: one recorded before
	// reads had their volume (5.31.0), or of a chapter without a volume.
	AnyVolume bool

	// Count is how many times it was opened.
	Count int
	// First and Last are when it was first and last opened.
	First, Last time.Time
}

const historyTable = `CREATE TABLE reads (
	provider      TEXT NOT NULL,
	manga_id      TEXT NOT NULL,
	manga_title   TEXT NOT NULL,
	volume        REAL NOT NULL,
	chapter       REAL NOT NULL,
	chapter_title TEXT NOT NULL,
	chapter_url   TEXT NOT NULL,
	library_manga INTEGER REFERENCES library_mangas (id) ON DELETE SET NULL,
	count         INTEGER NOT NULL,
	first_read    INTEGER NOT NULL,
	last_read     INTEGER NOT NULL,
	PRIMARY KEY (provider, manga_id, chapter)
);
CREATE INDEX reads_last ON reads (last_read);
CREATE INDEX reads_library_manga ON reads (library_manga)`

// key is the read's: its library manga, else its provider's manga (an error without).
func (r Read) key() (TrackKey, error) {
	if r.LibraryManga != 0 {
		return TrackKey{Manga: r.LibraryManga}, nil
	}
	if r.Provider == "" || r.MangaID == "" {
		return TrackKey{}, fmt.Errorf("read of chapter %g: no library manga or provider manga", r.Chapter)
	}
	return TrackKey{Provider: r.Provider, MangaID: r.MangaID}, nil
}

// readInsert inserts a read (user, library manga, then readColumns) keyed by its library
// manga, else by the one that has its provider manga (ownerSQL), else by the provider manga.
var readInsert = `INSERT INTO reads (user, library_manga, ` + readColumns + `)
SELECT ?1, coalesce(?2, ` + ownerSQLArgs + `), ?3, ?4, ?5, ?6, ?7, ?8, ?9, 1, ?10, ?10, ?11 WHERE 1 `

var ownerSQLArgs = ownerSQL("?3", "?4")

func readArgs(user string, r Read, at time.Time) []any {
	var libraryManga sql.NullInt64
	if r.LibraryManga != 0 {
		libraryManga = sql.NullInt64{Int64: r.LibraryManga, Valid: true}
	}
	return []any{user, libraryManga, r.Provider, r.MangaID, r.MangaTitle, r.Volume, r.Chapter, r.ChapterTitle, r.ChapterURL, at.Unix(), r.volumeKey()}
}

// volumeKey is the volume the read is keyed by, 0 for any.
func (r Read) volumeKey() float32 {
	if r.AnyVolume {
		return 0
	}
	return r.Volume
}

// Of says if the read counts for the chapter of the volume (0: none): its own volume, or
// any when either has none.
func (r Read) Of(volume float32) bool {
	return r.volumeKey() == 0 || volume == 0 || r.Volume == volume
}

// volumeMatch is the condition on reads that count for the chapter of the volume (Of),
// with its arg.
const volumeMatch = `(volume_key = 0 OR ?2 = 0 OR volume_key = ?2)`

// Record records a read of the chapter at r.Last (Count, First are ignored): of its library
// manga (LibraryManga, else the one that has its provider's manga), else of its provider's
// manga. Provider and MangaID are where it was read from.
func (h History) Record(r Read) error {
	if _, err := r.key(); err != nil {
		return err
	}
	h.DB.touch()
	reread := `count = count + 1, last_read = excluded.last_read, manga_title = excluded.manga_title, volume = excluded.volume,
	chapter_title = excluded.chapter_title, chapter_url = excluded.chapter_url,
	provider = CASE excluded.provider WHEN '' THEN provider ELSE excluded.provider END,
	manga_id = CASE excluded.provider WHEN '' THEN manga_id ELSE excluded.manga_id END`
	_, err := h.DB.Exec(readInsert+onLibraryRead+` DO UPDATE SET `+reread+` `+onProviderRead+` DO UPDATE SET `+reread,
		readArgs(h.User, r, r.Last)...)
	if err != nil {
		return fmt.Errorf("record read of %s %q chapter %g (library manga %d): %w", r.Provider, r.MangaID, r.Chapter, r.LibraryManga, err)
	}
	return nil
}

// MarkRead records a read at `at` of each chapter not read yet (a chapter read already is
// left as is), keyed as Record. It's how many were new.
func (h History) MarkRead(reads []Read, at time.Time) (int, error) {
	n := 0
	err := h.DB.InTx(func(tx *sql.Tx) error {
		for _, r := range reads {
			if _, err := r.key(); err != nil {
				return err
			}
			res, err := tx.Exec(readInsert+`ON CONFLICT DO NOTHING`, readArgs(h.User, r, at)...)
			if err != nil {
				return fmt.Errorf("mark %s %q chapter %g read: %w", r.Provider, r.MangaID, r.Chapter, err)
			}
			added, _ := res.RowsAffected()
			n += int(added)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if n > 0 {
		h.DB.touch()
	}
	return n, nil
}

// MarkUnread forgets the reads of the chapters (Volume and Chapter) of the manga, every
// read that counts for them (Read.Of). It's how many were forgotten.
func (h History) MarkUnread(key TrackKey, chapters []Read) (int, error) {
	n := 0
	err := h.DB.InTx(func(tx *sql.Tx) error {
		for _, ch := range chapters {
			cond, args := readsOf(key)
			res, err := tx.Exec(`DELETE FROM reads WHERE chapter = ?1 AND `+volumeMatch+` AND user = ?3 AND `+cond,
				append([]any{ch.Chapter, ch.Volume, h.User}, args...)...)
			if err != nil {
				return fmt.Errorf("mark %s chapter %g (volume %g) unread: %w", key, ch.Chapter, ch.Volume, err)
			}
			gone, _ := res.RowsAffected()
			n += int(gone)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if n > 0 {
		h.DB.touch()
	}
	return n, nil
}

// readsOf is the condition on reads of the manga, with its args.
func readsOf(key TrackKey) (string, []any) {
	if key.Manga != 0 {
		return `library_manga = ?`, []any{key.Manga}
	}
	return `library_manga IS NULL AND provider = ? AND manga_id = ?`, []any{key.Provider, key.MangaID}
}

const readSelect = `SELECT ` + readColumnsOut + ` FROM reads `

const readColumnsOut = `provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url,
	coalesce(library_manga, 0), count, first_read, last_read, volume_key = 0`

// List lists the reads of a provider and manga (where they were read from), empty for any,
// last read first.
func (h History) List(provider, mangaID string) ([]Read, error) {
	who, args := h.who(provider, mangaID)
	reads, err := queryAll(h.DB, scanRead, readSelect+`WHERE (?1 = '' OR provider = ?1) AND (?2 = '' OR manga_id = ?2)`+who+`
ORDER BY last_read DESC, provider, manga_id, chapter DESC, volume DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list reads: %w", err)
	}
	return reads, nil
}

// ReadSet is a manga's reads by chapter number, one per volume (or for any volume).
type ReadSet map[float32][]Read

// Get is the read of the chapter of the volume (0: none): the one of its volume, else one
// that counts for it (Read.Of).
func (s ReadSet) Get(volume, chapter float32) (Read, bool) {
	var found *Read
	for i, r := range s[chapter] {
		if r.Of(volume) && (found == nil || !r.AnyVolume && r.Volume == volume) {
			found = &s[chapter][i]
		}
	}
	if found == nil {
		return Read{}, false
	}
	return *found, true
}

// Has says if the chapter of the volume is read.
func (s ReadSet) Has(volume, chapter float32) bool {
	_, ok := s.Get(volume, chapter)
	return ok
}

// ReadSet is the chapters of the manga read (its library manga's from any provider, or a
// provider's manga outside the library). It's the one answer to "which chapters did the
// user read". A provider's manga's old provider ids (not migrated yet) count too.
func (h History) ReadSet(key TrackKey, oldIDs ...string) (ReadSet, error) {
	cond, args := readsOf(key)
	if key.Manga == 0 && len(oldIDs) > 0 {
		cond = `library_manga IS NULL AND provider IN (SELECT value FROM json_each(?)) AND manga_id = ?`
		ids, _ := json.Marshal(append([]string{key.Provider}, oldIDs...))
		args = []any{string(ids), key.MangaID}
	}
	who, args := h.who(args...)
	reads, err := queryAll(h.DB, scanRead, readSelect+`WHERE `+cond+who, args...)
	if err != nil {
		return nil, fmt.Errorf("reads of %s: %w", key, err)
	}
	set := make(ReadSet, len(reads))
	for _, r := range reads {
		set[r.Chapter] = append(set[r.Chapter], r)
	}
	return set, nil
}

func scanNumber(rows *sql.Rows) (float32, error) {
	var n float32
	err := rows.Scan(&n)
	return n, err
}

func scanRead(rows *sql.Rows) (Read, error) {
	var r Read
	var first, last int64
	err := rows.Scan(&r.Provider, &r.MangaID, &r.MangaTitle, &r.Volume, &r.Chapter, &r.ChapterTitle, &r.ChapterURL,
		&r.LibraryManga, &r.Count, &first, &last, &r.AnyVolume)
	r.First, r.Last = time.Unix(first, 0), time.Unix(last, 0)
	return r, err
}

// Clear forgets the reads of a provider and manga, empty for any. It returns how many
// chapters were forgotten.
func (h History) Clear(provider, mangaID string) (int64, error) {
	who, args := h.who(provider, mangaID)
	res, err := h.DB.Exec(`DELETE FROM reads WHERE (?1 = '' OR provider = ?1) AND (?2 = '' OR manga_id = ?2)`+who, args...)
	if err != nil {
		return 0, fmt.Errorf("clear history: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// migrateReads moves the reads (and reader positions) of an old provider id to the new
// one: a library manga's only change where they're from, a provider manga's read under
// both are merged.
func migrateReads(tx *sql.Tx, oldID, newID string) error {
	for _, stmt := range []string{
		`INSERT INTO reads (user, library_manga, ` + readColumns + `) SELECT user, NULL, ?2, ` + strings.TrimPrefix(readColumns, "provider, ") + `
	FROM reads WHERE library_manga IS NULL AND provider = ?1 ` + onProviderRead + ` DO UPDATE SET ` + readMerge,
		`DELETE FROM reads WHERE library_manga IS NULL AND provider = ?1`,
		`UPDATE reads SET provider = ?2 WHERE provider = ?1`,
		`INSERT INTO reader_positions (user, library_manga, ` + positionColumns + `) SELECT user, NULL, ?2, ` + strings.TrimPrefix(positionColumns, "provider, ") + `
	FROM reader_positions WHERE library_manga IS NULL AND provider = ?1 ` + onProviderPosition + ` DO UPDATE SET ` + positionMerge,
		`DELETE FROM reader_positions WHERE library_manga IS NULL AND provider = ?1`,
		`UPDATE reader_positions SET provider = ?2 WHERE provider = ?1`,
	} {
		if _, err := tx.Exec(stmt, oldID, newID); err != nil {
			return err
		}
	}
	_, err := tx.Exec(attachAll(trackCopyNow))
	return err
}

// historyUsers: each user of `mangal serve` gets their own reads and reader positions; the
// ones before are the server's own (user empty).
const historyUsers = `CREATE TABLE reads_users (
	user          TEXT NOT NULL DEFAULT '',
	provider      TEXT NOT NULL,
	manga_id      TEXT NOT NULL,
	manga_title   TEXT NOT NULL,
	volume        REAL NOT NULL,
	chapter       REAL NOT NULL,
	chapter_title TEXT NOT NULL,
	chapter_url   TEXT NOT NULL,
	library_manga INTEGER REFERENCES library_mangas (id) ON DELETE SET NULL,
	count         INTEGER NOT NULL,
	first_read    INTEGER NOT NULL,
	last_read     INTEGER NOT NULL,
	PRIMARY KEY (user, provider, manga_id, chapter)
);
INSERT INTO reads_users (provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, library_manga, count, first_read, last_read)
	SELECT provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, library_manga, count, first_read, last_read FROM reads;
DROP TABLE reads;
ALTER TABLE reads_users RENAME TO reads;
CREATE INDEX reads_last ON reads (last_read);
CREATE INDEX reads_library_manga ON reads (library_manga);
CREATE TABLE reader_positions_users (
	user    TEXT NOT NULL DEFAULT '',
	chapter TEXT NOT NULL,
	page    INTEGER NOT NULL,
	updated INTEGER NOT NULL,
	PRIMARY KEY (user, chapter)
);
INSERT INTO reader_positions_users (chapter, page, updated) SELECT chapter, page, updated FROM reader_positions;
DROP TABLE reader_positions;
ALTER TABLE reader_positions_users RENAME TO reader_positions`

// readVolumes (5.31.0): reads and reader positions are keyed by the chapter's volume too
// (volume_key, 0 for any volume), so chapters with the same number in different volumes
// are read apart. The ones before don't know theirs: they count for every volume.
var readVolumes = `ALTER TABLE reads ADD COLUMN volume_key REAL NOT NULL DEFAULT 0;
DROP INDEX reads_library;
DROP INDEX reads_provider;
CREATE UNIQUE INDEX reads_library ON reads (user, library_manga, chapter, volume_key) WHERE library_manga IS NOT NULL;
CREATE UNIQUE INDEX reads_provider ON reads (user, provider, manga_id, chapter, volume_key) WHERE library_manga IS NULL;
ALTER TABLE reader_positions ADD COLUMN volume_key REAL NOT NULL DEFAULT 0;
DROP INDEX reader_positions_library;
DROP INDEX reader_positions_provider;
CREATE UNIQUE INDEX reader_positions_library ON reader_positions (user, library_manga, chapter, volume_key) WHERE library_manga IS NOT NULL;
CREATE UNIQUE INDEX reader_positions_provider ON reader_positions (user, provider, manga_id, chapter, volume_key) WHERE library_manga IS NULL;
DROP TRIGGER attach_source;
DROP TRIGGER attach_source_update;
DROP TRIGGER attach_download;
DROP TRIGGER attach_download_update;
DROP TRIGGER detach_manga;
` + identityTriggers(trackCopyNow)
