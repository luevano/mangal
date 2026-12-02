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
// (the local user's read.history.local). Nothing is synced for an untracked manga.
// A chapter that opened is recorded even if the sync failed.
func ReadChapter(ctx context.Context, c *libmangal.Client, path string, chapter mangadata.Chapter) error {
	// libmangal's own sync (by title for the unbound) is off: TrackRead syncs what's tracked
	err := c.ReadChapterContext(ctx, path, chapter, libmangal.ReadOptions{})
	if err != nil {
		return err
	}
	user, err := cache.LocalUser()
	if err == nil {
		var key storage.TrackKey
		if key, err = resolve(c.Info(), chapter.Volume().Manga().Info().ID); err == nil {
			_, err = TrackRead(ctx, user, key, chapter.Info().Number)
		}
	}
	if !UserSetting(user, config.UserReadLocal) {
		return err
	}
	// the chapter was opened either way, a failed record is only logged
	if rerr := recordRead(c.Info(), chapter, time.Now()); rerr != nil {
		log.Error("%s", rerr)
	}
	return err
}

// resolve is the manga read: its library manga when the library has the provider's manga
// (storage.Library.Resolve), else the provider's manga.
func resolve(provider libmangal.ProviderInfo, mangaID string) (storage.TrackKey, error) {
	lib, err := cache.Library()
	if err != nil {
		return storage.TrackKey{}, err
	}
	return lib.Resolve(provider, mangaID)
}

func loggedIn(ctx context.Context, ensure func(context.Context) error, provider func() (*metadata.ProviderWithCache, error)) bool {
	_ = ensure(ctx)
	p, err := provider()
	return err == nil && p.Authenticated()
}

func recordRead(provider libmangal.ProviderInfo, chapter mangadata.Chapter, at time.Time) error {
	lib, err := cache.Library()
	if err != nil {
		return err
	}
	history, err := cache.History()
	if err != nil {
		return err
	}
	return record(history, lib, provider, chapter, at)
}

func record(history storage.History, lib storage.Library, provider libmangal.ProviderInfo, chapter mangadata.Chapter, at time.Time) error {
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
	key, err := lib.Resolve(provider, manga.Info().ID)
	if err != nil {
		return err
	}
	r.LibraryManga = key.Manga
	return history.Record(r)
}
