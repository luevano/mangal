package client

import (
	"context"
	"fmt"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/provider/loader"
)

// NoChaptersReason is why a manga may list no chapters: the unavailable ones are hidden (all
// of a MangaDex manga's can be external, e.g. MangaPlus). Empty when they're shown.
func NoChaptersReason() string {
	if config.Providers.Filter.ShowUnavailableChapters.Get() {
		return ""
	}
	return fmt.Sprintf("the unavailable ones (external, 0 pages) are hidden (%s)", config.Providers.Filter.ShowUnavailableChapters.Key)
}

// MangaChapters are the chapters of every volume of the manga, in order. Under
// libmangal.Fresh the list is kept for ListedChapters; when the site was asked, ListedAt is
// now.
func MangaChapters(ctx context.Context, client *libmangal.Client, manga mangadata.Manga) ([]mangadata.Chapter, error) {
	ctx, requests := loader.CountRequests(ctx)
	volumes, err := client.MangaVolumesContext(ctx, manga)
	if err != nil {
		return nil, fmt.Errorf("get volumes of %q: %w", manga, err)
	}
	var chapters []mangadata.Chapter
	for i, volume := range volumes {
		if len(volumes) > 1 {
			progress.Report(ctx, progress.Status{Source: client.Info().ID, Message: fmt.Sprintf("chapters of %q: volume", manga), Done: i + 1, Total: len(volumes)})
		}
		c, err := client.VolumeChaptersContext(ctx, volume)
		if err != nil {
			return nil, fmt.Errorf("get chapters of %q: %w", volume, err)
		}
		chapters = append(chapters, c...)
	}
	if libmangal.IsFresh(ctx) {
		keepChapterList(client, manga, chapters)
	}
	if libmangal.IsFresh(ctx) || requests.Load() > 0 {
		keepListedAt(client, manga.Info().ID, time.Now())
	}
	return chapters, nil
}
