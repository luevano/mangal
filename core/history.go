package core

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

// History is the read history of the ctx's user (HistoryUser); clearing it is a Change
// (HistoryClearReq).
type History interface {
	// List is the read chapters (of the provider, or its manga), last read first.
	List(ctx context.Context, provider, mangaID string) ([]storage.Read, error)
	// Mark marks a manga's chapters read or unread.
	Mark(ctx context.Context, req MarkReadReq) (MarkedRead, error)
}

// MarkReadReq marks chapters of a manga read without opening them (a chapter read already
// is left as is) or unread (their reads are forgotten), in the ctx's user's history.
type MarkReadReq struct {
	// LibraryManga is a library manga, its chapters its downloads; else Provider and
	// MangaID, the provider's chapters.
	LibraryManga int64  `json:"library_manga,omitempty"`
	Provider     string `json:"provider,omitempty"`
	MangaID      string `json:"manga_id,omitempty"`
	// Chapters is the chapter selector (mangal inline's -c: numbers, ranges, @substr@,
	// lists, new, unread): "-N" is every chapter up to N.
	Chapters string `json:"chapters"`
	Unread   bool   `json:"unread,omitempty"`
	// NoSync doesn't count the reads on the trackers. Marking read counts as reading the
	// highest chapter marked; marking unread never lowers anything.
	NoSync bool `json:"no_sync,omitempty"`
}

