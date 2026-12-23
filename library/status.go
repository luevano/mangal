package library

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/philippgille/gokv"
)

// StatusLabel is a publication status (storage.Manga.Status) for people: releasing,
// finished, hiatus, cancelled or not yet released; "" when unknown.
func StatusLabel(status string) string {
	if status == storage.PublicationUnknown || status == "" {
		return ""
	}
	if code := StatusCode(status); code != "" {
		return i18n.T(code, nil)
	}
	return strings.ReplaceAll(status, "_", " ")
}

// StatusCode is StatusLabel's message id, "" when it has none.
func StatusCode(status string) string {
	if code := "library.status." + status; i18n.Has(code) {
		return code
	}
	return ""
}

// StatusArgs sets args' status to StatusLabel and status_code to its code (a nested
// message, i18n.Nested), so a text sent as a code renders the status from the dictionary.
func StatusArgs(args map[string]string, status string) map[string]string {
	args["status"] = StatusLabel(status)
	if code := StatusCode(status); code != "" && args["status"] != "" {
		args["status_code"] = code
	}
	return args
}

// StatusDone is true for a manga nothing new comes out of: finished or cancelled.
func StatusDone(status string) bool {
	return status == storage.PublicationFinished || status == storage.PublicationCancelled
}

// How long a looked up status is trusted before a fetch asks again: an ongoing one may
// end, an ended one rarely changes.
const (
	statusFresh     = 24 * time.Hour
	statusDoneFresh = 30 * 24 * time.Hour
	// cachedFresh: the metadata cache keeps entries this long, an older status is
	// refreshed from the cache when it has the manga
	cachedFresh = 48 * time.Hour
)

// StatusFinder fills in the publication status of library mangas (storage.Manga.Status)
// from their AniList metadata: the cached one, or fetched when asked.
type StatusFinder struct {
	Library storage.Library
	// Cached is the cached AniList metadata of the ids, without a request; nil skips it.
	Cached func(ids []int) (map[int]metadata.Metadata, error)
	// Fetch gets the AniList metadata of the ids (cache first, the rest batched).
	Fetch func(ctx context.Context, ids []int) (map[int]metadata.Metadata, error)
	// Totals keeps AniList's chapter counts (ChapterTotal), nil to keep none.
	Totals gokv.Store
	// Now is time.Now when nil.
	Now func() time.Time
}

// ChapterTotal is AniList's chapter count of the id as StatusFinder kept it, 0 when
// unknown.
func ChapterTotal(totals gokv.Store, anilistID int) int {
	var n int
	if found, err := totals.Get(strconv.Itoa(anilistID), &n); err != nil || !found {
		return 0
	}
	return n
}

// Update fills in the statuses of the mangas linked to AniList, in place, and saves
// those it found: from the cache the unknown ones and those looked up more than two
// days ago; with fetch, also from AniList the unknown ones and those looked up more than
// a day ago (a month for finished and cancelled ones). bindings are every metadata
// binding (their sources' links count).
func (f StatusFinder) Update(ctx context.Context, mangas []storage.Manga, bindings []storage.Binding, fetch bool) error {
	now := time.Now()
	if f.Now != nil {
		now = f.Now()
	}
	bySource := map[[2]string][]storage.Binding{}
	for _, b := range bindings {
		k := [2]string{b.Provider, b.MangaID}
		bySource[k] = append(bySource[k], b)
	}
	// a title the slugs lack is looked up too
	titled, err := storage.MetadataTitles(f.Library).Known(metadata.IDCodeAnilist)
	if err != nil {
		return fmt.Errorf("metadata titles: %w", err)
	}
	anilist := map[int][]int{} // AniList id -> indexes of mangas
	var cachedIDs, fetchIDs []int
	for i, m := range mangas {
		var own []storage.Binding
		for _, src := range m.Sources {
			own = append(own, bySource[[2]string{src.Provider, src.MangaID}]...)
		}
		id, err := strconv.Atoi(LinkInfoOf(m, own, nil).Source(metadata.IDCodeAnilist).Current())
		if err != nil || id <= 0 {
			continue
		}
		if _, seen := anilist[id]; !seen {
			age := now.Sub(m.StatusUpdated)
			// no dates yet (they came after the statuses): the cache may have them
			untitled := !titled[strconv.Itoa(id)]
			// an ended one whose chapter count isn't kept is looked up as an untitled one
			untitled = untitled || f.Totals != nil && StatusDone(m.Status) && ChapterTotal(f.Totals, id) == 0
			if m.Status == storage.PublicationUnknown || age > cachedFresh || m.StartDate == "" || untitled {
				cachedIDs = append(cachedIDs, id)
			}
			fresh := statusFresh
			if StatusDone(m.Status) {
				fresh = statusDoneFresh
			}
			if fetch && (m.Status == storage.PublicationUnknown || age > fresh || untitled) {
				fetchIDs = append(fetchIDs, id)
			}
		}
		anilist[id] = append(anilist[id], i)
	}
	found := map[int]metadata.Metadata{}
	if f.Cached != nil && len(cachedIDs) != 0 {
		cached, err := f.Cached(cachedIDs)
		if err != nil {
			return fmt.Errorf("cached AniList metadata: %w", err)
		}
		found = cached
	}
	if fetch && f.Fetch != nil {
		var missing []int
		for _, id := range fetchIDs {
			if _, ok := found[id]; !ok {
				missing = append(missing, id)
			}
		}
		if len(missing) != 0 {
			report(ctx, Progress{Message: fmt.Sprintf("looking up the status of %d mangas on AniList", len(missing))})
			fetched, err := f.Fetch(ctx, missing)
			if err != nil {
				return fmt.Errorf("AniList metadata: %w", err)
			}
			maps.Copy(found, fetched)
		}
	}
	statuses := map[int64]string{}
	dates := map[int64][2]string{}
	titles := storage.MetadataTitles(f.Library)
	for id, meta := range found {
		if meta == nil {
			continue
		}
		// the slugs' titles too (storage.Library.SlugOrigins)
		if err := titles.Set(metadata.IDCodeAnilist, strconv.Itoa(id), SlugTitle(meta)); err != nil {
			return err
		}
		if n := meta.Chapters(); f.Totals != nil && n > 0 {
			if err := f.Totals.Set(strconv.Itoa(id), n); err != nil {
				return err
			}
		}
		status := storage.PublicationStatus(meta.Status())
		start, end := meta.StartDate().String(), meta.EndDate().String()
		for _, i := range anilist[id] {
			mangas[i].Status, mangas[i].StatusUpdated = status, now
			mangas[i].StartDate, mangas[i].EndDate = start, end
			statuses[mangas[i].ID] = status
			dates[mangas[i].ID] = [2]string{start, end}
		}
	}
	if err := f.Library.SetDates(dates); err != nil {
		return err
	}
	return f.Library.SetStatuses(statuses, now)
}

// HoldLabel is a hold mark (storage.Manga.Hold) for people: "on hold: hiatus", "on hold:
// ended"; "" for none.
func HoldLabel(hold string) string {
	if hold == "" {
		return ""
	}
	if code := HoldCode(hold); code != "" {
		return i18n.T(code, nil)
	}
	return "on hold: " + hold
}

// HoldCode is HoldLabel's message id, "" when it has none.
func HoldCode(hold string) string {
	if code := "library.hold_label." + hold; hold != "" && i18n.Has(code) {
		return code
	}
	return ""
}
