package client

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// SyncProgress sets the reading progress of a chapter the mangal user read without opening
// it here (the web reader) on the metadata sources the config syncs (read.history.anilist,
// .kitsu, .myanimelist) where the user is logged in (their own accounts; the local user's
// are this process' logins): with the manga's binding of the source, else its id in ids.
// It returns the sources synced; a source without an id is skipped.
func SyncProgress(ctx context.Context, user string, bindings []storage.Binding, ids map[metadata.IDCode]string, chapter float32) ([]string, error) {
	local, err := cache.LocalUser()
	if err != nil {
		return nil, err
	}
	if user != local {
		return syncAccounts(ctx, user, bindings, ids, chapter)
	}
	options := readOptions(ctx)
	enabled := map[metadata.IDCode]bool{
		metadata.IDCodeAnilist:     options.SaveAnilist,
		metadata.IDCodeKitsu:       options.SaveKitsu,
		metadata.IDCodeMyAnimeList: options.SaveMyAnimeList,
	}
	providers := map[metadata.IDCode]func() (*metadata.ProviderWithCache, error){
		metadata.IDCodeAnilist:     anilist.Anilist,
		metadata.IDCodeKitsu:       kitsu.Kitsu,
		metadata.IDCodeMyAnimeList: myanimelist.MyAnimeList,
	}
	progress := int(math.Trunc(float64(chapter)))
	var synced []string
	var errs []error
	for _, src := range MetadataSources {
		if !enabled[src.Code] || providers[src.Code] == nil {
			continue
		}
		id := ids[src.Code]
		for _, b := range bindings {
			if b.Source == src.Code {
				id = b.ID
				break
			}
		}
		if id == "" {
			log.Info("no %s id, its reading progress isn't synced", src.Name)
			continue
		}
		err := func() error {
			n, err := strconv.Atoi(id)
			if err != nil {
				return fmt.Errorf("id %q isn't an integer", id)
			}
			p, err := providers[src.Code]()
			if err != nil {
				return err
			}
			return p.SetMangaProgressContext(ctx, n, progress)
		}()
		if err != nil {
			log.Warn("set the progress on %s (%s): %s", src.Name, id, err)
			errs = append(errs, fmt.Errorf("set progress on %s: %w", src.Name, err))
			continue
		}
		synced = append(synced, src.Name)
	}
	return synced, errors.Join(errs...)
}

// syncAccounts is SyncProgress for a user other than the local one: with their accounts
// (cache.AuthAccount), each an instance of its own (ForAccount).
func syncAccounts(ctx context.Context, user string, bindings []storage.Binding, ids map[metadata.IDCode]string, chapter float32) ([]string, error) {
	enabled := map[metadata.IDCode]bool{
		metadata.IDCodeAnilist:     config.Read.History.Anilist.Get(),
		metadata.IDCodeKitsu:       config.Read.History.Kitsu.Get(),
		metadata.IDCodeMyAnimeList: config.Read.History.MyAnimeList.Get(),
	}
	sources := map[metadata.IDCode]struct {
		key string
		get func(context.Context, string) (*metadata.ProviderWithCache, error)
	}{
		metadata.IDCodeAnilist:     {cache.AnilistAuthHistory, anilist.ForAccount},
		metadata.IDCodeKitsu:       {cache.KitsuAuthHistory, kitsu.ForAccount},
		metadata.IDCodeMyAnimeList: {cache.MyAnimeListAuthHistory, myanimelist.ForAccount},
	}
	progress := int(math.Trunc(float64(chapter)))
	var synced []string
	var errs []error
	for _, src := range MetadataSources {
		s, ok := sources[src.Code]
		if !ok || !enabled[src.Code] {
			continue
		}
		account, err := cache.AuthAccount(user, s.key)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if account == "" {
			continue
		}
		id := ids[src.Code]
		for _, b := range bindings {
			if b.Source == src.Code {
				id = b.ID
				break
			}
		}
		if id == "" {
			log.Info("no %s id, %s's reading progress isn't synced", src.Name, user)
			continue
		}
		err = func() error {
			n, err := strconv.Atoi(id)
			if err != nil {
				return fmt.Errorf("id %q isn't an integer", id)
			}
			p, err := s.get(ctx, account)
			if err != nil {
				return err
			}
			return p.SetMangaProgressContext(ctx, n, progress)
		}()
		if err != nil {
			log.Warn("set %s's progress on %s (%s): %s", user, src.Name, id, err)
			errs = append(errs, fmt.Errorf("set progress on %s: %w", src.Name, err))
			continue
		}
		synced = append(synced, src.Name)
	}
	return synced, errors.Join(errs...)
}

// anilistProgress sets the manga's AniList progress with this process' login, false when
// it isn't logged in. Swapped in tests.
var anilistProgress = func(ctx context.Context, id, progress int) (bool, error) {
	if !loggedIn(ctx, anilist.EnsureLogin, anilist.Anilist) {
		return false, nil
	}
	p, err := anilist.Anilist()
	if err != nil {
		return false, err
	}
	return true, p.SetMangaProgressContext(ctx, id, progress)
}

// markDownloaded sets the AniList progress to the highest chapter downloaded, as a read
// would (read.history.anilist_on_download, off in incognito): with the manga's AniList
// binding, else the AniList id of its metadata. Reads to the temp dir aren't downloads.
// A failed sync is only logged, the chapters are downloaded.
func markDownloaded(ctx context.Context, provider string, results Results, options libmangal.DownloadOptions) {
	if !config.Read.History.AnilistOnDownload.Get() || options.Directory == path.Temp() || ctx.Err() != nil {
		return
	}
	var last *Result
	for _, r := range results {
		if r.Succeed() && (last == nil || r.Chapter.Info().Number > last.Chapter.Info().Number) {
			last = r
		}
	}
	if last == nil {
		return
	}
	manga := last.Chapter.Volume().Manga()
	id := ""
	for _, mid := range storage.MangaMetadataIDs(manga) {
		if mid.Code == metadata.IDCodeAnilist {
			id = mid.Raw
			break
		}
	}
	if bindings, err := cache.Bindings(); err != nil {
		log.Error("bindings: %s", err)
	} else if all, err := bindings.Get(provider, manga.Info().ID); err != nil {
		log.Error("bindings of %q: %s", manga, err)
	} else {
		for _, b := range all {
			if b.Source == metadata.IDCodeAnilist {
				id = b.ID
				break
			}
		}
	}
	n, err := strconv.Atoi(id)
	if err != nil {
		log.Info("%q has no anilist id, its progress isn't set on download", manga)
		return
	}
	chapter := int(math.Trunc(float64(last.Chapter.Info().Number)))
	switch synced, err := anilistProgress(ctx, n, chapter); {
	case err != nil:
		log.Warn("set the anilist progress of %q to %d on download: %s", manga, chapter, err)
	case !synced:
		log.Info("not logged into Anilist, the download's progress isn't synced")
	default:
		log.Info("anilist progress of %q set to %d on download", manga, chapter)
	}
}
