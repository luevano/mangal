package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStorageDays(t *testing.T) {
	cache, data := openBoth(t)
	st := Storage{Cache: cache, Data: data}
	days := st.StorageDays()
	for _, d := range []StorageDay{{Day: "2026-12-12", Library: 1}, {Day: "2026-12-13", Library: 2, Covers: 5, Versions: 9}, {Day: "2026-12-13", Library: 3}} {
		if err := days.Record(d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := days.Since("2026-12-13")
	if err != nil || len(got) != 1 || got[0].Library != 2 || got[0].Covers != 5 || got[0].Versions != 9 {
		t.Fatalf("since: %+v, %v (the first numbers of a day stay)", got, err)
	}
	if ok, err := days.Has(DayOf(time.Date(2026, 12, 12, 23, 0, 0, 0, time.UTC))); err != nil || !ok {
		t.Fatalf("has: %v, %v", ok, err)
	}

	library := st.Library()
	for i, dir := range []string{"A", "B"} {
		dl := Download{Path: filepath.Join("/lib", dir, "1.cbz"), Provider: "p", MangaID: dir, MangaTitle: dir, Chapter: 1, Format: "CBZ", Size: int64(10 * (i + 1))}
		if err := library.RecordDownload("/lib", dir, dl); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Bindings().Set(Binding{Provider: "p", MangaID: "A", Source: "al", ID: "1", Origin: OriginAutomatic, Score: 0.724}); err != nil {
		t.Fatal(err)
	}
	// an added manga with its bindings has metadata; its cover counts
	if err := st.Bindings().Set(Binding{Provider: "p", MangaID: "C", Source: "al", ID: "3"}); err != nil {
		t.Fatal(err)
	}
	added, err := library.AddPlanned("/lib", "C", Source{Provider: "p", MangaID: "C", Title: "C"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddCover(Cover{Manga: added, Source: "p", File: "p.jpg", Hash: "h", Size: 7, Added: time.Unix(100, 0)}); err != nil {
		t.Fatal(err)
	}
	stats, err := library.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Added != 1 || stats.Covers != 1 || stats.CoverBytes != 7 || !stats.CoversOldest.Equal(time.Unix(100, 0)) {
		t.Errorf("added and covers: %+v", stats)
	}
	if stats.Mangas != 3 || stats.Chapters != 2 || stats.Files != 2 || stats.Bytes != 30 || stats.NoMetadata != 1 || stats.Unapproved[72] != 1 {
		t.Errorf("stats: %+v", stats)
	}

	if _, _, err := data.WAL(); err != nil {
		t.Errorf("wal: %v", err)
	}
}
