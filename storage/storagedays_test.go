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
	for _, d := range []StorageDay{{Day: "2026-12-12", Library: 1}, {Day: "2026-12-13", Library: 2}, {Day: "2026-12-13", Library: 3}} {
		if err := days.Record(d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := days.Since("2026-12-13")
	if err != nil || len(got) != 1 || got[0].Library != 2 {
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
	stats, err := library.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Mangas != 2 || stats.Chapters != 2 || stats.Files != 2 || stats.Bytes != 30 || stats.NoMetadata != 1 || stats.Unapproved[72] != 1 {
		t.Errorf("stats: %+v", stats)
	}

	if _, _, err := data.WAL(); err != nil {
		t.Errorf("wal: %v", err)
	}
}
