package core

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// History is the read history of the ctx's user (HistoryUser); clearing it is a Change
// (HistoryClearReq).
type History interface {
	// List is the read chapters (of the provider, or its manga), last read first.
	List(ctx context.Context, provider, mangaID string) ([]storage.Read, error)
	// Mark marks a manga's chapters read or unread.
	Mark(ctx context.Context, req MarkReadReq) (MarkedRead, error)
	// ReadSet is the chapters of the manga read: a library manga's, or a
	// provider's manga's (its library manga's when the library has it, Env.Resolve).
	ReadSet(ctx context.Context, key storage.TrackKey) (storage.ReadSet, error)
}

// MarkReadReq marks chapters of a manga read without opening them (a chapter read already
// is left as is) or unread (their reads are forgotten), in the ctx's user's history.
type MarkReadReq struct {
	// LibraryManga is a library manga, its chapters its downloads, and with Provider and
	// MangaID (one of its sources) the ones that source lists and it lacks; else Provider
	// and MangaID alone, the provider's chapters.
	LibraryManga int64  `json:"library_manga,omitempty"`
	Provider     string `json:"provider,omitempty"`
	MangaID      string `json:"manga_id,omitempty"`
	// Chapters is the chapter selector (mangal inline's -c: numbers, v<volume>:<number>,
	// ranges, @substr@, lists, new, unread): "-N" is every chapter up to N (-v<volume>:<N>:
	// up to that volume's).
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
	// Synced are the trackers the read was sent to, Error why sending failed.
	Synced []string `json:"synced,omitempty"`
	Error  string   `json:"error,omitempty"`
}

