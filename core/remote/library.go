package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/luevano/libmangal"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// unsupported is what the API doesn't do: only the server's machine can.
func unsupported(what string) error {
	return fmt.Errorf("%s only works on the server's machine: %w", what, errors.ErrUnsupported)
}

// remoteLibrary is the server's library (core.Library).
type remoteLibrary struct{ c *Client }

var _ core.Library = remoteLibrary{}

func (remoteLibrary) Root(context.Context) (string, error) {
	return "", unsupported("the server's download path")
}

func (l remoteLibrary) list(ctx context.Context, params *apiv1.ListLibraryMangasParams) ([]storage.Manga, error) {
	r, err := l.c.API.ListLibraryMangasWithResponse(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	mangas := make([]storage.Manga, len(list.Mangas))
	for i, m := range list.Mangas {
		mangas[i] = apiconv.LibraryMangaOf(m)
	}
	return mangas, nil
}

// Mangas are the server's mangas; it keeps their statuses itself (its scans). The
// missing folders need API 1.1 (an older server's list says none).
func (l remoteLibrary) Mangas(ctx context.Context, opts core.MangasOptions) (core.MangaList, error) {
	if !opts.Missing || l.c.needsAPI(ctx, 1, "") != nil {
		mangas, err := l.list(ctx, nil)
		return core.MangaList{Mangas: mangas}, err
	}
	r, err := l.c.API.ListLibraryMangasWithResponse(ctx, &apiv1.ListLibraryMangasParams{Missing: &opts.Missing})
	if err != nil {
		return core.MangaList{}, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return core.MangaList{}, err
	}
	out := core.MangaList{Mangas: make([]storage.Manga, len(list.Mangas)), Missing: deref(list.Missing)}
	for i, m := range list.Mangas {
		out.Mangas[i] = apiconv.LibraryMangaOf(m)
	}
	return out, nil
}

func (l remoteLibrary) detail(ctx context.Context, id int64) (apiv1.LibraryMangaDetail, error) {
	r, err := l.c.API.GetLibraryMangaWithResponse(ctx, id)
	if err != nil {
		return apiv1.LibraryMangaDetail{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (l remoteLibrary) Manga(ctx context.Context, id int64) (storage.Manga, error) {
	d, err := l.detail(ctx, id)
	return apiconv.LibraryMangaOf(d.Manga), err
}

func (l remoteLibrary) MangaBySource(ctx context.Context, provider, mangaID string) (storage.Manga, bool, error) {
	mangas, err := l.list(ctx, &apiv1.ListLibraryMangasParams{Provider: &[]string{provider}})
	if err != nil {
		return storage.Manga{}, false, err
	}
	var found *storage.Manga
	for i, m := range mangas {
		for _, s := range m.Sources {
			if s.Provider == provider && s.MangaID == mangaID && (found == nil || s.Current) {
				found = &mangas[i]
			}
		}
	}
	if found == nil {
		return storage.Manga{}, false, nil
	}
	return *found, true, nil
}

// MangaFor is the library manga the provider's manga was downloaded into, else a folder
// sharing a metadata id where its downloads would go on the server (its own rule).
func (l remoteLibrary) MangaFor(ctx context.Context, provider libmangal.ProviderInfo, mangaID string, ids []lmmeta.ID) (storage.Manga, bool, error) {
	params := make([]string, len(ids))
	for i, id := range ids {
		params[i] = core.MetadataIDParam(id)
	}
	r, err := l.c.API.MatchLibraryMangaWithResponse(ctx, &apiv1.MatchLibraryMangaParams{Provider: provider.ID, MangaId: mangaID, Ids: &params})
	if err != nil {
		return storage.Manga{}, false, fmt.Errorf("mangal serve: %w", err)
	}
	match, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil || !match.Found || match.Manga == nil {
		return storage.Manga{}, false, err
	}
	return apiconv.LibraryMangaOf(*match.Manga), true, nil
}

func (l remoteLibrary) Downloads(ctx context.Context, manga int64) ([]storage.Download, error) {
	r, err := l.c.API.ListLibraryChaptersWithResponse(ctx, manga)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	out := make([]storage.Download, len(list))
	for i, ch := range list {
		out[i] = apiconv.DownloadOf(ch.Download)
	}
	return out, nil
}

func (l remoteLibrary) ProviderDownloads(ctx context.Context, provider, mangaID string) ([]storage.Download, error) {
	r, err := l.c.API.ListDownloadsWithResponse(ctx, &apiv1.ListDownloadsParams{Provider: opt(provider), MangaId: opt(mangaID)})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	out := make([]storage.Download, len(list.Downloads))
	for i, d := range list.Downloads {
		out[i] = apiconv.DownloadOf(d)
	}
	// the API's are newest first, the library's by manga and chapter
	slices.SortStableFunc(out, func(a, b storage.Download) int {
		return cmp.Or(cmp.Compare(a.MangaID, b.MangaID), cmp.Compare(a.Chapter, b.Chapter))
	})
	return out, nil
}

// ChapterFiles are the downloads of the provider's manga's library manga (MangaFor) and
// its reads (ReadSet), the token's user's. Scan isn't done (the server's
// scans keep the rows).
func (l remoteLibrary) ChapterFiles(ctx context.Context, req core.ChapterFilesReq) (core.ChapterFiles, error) {
	var out core.ChapterFiles
	var err error
	if out.Manga, out.Found, err = l.MangaFor(ctx, req.Provider, req.MangaID, req.MetadataIDs); err != nil {
		out.Errors = append(out.Errors, fmt.Sprintf("library manga: %s", err))
	}
	if out.Found {
		if out.Downloads, err = l.Downloads(ctx, out.Manga.ID); err != nil {
			out.Errors = append(out.Errors, fmt.Sprintf("library: %s", err))
		}
	}
	reads, err := l.c.ReadSet(ctx, storage.TrackKey{Provider: req.Provider.ID, MangaID: req.MangaID})
	if err != nil {
		out.Errors = append(out.Errors, fmt.Sprintf("read history: %s", err))
	}
	out.Read = reads
	return out, nil
}

func (l remoteLibrary) links(ctx context.Context, id int64) (apiv1.LibraryLinks, error) {
	if err := l.c.needsAPI(ctx, 1, "a library manga's links"); err != nil {
		return apiv1.LibraryLinks{}, err
	}
	r, err := l.c.API.GetLibraryLinksWithResponse(ctx, id)
	if err != nil {
		return apiv1.LibraryLinks{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
}

func (l remoteLibrary) Ahead(ctx context.Context, manga int64) (core.Ahead, error) {
	r, err := l.c.API.GetLibraryAheadWithResponse(ctx, manga)
	if err != nil {
		return core.Ahead{}, fmt.Errorf("mangal serve: %w", err)
	}
	a, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return core.Ahead{Own: a.Own, Default: a.Default}, err
}

func (l remoteLibrary) SetAhead(ctx context.Context, manga int64, own *int) (core.Ahead, error) {
	r, err := l.c.API.SetLibraryAheadWithResponse(ctx, manga, apiv1.DownloadAheadRequest{Chapters: own})
	if err != nil {
		return core.Ahead{}, fmt.Errorf("mangal serve: %w", err)
	}
	a, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return core.Ahead{Own: a.Own, Default: a.Default}, err
}

func (l remoteLibrary) Links(ctx context.Context, id int64) (library.LinkInfo, error) {
	links, err := l.links(ctx, id)
	return links.Info.Library(), err
}

func (l remoteLibrary) LinkPick(ctx context.Context, id int64, source lmmeta.IDCode) (storage.LinkPick, bool, error) {
	links, err := l.links(ctx, id)
	if err != nil {
		return storage.LinkPick{}, false, err
	}
	for _, p := range links.Picks {
		if p.Source == source {
			return p.Storage(), true, nil
		}
	}
	return storage.LinkPick{}, false, nil
}

func (l remoteLibrary) Trash(ctx context.Context) ([]library.TrashBatch, error) {
	return l.trash(ctx, "")
}

func (l remoteLibrary) TrashFiles(ctx context.Context, batch string) (library.TrashBatch, error) {
	list, err := l.trash(ctx, batch)
	if err != nil || len(list) == 0 {
		return library.TrashBatch{}, err
	}
	return list[0], nil
}

func (l remoteLibrary) trash(ctx context.Context, batch string) ([]library.TrashBatch, error) {
	r, err := l.c.API.GetTrashWithResponse(ctx, &apiv1.GetTrashParams{Batch: opt(batch)})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	t, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	out := make([]library.TrashBatch, len(t.Batches))
	for i, b := range t.Batches {
		out[i] = library.TrashBatch{Name: b.Name, Path: b.Path, Files: b.Files, Size: b.Size}
		for _, f := range b.Folders {
			folder := library.TrashFolder{Path: f.Path, Chapters: f.Chapters, Files: f.Files, Size: f.Size}
			if f.List != nil {
				for _, file := range *f.List {
					folder.List = append(folder.List, library.TrashFile{Path: file.Path, Size: file.Size})
				}
			}
			out[i].Folders = append(out[i].Folders, folder)
		}
		if b.Op != nil {
			op := fromAPIOp(*b.Op)
			out[i].Op = &op
		}
	}
	return out, nil
}

func (l remoteLibrary) Duplicates(ctx context.Context) ([]library.Duplicate, error) {
	r, err := l.c.API.ListDuplicatesWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	out := make([]library.Duplicate, len(list))
	for i, d := range list {
		dup := library.Duplicate{ID: lmmeta.IDCode(d.Source), Raw: d.Id}
		for _, m := range d.Mangas {
			dup.Mangas = append(dup.Mangas, library.DuplicateManga{Manga: apiconv.LibraryMangaOf(m), Watched: deref(m.Watched)})
		}
		out[i] = dup
	}
	return out, nil
}

// Scan runs the server's scan job and waits for it: the report has only its Summary.
func (l remoteLibrary) Scan(ctx context.Context, opts core.ScanOptions) (core.ScanReport, error) {
	r, err := l.c.API.ScanLibraryWithResponse(ctx, apiv1.ScanRequest{Check: opt(opts.Check), Statuses: opt(opts.Statuses), Info: opt(opts.Info)})
	if err != nil {
		return core.ScanReport{}, fmt.Errorf("mangal serve: %w", err)
	}
	job, err := answer(r.StatusCode(), r.Body, r.JSON202, r.JSONDefault)
	if err != nil {
		return core.ScanReport{}, err
	}
	j, err := l.c.WaitJob(ctx, apiconv.JobOf(job))
	if err != nil {
		return core.ScanReport{}, err
	}
	if j.Status != jobs.Done {
		return core.ScanReport{}, fmt.Errorf("the server's scan (job %d): %s", j.ID, cmp.Or(j.Error, j.Status.String()))
	}
	return core.ScanReport{Summary: j.Message, CheckLines: j.Lines}, nil
}

// ScanManga is the server's scan of the manga (API 1.1), the manga as it is on an older
// server or without the manage permission (the server's scans keep it then).
func (l remoteLibrary) ScanManga(ctx context.Context, id int64) (core.MangaScan, error) {
	st, err := l.c.status(ctx)
	if err != nil {
		return core.MangaScan{}, err
	}
	if l.c.needsAPI(ctx, 1, "") == nil && slices.Contains(st.Scopes, core.ScopeManage) {
		r, err := l.c.API.ScanLibraryMangaWithResponse(ctx, id)
		if err != nil {
			return core.MangaScan{}, fmt.Errorf("mangal serve: %w", err)
		}
		scan, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
		if !errors.Is(err, ErrForbidden) {
			return scan, err
		}
	}
	m, err := l.Manga(ctx, id)
	return core.MangaScan{Manga: m}, err
}

func (remoteLibrary) CheckIDs(context.Context) ([]library.IDCheck, error) {
	return nil, unsupported("checking the folders' ids")
}

func (l remoteLibrary) SourceURL(ctx context.Context, manga int64, provider, mangaID string, refresh bool) (string, error) {
	r, err := l.c.API.GetLibrarySourceURLWithResponse(ctx, manga, &apiv1.GetLibrarySourceURLParams{Provider: provider, MangaId: mangaID, Refresh: opt(refresh)})
	if err != nil {
		return "", fmt.Errorf("mangal serve: %w", err)
	}
	u, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return u.Url, err
}

func (l remoteLibrary) LookupSourceURLs(ctx context.Context, opts core.SourceURLsOptions) (core.SourceURLsReport, error) {
	r, err := l.c.API.LookupSourceURLsWithResponse(ctx, apiv1.SourceURLsRequest{All: opt(opts.All)})
	if err != nil {
		return core.SourceURLsReport{}, fmt.Errorf("mangal serve: %w", err)
	}
	job, err := answer(r.StatusCode(), r.Body, r.JSON202, r.JSONDefault)
	if err != nil {
		return core.SourceURLsReport{}, err
	}
	j, err := l.c.WaitJob(ctx, apiconv.JobOf(job))
	if err != nil {
		return core.SourceURLsReport{}, err
	}
	if j.Status != jobs.Done {
		return core.SourceURLsReport{Summary: j.Message}, fmt.Errorf("the server's lookup (job %d): %s", j.ID, cmp.Or(j.Error, j.Status.String()))
	}
	return core.SourceURLsReport{Summary: j.Message}, nil
}

// WaitJob polls the job until it's over.
func (c *Client) WaitJob(ctx context.Context, j core.Job) (core.Job, error) {
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for j.Status.Active() {
		if j.Message != "" {
			progress.Report(ctx, progress.Status{Message: j.Message})
		}
		select {
		case <-ctx.Done():
			return j, ctx.Err()
		case <-tick.C:
		}
		var err error
		if j, err = c.job(ctx, j.ID); err != nil {
			return j, err
		}
	}
	return j, nil
}

// remoteBindings are the server's bindings (core.Bindings).
type remoteBindings struct{ c *Client }

func (b remoteBindings) List(ctx context.Context, provider, mangaID string) ([]storage.Binding, error) {
	r, err := b.c.API.ListBindingsWithResponse(ctx, &apiv1.ListBindingsParams{Provider: opt(provider), MangaId: opt(mangaID)})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return core.StorageBindings(list), err
}

func (b remoteBindings) OfManga(ctx context.Context, id int64) ([]storage.Binding, error) {
	d, err := remoteLibrary(b).detail(ctx, id)
	return core.StorageBindings(d.Bindings), err
}

func (l remoteLibrary) IDLookup(ctx context.Context, manga int64, providers []string) (library.IDLookupPlan, error) {
	r, err := l.c.API.GetLibraryIDsWithResponse(ctx, &apiv1.GetLibraryIDsParams{Manga: opt(manga), Provider: optList(providers)})
	if err != nil {
		return library.IDLookupPlan{}, fmt.Errorf("mangal serve: %w", err)
	}
	plan, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return plan.Library(), err
}

func (l remoteLibrary) Upgrade(ctx context.Context, manga int64, chapters bool) (library.UpgradePlan, error) {
	if manga != 0 {
		r, err := l.c.API.GetLibraryMangaUpgradeWithResponse(ctx, manga)
		if err != nil {
			return library.UpgradePlan{}, fmt.Errorf("mangal serve: %w", err)
		}
		plan, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
		return plan.Library(), err
	}
	r, err := l.c.API.GetLibraryUpgradeWithResponse(ctx, &apiv1.GetLibraryUpgradeParams{Chapters: opt(chapters)})
	if err != nil {
		return library.UpgradePlan{}, fmt.Errorf("mangal serve: %w", err)
	}
	plan, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	return plan.Library(), err
}
