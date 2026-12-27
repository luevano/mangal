package core

import (
	"context"
	"slices"
	"time"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
)

// Ahead is how many of a library manga's next chapters are downloaded while someone reads it.
type Ahead struct {
	// Own is the manga's own number (0: none), nil when it follows Default (download.ahead).
	Own     *int `json:"own,omitempty"`
	Default int  `json:"default"`
}

// Chapters is the number that applies.
func (a Ahead) Chapters() int {
	if a.Own != nil {
		return *a.Own
	}
	return a.Default
}

func (l *localLibrary) Ahead(_ context.Context, manga int64) (Ahead, error) {
	if _, err := l.core.manga(manga); err != nil {
		return Ahead{}, err
	}
	own, err := l.lib().Ahead(manga)
	return Ahead{Own: own, Default: config.Download.Ahead.Current()}, err
}

func (l *localLibrary) SetAhead(ctx context.Context, manga int64, own *int) (Ahead, error) {
	if own != nil && (*own < 0 || *own > config.MaxAhead) {
		return Ahead{}, invalid("%d chapters ahead: 0 (none) to %d", *own, config.MaxAhead)
	}
	if _, err := l.core.manga(manga); err != nil {
		return Ahead{}, err
	}
	if err := l.lib().SetAhead(manga, own); err != nil {
		return Ahead{}, err
	}
	return l.Ahead(ctx, manga)
}

// DownloadAhead queues in jobs the library manga's next chapters (Ahead) after the one being read, the
// ones neither downloaded nor queued, from its current provider: a normal download, processed
// and put in volumes like any other. It's false when there's nothing to queue. The provider
// is asked for its chapters only when the kept list is short of them and not recent.
func (c *Core) DownloadAhead(ctx context.Context, jobs Jobs, manga int64, reading selector.Position, origin string) (Job, bool, error) {
	ahead, err := c.Library.Ahead(ctx, manga)
	if err != nil || ahead.Chapters() == 0 {
		return Job{}, false, err
	}
	m, err := c.manga(manga)
	if err != nil {
		return Job{}, false, err
	}
	src, ok := currentSource(m)
	if !ok || m.NewProvider != "" || config.ProviderDisabled(src.Provider) {
		return Job{}, false, nil
	}
	downloads, err := c.env.Storage.Library().Downloads(manga)
	if err != nil {
		return Job{}, false, err
	}
	var skip []float32
	watches, err := c.env.Storage.Watches().List()
	if err != nil {
		return Job{}, false, err
	}
	for _, w := range watches {
		if w.LibraryManga == manga {
			skip = append(skip, w.Skip...)
		}
	}

	listed, lists := withLists(ctx, true, nil)
	next, err := c.nextChapters(listed, src, reading, skip, ahead.Chapters())
	if err != nil {
		return Job{}, false, err
	}
	if len(next) < ahead.Chapters() && len(lists.got) != 0 && time.Since(lists.got[0].At) > client.ChapterListFresh {
		listed, _ = withLists(ctx, false, nil)
		if next, err = c.nextChapters(listed, src, reading, skip, ahead.Chapters()); err != nil {
			return Job{}, false, err
		}
		// the job goes by the list just got
		listed, _ = withLists(ctx, true, nil)
	}
	var refs []ChapterRef
	for _, n := range next {
		if n.has(downloads) {
			continue
		}
		ref := ChapterRefOf(n.chapter)
		if _, queued := jobs.ChapterStatus(src.Provider, src.MangaID, ref); !queued {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return Job{}, false, nil
	}
	job, err := jobs.Download(listed, DownloadReq{Provider: src.Provider, MangaID: src.MangaID, ChapterRefs: refs, Origin: origin})
	return job, err == nil, err
}

type nextChapter struct {
	chapter mangadata.Chapter
	at      selector.Position
	// restart: the manga's numbers restart each volume, a file of another volume isn't its own
	restart bool
}

func (n nextChapter) has(downloads []storage.Download) bool {
	return slices.ContainsFunc(downloads, func(d storage.Download) bool {
		return d.Chapter == n.at.Number && (!n.restart || d.Volume == 0 || d.Volume == n.at.Volume)
	})
}

// nextChapters are the source's n chapters after the one being read that can be downloaded,
// in reading order, one per number.
func (c *Core) nextChapters(ctx context.Context, src storage.Source, reading selector.Position, skip []float32, n int) ([]nextChapter, error) {
	_, _, chapters, release, err := c.env.ProviderChapters(ctx, src.Provider, src.MangaID, "", "")
	if err != nil {
		return nil, err
	}
	defer release()
	restart := volumes.Restart(chapters)
	// the library's volumes may not be the provider's: they only order numbers that restart
	if !restart {
		reading.Volume = 0
	}
	var next []nextChapter
	for _, ch := range chapters {
		at := selector.PositionOf(ch)
		if !restart {
			at.Volume = 0
		}
		if ch.Info().Unavailable != "" || !reading.Before(at) || slices.Contains(skip, at.Number) ||
			slices.ContainsFunc(next, func(o nextChapter) bool { return o.at == at }) {
			continue
		}
		next = append(next, nextChapter{chapter: ch, at: at, restart: restart})
	}
	slices.SortStableFunc(next, func(a, b nextChapter) int {
		switch {
		case a.at.Before(b.at):
			return -1
		case b.at.Before(a.at):
			return 1
		}
		return 0
	})
	return next[:min(n, len(next))], nil
}
