package storage

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/luevano/libmangal/metadata"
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

// PublicationStatus is the publication status (PublicationReleasing, ...) of a libmangal
// status: its constant lowercase, PublicationUnknown for anything else.
func PublicationStatus(status metadata.Status) string {
	if !status.Valid() {
		return PublicationUnknown
	}
	return strings.ToLower(string(status))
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

// statusNormalize: every stored status one of the Publication constants, the
// spellings read used to translate (AniList's enums, the sites' words) included; the
// stored values are read as they are since. A new manga's status (the column's default
// '') is unknown: the trigger, as older migrations insert mangas before the column exists.
const statusNormalize = `CREATE TRIGGER library_mangas_status AFTER INSERT ON library_mangas WHEN NEW.status = ''
BEGIN UPDATE library_mangas SET status = 'unknown' WHERE id = NEW.id; END;
UPDATE library_mangas SET status = CASE replace(replace(lower(trim(status)), ' ', '_'), '-', '_')
	WHEN 'releasing' THEN 'releasing' WHEN 'ongoing' THEN 'releasing' WHEN 'publishing' THEN 'releasing'
	WHEN 'currently_publishing' THEN 'releasing' WHEN 'current' THEN 'releasing'
	WHEN 'finished' THEN 'finished' WHEN 'completed' THEN 'finished' WHEN 'complete' THEN 'finished'
	WHEN 'hiatus' THEN 'hiatus' WHEN 'on_hiatus' THEN 'hiatus'
	WHEN 'cancelled' THEN 'cancelled' WHEN 'canceled' THEN 'cancelled' WHEN 'discontinued' THEN 'cancelled'
	WHEN 'not_yet_released' THEN 'not_yet_released' WHEN 'not_yet_published' THEN 'not_yet_released'
	WHEN 'upcoming' THEN 'not_yet_released' WHEN 'unreleased' THEN 'not_yet_released'
	ELSE 'unknown' END
WHERE status NOT IN ('unknown', 'releasing', 'finished', 'hiatus', 'cancelled', 'not_yet_released')`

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

// SetStatuses sets the publication status of library mangas (by id, one of the
// Publication constants).
func (l Library) SetStatuses(statuses map[int64]string, at time.Time) error {
	if len(statuses) == 0 {
		return nil
	}
	err := l.DB.InTx(func(tx *sql.Tx) error {
		for id, status := range statuses {
			if _, err := tx.Exec(`UPDATE library_mangas SET status = ?, status_updated = ? WHERE id = ?`, status, unix(at), id); err != nil {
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
