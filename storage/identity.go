package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
)

// A manga in the library is its library manga, whichever provider its chapters came from:
// its reads, reader positions, tracking and watches are keyed by it. A provider's manga is
// a manga of its own only while the library doesn't have it; once it does (a source, or a
// download of it), what it had moves to its library manga (attachSQL, by triggers).

// ownerSQL is the library manga that has the provider manga (p, m: SQL expressions),
// NULL when none: its source, else the latest download of it (a fill, an old provider id
// not migrated yet).
func ownerSQL(p, m string) string {
	return `(SELECT coalesce((SELECT manga FROM library_sources WHERE provider = ` + p + ` AND manga_id = ` + m + `),
	(SELECT c.manga FROM downloads d JOIN library_chapters c ON c.id = d.chapter_id WHERE d.provider = ` + p + ` AND d.manga_id = ` + m + `
		ORDER BY d.downloaded DESC LIMIT 1)) WHERE ` + p + ` != '' AND ` + m + ` != '')`
}

// Resolve is what a provider's manga is: its library manga when the library has it (a
// source or a download, under the provider's current or an old id), else the provider's
// manga itself. It's the one answer to "which manga is this" for reads, positions and
// tracking.
func (l Library) Resolve(provider libmangal.ProviderInfo, mangaID string) (TrackKey, error) {
	for _, id := range providerIDs(provider) {
		var manga sql.NullInt64
		if err := l.DB.QueryRow(`SELECT `+ownerSQL("?1", "?2"), id, mangaID).Scan(&manga); err != nil {
			return TrackKey{}, fmt.Errorf("library manga of %s %q: %w", provider.ID, mangaID, err)
		}
		if manga.Valid {
			return TrackKey{Manga: manga.Int64}, nil
		}
	}
	return TrackKey{Provider: provider.ID, MangaID: mangaID}, nil
}

// readColumns are a read's columns after its key (user, library_manga); the V1 ones
// before readVolumes, for the migrations before it.
const (
	readColumnsV1 = `provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, count, first_read, last_read`
	readColumns   = readColumnsV1 + `, volume_key`
)

// readMerge merges two reads of a chapter: the opens add up, where it's from is the later one's.
const readMerge = `count = count + excluded.count, first_read = min(first_read, excluded.first_read), last_read = max(last_read, excluded.last_read),
	provider = CASE WHEN excluded.last_read > last_read AND excluded.provider != '' THEN excluded.provider ELSE provider END,
	manga_id = CASE WHEN excluded.last_read > last_read AND excluded.provider != '' THEN excluded.manga_id ELSE manga_id END,
	manga_title = CASE WHEN excluded.last_read > last_read THEN excluded.manga_title ELSE manga_title END,
	volume = CASE WHEN excluded.last_read > last_read THEN excluded.volume ELSE volume END,
	chapter_title = CASE WHEN excluded.last_read > last_read THEN excluded.chapter_title ELSE chapter_title END,
	chapter_url = CASE WHEN excluded.last_read > last_read THEN excluded.chapter_url ELSE chapter_url END`

const (
	onLibraryReadV1  = `ON CONFLICT (user, library_manga, chapter) WHERE library_manga IS NOT NULL`
	onProviderReadV1 = `ON CONFLICT (user, provider, manga_id, chapter) WHERE library_manga IS NULL`
	onLibraryRead    = `ON CONFLICT (user, library_manga, chapter, volume_key) WHERE library_manga IS NOT NULL`
	onProviderRead   = `ON CONFLICT (user, provider, manga_id, chapter, volume_key) WHERE library_manga IS NULL`
)

const (
	positionColumnsV1 = `provider, manga_id, chapter, page, updated`
	positionColumns   = positionColumnsV1 + `, volume_key`
)

// positionMerge keeps the later position.
const positionMerge = `page = CASE WHEN excluded.updated > updated THEN excluded.page ELSE page END, updated = max(updated, excluded.updated)`

