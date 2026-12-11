package serve

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/maruel/natural"
)

func toAPILibraryManga(m storage.Manga, watched bool) apiv1.LibraryManga {
	out := apiv1.LibraryManga{Id: m.ID, Title: m.Title, Path: m.Path(), Chapters: m.Chapters,
		MetadataIds: []apiv1.MetadataID{}, Sources: []apiv1.LibrarySource{}}
	if m.Dir != "" {
		out.Dir = &m.Dir
	}
	if rel, err := filepath.Rel(path.Downloads(), m.Path()); err == nil && rel != "." && filepath.IsLocal(rel) {
		out.LibraryPath = new(filepath.ToSlash(rel))
	}
	out.Status = new(apiv1.PublicationStatus(m.Status))
	out.StatusUpdated = optTime(m.StatusUpdated)
	if m.Hold != "" {
		out.Hold = &m.Hold
	}
	if m.NewProvider != "" {
		out.NewProvider = &m.NewProvider
	}
	if m.Size > 0 {
		out.Size = &m.Size
	}
	if m.Latest > 0 {
		out.Latest = &m.Latest
	}
	out.LastDownload = optTime(m.LastDownload)
	if m.StartDate != "" {
		out.StartDate = &m.StartDate
	}
	if m.EndDate != "" {
		out.EndDate = &m.EndDate
	}
	for _, id := range m.MetadataIDs {
		out.MetadataIds = append(out.MetadataIds, apiv1.MetadataID{Source: string(id.Code), Id: id.Raw})
	}
	for _, s := range m.Sources {
		src := apiv1.LibrarySource{Provider: s.Provider, MangaId: s.MangaID, Title: s.Title,
			Moved: optTime(s.Moved), Current: s.Current, Gone: optTime(s.Gone)}
		if core.WebURL(s.URL) {
			src.Url = &s.URL
		}
		out.Sources = append(out.Sources, src)
	}
	if watched {
		out.Watched = &watched
	}
	return out
}

// watchedMangas are the library mangas with a watch, and the watches by library manga.
func (a *API) watchedMangas(ctx context.Context) (map[int64][]watch.Watch, error) {
	list, err := a.Manager().List(ctx)
	if err != nil {
		return nil, err
	}
	by := map[int64][]watch.Watch{}
	for _, w := range list {
		if w.LibraryManga != 0 {
			by[w.LibraryManga] = append(by[w.LibraryManga], w)
		}
	}
	return by, nil
}

// page is the part of list limit and offset ask for.
func page[T any](list []T, limit, offset *int) []T {
	o := min(max(deref(offset), 0), len(list))
	list = list[o:]
	if l := deref(limit); l > 0 && l < len(list) {
		list = list[:l]
	}
	return list
}

