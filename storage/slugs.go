package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gosimple/slug"
	"github.com/luevano/libmangal/metadata"
)

// What a library manga's slug (Manga.Slug) was made from (library_slugs.kind).
const (
	SlugMetadata = "metadata"
	SlugProvider = "provider"
	SlugTitle    = "title"
)

// librarySlugsTables: a readable name per library manga (its id stays the key). The slug
// links to the row it was made from: the metadata binding (bind_*) or the source (src_*),
// as foreign keys (SET NULL when that row goes, CASCADE when its key changes);
// metadata_source/metadata_id say the metadata as text, also when it's the manga's own id
// (no binding row). metadata_titles are the titles mangal learnt of metadata ids (AniList's
// romaji, ...), kept past the metadata cache. The triggers mark the mangas whose slug may
// change in library_slugs_dirty (no key: a statement's own conflict clause would
// override the triggers' OR IGNORE); DB.InTx works them out before its commit (refreshSlugs).
const librarySlugsTables = `CREATE TABLE metadata_titles (
	source      TEXT NOT NULL,
	metadata_id TEXT NOT NULL,
	title       TEXT NOT NULL,
	updated     INTEGER NOT NULL,
	PRIMARY KEY (source, metadata_id)
) WITHOUT ROWID;
CREATE TABLE library_slugs (
	manga           INTEGER PRIMARY KEY REFERENCES library_mangas (id) ON DELETE CASCADE,
	slug            TEXT NOT NULL,
	kind            TEXT NOT NULL,
	bind_provider   TEXT,
	bind_manga_id   TEXT,
	bind_source     TEXT,
	src_provider    TEXT,
	src_manga_id    TEXT,
	metadata_source TEXT NOT NULL DEFAULT '',
	metadata_id     TEXT NOT NULL DEFAULT '',
	FOREIGN KEY (bind_provider, bind_manga_id, bind_source) REFERENCES metadata_bindings (provider, manga_id, source)
		ON DELETE SET NULL ON UPDATE CASCADE,
	FOREIGN KEY (src_provider, src_manga_id) REFERENCES library_sources (provider, manga_id)
		ON DELETE SET NULL ON UPDATE CASCADE
);
CREATE INDEX library_slugs_slug ON library_slugs (slug);
CREATE INDEX library_slugs_binding ON library_slugs (bind_provider, bind_manga_id, bind_source);
CREATE INDEX library_slugs_source ON library_slugs (src_provider, src_manga_id);
CREATE TABLE library_slugs_dirty (manga INTEGER NOT NULL);
CREATE TRIGGER library_slugs_manga_new AFTER INSERT ON library_mangas
BEGIN INSERT INTO library_slugs_dirty VALUES (NEW.id); END;
CREATE TRIGGER library_slugs_manga AFTER UPDATE OF title, metadata_ids ON library_mangas
BEGIN INSERT INTO library_slugs_dirty VALUES (NEW.id); END;
CREATE TRIGGER library_slugs_source_new AFTER INSERT ON library_sources
BEGIN INSERT INTO library_slugs_dirty VALUES (NEW.manga); END;
CREATE TRIGGER library_slugs_source_gone AFTER DELETE ON library_sources
BEGIN INSERT INTO library_slugs_dirty VALUES (OLD.manga); END;
CREATE TRIGGER library_slugs_source AFTER UPDATE OF provider, manga_id, manga, title, moved ON library_sources
BEGIN INSERT INTO library_slugs_dirty VALUES (OLD.manga), (NEW.manga); END;
CREATE TRIGGER library_slugs_binding_new AFTER INSERT ON metadata_bindings
BEGIN INSERT INTO library_slugs_dirty SELECT manga FROM library_sources WHERE provider = NEW.provider AND manga_id = NEW.manga_id; END;
CREATE TRIGGER library_slugs_binding_gone AFTER DELETE ON metadata_bindings
BEGIN INSERT INTO library_slugs_dirty SELECT manga FROM library_sources WHERE provider = OLD.provider AND manga_id = OLD.manga_id; END;
CREATE TRIGGER library_slugs_binding AFTER UPDATE OF provider, manga_id, source, metadata_id, is_primary ON metadata_bindings
BEGIN INSERT INTO library_slugs_dirty SELECT manga FROM library_sources
	WHERE (provider = OLD.provider AND manga_id = OLD.manga_id) OR (provider = NEW.provider AND manga_id = NEW.manga_id); END;
CREATE TRIGGER library_slugs_title_new AFTER INSERT ON metadata_titles
BEGIN INSERT INTO library_slugs_dirty
	SELECT s.manga FROM metadata_bindings b JOIN library_sources s ON s.provider = b.provider AND s.manga_id = b.manga_id
		WHERE b.source = NEW.source AND b.metadata_id = NEW.metadata_id
	UNION SELECT m.id FROM library_mangas m, json_each(m.metadata_ids) j
		WHERE j.value ->> 'code' = NEW.source AND j.value ->> 'raw' = NEW.metadata_id; END;
CREATE TRIGGER library_slugs_title AFTER UPDATE OF title ON metadata_titles
BEGIN INSERT INTO library_slugs_dirty
	SELECT s.manga FROM metadata_bindings b JOIN library_sources s ON s.provider = b.provider AND s.manga_id = b.manga_id
		WHERE b.source = NEW.source AND b.metadata_id = NEW.metadata_id
	UNION SELECT m.id FROM library_mangas m, json_each(m.metadata_ids) j
		WHERE j.value ->> 'code' = NEW.source AND j.value ->> 'raw' = NEW.metadata_id; END`