const (
	onLibraryPositionV1  = `ON CONFLICT (user, library_manga, chapter) WHERE library_manga IS NOT NULL`
	onProviderPositionV1 = `ON CONFLICT (user, provider, manga_id, chapter) WHERE library_manga IS NULL`
	onLibraryPosition    = `ON CONFLICT (user, library_manga, chapter, volume_key) WHERE library_manga IS NOT NULL`
	onProviderPosition   = `ON CONFLICT (user, provider, manga_id, chapter, volume_key) WHERE library_manga IS NULL`
)

// historyCols are the reads' and positions' columns and conflict targets of a schema.
type historyCols struct{ reads, onLibraryRead, onProviderRead, positions, onLibraryPosition, onProviderPosition string }

var (
	historyV1  = historyCols{readColumnsV1, onLibraryReadV1, onProviderReadV1, positionColumnsV1, onLibraryPositionV1, onProviderPositionV1}
	historyNow = historyCols{readColumns, onLibraryRead, onProviderRead, positionColumns, onLibraryPosition, onProviderPosition}
)

// trackingMerge merges two trackings of a manga on a tracker: the higher progress and the
// start date set first win, what's pending adds up.
const trackingMerge = `progress = max(progress, excluded.progress),
	started = CASE WHEN started = '' THEN excluded.started ELSE started END, pending = pending | excluded.pending, updated = max(updated, excluded.updated)`

// trackCopy are the columns of a tracking row a move copies (after user and the manga) and
// how two rows merge, with the history's columns of the same schema.
type trackCopy struct {
	cols, merge string
	h           historyCols
}

var (
	// trackCopyV1 is before trackingIDs, trackCopyV2 before trackingEntries, trackCopyV3
	// before readVolumes, for the migrations before them
	trackCopyV1 = trackCopy{"source, started, progress, pending, updated", trackingMerge, historyV1}
	trackCopyV2 = trackCopy{trackCopyV1.cols + ", tracker_id", trackingMerge + `,
	tracker_id = CASE WHEN tracker_id = '' THEN excluded.tracker_id ELSE tracker_id END`, historyV1}
	trackCopyV3 = trackCopy{trackCopyV2.cols + ", status, score, finished, private", trackCopyV2.merge + `,
	status = CASE WHEN status = '' THEN excluded.status ELSE status END, score = CASE WHEN score = 0 THEN excluded.score ELSE score END,
	finished = CASE WHEN finished = '' THEN excluded.finished ELSE finished END, private = max(private, excluded.private)`, historyV1}
	trackCopyNow = trackCopy{trackCopyV3.cols, trackCopyV3.merge, historyNow}
)

// attachSQL moves what the provider mangas outside the library have (reads, positions,
// tracking; cond picks them, over the columns of x) to the library manga that has them
// now, and links their watches to it.
func attachSQL(tc trackCopy, cond func(x string) string) string {
	owner := func(x string) string { return ownerSQL(x+".provider", x+".manga_id") }
	return `INSERT INTO reads (user, library_manga, ` + tc.h.reads + `)
	SELECT * FROM (SELECT x.user, ` + owner("x") + ` AS lm, ` + prefixed("x.", tc.h.reads) + ` FROM reads x
		WHERE x.library_manga IS NULL AND ` + cond("x") + `) WHERE lm IS NOT NULL
	` + tc.h.onLibraryRead + ` DO UPDATE SET ` + readMerge + `;
DELETE FROM reads AS x WHERE x.library_manga IS NULL AND ` + cond("x") + ` AND ` + owner("x") + ` IS NOT NULL;
INSERT INTO reader_positions (user, library_manga, ` + tc.h.positions + `)
	SELECT * FROM (SELECT x.user, ` + owner("x") + ` AS lm, ` + prefixed("x.", tc.h.positions) + ` FROM reader_positions x
		WHERE x.library_manga IS NULL AND ` + cond("x") + `) WHERE lm IS NOT NULL
	` + tc.h.onLibraryPosition + ` DO UPDATE SET ` + positionMerge + `;
DELETE FROM reader_positions AS x WHERE x.library_manga IS NULL AND ` + cond("x") + ` AND ` + owner("x") + ` IS NOT NULL;
INSERT INTO tracking (user, manga, ` + tc.cols + `)
	SELECT * FROM (SELECT x.user, ` + owner("x") + ` AS lm, ` + prefixed("x.", tc.cols) + ` FROM tracking_sources x
		WHERE ` + cond("x") + `) WHERE lm IS NOT NULL
	ON CONFLICT (user, manga, source) DO UPDATE SET ` + tc.merge + `;
DELETE FROM tracking_sources AS x WHERE ` + cond("x") + ` AND ` + owner("x") + ` IS NOT NULL;
UPDATE watches AS x SET library_manga = ` + owner("x") + ` WHERE ` + cond("x") + ` AND ` + owner("x") + ` IS NOT NULL
	AND x.library_manga IS NOT ` + owner("x") + `;`
}