// MarkedRead is what a mark did.
type MarkedRead struct {
	// Chapters is how many chapters were selected, Changed how many reads were added (or
	// forgotten).
	Chapters int `json:"chapters"`
	Changed  int `json:"changed"`
	// Skipped are the chapters without a provider's manga (a scanned folder's): the
	// history is by provider and manga.
	Skipped int `json:"skipped,omitempty"`
	// Synced are the trackers the read was sent to, Error why sending failed.
	Synced []string `json:"synced,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// NextChapter is the index of the chapter to continue reading with: the first one
// numbered above the highest read (the lowest numbered when none is read), -1 when there's
// none. A NaN number (an unavailable chapter) is skipped.
func NextChapter(numbers, read []float32) int {
	top := float32(math.Inf(-1))
	for _, n := range read {
		top = max(top, n)
	}
	next := -1
	for i, n := range numbers {
		if n > top && (next < 0 || n < numbers[next]) {
			next = i
		}
	}
	return next
}

type localHistory struct {
	core *Core
}

func (h *localHistory) List(ctx context.Context, provider, mangaID string) ([]storage.Read, error) {
	return h.core.env.Storage.History().Of(HistoryUser(ctx)).List(provider, mangaID)
}

// trackRead is client.TrackRead, swapped in tests.
var trackRead, defaultTrackRead = client.TrackRead, client.TrackRead

func (h *localHistory) Mark(ctx context.Context, req MarkReadReq) (MarkedRead, error) {
	st := h.core.env.Storage
	history := st.History().Of(HistoryUser(ctx))
	var chapters []mangadata.Chapter
	var reads []storage.Read
	var lookup selector.Lookup
	var key storage.TrackKey
	switch {
	case req.LibraryManga != 0:
		m, err := h.core.manga(req.LibraryManga)
		if err != nil {
			return MarkedRead{}, err
		}
		downloads, err := st.Library().Downloads(m.ID)
		if err != nil {
			return MarkedRead{}, err
		}
		// in order, for the first and last selectors
		slices.SortStableFunc(downloads, func(a, b storage.Download) int {
			return cmp.Or(cmp.Compare(a.Volume, b.Volume), cmp.Compare(a.Chapter, b.Chapter))
		})
		var known selector.Known
		// a download recorded without its provider (an adopted folder's) reads as the manga's
		// current source's chapter; only a manga without a source skips it
		var current storage.Source
		if len(m.Sources) != 0 {
			current = m.Sources[0]
		}
		for _, d := range downloads {
			chapters = append(chapters, &downloadChapter{d})
			r := storage.Read{Provider: d.Provider, MangaID: d.MangaID, MangaTitle: d.MangaTitle, Volume: d.Volume,
				Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, ChapterURL: d.ChapterURL, LibraryManga: m.ID}
			if r.Provider == "" || r.MangaID == "" {
				r.Provider, r.MangaID = current.Provider, current.MangaID
				r.MangaTitle = cmp.Or(r.MangaTitle, current.Title, m.Title)
			}
			reads = append(reads, r)
			known.Downloaded = append(known.Downloaded, d.Chapter)
		}
		lookup = func() (selector.Known, error) {
			read, err := history.ReadChapters(nil, "", m.ID)
			if err != nil {
				return known, err
			}
			for _, s := range m.Sources {
				more, err := history.ReadChapters([]string{s.Provider}, s.MangaID, 0)
				if err != nil {
					return known, err
				}
				for n := range more {
					read[n] = true
				}
			}
			for n := range read {
				known.Read = append(known.Read, n)
			}
			return known, nil
		}
		key = storage.TrackKey{Manga: m.ID}
	case req.Provider != "" && req.MangaID != "":
		cl, manga, list, release, err := h.core.env.ProviderChapters(ctx, req.Provider, req.MangaID, "", "")
		if err != nil {
			return MarkedRead{}, err
		}
		defer release()
		info := manga.Info()
		if key, err = client.TrackKeyOf(st.Library(), cl.Info().ID, info.ID); err != nil {
			return MarkedRead{}, err
		}
		for _, ch := range list {
			ci := ch.Info()
			reads = append(reads, storage.Read{Provider: cl.Info().ID, MangaID: info.ID, MangaTitle: info.Title, Volume: ch.Volume().Info().Number,
				Chapter: ci.Number, ChapterTitle: ci.Title, ChapterURL: ci.URL, LibraryManga: key.Manga})
		}
		chapters, lookup = list, KnownChapters(ctx, h.core.Library, cl.Info(), manga)
		if key.Manga == 0 {
			key = storage.TrackKey{Provider: cl.Info().ID, MangaID: info.ID}
		}
	default:
		return MarkedRead{}, invalid("a library manga, or a provider and manga id, is needed")
	}
	picked, err := pickChapters(req.Chapters, chapters, lookup)
	if err != nil {
		return MarkedRead{}, err
	}
	var selected []storage.Read
	out := MarkedRead{Chapters: len(picked)}
	for i, ch := range chapters {
		switch {
		case !slices.Contains(picked, ch):
		case reads[i].Provider == "" || reads[i].MangaID == "":
			out.Skipped++
		default:
			selected = append(selected, reads[i])
		}
	}
	if req.Unread {
		out.Changed, err = history.MarkUnread(selected)
		return out, err
	}
	if out.Changed, err = history.MarkRead(selected, h.core.env.Now()); err != nil {
		return out, err
	}
	if len(selected) > 0 && !req.NoSync {
		top := slices.MaxFunc(selected, func(a, b storage.Read) int { return cmp.Compare(a.Chapter, b.Chapter) }).Chapter
		synced, err := trackRead(ctx, HistoryUser(ctx), key, top)
		out.Synced = synced
		if err != nil {
			out.Error = fmt.Sprintf("sync: %s", err)
		}
	}
	return out, nil
}

// pickChapters are the chapters the selector picks. "-N" is every one up to N without the
// selector's range checks: a tracker's count is often past the last chapter listed.
func pickChapters(sel string, chapters []mangadata.Chapter, lookup selector.Lookup) ([]mangadata.Chapter, error) {
	n, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(sel), "-"), 32)
	if !strings.HasPrefix(strings.TrimSpace(sel), "-") || err != nil {
		picked, err := selector.ChaptersWith(sel, chapters, lookup)
		if err != nil {
			return nil, invalid("%s", err)
		}
		return picked, nil
	}
	var picked []mangadata.Chapter
	for _, ch := range chapters {
		if ch.Info().Number <= float32(n) {
			picked = append(picked, ch)
		}
	}
	if len(picked) == 0 {
		return nil, invalid("no chapter up to %g", n)
	}
	return picked, nil
}

// downloadChapter is a library manga's chapter, for the selectors.
type downloadChapter struct{ d storage.Download }

func (c *downloadChapter) String() string { return c.d.ChapterTitle }
func (c *downloadChapter) Info() mangadata.ChapterInfo {
	return mangadata.ChapterInfo{Title: c.d.ChapterTitle, URL: c.d.ChapterURL, Number: c.d.Chapter}
}

// Volume isn't needed by the selectors.
func (c *downloadChapter) Volume() mangadata.Volume { return nil }
