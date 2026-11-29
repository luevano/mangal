package client

import (
	"context"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// ReadChapter opens the chapter's file at path with the default app, counts the read on the
// trackers its manga is tracked on (TrackRead) and records it in the read history
// (read.history.local). Nothing is synced for an untracked manga.
// A chapter that opened is recorded even if the sync failed.
func ReadChapter(ctx context.Context, c *libmangal.Client, path string, chapter mangadata.Chapter) error {
	// libmangal's own sync (by title for the unbound) is off: TrackRead syncs what's tracked
	err := c.ReadChapterContext(ctx, path, chapter, libmangal.ReadOptions{})
	if err != nil {
		return err
	}
	user, err := cache.LocalUser()
	if err == nil {
		// a manga outside the library is tracked by its source
		key := storage.TrackKey{Provider: c.Info().ID, MangaID: chapter.Volume().Manga().Info().ID}
		if key.Manga, err = libraryMangaOf(c.Info(), chapter); err != nil {
			log.Error("%s", err)
		}
		if key.Manga != 0 {
			key.Provider, key.MangaID = "", ""
		}
		_, err = TrackRead(ctx, user, key, chapter.Info().Number)
	}
	if !config.Read.History.Local.Get() {
		return err
	}
	// the chapter was opened either way, a failed record is only logged
	if rerr := recordRead(c.Info(), chapter, config.Download.Provider.CreateDir.Get(), time.Now()); rerr != nil {
		log.Error("%s", rerr)
	}
	return err
}

// libraryMangaOf is the library manga the chapter's manga is downloaded into, 0 if none.
func libraryMangaOf(provider libmangal.ProviderInfo, chapter mangadata.Chapter) (int64, error) {
	lib, err := cache.Library()
	if err != nil {
		return 0, err
	}
	manga := chapter.Volume().Manga()
	m, ok, err := lib.MangaFor(provider, manga, config.Download.Provider.CreateDir.Get())
	if err != nil || !ok {
		return 0, err
	}
	return m.ID, nil
}

func loggedIn(ctx context.Context, ensure func(context.Context) error, provider func() (*metadata.ProviderWithCache, error)) bool {
	_ = ensure(ctx)
	p, err := provider()
	return err == nil && p.Authenticated()
}

func recordRead(provider libmangal.ProviderInfo, chapter mangadata.Chapter, providerDirs bool, at time.Time) error {
	lib, err := cache.Library()
	if err != nil {
		return err
	}
	history, err := cache.History()
	if err != nil {
		return err
	}
	return record(history, lib, provider, chapter, providerDirs, at)
}

func record(history storage.History, lib storage.Library, provider libmangal.ProviderInfo, chapter mangadata.Chapter, providerDirs bool, at time.Time) error {
	manga := chapter.Volume().Manga()
	r := storage.Read{
		Provider:     provider.ID,
		MangaID:      manga.Info().ID,
		MangaTitle:   manga.Info().Title,
		Volume:       chapter.Volume().Info().Number,
		Chapter:      chapter.Info().Number,
		ChapterTitle: chapter.Info().Title,
		ChapterURL:   chapter.Info().URL,
		Last:         at,
	}
	// not in the library is fine, the read is still recorded
	if m, ok, err := lib.MangaFor(provider, manga, providerDirs); err != nil {
		log.Error("library manga of %q: %s", manga, err)
	} else if ok {
		r.LibraryManga = m.ID
	}
	return history.Record(r)
}
