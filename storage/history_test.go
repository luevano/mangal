package storage

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/libmangal"
)

func TestMigrateHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	// a data database from mangal 5.15 (schema 3)
	old, err := Open(path, dataMigrations[:3])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO library_mangas (id, title, parent, dir) VALUES (1, 'Berserk', '/lib', 'Berserk');
INSERT INTO library_chapters (id, manga, number) VALUES (1, 1, 1);
INSERT INTO downloads (path, chapter_id, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, format, pages, downloaded)
VALUES ('/lib/Berserk/1.cbz', 1, 'p', 'berserk', 'Berserk', 0, 1, '', '', 'CBZ', 0, 0)`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	var version int
	if err := data.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != len(dataMigrations) {
		t.Fatalf("version %d, %v", version, err)
	}
	if mangas, _ := (Library{DB: data}).Mangas(); len(mangas) != 1 {
		t.Errorf("library lost: %+v", mangas)
	}
	if reads, err := (History{DB: data}).List("", ""); err != nil || len(reads) != 0 {
		t.Errorf("reads %+v, %v", reads, err)
	}
}

func TestHistory(t *testing.T) {
	data := openData(t)
	history, library := History{DB: data}, Library{DB: data}
	if err := library.RecordDownload("/lib", "Berserk", Download{Path: "/lib/Berserk/1.cbz", Provider: "mango-weebcentral", MangaID: "berserk", MangaTitle: "Berserk", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	berserk, _, _ := library.MangaBySource("mango-weebcentral", "berserk")

	read := func(provider, manga string, chapter float32, libraryManga int64, at int64) {
		t.Helper()
		err := history.Record(Read{Provider: provider, MangaID: manga, MangaTitle: manga, Chapter: chapter, ChapterTitle: "t", LibraryManga: libraryManga, Last: time.Unix(at, 0)})
		if err != nil {
			t.Fatal(err)
		}
	}
	read("mango-weebcentral", "berserk", 1, berserk.ID, 10)
	read("mango-weebcentral", "berserk", 1, 0, 20) // read again, the library manga is kept
	read("mango-weebcentral", "berserk", 2, berserk.ID, 15)
	read("mango-mangadex", "berserk-md", 3, berserk.ID, 30) // another provider, same library manga
	read("mango-mangasee", "berserk", 4, 0, 5)              // the old id
	read("mango-weebcentral", "vagabond", 1, 0, 40)

	reads, err := history.List("mango-weebcentral", "berserk")
	if err != nil || len(reads) != 2 {
		t.Fatalf("got %+v, %v", reads, err)
	}
	if r := reads[0]; r.Chapter != 1 || r.Count != 2 || r.First.Unix() != 10 || r.Last.Unix() != 20 || r.LibraryManga != berserk.ID {
		t.Errorf("chapter 1: %+v", r)
	}
	if all, _ := history.List("", ""); len(all) != 5 || all[0].MangaID != "vagabond" {
		t.Errorf("all, last read first: %+v", all)
	}

	got, err := history.ReadSet(TrackKey{Manga: berserk.ID})
	if _, ok := got[3]; err != nil || len(got) != 3 || got[1][0].Count != 2 || !ok {
		t.Errorf("read set %v, %v", got, err)
	}
	// the old id isn't the library's until it's migrated (or Library.Resolve gets it)
	if got, _ := history.ReadSet(TrackKey{Provider: "mango-mangasee", MangaID: "berserk"}); len(got) != 1 {
		t.Errorf("outside the library: %v", got)
	}

	// a provider manga read outside the library joins it with what it read
	read("mango-comick", "berserk-ck", 3, 0, 50)
	read("mango-comick", "berserk-ck", 9, 0, 50)
	if ok, err := library.AddSource(berserk.ID, Source{Provider: "mango-comick", MangaID: "berserk-ck"}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	got, _ = history.ReadSet(TrackKey{Manga: berserk.ID})
	if len(got) != 4 || got[3][0].Count != 2 || got[3][0].First.Unix() != 30 || got[3][0].Last.Unix() != 50 || got[3][0].Provider != "mango-comick" {
		t.Errorf("joined: %+v", got)
	}
	if got, _ := history.ReadSet(TrackKey{Provider: "mango-comick", MangaID: "berserk-ck"}); len(got) != 0 {
		t.Errorf("left outside: %v", got)
	}

	// deleting the library manga keeps the reads
	if err := library.RemoveManga(berserk.ID); err != nil {
		t.Fatal(err)
	}
	if reads, _ := history.List("mango-comick", ""); len(reads) != 2 || reads[0].LibraryManga != 0 {
		t.Errorf("after removing the library manga: %+v", reads)
	}
	if got, _ := history.ReadSet(TrackKey{Provider: "mango-weebcentral", MangaID: "berserk"}); len(got) != 2 {
		t.Errorf("back to the provider mangas: %+v", got)
	}

	if n, err := history.Clear("mango-weebcentral", "vagabond"); err != nil || n != 1 {
		t.Errorf("clear vagabond: %d, %v", n, err)
	}
	if n, err := history.Clear("", ""); err != nil || n != 5 {
		t.Errorf("clear all: %d, %v", n, err)
	}
}

func TestMergeKeepsReads(t *testing.T) {
	data := openData(t)
	history, library := History{DB: data}, Library{DB: data}
	for _, dir := range []string{"Berserk", "Berserk (1989)"} {
		if err := library.RecordDownload("/lib", dir, Download{Path: filepath.Join("/lib", dir, "1.cbz"), Provider: "p", MangaID: dir, MangaTitle: dir, Chapter: 1, Format: "CBZ"}); err != nil {
			t.Fatal(err)
		}
	}
	keep, _, _ := library.MangaByFolder("/lib", "Berserk")
	other, _, _ := library.MangaByFolder("/lib", "Berserk (1989)")
	if err := history.Record(Read{Provider: "p", MangaID: "Berserk (1989)", Chapter: 5, LibraryManga: other.ID, Last: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := library.Merge(keep.ID, other.ID, nil, []string{"/lib/Berserk (1989)/1.cbz"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := history.ReadSet(TrackKey{Manga: keep.ID}); got[5][0].Count != 1 {
		t.Errorf("read of the merged manga not under the kept one: %v", got)
	}
}

func TestMigrateOldIDsReads(t *testing.T) {
	cache, data := openBoth(t)
	st := Storage{Cache: cache, Data: data}
	history := st.History()
	loaders := []libmangal.ProviderLoader{loader{weebCentral}}
	for _, r := range []Read{
		{Provider: "mango-mangasee", MangaID: "berserk", Chapter: 1, Last: time.Unix(10, 0)},
		{Provider: "mango-weebcentral", MangaID: "berserk", Chapter: 1, Last: time.Unix(20, 0)},
		{Provider: "mango-mangasee", MangaID: "berserk", Chapter: 2, Last: time.Unix(30, 0)},
	} {
		if err := history.Record(r); err != nil {
			t.Fatal(err)
		}
	}

	oldIDs, err := st.FindOldIDs(loaders)
	if err != nil || len(oldIDs) != 1 || oldIDs[0].Reads != 2 {
		t.Fatalf("got %+v, %v", oldIDs, err)
	}
	if err := st.MigrateOldIDs(oldIDs); err != nil {
		t.Fatal(err)
	}
	if oldIDs, _ := st.FindOldIDs(loaders); len(oldIDs) != 0 {
		t.Errorf("still %+v", oldIDs)
	}
	reads, _ := history.List("", "")
	if len(reads) != 2 || reads[0].Provider != "mango-weebcentral" || reads[1].Provider != "mango-weebcentral" {
		t.Fatalf("got %+v", reads)
	}
	// chapter 1 was read under both ids: merged
	if r := reads[1]; r.Chapter != 1 || r.Count != 2 || r.First.Unix() != 10 || r.Last.Unix() != 20 {
		t.Errorf("chapter 1: %+v", r)
	}
}

func TestMarkReadUnread(t *testing.T) {
	data := openData(t)
	history := History{DB: data}.Of("ana")
	if err := history.Record(Read{Provider: "p", MangaID: "m", Chapter: 1, Last: time.Unix(10, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := history.Record(Read{Provider: "q", MangaID: "other", Chapter: 2, LibraryManga: 0, Last: time.Unix(10, 0)}); err != nil {
		t.Fatal(err)
	}
	marks := []Read{{Provider: "p", MangaID: "m", MangaTitle: "M", Chapter: 1}, {Provider: "p", MangaID: "m", MangaTitle: "M", Chapter: 2}}
	if n, err := history.MarkRead(marks, time.Unix(50, 0)); err != nil || n != 1 {
		t.Fatalf("mark read: %d, %v", n, err)
	}
	reads, _ := history.List("p", "m")
	if len(reads) != 2 || reads[0].Chapter != 2 || reads[0].Count != 1 || reads[0].Last.Unix() != 50 {
		t.Errorf("marked: %+v", reads)
	}
	if reads[1].Chapter != 1 || reads[1].Count != 1 || reads[1].Last.Unix() != 10 {
		t.Errorf("a chapter read already is left as is: %+v", reads[1])
	}
	if other, _ := (History{DB: data}).Of("bob").List("p", "m"); len(other) != 0 {
		t.Errorf("another user's: %+v", other)
	}

	if n, err := history.MarkUnread(TrackKey{Provider: "p", MangaID: "m"}, []Read{{Chapter: 2}}); err != nil || n != 1 {
		t.Fatalf("mark unread: %d, %v", n, err)
	}
	if reads, _ := history.List("p", "m"); len(reads) != 1 || reads[0].Chapter != 1 {
		t.Errorf("after unread: %+v", reads)
	}
	if reads, _ := history.List("q", "other"); len(reads) != 1 {
		t.Errorf("another manga's: %+v", reads)
	}
}

// reads before readVolumes count for every volume; new ones only for their own
func TestReadVolumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:len(dataMigrations)-1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO reads (user, provider, manga_id, manga_title, volume, chapter, chapter_title, chapter_url, count, first_read, last_read)
VALUES ('ana', 'p', 'm', 'M', 2, 1, 'one', '', 3, 10, 20);
INSERT INTO reader_positions (user, provider, manga_id, chapter, page, updated) VALUES ('ana', 'p', 'm', 1, 4, 1)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	history, key := History{DB: data}.Of("ana"), TrackKey{Provider: "p", MangaID: "m"}
	set, err := history.ReadSet(key)
	if r, ok := set.Get(7, 1); err != nil || !ok || !r.AnyVolume || r.Volume != 2 || r.Count != 3 || r.ChapterTitle != "one" || r.Last.Unix() != 20 {
		t.Fatalf("old read, any volume: %+v %t %v", r, ok, err)
	}
	if pos, found, _ := (ReaderPositions{DB: data, User: "ana"}).Get(key, 7, 1); !found || pos.Page != 4 {
		t.Errorf("old position, any volume: %+v %t", pos, found)
	}

	read := func(volume, chapter float32) {
		t.Helper()
		if err := history.Record(Read{Provider: "p", MangaID: "m", Volume: volume, Chapter: chapter, Last: time.Unix(30, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	read(5, 5)
	set, _ = history.ReadSet(key)
	if !set.Has(5, 5) || set.Has(6, 5) || !set.Has(0, 5) {
		t.Errorf("volume 5's chapter 5 is read, volume 6's isn't, one without a volume is: %+v", set)
	}
	read(6, 5)
	read(6, 5)
	set, _ = history.ReadSet(key)
	if r, _ := set.Get(6, 5); len(set[5]) != 2 || r.Count != 2 || r.Volume != 6 {
		t.Errorf("volume 6 read apart: %+v", set)
	}
	// an old read of chapter 1 and a new one of volume 3's: each volume gets its own first
	read(3, 1)
	set, _ = history.ReadSet(key)
	if r, _ := set.Get(3, 1); r.AnyVolume || r.Count != 1 {
		t.Errorf("volume 3's own: %+v", r)
	}
	if r, _ := set.Get(4, 1); !r.AnyVolume {
		t.Errorf("volume 4: the old read: %+v", r)
	}

	if n, err := history.MarkUnread(key, []Read{{Volume: 5, Chapter: 5}}); err != nil || n != 1 {
		t.Fatalf("unread volume 5's: %d %v", n, err)
	}
	set, _ = history.ReadSet(key)
	if set.Has(5, 5) || !set.Has(6, 5) {
		t.Errorf("after unread of volume 5's: %+v", set)
	}
	// marking read leaves a read volume as is, adds the other
	if n, err := history.MarkRead([]Read{{Provider: "p", MangaID: "m", Volume: 6, Chapter: 5}, {Provider: "p", MangaID: "m", Volume: 5, Chapter: 5}}, time.Unix(40, 0)); err != nil || n != 1 {
		t.Fatalf("mark read: %d %v", n, err)
	}
}
