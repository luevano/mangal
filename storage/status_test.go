package storage

import (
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
	if err := library.SetStatuses(map[int64]string{m.ID: string(metadata.StatusFinished)}, time.Unix(100, 0)); err != nil {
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
	for want, spellings := range map[string][]string{
		PublicationReleasing:      {"RELEASING", "releasing", "Ongoing", "publishing", "currently_publishing", "current"},
		PublicationFinished:       {"FINISHED", "Finished", "completed", "complete"},
		PublicationHiatus:         {"HIATUS", "on hiatus", "On-Hiatus"},
		PublicationCancelled:      {"CANCELLED", "canceled", "discontinued"},
		PublicationNotYetReleased: {"NOT_YET_RELEASED", "not yet released", "not_yet_published", "upcoming", "unreleased"},
		PublicationUnknown:        {"", "UNKNOWN", "unknown", "dropped"},
	} {
		for _, s := range spellings {
			if got := PublicationStatus(s); got != want {
				t.Errorf("%q: %q, want %q", s, got, want)
			}
		}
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