// librarySlugs makes the slug tables and every library manga's slug.
func librarySlugs(tx *sql.Tx) error {
	if _, err := tx.Exec(librarySlugsTables); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO library_slugs_dirty SELECT id FROM library_mangas`); err != nil {
		return err
	}
	return refreshSlugs(tx)
}

// MangaRef is how a library manga is shown to people: its id (the key) with its slug,
// the title for a hover. Frontends show it, never the bare id.
type MangaRef struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// Ref is the manga's reference.
func (m Manga) Ref() MangaRef { return MangaRef{ID: m.ID, Slug: m.Slug, Title: m.Title} }

// String is "#11 shingeki-no-kyojin", "#11" without a slug.
func (r MangaRef) String() string {
	if r.Slug == "" {
		return fmt.Sprintf("#%d", r.ID)
	}
	return fmt.Sprintf("#%d %s", r.ID, r.Slug)
}

// slugMax cuts longer slugs at a word.
const slugMax = 60

// Slug is the readable name of a title: lowercase ASCII words joined by "-", at most 60
// characters, "" when nothing's left (only symbols).
func Slug(title string) string {
	s := slug.Make(title)
	if len(s) > slugMax {
		s = s[:slugMax+1]
		if i := strings.LastIndexByte(s, '-'); i > 0 {
			s = s[:i]
		} else {
			s = s[:slugMax]
		}
	}
	return s
}

// SlugSources are the metadata sources a slug's title comes from, by priority: the same as
// library.LinkSources (a library test keeps them so).
var SlugSources = []metadata.IDCode{metadata.IDCodeAnilist, metadata.IDCodeKitsu, metadata.IDCodeMyAnimeList, metadata.IDCodeMangaUpdates}

// MetadataTitles are the titles mangal learnt of metadata ids, for the slugs.
type MetadataTitles struct {
	DB *DB
}

// Set records the title of the source's metadata id (its romaji one, when it has one);
// the same title again writes nothing.
func (t MetadataTitles) Set(source metadata.IDCode, id, title string) error {
	title = strings.TrimSpace(title)
	if source == "" || id == "" || title == "" {
		return nil
	}
	err := t.DB.InTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO metadata_titles (source, metadata_id, title, updated) VALUES (?, ?, ?, ?)
ON CONFLICT DO UPDATE SET title = excluded.title, updated = excluded.updated WHERE title != excluded.title`,
			source, id, title, unix(time.Now()))
		return err
	})
	if err != nil {
		return fmt.Errorf("record the title of %s %s: %w", source, id, err)
	}
	return nil
}

// Known are the metadata ids of the source whose title is known.
func (t MetadataTitles) Known(source metadata.IDCode) (map[string]bool, error) {
	ids, err := queryAll(t.DB, func(rows *sql.Rows) (string, error) {
		var id string
		return id, rows.Scan(&id)
	}, `SELECT metadata_id FROM metadata_titles WHERE source = ?`, source)
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	return known, err
}

// SlugOrigin is what a library manga's slug was made from.
type SlugOrigin struct {
	Manga int64
	Slug  string
	// Kind is SlugMetadata, SlugProvider or SlugTitle (the library title, when it has no
	// source or metadata title).
	Kind string
	// Binding is the metadata binding it came from, nil when none (the metadata is the
	// manga's own id, or Kind isn't SlugMetadata).
	Binding *[3]string
	// Source is the source (provider, manga id) it came from, nil when none.
	Source *[2]string
	// MetadataSource and MetadataID are the metadata, "" when not SlugMetadata.
	MetadataSource, MetadataID string
}

// SlugOrigins are the slugs of the library mangas, by id.
func (l Library) SlugOrigins() ([]SlugOrigin, error) {
	return queryAll(l.DB, func(rows *sql.Rows) (SlugOrigin, error) {
		var o SlugOrigin
		var bp, bm, bs, sp, sm sql.NullString
		err := rows.Scan(&o.Manga, &o.Slug, &o.Kind, &bp, &bm, &bs, &sp, &sm, &o.MetadataSource, &o.MetadataID)
		if bp.Valid {
			o.Binding = &[3]string{bp.String, bm.String, bs.String}
		}
		if sp.Valid {
			o.Source = &[2]string{sp.String, sm.String}
		}
		return o, err
	}, `SELECT manga, slug, kind, bind_provider, bind_manga_id, bind_source, src_provider, src_manga_id, metadata_source, metadata_id
FROM library_slugs ORDER BY manga`)
}

