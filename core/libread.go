package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// Library reads the library: its mangas, downloads and trash. Scans reconcile the
// library's rows with the files (never touching them), so they're here and not Changes.
type Library interface {
	// Root is the download directory.
	Root(ctx context.Context) (string, error)
	Mangas(ctx context.Context, opts MangasOptions) (MangaList, error)
	// Manga is the library manga with the id, a *NotFoundError when there's none.
	Manga(ctx context.Context, id int64) (storage.Manga, error)
	// MangaBySource is the library manga the provider's manga was last downloaded into.
	MangaBySource(ctx context.Context, provider, mangaID string) (storage.Manga, bool, error)
	// MangaFor is the library manga the provider's manga (with its metadata ids) is
	// downloaded into: the one it was downloaded into, else a folder sharing an id.
	MangaFor(ctx context.Context, provider libmangal.ProviderInfo, mangaID string, ids []lmmeta.ID) (storage.Manga, bool, error)
	// Downloads are the library manga's downloaded chapters.
	Downloads(ctx context.Context, manga int64) ([]storage.Download, error)
	// Ahead is how many of the manga's next chapters are downloaded while someone reads it,
	// SetAhead sets its own number (0: none), nil for the server's default (download.ahead).
	Ahead(ctx context.Context, manga int64) (Ahead, error)
	SetAhead(ctx context.Context, manga int64, own *int) (Ahead, error)
	// ProviderDownloads are the downloads of a provider and manga (empty for any), by
	// manga and chapter.
	ProviderDownloads(ctx context.Context, provider, mangaID string) ([]storage.Download, error)
	ChapterFiles(ctx context.Context, req ChapterFilesReq) (ChapterFiles, error)
	// Links are the library manga's metadata links: each source's ids from its sources'
	// bindings, its own ids and its folder.
	Links(ctx context.Context, id int64) (library.LinkInfo, error)
	// LinkPick is the ids of the source the library manga's link check left to choose
	// from (a dismissed pick too), false when there's none.
	LinkPick(ctx context.Context, id int64, source lmmeta.IDCode) (storage.LinkPick, bool, error)
	// Trash is what's in the trash, oldest first.
	Trash(ctx context.Context) ([]library.TrashBatch, error)
	// TrashFiles is one batch of the trash with its files.
	TrashFiles(ctx context.Context, batch string) (library.TrashBatch, error)
	// Duplicates are the library mangas sharing a metadata id, the one to keep suggested.
	Duplicates(ctx context.Context) ([]library.Duplicate, error)
	Scan(ctx context.Context, opts ScanOptions) (ScanReport, error)
	ScanManga(ctx context.Context, id int64) (MangaScan, error)
	// Upgrade is what the chapters of a library manga (0: of every one) lack of the
	// chapter metadata schema (library.PlanUpgrade): every manga's chapters with
	// chapters or a manga, else a summary (library.UpgradePlan.Summary). UpgradeReq
	// applies it.
	Upgrade(ctx context.Context, manga int64, chapters bool) (library.UpgradePlan, error)
	// IDLookup is, by provider, the chapters of a library manga (0: of every one) an id
	// lookup is for, only the providers' when given (library.IDLookupPlan.Summary).
	// IDLookupReq looks them up.
	IDLookup(ctx context.Context, manga int64, providers []string) (library.IDLookupPlan, error)
	CheckIDs(ctx context.Context) ([]library.IDCheck, error)
	// SourceURL is the web page of the library manga's source: the recorded one, else
	// (or with refresh) looked up on its provider and recorded.
	SourceURL(ctx context.Context, manga int64, provider, mangaID string, refresh bool) (string, error)
	// LookupSourceURLs looks the urls of the library's sources up and records them.
	LookupSourceURLs(ctx context.Context, opts SourceURLsOptions) (SourceURLsReport, error)
}

// MangasOptions are what Library.Mangas does besides listing.
type MangasOptions struct {
	// Statuses updates the publication statuses first, from the cached AniList metadata
	// (Fetch looks the unknown and old ones up).
	Statuses, Fetch bool `json:",omitempty"`
	// Missing lists the mangas whose folder is gone.
	Missing bool `json:",omitempty"`
}

// MangaList is the library's mangas.
type MangaList struct {
	Mangas []storage.Manga `json:"mangas"`
	// Missing are the ids of the mangas whose folder is gone (MangasOptions.Missing).
	Missing []int64 `json:"missing,omitempty"`
	// StatusError is why the statuses couldn't be updated, the list is there anyway.
	StatusError string `json:"status_error,omitempty"`
}

