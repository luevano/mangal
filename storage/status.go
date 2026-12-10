package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// The publication statuses of library mangas (Manga.Status).
const (
	PublicationUnknown        = "unknown"
	PublicationReleasing      = "releasing"
	PublicationFinished       = "finished"
	PublicationHiatus         = "hiatus"
	PublicationCancelled      = "cancelled"
	PublicationNotYetReleased = "not_yet_released"
)

// publicationStatuses maps every spelling that can come in (libmangal's AniList enum
// in any case, the sites' own words) to one publication status.
var publicationStatuses = map[string]string{
	"releasing": PublicationReleasing, "ongoing": PublicationReleasing, "publishing": PublicationReleasing,
	"currently_publishing": PublicationReleasing, "current": PublicationReleasing,
	"finished": PublicationFinished, "completed": PublicationFinished, "complete": PublicationFinished,
	"hiatus": PublicationHiatus, "on_hiatus": PublicationHiatus,
	"cancelled": PublicationCancelled, "canceled": PublicationCancelled, "discontinued": PublicationCancelled,
	"not_yet_released": PublicationNotYetReleased, "not_yet_published": PublicationNotYetReleased,
	"upcoming": PublicationNotYetReleased, "unreleased": PublicationNotYetReleased,
}

// PublicationStatus is the publication status (PublicationReleasing, ...) a status
// spelled any way stands for, PublicationUnknown when it's none of them (or empty).
func PublicationStatus(status string) string {
	key := strings.NewReplacer(" ", "_", "-", "_").Replace(strings.ToLower(strings.TrimSpace(status)))
	if s, ok := publicationStatuses[key]; ok {
		return s
	}
	return PublicationUnknown
}

// libraryStatus: the publication status of each library manga (AniList's: FINISHED,
// RELEASING, HIATUS, ...; lowercase since statusLowercase), from its metadata, kept past
// the metadata cache.
const libraryStatus = `ALTER TABLE library_mangas ADD COLUMN status TEXT NOT NULL DEFAULT '';
ALTER TABLE library_mangas ADD COLUMN status_updated INTEGER NOT NULL DEFAULT 0`

// statusLowercase: the stored statuses as PublicationStatus spells them.
const statusLowercase = `UPDATE library_mangas SET status = lower(status);
UPDATE library_mangas SET status = '' WHERE status NOT IN ('releasing', 'finished', 'hiatus', 'cancelled', 'not_yet_released')`

// statusUnknown (5.30.0): an unknown status is stored as such, not empty.
const statusUnknown = `UPDATE library_mangas SET status = 'unknown' WHERE status = ''`

// libraryDates: when each library manga started and ended publishing, see Manga.StartDate.
const libraryDates = `ALTER TABLE library_mangas ADD COLUMN start_date TEXT NOT NULL DEFAULT '';
ALTER TABLE library_mangas ADD COLUMN end_date TEXT NOT NULL DEFAULT ''`

// SetDates sets when library mangas (by id) started and ended publishing.
func (l Library) SetDates(dates map[int64][2]string) error {
	if len(dates) == 0 {
		return nil
	}
	err := l.DB.InTx(func(tx *sql.Tx) error {
		for id, d := range dates {
			if _, err := tx.Exec(`UPDATE library_mangas SET start_date = ?, end_date = ? WHERE id = ?`, d[0], d[1], id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set the dates of %d library mangas: %w", len(dates), err)
	}
	return nil
}

// SetStatuses sets the publication status of library mangas (by id, spelled any way
// PublicationStatus knows).
func (l Library) SetStatuses(statuses map[int64]string, at time.Time) error {
	if len(statuses) == 0 {
		return nil
	}
	err := l.DB.InTx(func(tx *sql.Tx) error {
		for id, status := range statuses {
			if _, err := tx.Exec(`UPDATE library_mangas SET status = ?, status_updated = ? WHERE id = ?`, PublicationStatus(status), unix(at), id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set the status of %d library mangas: %w", len(statuses), err)
	}
	return nil
}
