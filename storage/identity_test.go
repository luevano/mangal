package storage

import (
	"path/filepath"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
)

// a 5.29.3 database: reads keyed by provider manga, an adopted folder's downloads without
// a provider, positions by the web reader's chapter keys
func TestMigrateIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:schema5293])
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO library_mangas (id, title, parent, dir, metadata_ids) VALUES (1, 'Overgeared', '/lib', 'Overgeared', '[]'),
			(2, 'Solo', '/lib', 'Solo', '[{"code":"anilist","raw":"1"}]'), (3, 'Berserk', '/lib', 'Berserk', '[]')`,
		`INSERT INTO library_sources (provider, manga_id, manga, title) VALUES ('mango-mangadex', 'og', 1, 'Overgeared'),
			('mango-weebcentral', 'b', 3, 'Berserk'), ('mango-mangadex', 'bmd', 3, 'Berserk')`,
		`INSERT INTO library_chapters (id, manga, number) VALUES (1, 1, 1), (2, 1, 2), (3, 2, 1), (4, 3, 7)`,
		`INSERT INTO downloads (path, chapter_id, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, format, pages, downloaded) VALUES
			('/dl/Overgeared/1.cbz', 1, '', '', '', 0, 1, '', '', 'CBZ', 0, 1), ('/dl/Overgeared/2.cbz', 2, '', '', '', 0, 2, '', '', 'CBZ', 0, 1),
			('/dl/Solo/1.cbz', 3, '', '', '', 0, 1, '', '', 'CBZ', 0, 1), ('/lib/Berserk/7.cbz', 4, 'mango-mangasee', 'b2', 'Berserk', 0, 7, '', '', 'CBZ', 0, 1)`,
		`INSERT INTO reads (user, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, library_manga, count, first_read, last_read) VALUES
			('david', 'mango-mangadex', 'og', 'Overgeared', 0, 1, '', '', NULL, 1, 10, 10),
			('david', 'mango-weebcentral', 'b', 'Berserk', 0, 5, '', '', 3, 2, 10, 20),
			('david', 'mango-mangadex', 'bmd', 'Berserk', 0, 5, 'md', '', 3, 1, 5, 30),
			('david', 'mango-mangasee', 'b2', 'Berserk', 0, 7, '', '', NULL, 1, 1, 1),
			('david', 'mango-comick', 'solo', 'Solo', 0, 1, '', '', 2, 1, 1, 1),
			('david', 'x', 'y', 'Y', 0, 1, '', '', NULL, 1, 1, 1)`,
		`INSERT INTO tracking_sources (user, provider, manga_id, source, progress, updated) VALUES ('david', 'mango-mangasee', 'b2', 'anilist', 7, 1)`,
		`INSERT INTO tracking (user, manga, source, progress, updated) VALUES ('david', 1, 'anilist', 1, 1)`,
		`INSERT INTO reader_positions (user, chapter, page, updated) VALUES ('david', 'lib:1:Overgeared/2.cbz', 3, 100),
			('david', 'mango-mangadex:og:0:2', 5, 50), ('david', 'x:y:0:1', 2, 1), ('david', 'lib:9:gone.cbz', 1, 1), ('david', 'junk', 1, 1)`,
	} {
		if _, err := old.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	lib, history, positions := Library{DB: data}, History{DB: data, User: "david"}, ReaderPositions{DB: data, User: "david"}

	// the adopted folder's downloads have its source, the sourceless one's stay empty
	if d, _ := lib.Downloads(1); len(d) != 2 || d[0].Provider != "mango-mangadex" || d[1].MangaID != "og" {
		t.Errorf("Overgeared: %+v", d)
	}
	if d, _ := lib.Downloads(2); len(d) != 1 || d[0].Provider != "" {
		t.Errorf("Solo: %+v", d)
	}

	read := func(key TrackKey) ReadSet {
		t.Helper()
		set, err := history.ReadSet(key)
		if err != nil {
			t.Fatal(err)
		}
		return set
	}
	if got := read(TrackKey{Manga: 1}); len(got) != 1 || got[1][0].Count != 1 {
		t.Errorf("Overgeared: %+v", got)
	}
	if got := read(TrackKey{Manga: 2}); len(got) != 1 || got[1][0].Provider != "mango-comick" {
		t.Errorf("Solo (by the read's library manga): %+v", got)
	}
	// two sources' reads of chapter 5 merged; the old id's (a download of it) attached
	got := read(TrackKey{Manga: 3})
	if r := got[5][0]; len(got) != 2 || r.Count != 3 || r.First.Unix() != 5 || r.Last.Unix() != 30 || r.Provider != "mango-mangadex" || r.ChapterTitle != "md" {
		t.Errorf("Berserk: %+v", got)
	}
	if got := read(TrackKey{Provider: "x", MangaID: "y"}); len(got) != 1 {
		t.Errorf("outside the library: %+v", got)
	}
	if all, _ := history.List("", ""); len(all) != 5 {
		t.Errorf("reads: %+v", all)
	}

	if rows, _ := (Tracking{DB: data, User: "david"}).List(TrackKey{Manga: 3}); len(rows) != 1 || rows[0].Progress != 7 {
		t.Errorf("tracking of the old id's manga: %+v", rows)
	}
	if rows, _ := (Tracking{DB: data, User: "david"}).List(TrackKey{Manga: 1}); len(rows) != 1 {
		t.Errorf("tracking: %+v", rows)
	}

	// the later of the two positions of Overgeared 2
	if pos, found, _ := positions.Get(TrackKey{Manga: 1}, 0, 2); !found || pos.Page != 3 {
		t.Errorf("Overgeared position: %+v, %v", pos, found)
	}
	if pos, found, _ := positions.Get(TrackKey{Provider: "x", MangaID: "y"}, 0, 1); !found || pos.Page != 2 {
		t.Errorf("provider position: %+v, %v", pos, found)
	}
	var n int
	if err := data.QueryRow(`SELECT count(*) FROM reader_positions`).Scan(&n); err != nil || n != 2 {
		t.Errorf("positions %d, %v", n, err)
	}

	// the resolver knows old provider ids
	key, err := lib.Resolve(libmangal.ProviderInfo{ID: "mango-weebcentral", History: []libmangal.ProviderAlias{{ID: "mango-mangasee"}}}, "b2")
	if err != nil || key.Manga != 3 {
		t.Errorf("resolve: %+v, %v", key, err)
	}
	// forgetting a manga leaves its reads to where they're from, its tracking to its source
	if err := lib.RemoveManga(1); err != nil {
		t.Fatal(err)
	}
	if got := read(TrackKey{Provider: "mango-mangadex", MangaID: "og"}); len(got) != 1 {
		t.Errorf("forgotten: %+v", got)
	}
	if rows, _ := (Tracking{DB: data, User: "david"}).List(TrackKey{Provider: "mango-mangadex", MangaID: "og"}); len(rows) != 1 {
		t.Errorf("forgotten tracking: %+v", rows)
	}
}

// a library manga's own ids come first, a source fills the ones it lacks; a merge keeps
// both mangas' tracking (the higher progress)
func TestLinksAndMergedTracking(t *testing.T) {
	data := openData(t)
	lib, bindings, tracking := Library{DB: data}, Bindings{DB: data}, Tracking{DB: data, User: "ana"}
	for _, dir := range []string{"A", "B"} {
		if err := lib.RecordDownload("/lib", dir, Download{Path: "/lib/" + dir + "/1.cbz", Provider: "p", MangaID: dir, MangaTitle: dir, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	a, _, _ := lib.MangaByFolder("/lib", "A")
	b, _, _ := lib.MangaByFolder("/lib", "B")
	if err := lib.AddMetadataIDs(a.ID, []metadata.ID{{Raw: "1", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}); err != nil {
		t.Fatal(err)
	}
	for _, bd := range []Binding{{Provider: "q", MangaID: "a", Source: metadata.IDCodeAnilist, ID: "2"}, {Provider: "q", MangaID: "a", Source: metadata.IDCodeKitsu, ID: "3"}} {
		if err := bindings.Set(bd); err != nil {
			t.Fatal(err)
		}
	}
	if ok, err := lib.AddSource(a.ID, Source{Provider: "q", MangaID: "a"}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	a, _, _ = lib.MangaByID(a.ID)
	if len(a.MetadataIDs) != 2 || a.MetadataIDs[0].Raw != "1" || a.MetadataIDs[1].Raw != "3" {
		t.Errorf("own ids %+v", a.MetadataIDs)
	}

	for _, tr := range []Track{{TrackKey: TrackKey{Manga: a.ID}, Source: metadata.IDCodeAnilist, Progress: 3},
		{TrackKey: TrackKey{Manga: b.ID}, Source: metadata.IDCodeAnilist, Progress: 9, Pending: PendingRead}} {
		if err := tracking.Set(tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := lib.Merge(a.ID, b.ID, nil, []string{"/lib/B/1.cbz"}); err != nil {
		t.Fatal(err)
	}
	if rows, _ := tracking.List(TrackKey{Manga: a.ID}); len(rows) != 1 || rows[0].Progress != 9 || rows[0].Pending != PendingRead {
		t.Errorf("merged tracking %+v", rows)
	}
}