func prefixed(prefix, columns string) string {
	cols := strings.Split(columns, ", ")
	for i, c := range cols {
		cols[i] = prefix + c
	}
	return strings.Join(cols, ", ")
}

// attachNew is attachSQL in a trigger: the provider manga of the row (NEW).
func attachNew(tc trackCopy) string {
	return attachSQL(tc, func(x string) string {
		return x + ".provider = NEW.provider AND " + x + ".manga_id = NEW.manga_id"
	})
}

// attachAll is attachSQL over every provider manga.
func attachAll(tc trackCopy) string { return attachSQL(tc, func(string) string { return "1" }) }

// moveManga moves what library manga from has (reads, positions, tracking) to library
// manga to, merged with what to has.
func moveManga(tx *sql.Tx, from, to int64) error {
	for _, stmt := range []string{
		`INSERT INTO reads (user, library_manga, ` + readColumns + `) SELECT user, ?2, ` + readColumns + ` FROM reads WHERE library_manga = ?1
	` + onLibraryRead + ` DO UPDATE SET ` + readMerge,
		`DELETE FROM reads WHERE library_manga = ?1`,
		`INSERT INTO reader_positions (user, library_manga, ` + positionColumns + `) SELECT user, ?2, ` + positionColumns + ` FROM reader_positions WHERE library_manga = ?1
	` + onLibraryPosition + ` DO UPDATE SET ` + positionMerge,
		`DELETE FROM reader_positions WHERE library_manga = ?1`,
		`INSERT INTO tracking (user, manga, ` + trackCopyNow.cols + `) SELECT user, ?2, ` + trackCopyNow.cols + ` FROM tracking WHERE manga = ?1
	ON CONFLICT (user, manga, source) DO UPDATE SET ` + trackCopyNow.merge,
		`DELETE FROM tracking WHERE manga = ?1`,
	} {
		if _, err := tx.Exec(stmt, from, to); err != nil {
			return fmt.Errorf("move library manga %d's history to %d: %w", from, to, err)
		}
	}
	return nil
}

// identityTriggers keep the history attached: a provider manga joining the library (a
// source, a download) brings what it had; a library manga forgotten leaves its reads to
// the provider mangas they're from, its tracking to its current source.
func identityTriggers(tc trackCopy) string {
	return `DROP TRIGGER IF EXISTS tracking_sources_join;
DROP TRIGGER IF EXISTS tracking_sources_rejoin;
CREATE TRIGGER attach_source AFTER INSERT ON library_sources BEGIN ` + attachNew(tc) + ` END;
CREATE TRIGGER attach_source_update AFTER UPDATE OF provider, manga_id, manga ON library_sources BEGIN ` + attachNew(tc) + ` END;
CREATE TRIGGER attach_download AFTER INSERT ON downloads WHEN NEW.provider != '' AND NEW.manga_id != '' BEGIN ` + attachNew(tc) + ` END;
CREATE TRIGGER attach_download_update AFTER UPDATE OF provider, manga_id ON downloads WHEN NEW.provider != '' AND NEW.manga_id != '' BEGIN ` + attachNew(tc) + ` END;
CREATE TRIGGER detach_manga BEFORE DELETE ON library_mangas BEGIN
INSERT INTO reads (user, library_manga, ` + tc.h.reads + `) SELECT user, NULL, ` + tc.h.reads + ` FROM reads
	WHERE library_manga = OLD.id AND provider != '' AND manga_id != '' ` + tc.h.onProviderRead + ` DO UPDATE SET ` + readMerge + `;
DELETE FROM reads WHERE library_manga = OLD.id;
INSERT INTO tracking_sources (user, provider, manga_id, ` + tc.cols + `)
	SELECT t.user, s.provider, s.manga_id, ` + prefixed("t.", tc.cols) + ` FROM tracking t
	JOIN (SELECT s.provider, s.manga_id FROM library_sources s WHERE s.manga = OLD.id ORDER BY ` + currentFirst + ` LIMIT 1) s
	WHERE t.manga = OLD.id
	ON CONFLICT (user, provider, manga_id, source) DO UPDATE SET ` + tc.merge + `;
END`
}