// NextChapter is the index of the chapter to continue reading with: the first one after
// the last read (selector.Position order; the first when none is read), -1 when there's
// none. A NaN number (an unavailable chapter) is skipped.
func NextChapter(chapters []selector.Position, read storage.ReadSet) int {
	top := selector.Position{Number: float32(math.Inf(-1))}
	for _, reads := range read {
		for _, r := range reads {
			p := selector.Position{Number: r.Chapter}
			if !r.AnyVolume {
				p.Volume = r.Volume
			}
			if top.Before(p) {
				top = p
			}
		}
	}
	next := -1
	for i, p := range chapters {
		if top.Before(p) && (next < 0 || p.Before(chapters[next])) {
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

func (h *localHistory) ReadSet(ctx context.Context, key storage.TrackKey) (storage.ReadSet, error) {
	return h.core.env.ReadSet(HistoryUser(ctx), key)
}

func (h *localHistory) Mark(ctx context.Context, req MarkReadReq) (MarkedRead, error) {
	st := h.core.env.Storage
	history := st.History().Of(HistoryUser(ctx))
	var chapters []mangadata.Chapter
	var reads []storage.Read
	var known selector.Known
	key, err := h.core.env.Resolve(storage.TrackKey{Manga: req.LibraryManga, Provider: req.Provider, MangaID: req.MangaID})
	if err != nil {
		return MarkedRead{}, err
	}
	if req.LibraryManga != 0 {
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
		for _, d := range downloads {
			chapters = append(chapters, &downloadChapter{d})
			reads = append(reads, storage.Read{Provider: d.Provider, MangaID: d.MangaID, MangaTitle: cmp.Or(d.MangaTitle, m.Title), Volume: d.Volume,
				Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, ChapterURL: d.ChapterURL, LibraryManga: m.ID})
			known.Downloaded = append(known.Downloaded, d.Chapter)
		}
		if req.Provider != "" {
			owner, err := h.core.env.Resolve(storage.TrackKey{Provider: req.Provider, MangaID: req.MangaID})
			if err != nil {
				return MarkedRead{}, err
			}
			if owner.Manga != m.ID {
				return MarkedRead{}, invalid("%s %q isn't a source of library manga %d", req.Provider, req.MangaID, m.ID)
			}
			cl, manga, list, release, err := h.core.env.ProviderChapters(ctx, req.Provider, req.MangaID, "", "")
			if err != nil {
				return MarkedRead{}, err
			}
			defer release()
			for _, ch := range list {
				r := listedRead(cl, manga, ch, m.ID)
				if slices.ContainsFunc(downloads, func(d storage.Download) bool {
					return d.Chapter == r.Chapter && (d.Volume == r.Volume || d.Volume == 0 || r.Volume == 0)
				}) {
					continue
				}
				// in its place among the downloads
				i := slices.IndexFunc(reads, func(o storage.Read) bool {
					return cmp.Or(cmp.Compare(o.Volume, r.Volume), cmp.Compare(o.Chapter, r.Chapter)) > 0
				})
				if i < 0 {
					i = len(reads)
				}
				chapters, reads = slices.Insert(chapters, i, ch), slices.Insert(reads, i, r)
			}
		}
	} else {
		cl, manga, list, release, err := h.core.env.ProviderChapters(ctx, req.Provider, req.MangaID, "", "")
		if err != nil {
			return MarkedRead{}, err
		}
		defer release()
		info := manga.Info()
		for _, ch := range list {
			reads = append(reads, listedRead(cl, manga, ch, key.Manga))
		}
		chapters = list
		files, err := h.core.Library.ChapterFiles(ctx, ChapterFilesReq{Provider: cl.Info(), MangaID: info.ID, MetadataIDs: storage.MangaMetadataIDs(manga)})
		if err != nil {
			return MarkedRead{}, err
		}
		for _, d := range files.Downloads {
			known.Downloaded = append(known.Downloaded, d.Chapter)
		}
	}
	lookup := func() (selector.Known, error) {
		read, err := history.ReadSet(key)
		known.Read = read.Has
		return known, err
	}
	picked, err := pickChapters(req.Chapters, chapters, lookup)
	if err != nil {
		return MarkedRead{}, err
	}
	var selected []storage.Read
	var numbers []float32
	for i, ch := range chapters {
		if slices.Contains(picked, ch) {
			selected = append(selected, reads[i])
			numbers = append(numbers, reads[i].Chapter)
		}
	}
	out := MarkedRead{Chapters: len(picked)}
	if req.Unread {
		out.Changed, err = history.MarkUnread(key, selected)
		return out, err
	}
	if out.Changed, err = history.MarkRead(selected, h.core.env.Now()); err != nil {
		return out, err
	}
	if len(selected) > 0 && !req.NoSync {
		synced, err := trackRead(ctx, h.core.env.Storage, HistoryUser(ctx), key, slices.Max(numbers), h.core.env.Now())
		out.Synced = synced
		if err != nil {
			out.Error = fmt.Sprintf("sync: %s", err)
		}
	}
	return out, nil
}

// listedRead is the read of a chapter the provider lists, the library manga's (0: none).
func listedRead(cl *libmangal.Client, manga mangadata.Manga, ch mangadata.Chapter, libraryManga int64) storage.Read {
	info, ci := manga.Info(), ch.Info()
	return storage.Read{Provider: cl.Info().ID, MangaID: info.ID, MangaTitle: info.Title, Volume: ch.Volume().Info().Number,
		Chapter: ci.Number, ChapterTitle: ci.Title, ChapterURL: ci.URL, LibraryManga: libraryManga}
}

// pickChapters are the chapters the selector picks. "-N" (or -v<volume>:<N>) is every one
// up to it without the selector's range checks: a tracker's count is often past the last
// chapter listed.
func pickChapters(sel string, chapters []mangadata.Chapter, lookup selector.Lookup) ([]mangadata.Chapter, error) {
	to, _, err := selector.ParsePosition(strings.TrimPrefix(strings.TrimSpace(sel), "-"))
	if !strings.HasPrefix(strings.TrimSpace(sel), "-") || err != nil {
		picked, err := selector.ChaptersWith(sel, chapters, lookup)
		if err != nil {
			return nil, invalid("%s", err)
		}
		return picked, nil
	}
	var picked []mangadata.Chapter
	for _, ch := range chapters {
		if !to.Before(selector.PositionOf(ch)) {
			picked = append(picked, ch)
		}
	}
	if len(picked) == 0 {
		return nil, invalid("no chapter up to %s", to)
	}
	return picked, nil
}

// downloadChapter is a library manga's chapter, for the selectors.
type downloadChapter struct{ d storage.Download }

func (c *downloadChapter) String() string { return c.d.ChapterTitle }
func (c *downloadChapter) Info() mangadata.ChapterInfo {
	return mangadata.ChapterInfo{Title: c.d.ChapterTitle, URL: c.d.ChapterURL, Number: c.d.Chapter}
}

func (c *downloadChapter) Volume() mangadata.Volume { return downloadVolume(c.d.Volume) }

// downloadVolume is a library chapter's volume, for the selectors.
type downloadVolume float32

func (v downloadVolume) String() string { return stringutil.FormatFloat32(float32(v)) }
func (v downloadVolume) Info() mangadata.VolumeInfo {
	return mangadata.VolumeInfo{Number: float32(v)}
}
func (v downloadVolume) Manga() mangadata.Manga { return nil }

// PickDownloads are the library manga's downloads the chapter selector picks (as
// MarkReadReq's Chapters), in order; read is the manga's reads (the unread selector's).
func PickDownloads(sel string, downloads []storage.Download, read storage.ReadSet) ([]storage.Download, error) {
	sorted := slices.Clone(downloads)
	slices.SortStableFunc(sorted, func(a, b storage.Download) int {
		return cmp.Or(cmp.Compare(a.Volume, b.Volume), cmp.Compare(a.Chapter, b.Chapter))
	})
	known := selector.Known{Read: read.Has}
	chapters := make([]mangadata.Chapter, len(sorted))
	for i, d := range sorted {
		chapters[i] = &downloadChapter{d}
		known.Downloaded = append(known.Downloaded, d.Chapter)
	}
	picked, err := pickChapters(sel, chapters, func() (selector.Known, error) { return known, nil })
	if err != nil {
		return nil, err
	}
	var out []storage.Download
	for i, ch := range chapters {
		if slices.Contains(picked, ch) {
			out = append(out, sorted[i])
		}
	}
	return out, nil
}
