package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// readerPositionsTable: the page the web reader is on per chapter, by the reader's chapter
// key, so another device resumes there.
const readerPositionsTable = `CREATE TABLE reader_positions (
	chapter TEXT PRIMARY KEY,
	page    INTEGER NOT NULL,
	updated INTEGER NOT NULL
)`

// positionPages: how many pages the chapter has, to say how far in it is.
// shortcut: moves and merges (positionColumns) don't copy it, it's back on the next page read;
// upgrade when the identity triggers are written again.
const positionPages = `ALTER TABLE reader_positions ADD COLUMN pages INTEGER NOT NULL DEFAULT 0`

// ReaderPosition is the page a chapter was left on in the web reader.
type ReaderPosition struct {
	// Manga is the chapter's manga, keyed as reads are (Read).
	Manga TrackKey
	// Volume and Chapter are the chapter's volume (0: none or unknown) and number.
	Volume  float32
	Chapter float32
	// Page is the page index, 0 the first.
	Page int
	// Pages is how many the chapter has, 0 when unknown.
	Pages   int
	Updated time.Time
}

// ReaderPositions are the web reader's page positions of a user (empty: the server's own,
// as History).
type ReaderPositions struct {
	DB   *DB
	User string
}

// positionArgs are the position's key args: the library manga (NULL for none), provider,
// manga id and chapter.
func positionArgs(key TrackKey, chapter float32) []any {
	var lm sql.NullInt64
	if key.Manga != 0 {
		lm = sql.NullInt64{Int64: key.Manga, Valid: true}
		key.Provider, key.MangaID = "", ""
	}
	return []any{lm, key.Provider, key.MangaID, chapter}
}

// Get is the chapter's position (of its volume, else one saved without a volume), found
// false if none was saved.
func (p ReaderPositions) Get(key TrackKey, volume, chapter float32) (pos ReaderPosition, found bool, err error) {
	var updated int64
	cond, args := readsOf(key)
	err = p.DB.QueryRow(`SELECT page, updated FROM reader_positions WHERE user = ? AND chapter = ? AND volume_key IN (0, ?) AND `+cond+`
ORDER BY volume_key = 0 LIMIT 1`, append([]any{p.User, chapter, volume}, args...)...).Scan(&pos.Page, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return ReaderPosition{}, false, nil
	}
	if err != nil {
		return ReaderPosition{}, false, fmt.Errorf("reader position of %s chapter %g: %w", key, chapter, err)
	}
	pos.Manga, pos.Volume, pos.Chapter, pos.Updated = key, volume, chapter, time.UnixMilli(updated)
	return pos, true, nil
}

