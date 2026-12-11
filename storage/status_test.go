package storage

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
)

func TestStatuses(t *testing.T) {
	library := Library{DB: openData(t)}
	if err := library.RememberMangaDir("/lib", "DN", libmangal.MangaDirInfo{Provider: "p", Manga: mangadata.MangaInfo{ID: "1", Title: "DN"}}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := library.MangaByFolder("/lib", "DN")
	if err := library.SetLinks(LinkChange{Manga: m.ID, Links: map[metadata.IDCode]string{metadata.IDCodeAnilist: "30021"}}); err != nil {
		t.Fatal(err)
	}
	if err := library.SetStatuses(map[int64]string{m.ID: PublicationFinished}, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	if m, _, _ = library.MangaByID(m.ID); m.Status != PublicationFinished || m.StatusUpdated.Unix() != 100 {
		t.Errorf("status %q %v", m.Status, m.StatusUpdated)
	}
	// the same AniList id keeps it, another one forgets it
	_ = library.SetLinks(LinkChange{Manga: m.ID, Links: map[metadata.IDCode]string{metadata.IDCodeAnilist: "30021", metadata.IDCodeKitsu: "1"}})
	if m, _, _ = library.MangaByID(m.ID); m.Status != PublicationFinished {
		t.Errorf("status %q after the same link", m.Status)
	}
	_ = library.SetLinks(LinkChange{Manga: m.ID, Links: map[metadata.IDCode]string{metadata.IDCodeAnilist: "1"}})
	if m, _, _ = library.MangaByID(m.ID); m.Status != PublicationUnknown || !m.StatusUpdated.IsZero() {
		t.Errorf("status %q after another link", m.Status)
	}
}

func TestPublicationStatus(t *testing.T) {
	for status, want := range map[metadata.Status]string{
		metadata.StatusReleasing: PublicationReleasing, metadata.StatusFinished: PublicationFinished,
		metadata.StatusHiatus: PublicationHiatus, metadata.StatusCancelled: PublicationCancelled,
		metadata.StatusNotYetReleased: PublicationNotYetReleased, metadata.StatusUnknown: PublicationUnknown,
		"": PublicationUnknown, "ongoing": PublicationUnknown,
	} {
		if got := PublicationStatus(status); got != want {
			t.Errorf("%q: %q, want %q", status, got, want)
		}
	}
}

// every spelling read used to translate is stored as its constant, once
func TestMigrateStatusNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:len(dataMigrations)-2])
	if err != nil {
		t.Fatal(err)
	}
	spellings := map[string]string{
		"FINISHED": "finished", "Ongoing": "releasing", "currently publishing": "releasing", "current": "releasing",
		"completed": "finished", "On-Hiatus": "hiatus", "canceled": "cancelled", "discontinued": "cancelled",
		"not yet published": "not_yet_released", "upcoming": "not_yet_released", "NOT_YET_RELEASED": "not_yet_released",
		"": "unknown", "UNKNOWN": "unknown", "dropped": "unknown", "hiatus": "hiatus", "unknown": "unknown",
	}
	var id int
	want := map[int]string{}
	for spelling, s := range spellings {
		id++
		if _, err := old.Exec(`INSERT INTO library_mangas (id, title, parent, dir, status, status_updated) VALUES (?, 'M', '/lib', ?, ?, 7)`,
			id, fmt.Sprint(id), spelling); err != nil {
			t.Fatal(err)
		}
		want[id] = s
	}
	old.Close()
	for range 2 { // the second open finds nothing to do
		data, err := OpenData(path)
		if err != nil {
			t.Fatal(err)
		}
		lib := Library{DB: data}
		for id, s := range want {
			m, _, err := lib.MangaByID(int64(id))
			if err != nil || m.Status != s || m.StatusUpdated.Unix() != 7 {
				t.Errorf("manga %d: %q %v (%v), want %q", id, m.Status, m.StatusUpdated, err, s)
			}
		}
		data.Close()
	}
}

// schema5293 is the data schema of mangal 5.29.3.
const schema5293 = 36

// the statuses stored before statusLowercase (AniList's) come out lowercase
func TestMigrateStatusLowercase(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	n := schema5293 - 1
	old, err := Open(path, dataMigrations[:n])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO library_mangas (id, title, parent, dir, status) VALUES
(1, 'A', '/lib', 'A', 'FINISHED'), (2, 'B', '/lib', 'B', 'NOT_YET_RELEASED'), (3, 'C', '/lib', 'C', 'UNKNOWN'), (4, 'D', '/lib', 'D', '')`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	data, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	rows, err := data.Query(`SELECT status FROM library_mangas ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		got = append(got, s)
	}
	if want := []string{"finished", "not_yet_released", "unknown", "unknown"}; !slices.Equal(got, want) {
		t.Errorf("statuses %q, want %q", got, want)
	}
}
