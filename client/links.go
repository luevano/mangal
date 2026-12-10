package client

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/provider/manager"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/template"
	"github.com/luevano/mangal/v5/util/cache"
)

// LibraryLinker links library mangas to metadata sources, with the configured name
// template for the folder names the links imply.
func LibraryLinker() (library.Linker, error) {
	files, err := LibraryFiles()
	if err != nil {
		return library.Linker{}, err
	}
	loaders, err := manager.Loaders()
	if err != nil {
		return library.Linker{}, err
	}
	return library.Linker{
		Files:     files,
		Loaders:   loaders,
		MangaName: template.Manga,
		Metadata:  MetadataByIDs,
	}, nil
}

// MetadataProvider is the metadata source's provider without a provider's client (the
// library's links): AniList, Kitsu and MangaUpdates when enabled, MyAnimeList when configured.
func MetadataProvider(source metadata.IDSource) (*metadata.ProviderWithCache, error) {
	switch source {
	case metadata.IDSourceAnilist:
		return anilist.Anilist()
	case metadata.IDSourceKitsu:
		if !config.Metadata.Kitsu.Enabled.Get() {
			return nil, errors.New("kitsu isn't enabled (metadata.kitsu.enabled)")
		}
		return kitsu.Kitsu()
	case metadata.IDSourceMyAnimeList:
		if !myanimelist.Configured() {
			return nil, errors.New("myanimelist has no API client (mangal myanimelist client)")
		}
		return myanimelist.MyAnimeList()
	case metadata.IDSourceMangaUpdates:
		if !config.Metadata.MangaUpdates.Enabled.Get() {
			return nil, errors.New("mangaupdates isn't enabled (metadata.mangaupdates.enabled)")
		}
		return mangaupdates.MangaUpdates()
	}
	return nil, fmt.Errorf("no metadata provider %v", source)
}

type metadataSet struct{}

func (metadataSet) GetMetadataProvider(source metadata.IDSource) (*metadata.ProviderWithCache, error) {
	return MetadataProvider(source)
}

// LinkMetadata is the metadata of the source's id, to check it before linking a library
// manga to it. MyAnimeList without an API client isn't checked: nil metadata, no error.
func LinkMetadata(ctx context.Context, code metadata.IDCode, id string) (metadata.Metadata, error) {
	if code == metadata.IDCodeMyAnimeList && !myanimelist.Configured() {
		if n, err := strconv.Atoi(id); err != nil || n <= 0 {
			return nil, fmt.Errorf("MyAnimeList id %q isn't a positive integer", id)
		}
		return nil, nil
	}
	return BoundMetadata(ctx, metadataSet{}, code, id)
}

// LibraryBackups finds the Kitsu and MyAnimeList links of library mangas linked to AniList:
// AniList's MyAnimeList ids (batched), the links of their MangaDex sources, Kitsu's
// mappings of the AniList ids (batched, when Kitsu is enabled).
func LibraryBackups() (library.BackupFinder, error) {
	files, err := LibraryFiles()
	if err != nil {
		return library.BackupFinder{}, err
	}
	finder := library.BackupFinder{Files: files, AniList: anilist.MetadataByIDsBatch, ProviderIDs: providerLinks}
	if config.Metadata.Kitsu.Enabled.Get() {
		finder.KitsuIDs = kitsuIDs
	}
	return finder, nil
}

// LibrarySources finds MangaDex's manga (holdLinksProvider) of the library mangas without a
// source by their AniList id (library.SourceFinder): searches and chapter lists through its
// shared client (its throttle), the titles from the cached AniList metadata.
func LibrarySources() (library.SourceFinder, error) {
	lib, err := cache.Library()
	if err != nil {
		return library.SourceFinder{}, err
	}
	return library.SourceFinder{
		Library: lib,
		Search: func(ctx context.Context, query string) (libmangal.ProviderInfo, []mangadata.Manga, error) {
			cl, release, err := holdLinksProvider(ctx)
			if err != nil {
				return libmangal.ProviderInfo{}, nil, err
			}
			defer release()
			mangas, err := cl.SearchMangasContext(ctx, query)
			if err != nil {
				return cl.Info(), nil, fmt.Errorf("search %q: %w", query, err)
			}
			return cl.Info(), mangas, nil
		},
		Chapters: func(ctx context.Context, id string) (int, error) {
			cl, release, err := holdLinksProvider(ctx)
			if err != nil {
				return 0, err
			}
			defer release()
			m, found, err := selector.ByID(ctx, Searcher(cl), id, "")
			if err != nil || !found {
				return 0, cmp.Or(err, fmt.Errorf("manga %q not found", id))
			}
			chapters, err := MangaChapters(ctx, cl, m)
			return len(chapters), err
		},
		Language: config.Providers.Filter.Language.Get(),
		InPlace: func(m storage.Manga, provider libmangal.ProviderInfo) bool {
			if !config.Download.Provider.CreateDir.Get() {
				return true
			}
			dir := filepath.Base(m.Parent)
			if dir == template.Provider(provider) {
				return true
			}
			return slices.ContainsFunc(library.OldInfos(provider), func(old libmangal.ProviderInfo) bool { return dir == template.Provider(old) })
		},
		Metadata: anilist.MetadataByIDsCached,
	}, nil
}