// Of is the manga's positions.
func (p ReaderPositions) Of(key TrackKey) ([]ReaderPosition, error) {
	cond, args := readsOf(key)
	rows, err := p.DB.Query(`SELECT volume_key, chapter, page, pages, updated FROM reader_positions WHERE user = ? AND `+cond, append([]any{p.User}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("reader positions of %s: %w", key, err)
	}
	defer rows.Close()
	var out []ReaderPosition
	for rows.Next() {
		pos := ReaderPosition{Manga: key}
		var updated int64
		if err := rows.Scan(&pos.Volume, &pos.Chapter, &pos.Page, &pos.Pages, &updated); err != nil {
			return nil, fmt.Errorf("reader positions of %s: %w", key, err)
		}
		pos.Updated = time.UnixMilli(updated)
		out = append(out, pos)
	}
	return out, rows.Err()
}

// Set saves the position unless a newer one is saved (another device moved on since).
func (p ReaderPositions) Set(pos ReaderPosition) error {
	if pos.Updated.IsZero() {
		pos.Updated = time.Now()
	}
	if pos.Manga.Manga == 0 && (pos.Manga.Provider == "" || pos.Manga.MangaID == "") {
		return fmt.Errorf("save a reader position: no library manga or provider manga")
	}
	newer := `DO UPDATE SET page = excluded.page, pages = excluded.pages, updated = excluded.updated WHERE excluded.updated >= reader_positions.updated `
	_, err := p.DB.Exec(`INSERT INTO reader_positions (user, library_manga, provider, manga_id, chapter, page, updated, volume_key, pages)
SELECT ?1, coalesce(?2, `+ownerSQL("?3", "?4")+`), ?3, ?4, ?5, ?6, ?7, ?8, ?9 WHERE 1 `+onLibraryPosition+` `+newer+onProviderPosition+` `+newer,
		append(append([]any{p.User}, positionArgs(pos.Manga, pos.Chapter)...), pos.Page, pos.Updated.UnixMilli(), pos.Volume, pos.Pages)...)
	if err != nil {
		return fmt.Errorf("save the reader position of %s chapter %g: %w", pos.Manga, pos.Chapter, err)
	}
	p.DB.touch()
	return nil
}

// historyByManga (5.30.0): reads and reader positions are keyed by the library manga, by
// the provider's manga only outside the library. Each read goes to the library manga that
// has its provider manga (a source, a download), else to the one it was read in; reads of
// a chapter that end up in one manga are merged (opens added up, first and last kept). A
// position (the web reader's chapter key: lib:<manga>:<path>, or
// <provider>:<manga>:<volume>:<chapter>) goes to its chapter, one it can't place is
// dropped.
func historyByManga(tx *sql.Tx) error {
	if _, err := tx.Exec(`CREATE TABLE reads_v2 (
	user          TEXT NOT NULL DEFAULT '',
	library_manga INTEGER REFERENCES library_mangas (id) ON DELETE CASCADE,
	provider      TEXT NOT NULL,
	manga_id      TEXT NOT NULL,
	manga_title   TEXT NOT NULL,
	volume        REAL NOT NULL,
	chapter       REAL NOT NULL,
	chapter_title TEXT NOT NULL,
	chapter_url   TEXT NOT NULL,
	count         INTEGER NOT NULL,
	first_read    INTEGER NOT NULL,
	last_read     INTEGER NOT NULL
);
INSERT INTO reads_v2 (user, library_manga, ` + readColumnsV1 + `)
SELECT user, lm, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, total, first, last FROM (
	SELECT *, row_number() OVER w AS n, sum(count) OVER p AS total, min(first_read) OVER p AS first, max(last_read) OVER p AS last FROM (
		SELECT r.*, coalesce(` + ownerSQL("r.provider", "r.manga_id") + `, (SELECT id FROM library_mangas WHERE id = r.library_manga)) AS lm FROM reads r)
	WINDOW p AS (PARTITION BY user, lm, CASE WHEN lm IS NULL THEN provider END, CASE WHEN lm IS NULL THEN manga_id END, chapter),
		w AS (p ORDER BY last_read DESC))
WHERE n = 1;
DROP TABLE reads;
ALTER TABLE reads_v2 RENAME TO reads;
CREATE UNIQUE INDEX reads_library ON reads (user, library_manga, chapter) WHERE library_manga IS NOT NULL;
CREATE UNIQUE INDEX reads_provider ON reads (user, provider, manga_id, chapter) WHERE library_manga IS NULL;
CREATE INDEX reads_manga ON reads (library_manga);
CREATE INDEX reads_from ON reads (provider, manga_id);
CREATE INDEX reads_last ON reads (last_read);
CREATE TRIGGER rev_reads_insert AFTER INSERT ON reads BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_reads_update AFTER UPDATE ON reads BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
CREATE TRIGGER rev_reads_delete AFTER DELETE ON reads BEGIN UPDATE revisions SET rev = rev + 1 WHERE topic = 'history'; END;
ALTER TABLE reader_positions RENAME TO reader_positions_v1;
CREATE TABLE reader_positions (
	user          TEXT NOT NULL DEFAULT '',
	library_manga INTEGER REFERENCES library_mangas (id) ON DELETE CASCADE,
	provider      TEXT NOT NULL DEFAULT '',
	manga_id      TEXT NOT NULL DEFAULT '',
	chapter       REAL NOT NULL,
	page          INTEGER NOT NULL,
	updated       INTEGER NOT NULL
);
CREATE UNIQUE INDEX reader_positions_library ON reader_positions (user, library_manga, chapter) WHERE library_manga IS NOT NULL;
CREATE UNIQUE INDEX reader_positions_provider ON reader_positions (user, provider, manga_id, chapter) WHERE library_manga IS NULL;
CREATE INDEX reader_positions_manga ON reader_positions (library_manga)`); err != nil {
		return err
	}
	type old struct {
		user, chapter string
		page          int
		updated       int64
	}
	positions, err := queryAll(tx, func(rows *sql.Rows) (old, error) {
		var o old
		return o, rows.Scan(&o.user, &o.chapter, &o.page, &o.updated)
	}, `SELECT user, chapter, page, updated FROM reader_positions_v1`)
	if err != nil {
		return err
	}
	for _, o := range positions {
		key, chapter, ok, err := oldPositionKey(tx, o.chapter)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		upsert := `DO UPDATE SET ` + positionMerge + ` `
		if _, err := tx.Exec(`INSERT INTO reader_positions (user, library_manga, provider, manga_id, chapter, page, updated) VALUES (?, ?, ?, ?, ?, ?, ?) `+
			onLibraryPositionV1+` `+upsert+onProviderPositionV1+` `+upsert,
			append(append([]any{o.user}, positionArgs(key, chapter)...), o.page, o.updated)...); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DROP TABLE reader_positions_v1;` + identityTriggers(trackCopyV1) + `;` + attachAll(trackCopyV1)); err != nil {
		return err
	}
	return nil
}

// oldPositionKey is the manga and chapter of a web reader's chapter key before 5.30.0,
// false when it isn't one (or its file is gone).
func oldPositionKey(tx *sql.Tx, key string) (TrackKey, float32, bool, error) {
	if rest, ok := strings.CutPrefix(key, "lib:"); ok {
		id, path, ok := strings.Cut(rest, ":")
		manga, err := strconv.ParseInt(id, 10, 64)
		if !ok || err != nil {
			return TrackKey{}, 0, false, nil
		}
		// the reader's path is the download's, or relative to the download directory
		numbers, err := queryAll(tx, scanNumber, `SELECT c.number FROM downloads d JOIN library_chapters c ON c.id = d.chapter_id
WHERE c.manga = ?1 AND (d.path = ?2 OR substr(d.path, -length(?3)) = ?3)`, manga, path, string(filepath.Separator)+filepath.FromSlash(path))
		if err != nil || len(numbers) == 0 {
			return TrackKey{}, 0, false, err
		}
		return TrackKey{Manga: manga}, numbers[0], true, nil
	}
	provider, rest, ok := strings.Cut(key, ":")
	i := strings.LastIndex(rest, ":")
	if !ok || i < 0 {
		return TrackKey{}, 0, false, nil
	}
	n, err := strconv.ParseFloat(rest[i+1:], 32)
	j := strings.LastIndex(rest[:i], ":")
	if err != nil || j < 0 || provider == "" || rest[:j] == "" {
		return TrackKey{}, 0, false, nil
	}
	return TrackKey{Provider: provider, MangaID: rest[:j]}, float32(n), true, nil
}
