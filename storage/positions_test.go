package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestReaderPositions(t *testing.T) {
	data, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	lib := Library{DB: data}
	if err := lib.RecordDownload("/lib", "A", Download{Path: "/lib/A/1.cbz", Provider: "p", MangaID: "a", MangaTitle: "A", Chapter: 1, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	a, _, _ := lib.MangaByFolder("/lib", "A")
	key := TrackKey{Manga: a.ID}
	p := ReaderPositions{DB: data}
	if _, found, err := p.Get(key, 0, 1); found || err != nil {
		t.Fatalf("empty: %v, %v", found, err)
	}
	now := time.Now()
	if err := p.Set(ReaderPosition{Manga: key, Chapter: 1, Page: 4, Pages: 20, Updated: now}); err != nil {
		t.Fatal(err)
	}
	// an older position (a device that was offline) doesn't win
	if err := p.Set(ReaderPosition{Manga: key, Chapter: 1, Page: 1, Updated: now.Add(-time.Minute)}); err != nil {
		t.Fatal(err)
	}
	pos, found, err := p.Get(key, 0, 1)
	if !found || err != nil || pos.Page != 4 || pos.Updated.UnixMilli() != now.UnixMilli() {
		t.Fatalf("got %+v, %v, %v", pos, found, err)
	}
	if list, err := p.Of(key); err != nil || len(list) != 1 || list[0].Page != 4 || list[0].Pages != 20 {
		t.Fatalf("of %+v, %v", list, err)
	}
	// read online from its source: the same chapter
	if err := p.Set(ReaderPosition{Manga: TrackKey{Provider: "p", MangaID: "a"}, Chapter: 1, Page: 9}); err != nil {
		t.Fatal(err)
	}
	if pos, _, _ := p.Get(key, 0, 1); pos.Page != 9 {
		t.Errorf("newer position not saved: %+v", pos)
	}

	// outside the library until a download of it lands in a library manga
	b := TrackKey{Provider: "q", MangaID: "b"}
	if err := p.Set(ReaderPosition{Manga: b, Chapter: 2, Page: 3}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := p.Get(b, 0, 2); !found {
		t.Fatal("provider position not saved")
	}
	if err := lib.RecordDownload("/lib", "B", Download{Path: "/lib/B/2.cbz", Provider: "q", MangaID: "b", MangaTitle: "B", Chapter: 2, Format: "CBZ"}); err != nil {
		t.Fatal(err)
	}
	bm, _, _ := lib.MangaByFolder("/lib", "B")
	if pos, found, _ := p.Get(TrackKey{Manga: bm.ID}, 0, 2); !found || pos.Page != 3 {
		t.Errorf("joined: %+v, %v", pos, found)
	}
	// a merge keeps them, the later one wins
	if err := lib.Merge(a.ID, bm.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if pos, found, _ := p.Get(key, 0, 2); !found || pos.Page != 3 {
		t.Errorf("merged: %+v, %v", pos, found)
	}

	// a volume's position is its own; one saved without a volume counts for any
	if err := p.Set(ReaderPosition{Manga: key, Volume: 5, Chapter: 2, Page: 7}); err != nil {
		t.Fatal(err)
	}
	if pos, _, _ := p.Get(key, 5, 2); pos.Page != 7 {
		t.Errorf("volume 5: %+v", pos)
	}
	if pos, _, _ := p.Get(key, 6, 2); pos.Page != 3 {
		t.Errorf("volume 6 (the one without a volume): %+v", pos)
	}
}