// kitsuIDs maps AniList ids to Kitsu ids with Kitsu's mappings (cached).
func kitsuIDs(ctx context.Context, anilist []int) (map[int]int, error) {
	p, err := kitsu.Kitsu()
	if err != nil {
		return nil, err
	}
	return p.IDsFromContext(ctx, metadata.IDCodeAnilist, anilist)
}

// holdLinksProvider holds the first provider whose mangas link to metadata ids
// (libmangal.ProviderTraits.MetadataLinks: MangaDex), see HoldByID.
func holdLinksProvider(ctx context.Context) (*libmangal.Client, func(), error) {
	loaders, err := manager.Loaders()
	if err != nil {
		return nil, nil, err
	}
	for _, l := range loaders {
		if t := l.Info().Traits; t.MetadataLinks && !t.Hidden {
			cl, _, release, err := HoldByID(ctx, l.Info().ID)
			return cl, release, err
		}
	}
	return nil, nil, errors.New("no provider links its mangas to metadata ids")
}

// providerLinks are the metadata ids a source's manga links to, none for providers without
// such links (libmangal.ProviderTraits.MetadataLinks) or one that isn't installed.
func providerLinks(ctx context.Context, src storage.Source) ([]metadata.ID, error) {
	loaders, err := manager.Loaders()
	if err != nil {
		return nil, err
	}
	loader, _, ok := libmangal.FindLoader(loaders, src.Provider)
	if !ok || !loader.Info().Traits.MetadataLinks {
		return nil, nil
	}
	c, err := Acquire(ctx, loader)
	if err != nil {
		return nil, err
	}
	manga, found, err := c.MangaByIDContext(ctx, src.MangaID)
	if err != nil || !found {
		return nil, err
	}
	meta := manga.Metadata()
	if meta == nil {
		return nil, nil
	}
	return kitsuSlugIDs(ctx, meta.ExtraIDs())
}

// kitsuSlugIDs swaps a Kitsu link given as a slug (MangaDex has both) for its id, or drops
// it when Kitsu doesn't know it or isn't enabled: a slug is never linked as the id.
func kitsuSlugIDs(ctx context.Context, ids []metadata.ID) ([]metadata.ID, error) {
	i := slices.IndexFunc(ids, func(id metadata.ID) bool { return id.Code == metadata.IDCodeKitsu })
	if i < 0 {
		return ids, nil
	}
	if _, err := strconv.Atoi(ids[i].Raw); err == nil {
		return ids, nil
	}
	ids = slices.Clone(ids)
	slug := ids[i].Raw
	ids = slices.Delete(ids, i, i+1)
	if !config.Metadata.Kitsu.Enabled.Get() {
		return ids, nil
	}
	found, err := kitsu.IDsBySlugs(ctx, []string{slug})
	if err != nil {
		return nil, fmt.Errorf("kitsu slug %q: %w", slug, err)
	}
	if id, ok := found[slug]; ok {
		ids = append(ids, metadata.ID{Raw: strconv.Itoa(id), Code: metadata.IDCodeKitsu, Source: metadata.IDSourceKitsu})
	}
	return ids, nil
}

// LibraryStatuses fills in the publication status of library mangas from AniList: the
// cached metadata, the rest fetched (batched) when asked.
func LibraryStatuses(lib storage.Library) library.StatusFinder {
	return library.StatusFinder{
		Library: lib,
		Cached: func(ids []int) (map[int]metadata.Metadata, error) {
			ani, err := anilist.Anilist()
			if err != nil {
				return nil, err
			}
			return ani.CachedByIDs(ids)
		},
		Fetch: func(ctx context.Context, ids []int) (map[int]metadata.Metadata, error) {
			ani, err := anilist.Anilist()
			if err != nil {
				return nil, err
			}
			_ = anilist.EnsureLogin(ctx)
			return ani.SearchByIDsContext(ctx, ids)
		},
	}
}

// UpdateLibraryStatuses fills in the statuses of the mangas (in place), fetching from
// AniList only when fetch.
func UpdateLibraryStatuses(ctx context.Context, lib storage.Library, mangas []storage.Manga, fetch bool) error {
	bindings, err := storage.Bindings(lib).List("", "")
	if err != nil {
		return err
	}
	finder := LibraryStatuses(lib)
	finder.OnProgress = func(p library.Progress) { progress.Report(ctx, p) }
	return finder.Update(ctx, mangas, bindings, fetch)
}