// refreshSlugs works out again the slugs of the mangas marked in library_slugs_dirty.
func refreshSlugs(tx *sql.Tx) error {
	ids, err := queryAll(tx, func(rows *sql.Rows) (int64, error) {
		var id int64
		return id, rows.Scan(&id)
	}, `SELECT DISTINCT manga FROM library_slugs_dirty`)
	if err != nil || len(ids) == 0 {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM library_slugs_dirty`); err != nil {
		return err
	}
	for _, id := range ids {
		if err := refreshSlug(tx, id); err != nil {
			return fmt.Errorf("slug of library manga %d: %w", id, err)
		}
	}
	return nil
}

type slugBinding struct {
	provider, mangaID, source, id string
	primary                       bool
}

// refreshSlug works out the manga's slug: from its main metadata's title (the primary link,
// as library.LinkInfo.Primary picks it) when mangal knows it, else its current source's
// title, else its own title.
func refreshSlug(tx *sql.Tx, manga int64) error {
	var title, idsJSON string
	switch err := tx.QueryRow(`SELECT title, metadata_ids FROM library_mangas WHERE id = ?`, manga).Scan(&title, &idsJSON); {
	case err == sql.ErrNoRows:
		return nil
	case err != nil:
		return err
	}
	var own []metadata.ID
	if err := json.Unmarshal([]byte(idsJSON), &own); err != nil {
		return err
	}
	// the current source first, as Library.mangas
	type source struct{ provider, mangaID, title string }
	sources, err := queryAll(tx, func(rows *sql.Rows) (source, error) {
		var s source
		return s, rows.Scan(&s.provider, &s.mangaID, &s.title)
	}, `SELECT s.provider, s.manga_id, s.title FROM library_sources s WHERE s.manga = ?
ORDER BY `+currentFirst, manga)
	if err != nil {
		return err
	}
	var bound []slugBinding
	for _, s := range sources {
		list, err := queryAll(tx, func(rows *sql.Rows) (slugBinding, error) {
			var b slugBinding
			return b, rows.Scan(&b.provider, &b.mangaID, &b.source, &b.id, &b.primary)
		}, `SELECT provider, manga_id, source, metadata_id, is_primary FROM metadata_bindings WHERE provider = ? AND manga_id = ?`, s.provider, s.mangaID)
		if err != nil {
			return err
		}
		bound = append(bound, list...)
	}

	o := SlugOrigin{Manga: manga, Kind: SlugTitle, Slug: Slug(title)}
	code, id, from := mainMetadata(own, bound)
	var metaTitle string
	if code != "" {
		err := tx.QueryRow(`SELECT title FROM metadata_titles WHERE source = ? AND metadata_id = ?`, code, id).Scan(&metaTitle)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
	}
	switch {
	case metaTitle != "" && Slug(metaTitle) != "":
		o.Kind, o.Slug, o.MetadataSource, o.MetadataID = SlugMetadata, Slug(metaTitle), string(code), id
		if from != nil {
			o.Binding = &[3]string{from.provider, from.mangaID, from.source}
		}
	case len(sources) != 0 && Slug(sources[0].title) != "":
		o.Kind, o.Slug = SlugProvider, Slug(sources[0].title)
		o.Source = &[2]string{sources[0].provider, sources[0].mangaID}
	}
	var bp, bm, bs, sp, sm any
	if o.Binding != nil {
		bp, bm, bs = o.Binding[0], o.Binding[1], o.Binding[2]
	}
	if o.Source != nil {
		sp, sm = o.Source[0], o.Source[1]
	}
	_, err = tx.Exec(`INSERT OR REPLACE INTO library_slugs (manga, slug, kind, bind_provider, bind_manga_id, bind_source, src_provider, src_manga_id, metadata_source, metadata_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, manga, o.Slug, o.Kind, bp, bm, bs, sp, sm, o.MetadataSource, o.MetadataID)
	return err
}

// mainMetadata is the manga's primary link (library.LinkInfo.Primary and its Current id):
// the picked source when linked, else the first linked by SlugSources; per source its
// sources' first binding (the current source's first), else its own last id. from is the
// binding it came from, nil for its own id.
func mainMetadata(own []metadata.ID, bound []slugBinding) (code metadata.IDCode, id string, from *slugBinding) {
	current := func(c metadata.IDCode) (string, *slugBinding) {
		for i, b := range bound {
			if metadata.IDCode(b.source) == c {
				return b.id, &bound[i]
			}
		}
		for i := len(own) - 1; i >= 0; i-- {
			if own[i].Code == c {
				return own[i].Raw, nil
			}
		}
		return "", nil
	}
	for _, c := range SlugSources {
		if id, b := current(c); b != nil && b.primary {
			return c, id, b
		}
	}
	for _, c := range SlugSources {
		if id, b := current(c); id != "" {
			return c, id, b
		}
	}
	return "", "", nil
}