// sourcesChanged keeps a library manga (0: every one) whole after its sources changed: its
// downloads get a provider manga (fillOrigins), its own metadata ids the ones its sources
// have (fillLinks).
func sourcesChanged(tx *sql.Tx, manga int64) error {
	if err := fillOrigins(tx, manga); err != nil {
		return err
	}
	return fillLinks(tx, manga)
}

// fillLinks gives the library manga (0: every one) the metadata ids of its sources'
// bindings (the current source's first) for the trackers and sites it has none of: its
// own ids are what tracking, statuses and links read. One it has stays (set by a link,
// or by hand).
func fillLinks(tx *sql.Tx, manga int64) error {
	type row struct {
		manga int64
		ids   string
		b     Binding
	}
	rows, err := queryAll(tx, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.manga, &r.ids, &r.b.Source, &r.b.ID)
	}, `SELECT m.id, m.metadata_ids, b.source, b.metadata_id FROM library_mangas m
JOIN library_sources s ON s.manga = m.id JOIN metadata_bindings b ON b.provider = s.provider AND b.manga_id = s.manga_id
WHERE ?1 = 0 OR m.id = ?1 ORDER BY m.id, `+currentFirst, manga)
	if err != nil {
		return fmt.Errorf("fill the metadata ids: %w", err)
	}
	for i := 0; i < len(rows); {
		j := i
		for j < len(rows) && rows[j].manga == rows[i].manga {
			j++
		}
		var ids []metadata.ID
		if err := json.Unmarshal([]byte(rows[i].ids), &ids); err != nil {
			return fmt.Errorf("fill the metadata ids of library manga %d: %w", rows[i].manga, err)
		}
		added := false
		for _, r := range rows[i:j] {
			id, ok := r.b.MetadataID()
			if ok && !slices.ContainsFunc(ids, func(have metadata.ID) bool { return have.Code == id.Code }) {
				ids, added = append(ids, id), true
			}
		}
		if added {
			data, err := json.Marshal(ids)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE library_mangas SET metadata_ids = ? WHERE id = ?`, string(data), rows[i].manga); err != nil {
				return fmt.Errorf("fill the metadata ids of library manga %d: %w", rows[i].manga, err)
			}
		}
		i = j
	}
	return nil
}

// fillLinks0 (5.30.0): every library manga gets its sources' metadata ids it lacks.
func fillLinks0(tx *sql.Tx) error { return fillLinks(tx, 0) }

// Unattached is a provider manga outside the library with history (reads, reader
// positions, tracking): its own while the library doesn't have it.
type Unattached struct {
	Provider, MangaID string
	Rows              int
}

// Unattached are the provider mangas outside the library with history.
func (l Library) Unattached() ([]Unattached, error) {
	list, err := queryAll(l.DB, func(rows *sql.Rows) (Unattached, error) {
		var u Unattached
		return u, rows.Scan(&u.Provider, &u.MangaID, &u.Rows)
	}, `SELECT provider, manga_id, count(*) FROM (
	SELECT provider, manga_id FROM reads WHERE library_manga IS NULL
	UNION ALL SELECT provider, manga_id FROM reader_positions WHERE library_manga IS NULL
	UNION ALL SELECT provider, manga_id FROM tracking_sources) GROUP BY provider, manga_id ORDER BY provider, manga_id`)
	if err != nil {
		return nil, fmt.Errorf("history outside the library: %w", err)
	}
	return list, nil
}