// ListLibraryMangas implements apiv1.StrictServerInterface.
func (a *API) ListLibraryMangas(ctx context.Context, request apiv1.ListLibraryMangasRequestObject) (apiv1.ListLibraryMangasResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	ml, err := c.Library.Mangas(ctx, core.MangasOptions{Missing: deref(p.Missing)})
	if err != nil {
		return nil, err
	}
	mangas := ml.Mangas
	watched, err := a.watchedMangas(ctx)
	if err != nil {
		return nil, err
	}
	duplicates := map[int64]bool{}
	if deref(p.Duplicates) {
		dups, err := c.Library.Duplicates(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range dups {
			for _, m := range d.Mangas {
				duplicates[m.Manga.ID] = true
			}
		}
	}
	q := strings.ToLower(deref(p.Q))
	var list []apiv1.LibraryManga
	providers := map[string]bool{}
	for _, m := range mangas {
		_, isWatched := watched[m.ID]
		provs := sourceProviders(m)
		for _, s := range provs {
			providers[s] = true
		}
		switch {
		case q != "" && !mangaMatches(m, q):
			continue
		case p.Status != nil && !statusMatches(m.Status, *p.Status):
			continue
		case p.HideStatus != nil && slices.ContainsFunc(*p.HideStatus, func(s string) bool { return statusMatches(m.Status, s) }):
			continue
		case p.Provider != nil && !slices.ContainsFunc(provs, func(s string) bool { return slices.Contains(*p.Provider, s) }):
			continue
		case p.HideProvider != nil && !slices.ContainsFunc(provs, func(s string) bool { return !slices.Contains(*p.HideProvider, s) }):
			continue
		case deref(p.Duplicates) && !duplicates[m.ID]:
			continue
		case p.Watched != nil && *p.Watched != isWatched:
			continue
		}
		list = append(list, toAPILibraryManga(m, isWatched))
	}
	err = sortBy(list, string(deref(p.Sort)), map[string]sortCol[apiv1.LibraryManga]{
		"title":    textCol(func(m apiv1.LibraryManga) string { return m.Title }),
		"chapters": numCol(func(m apiv1.LibraryManga) int { return m.Chapters }),
		"size":     optCol(func(m apiv1.LibraryManga) *int64 { return m.Size }),
		"latest":   optCol(func(m apiv1.LibraryManga) *float32 { return m.Latest }),
		"last_download": {
			cmp:   func(a, b apiv1.LibraryManga) int { return a.LastDownload.Compare(*b.LastDownload) },
			empty: func(m apiv1.LibraryManga) bool { return m.LastDownload == nil },
		},
		// as text: YYYY, YYYY-MM and YYYY-MM-DD order as their dates do
		"start_date": optCol(func(m apiv1.LibraryManga) *string { return m.StartDate }),
		"end_date":   optCol(func(m apiv1.LibraryManga) *string { return m.EndDate }),
		// unknown last, as an empty column
		"status": textCol(func(m apiv1.LibraryManga) string {
			return strings.TrimPrefix(string(deref(m.Status)), storage.PublicationUnknown)
		}),
	})
	if err != nil {
		return nil, err
	}
	shown := page(list, p.Limit, p.Offset)
	for i := range shown {
		bindings, err := c.Bindings.OfManga(ctx, shown[i].Id)
		if err != nil {
			return nil, err
		}
		markUnsure(shown[i].MetadataIds, bindings)
	}
	out := apiv1.ListLibraryMangas200JSONResponse{Total: len(list), Mangas: orEmpty(shown),
		Providers: slices.Sorted(maps.Keys(providers))}
	if deref(p.Missing) {
		out.Missing = &ml.Missing
	}
	return out, nil
}

// markUnsure gives the ids that one of the bindings has from a metadata search nobody
// approved its origin and score, so the list's badges show them as the manga page's do.
func markUnsure(ids []apiv1.MetadataID, bindings []storage.Binding) {
	for i, id := range ids {
		for _, b := range bindings {
			if b.Unsure() && string(b.Source) == id.Source && b.ID == id.Id {
				ids[i].Origin, ids[i].Score = new(apiv1.Automatic), new(b.Score)
				break
			}
		}
	}
}

func mangaMatches(m storage.Manga, q string) bool {
	if strings.Contains(strings.ToLower(m.Title), q) || strings.Contains(strings.ToLower(m.Dir), q) {
		return true
	}
	for _, s := range m.Sources {
		if strings.Contains(strings.ToLower(s.Title), q) {
			return true
		}
	}
	return false
}

func statusMatches(status, want string) bool {
	return status == storage.PublicationStatus(metadata.StatusFromWord(want))
}

// sourceProviders are the providers of m's sources, an empty one when it has none.
func sourceProviders(m storage.Manga) []string {
	if len(m.Sources) == 0 {
		return []string{""}
	}
	provs := make([]string, len(m.Sources))
	for i, s := range m.Sources {
		provs[i] = s.Provider
	}
	return provs
}

// sortCol is a column a list sorts by: cmp orders two rows, empty ones go last both ways.
type sortCol[T any] struct {
	cmp   func(a, b T) int
	empty func(T) bool
}

// textCol sorts by text as the web tables do: any case, the numbers in it as numbers.
func textCol[T any](f func(T) string) sortCol[T] {
	return sortCol[T]{
		cmp:   func(a, b T) int { return natural.Compare(strings.ToLower(f(a)), strings.ToLower(f(b))) },
		empty: func(r T) bool { return f(r) == "" },
	}
}

func numCol[T any, N cmp.Ordered](f func(T) N) sortCol[T] {
	return sortCol[T]{cmp: func(a, b T) int { return cmp.Compare(f(a), f(b)) }}
}

// optCol sorts by an optional value, absent ones last.
func optCol[T any, N cmp.Ordered](f func(T) *N) sortCol[T] {
	return sortCol[T]{
		cmp:   func(a, b T) int { return cmp.Compare(*f(a), *f(b)) },
		empty: func(r T) bool { return f(r) == nil },
	}
}

// sortBy sorts list by a sort parameter: a column of cols, a leading - for descending;
// rows alike keep their order, none keeps the list's.
func sortBy[T any](list []T, sort string, cols map[string]sortCol[T]) error {
	if sort == "" {
		return nil
	}
	desc := strings.HasPrefix(sort, "-")
	c, ok := cols[strings.TrimPrefix(sort, "-")]
	if !ok {
		return badRequest("can't sort by %q", sort)
	}
	slices.SortStableFunc(list, func(a, b T) int {
		if c.empty != nil {
			switch ea, eb := c.empty(a), c.empty(b); {
			case ea && eb:
				return 0
			case ea:
				return 1
			case eb:
				return -1
			}
		}
		if desc {
			return c.cmp(b, a)
		}
		return c.cmp(a, b)
	})
	return nil
}

// GetLibraryManga implements apiv1.StrictServerInterface.
func (a *API) GetLibraryManga(ctx context.Context, request apiv1.GetLibraryMangaRequestObject) (apiv1.GetLibraryMangaResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	m, err := c.Library.Manga(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	watched, err := a.watchedMangas(ctx)
	if err != nil {
		return nil, err
	}
	bindings, err := c.Env().Storage.Bindings().OfLibraryManga(m.ID)
	if err != nil {
		return nil, err
	}
	fsys := c.Env().FS
	_, statErr := fsys.Stat(m.Path())
	_, markerErr := fsys.Stat(filepath.Join(m.Path(), libmangal.FilenameMangaDirInfo))
	downloads, err := c.Library.Downloads(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	info := library.ReadInfo(fsys, m.Path(), downloads)
	return apiv1.GetLibraryManga200JSONResponse{
		Manga:    toAPILibraryManga(m, len(watched[m.ID]) != 0),
		Bindings: core.BindingsOf(bindings),
		Watches:  core.WatchesOf(watched[m.ID]),
		Marker:   markerErr == nil,
		Missing:  statErr != nil,
		Info: &apiv1.MangaInfo{
			Description:    info.Description,
			Year:           zeroNil(info.Year),
			PublicationRun: zeroNil(info.PublicationRun),
			Genres:         orEmpty(info.Genres),
			Tags:           orEmpty(info.Tags),
		},
	}, nil
}

// ScanLibraryManga implements apiv1.StrictServerInterface: the library manga screen's
// scan on open.
func (a *API) ScanLibraryManga(ctx context.Context, request apiv1.ScanLibraryMangaRequestObject) (apiv1.ScanLibraryMangaResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Library.ScanManga(ctx, request.Id)
	if err != nil {
		if !errors.Is(err, core.ErrNotFound) {
			// the drive not mounted, a folder that can't be read
			err = unprocessable(err)
		}
		return nil, err
	}
	return apiv1.ScanLibraryManga200JSONResponse(res), nil
}

// GetLibraryLinks implements apiv1.StrictServerInterface.
func (a *API) GetLibraryLinks(ctx context.Context, request apiv1.GetLibraryLinksRequestObject) (apiv1.GetLibraryLinksResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	info, err := c.Library.Links(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	out := apiv1.GetLibraryLinks200JSONResponse{Info: core.LinkInfoOf(info), Picks: []core.LinkPick{}}
	for _, src := range client.MetadataSources {
		pick, ok, err := c.Library.LinkPick(ctx, request.Id, src.Code)
		if err != nil {
			return nil, err
		}
		if ok {
			out.Picks = append(out.Picks, core.LinkPickOf(pick))
		}
	}
	return out, nil
}

// GetLibrarySourceURL implements apiv1.StrictServerInterface.
func (a *API) GetLibrarySourceURL(ctx context.Context, request apiv1.GetLibrarySourceURLRequestObject) (apiv1.GetLibrarySourceURLResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	u, err := c.Library.SourceURL(ctx, request.Id, p.Provider, p.MangaId, deref(p.Refresh))
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibrarySourceURL200JSONResponse{Url: u}, nil
}

func toAPIDownload(d storage.Download) apiv1.Download {
	out := apiv1.Download{Path: d.Path, Provider: d.Provider, MangaId: d.MangaID, MangaTitle: d.MangaTitle,
		Volume: d.Volume, Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, Format: d.Format, Pages: d.Pages, Downloaded: d.Downloaded}
	if d.ChapterURL != "" {
		out.ChapterUrl = &d.ChapterURL
	}
	if d.TitleProvider != "" {
		out.TitleProvider, out.TitleMangaId = &d.TitleProvider, &d.TitleMangaID
	}
	if !d.TitleChanged.IsZero() {
		out.TitleChanged = &d.TitleChanged
	}
	if d.PageFormat != "" {
		out.PageFormat = &d.PageFormat
	}
	if d.Size > 0 {
		out.Size = &d.Size
	}
	return out
}

// ListLibraryChapters implements apiv1.StrictServerInterface.
func (a *API) ListLibraryChapters(ctx context.Context, request apiv1.ListLibraryChaptersRequestObject) (apiv1.ListLibraryChaptersResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	m, err := c.Library.Manga(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	chapters, _, err := core.LibraryChapters(ctx, c.Services, m.ID)
	if err != nil {
		return nil, err
	}
	out := apiv1.ListLibraryChapters200JSONResponse{}
	for _, state := range chapters {
		ch := apiv1.LibraryChapter{Download: toAPIDownload(state.Download)}
		if state.Read {
			ch.Reads, ch.LastRead = state.Reads.Count, optTime(state.Reads.Last)
		}
		if state.Next {
			ch.Next = new(true)
		}
		out = append(out, ch)
	}
	return out, nil
}

// ListDownloads implements apiv1.StrictServerInterface: newest first.
func (a *API) ListDownloads(ctx context.Context, request apiv1.ListDownloadsRequestObject) (apiv1.ListDownloadsResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	downloads, err := c.Env().Storage.Library().ListDownloads(deref(p.Provider), deref(p.MangaId))
	if err != nil {
		return nil, err
	}
	list := make([]apiv1.Download, 0, len(downloads))
	for _, d := range downloads {
		list = append(list, toAPIDownload(d))
	}
	sortNewest(list)
	return apiv1.ListDownloads200JSONResponse{Total: len(list), Downloads: orEmpty(page(list, p.Limit, p.Offset))}, nil
}

func sortNewest(list []apiv1.Download) {
	// stable: the same time keeps the library's order (by manga and chapter)
	slices.SortStableFunc(list, func(x, y apiv1.Download) int { return y.Downloaded.Compare(x.Downloaded) })
}

// ListDuplicates implements apiv1.StrictServerInterface.
func (a *API) ListDuplicates(ctx context.Context, _ apiv1.ListDuplicatesRequestObject) (apiv1.ListDuplicatesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	dups, err := c.Library.Duplicates(ctx)
	if err != nil {
		return nil, err
	}
	out := apiv1.ListDuplicates200JSONResponse{}
	for _, d := range dups {
		dup := apiv1.Duplicate{Source: string(d.ID), Id: d.Raw, Mangas: []apiv1.LibraryManga{}}
		for _, m := range d.Mangas {
			dup.Mangas = append(dup.Mangas, toAPILibraryManga(m.Manga, m.Watched))
		}
		out = append(out, dup)
	}
	return out, nil
}

// GetLibraryUpgrade implements apiv1.StrictServerInterface.
func (a *API) GetLibraryUpgrade(ctx context.Context, request apiv1.GetLibraryUpgradeRequestObject) (apiv1.GetLibraryUpgradeResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := c.Library.Upgrade(ctx, 0, deref(request.Params.Chapters))
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibraryUpgrade200JSONResponse(core.UpgradePlanOf(plan)), nil
}

// GetLibraryIDs implements apiv1.StrictServerInterface.
func (a *API) GetLibraryIDs(ctx context.Context, request apiv1.GetLibraryIDsRequestObject) (apiv1.GetLibraryIDsResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := c.Library.IDLookup(ctx, deref(request.Params.Manga), deref(request.Params.Provider))
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibraryIDs200JSONResponse(core.IDLookupPlanOf(plan)), nil
}

// GetLibraryMangaUpgrade implements apiv1.StrictServerInterface.
func (a *API) GetLibraryMangaUpgrade(ctx context.Context, request apiv1.GetLibraryMangaUpgradeRequestObject) (apiv1.GetLibraryMangaUpgradeResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	plan, err := c.Library.Upgrade(ctx, request.Id, true)
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibraryMangaUpgrade200JSONResponse(core.UpgradePlanOf(plan)), nil
}

// GetTrash implements apiv1.StrictServerInterface.
func (a *API) GetTrash(ctx context.Context, _ apiv1.GetTrashRequestObject) (apiv1.GetTrashResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	batches, err := c.Library.Trash(ctx)
	if err != nil {
		return nil, err
	}
	out := apiv1.GetTrash200JSONResponse{Batches: []apiv1.TrashBatch{}}
	for _, b := range batches {
		out.Batches = append(out.Batches, toAPITrash(b))
		out.Files += b.Files
		out.Size += b.Size
	}
	return out, nil
}

func toAPITrash(b library.TrashBatch) apiv1.TrashBatch {
	return apiv1.TrashBatch{Name: b.Name, Path: b.Path, Files: b.Files, Size: b.Size}
}

func toAPIOp(op storage.Op) apiv1.Op {
	out := apiv1.Op{Id: op.ID, Kind: op.Kind, Summary: op.Summary, Started: op.Started, Steps: op.Steps,
		Finished: optTime(op.Finished), Undone: optTime(op.Undone)}
	if op.Error != "" {
		out.Error = &op.Error
	}
	if op.Snapshot != "" {
		out.Snapshot = &op.Snapshot
	}
	if op.Interfered != "" {
		out.Interfered = &op.Interfered
	}
	if op.Origin != "" {
		out.Origin = &op.Origin
	}
	return out
}

// ListOps implements apiv1.StrictServerInterface.
func (a *API) ListOps(ctx context.Context, request apiv1.ListOpsRequestObject) (apiv1.ListOpsResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	ops, err := c.Journal.Ops(ctx, deref(request.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := apiv1.ListOps200JSONResponse{}
	for _, op := range ops {
		out = append(out, toAPIOp(op))
	}
	return out, nil
}

// MatchLibraryManga implements apiv1.StrictServerInterface: core's identity rule
// (Library.MangaFor).
func (a *API) MatchLibraryManga(ctx context.Context, request apiv1.MatchLibraryMangaRequestObject) (apiv1.MatchLibraryMangaResponseObject, error) {
	p := request.Params
	var ids []metadata.ID
	for _, s := range deref(p.Ids) {
		id, err := core.ParseMetadataIDParam(s)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	// the provider's name places its folder: the installed one's, else the id alone
	info := libmangal.ProviderInfo{ID: p.Provider}
	if l, err := a.installed(p.Provider); err == nil {
		info = l.Info()
	}
	m, found, err := c.Library.MangaFor(ctx, info, p.MangaId, ids)
	if err != nil {
		return nil, err
	}
	out := apiv1.LibraryMatch{Found: found}
	if found {
		watched, err := a.watchedMangas(ctx)
		if err != nil {
			return nil, err
		}
		lm := toAPILibraryManga(m, len(watched[m.ID]) != 0)
		out.Manga = &lm
	}
	return apiv1.MatchLibraryManga200JSONResponse(out), nil
}