// IsMissing is true when the manga's folder is gone.
func (l MangaList) IsMissing(id int64) bool { return slices.Contains(l.Missing, id) }

// ChapterFilesReq is a provider's manga whose chapters are looked for in the library and
// the read history.
type ChapterFilesReq struct {
	Provider    libmangal.ProviderInfo `json:"provider"`
	MangaID     string                 `json:"manga_id"`
	MetadataIDs []lmmeta.ID            `json:"metadata_ids,omitempty"`
	// Scan checks the library manga's folder against the files first.
	Scan bool `json:"scan,omitempty"`
}

// ChapterFiles are where a provider's manga's chapters are.
type ChapterFiles struct {
	// Manga is its library manga, zero when Found is false.
	Manga storage.Manga `json:"manga"`
	Found bool          `json:"found"`
	// Downloads are the library manga's chapters: the library is the one answer to "is
	// it downloaded", whichever provider got it.
	Downloads []storage.Download `json:"downloads,omitempty"`
	// Read are the chapters read: of the provider's manga's library manga when the
	// library has it (History.ReadSet), else of the provider's manga.
	Read storage.ReadSet `json:"read,omitempty"`
	// Errors are what couldn't be looked up, the rest is there anyway.
	Errors []string `json:"errors,omitempty"`
}

// KnownChapters is what lib knows of the provider's manga's chapters, for the new and
// unread chapter selectors. Anything it couldn't look up is an error: new would pick
// every chapter.
func KnownChapters(ctx context.Context, lib Library, provider libmangal.ProviderInfo, manga mangadata.Manga) selector.Lookup {
	return func() (selector.Known, error) {
		files, err := lib.ChapterFiles(ctx, ChapterFilesReq{Provider: provider, MangaID: manga.Info().ID, MetadataIDs: storage.MangaMetadataIDs(manga)})
		if err == nil && len(files.Errors) > 0 {
			err = errors.New(strings.Join(files.Errors, "; "))
		}
		if err != nil {
			return selector.Known{}, fmt.Errorf("library of %q: %w", manga, err)
		}
		known := selector.Known{Read: files.Read.Has}
		for _, d := range files.Downloads {
			known.Downloaded = append(known.Downloaded, d.Chapter)
		}
		return known, nil
	}
}

// MangaScan is a library manga reconciled with its folder.
type MangaScan struct {
	Result library.ScanResult `json:"result"`
	// Manga is the manga after the scan (a folder found elsewhere moves it).
	Manga storage.Manga `json:"manga"`
}

type localLibrary struct {
	core *Core
}

func (l *localLibrary) lib() storage.Library { return l.core.env.Storage.Library() }

func (l *localLibrary) Root(context.Context) (string, error) { return l.core.env.Root(), nil }

func (l *localLibrary) Mangas(ctx context.Context, opts MangasOptions) (MangaList, error) {
	mangas, err := l.lib().Mangas()
	if err != nil {
		return MangaList{}, err
	}
	for i := range mangas {
		l.core.statVersions(&mangas[i])
	}
	list := MangaList{Mangas: mangas}
	if opts.Statuses {
		if err := client.UpdateLibraryStatuses(ctx, l.lib(), mangas, opts.Fetch); err != nil {
			list.StatusError = err.Error()
		}
	}
	if opts.Missing {
		for _, m := range mangas {
			if m.State == storage.StateAdded {
				continue
			}
			exists, err := afero.DirExists(l.core.env.FS, m.Path())
			if err != nil {
				return list, err
			}
			if !exists {
				list.Missing = append(list.Missing, m.ID)
			}
		}
	}
	return list, nil
}

func (l *localLibrary) Manga(_ context.Context, id int64) (storage.Manga, error) {
	return l.core.manga(id)
}

func (l *localLibrary) MangaBySource(_ context.Context, provider, mangaID string) (storage.Manga, bool, error) {
	return l.lib().MangaBySource(provider, mangaID)
}

func (l *localLibrary) MangaFor(_ context.Context, provider libmangal.ProviderInfo, mangaID string, ids []lmmeta.ID) (storage.Manga, bool, error) {
	match, err := l.lib().Match(provider, mangaID, ids, l.core.env.ProviderDirs())
	return match.Manga, match.Linked, err
}

func (l *localLibrary) Downloads(_ context.Context, manga int64) ([]storage.Download, error) {
	return l.lib().Downloads(manga)
}

func (l *localLibrary) ProviderDownloads(_ context.Context, provider, mangaID string) ([]storage.Download, error) {
	return l.lib().ListDownloads(provider, mangaID)
}

func (l *localLibrary) ChapterFiles(ctx context.Context, req ChapterFilesReq) (ChapterFiles, error) {
	var out ChapterFiles
	var err error
	out.Manga, out.Found, err = l.MangaFor(ctx, req.Provider, req.MangaID, req.MetadataIDs)
	if err != nil {
		out.Errors = append(out.Errors, fmt.Sprintf("library manga: %s", err))
	}
	if out.Found {
		if req.Scan {
			scanner := library.Scanner{FS: l.core.env.FS, Library: l.lib()}
			if _, err := scanner.ScanManga(ctx, out.Manga, l.core.env.Root(), l.core.env.ProviderDirs()); err != nil {
				out.Errors = append(out.Errors, fmt.Sprintf("library: %s", err))
			}
		}
		if out.Downloads, err = l.lib().Downloads(out.Manga.ID); err != nil {
			out.Errors = append(out.Errors, fmt.Sprintf("library: %s", err))
		}
	}
	read, err := l.core.env.providerReadSet(HistoryUser(ctx), req.Provider, req.MangaID)
	if err != nil {
		out.Errors = append(out.Errors, fmt.Sprintf("read history: %s", err))
	}
	out.Read = read
	return out, nil
}

func (l *localLibrary) Links(ctx context.Context, id int64) (library.LinkInfo, error) {
	m, err := l.core.manga(id)
	if err != nil {
		return library.LinkInfo{}, err
	}
	linker, err := l.core.linker(ctx)
	if err != nil {
		return library.LinkInfo{}, err
	}
	return linker.LinkInfo(m)
}

func (l *localLibrary) LinkPick(_ context.Context, id int64, source lmmeta.IDCode) (storage.LinkPick, bool, error) {
	return l.lib().LinkPick(id, source)
}

func (l *localLibrary) Trash(context.Context) ([]library.TrashBatch, error) {
	root := l.core.env.Root()
	batches, err := library.Trash(l.core.env.FS, root)
	if err != nil {
		return nil, err
	}
	return batches, l.core.undoer().TrashOps(root, batches)
}

func (l *localLibrary) TrashFiles(_ context.Context, name string) (library.TrashBatch, error) {
	root := l.core.env.Root()
	b, ok, err := library.TrashFiles(l.core.env.FS, root, name)
	if err != nil {
		return b, err
	}
	if !ok {
		return b, fmt.Errorf("trash batch %q: %w", name, ErrNotFound)
	}
	batches := []library.TrashBatch{b}
	err = l.core.undoer().TrashOps(root, batches)
	return batches[0], err
}

func (l *localLibrary) Upgrade(_ context.Context, manga int64, chapters bool) (library.UpgradePlan, error) {
	plan, err := l.core.planUpgrade(manga)
	if err != nil || chapters || manga != 0 {
		return plan, err
	}
	return plan.Summary(), nil
}

func (l *localLibrary) IDLookup(ctx context.Context, manga int64, providers []string) (library.IDLookupPlan, error) {
	plan, err := l.core.planIDLookup(manga, providers)
	if err != nil {
		return plan.Summary(), err
	}
	for i, pr := range plan.Providers {
		plan.Providers[i].CantLookUp = l.core.cantLookUp(ctx, pr.Provider)
	}
	return plan.Summary(), nil
}

// ScanManga reconciles the library manga with its folder (a missing one is looked for
// under the download directory), like a scan does for every manga: no operation.
func (l *localLibrary) ScanManga(ctx context.Context, id int64) (MangaScan, error) {
	m, err := l.core.manga(id)
	if err != nil {
		return MangaScan{}, err
	}
	files, err := l.core.existingFiles()
	if err != nil {
		return MangaScan{}, err
	}
	scanner := library.Scanner{FS: l.core.env.FS, Library: files.Library}
	res, err := scanner.ScanManga(ctx, m, files.Root, l.core.env.ProviderDirs())
	if err != nil {
		return MangaScan{}, err
	}
	if after, ok, err := files.Library.MangaByID(id); err == nil && ok {
		m = after
	}
	return MangaScan{Result: res, Manga: m}, nil
}
