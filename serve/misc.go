package serve

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiconv"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// ListLogs implements apiv1.StrictServerInterface: the last limit entries (200 by
// default) of every file (or the one named), oldest first.
func (a *API) ListLogs(ctx context.Context, request apiv1.ListLogsRequestObject) (apiv1.ListLogsResponseObject, error) {
	p := request.Params
	q := core.LogQuery{Level: deref(p.Level), Grep: deref(p.Grep), Limit: deref(p.Limit)}
	if p.Limit == nil {
		q.Limit = 200
	}
	var err error
	if s := deref(p.Since); s != "" {
		if q.Since, err = parseSince(s); err != nil {
			return nil, badRequest("since: %w", err)
		}
	}
	if s := deref(p.Until); s != "" {
		if q.Until, err = parseSince(s); err != nil {
			return nil, badRequest("until: %w", err)
		}
	}
	if name := deref(p.File); name != "" {
		q.Files = []string{name}
	}
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	entries := []apiv1.LogEntry{}
	err = c.Logs.Entries(ctx, q, func(e log.Entry) error {
		entries = append(entries, toAPILog(e))
		return nil
	})
	if errors.Is(err, core.ErrNotFound) {
		return nil, fmt.Errorf("%w (see /api/v1/logs/files)", err)
	}
	if err != nil {
		return nil, fmt.Errorf("read logs: %w", err)
	}
	return apiv1.ListLogs200JSONResponse(entries), nil
}

// ListLogFiles implements apiv1.StrictServerInterface.
func (a *API) ListLogFiles(ctx context.Context, _ apiv1.ListLogFilesRequestObject) (apiv1.ListLogFilesResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	files, err := c.Logs.Files(ctx)
	if err != nil {
		return nil, err
	}
	out := apiv1.ListLogFiles200JSONResponse{}
	for _, f := range files {
		out = append(out, apiv1.LogFile{Name: f.Name, Path: f.Path, Size: f.Size, Modified: f.ModTime, Closed: f.Closed, Compressed: f.Compressed})
	}
	return out, nil
}

func toAPIManga(m mangadata.Manga) apiv1.Manga {
	info := m.Info()
	out := apiv1.Manga{Id: info.ID, Title: info.Title}
	for _, f := range []struct {
		v string
		p **string
	}{{info.URL, &out.Url}, {info.Cover, &out.Cover}, {info.Banner, &out.Banner}} {
		if f.v != "" {
			v := f.v
			*f.p = &v
		}
	}
	return out
}

// ListProviders implements apiv1.StrictServerInterface.
func (a *API) ListProviders(_ context.Context, _ apiv1.ListProvidersRequestObject) (apiv1.ListProvidersResponseObject, error) {
	// every one, core's List leaves out the disabled and hidden ones: the frontends need
	// their names (a hidden one's downloads, watches) and offer neither
	loaders, err := a.loaders()
	if err != nil {
		return nil, err
	}
	out := apiv1.ListProviders200JSONResponse{}
	for _, l := range loaders {
		out = append(out, apiconv.Provider(l.Info()))
	}
	return out, nil
}

// GetProviderInfo implements apiv1.StrictServerInterface.
func (a *API) GetProviderInfo(ctx context.Context, request apiv1.GetProviderInfoRequestObject) (apiv1.GetProviderInfoResponseObject, error) {
	info, err := core.NewProviders(a.loaders).Info(ctx, request.Provider)
	if err != nil {
		return nil, err
	}
	return apiv1.GetProviderInfo200JSONResponse(apiconv.Provider(info)), nil
}

// iconCache is how long the browser keeps a site's icon, or a cover of its.
const iconCache = "private, max-age=86400"

// GetProviderIcon implements apiv1.StrictServerInterface.
func (a *API) GetProviderIcon(ctx context.Context, request apiv1.GetProviderIconRequestObject) (apiv1.GetProviderIconResponseObject, error) {
	if a.Browser == nil {
		return nil, newAPIError(http.StatusServiceUnavailable, CodeUnavailable, "no image proxy here")
	}
	info, err := core.NewProviders(a.loaders).Info(ctx, request.Provider)
	if err != nil {
		return nil, err
	}
	data, contentType, err := a.Browser.Icon(ctx, info.Icon, info.Website)
	if err != nil {
		return nil, err
	}
	return apiv1.GetProviderIcon200ImageResponse{Body: bytes.NewReader(data), ContentType: contentType, ContentLength: int64(len(data)),
		Headers: apiv1.GetProviderIcon200ResponseHeaders{CacheControl: new(iconCache)}}, nil
}

// withClient runs fn with the provider's client.
func withClient[T any](ctx context.Context, a *API, provider string, fn func(*libmangal.Client) (T, error)) (T, error) {
	var zero T
	l, err := a.loader(provider)
	if err != nil {
		return zero, err
	}
	c, release, err := client.Hold(ctx, l)
	if err != nil {
		return zero, unprocessable(err)
	}
	defer release()
	return fn(c)
}

// SearchProvider implements apiv1.StrictServerInterface.
func (a *API) SearchProvider(ctx context.Context, request apiv1.SearchProviderRequestObject) (apiv1.SearchProviderResponseObject, error) {
	id, q := deref(request.Params.Id), deref(request.Params.Q)
	if id == "" && q == "" {
		return nil, badRequest("q or id is needed")
	}
	warnIDQuery(q)
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.SearchProviderResponseObject, error) {
		mangas, err := selector.Search(ctx, client.Searcher(c), id, q)
		if errors.Is(err, libmangal.ErrMangaByIDUnsupported) {
			return nil, unprocessable(err)
		}
		if err != nil {
			return nil, err
		}
		out := apiv1.SearchProvider200JSONResponse{}
		for _, m := range mangas {
			out = append(out, toAPIManga(m))
		}
		return out, nil
	})
}

// warnIDQuery logs a deprecated "mid:<id>" query.
func warnIDQuery(q string) {
	if id, ok := selector.IDQuery(q); ok {
		log.Warn(`search: "mid:" queries are deprecated, use id=%s`, id)
	}
}

// providerManga finds the provider's manga by its id (or a search of q, when the
// provider can't get one by id).
func providerManga(ctx context.Context, c *libmangal.Client, id, q string) (mangadata.Manga, error) {
	m, err := selector.Find(ctx, client.Searcher(c), id, q, "")
	if err != nil {
		return nil, providerError(err)
	}
	return m, nil
}

// providerError is a provider's error: a manga it doesn't have (any more) is a 404, the
// rest a 422 (rate limits stay 429s).
func providerError(err error) error {
	if _, limited := netutil.RetryAfterOf(err); limited || errors.Is(err, libmangal.ErrNotFound) {
		return err
	}
	return unprocessable(err)
}

// providerMangaInfo is what the provider tells about the manga (MangaDex: the description,
// genres, tags, status, dates), nil when it has no metadata.
func providerMangaInfo(m mangadata.Manga) *apiv1.MangaInfo {
	meta := m.Metadata()
	if meta == nil {
		return nil
	}
	out := &apiv1.MangaInfo{Description: strings.TrimSpace(meta.Description()), Genres: orEmpty(library.Trimmed(meta.Genres())), Tags: orEmpty(library.Trimmed(meta.Tags()))}
	setPublication(out, meta)
	return out
}

// setPublication sets the info's status, year and publication run from the metadata.
func setPublication(out *apiv1.MangaInfo, meta metadata.Metadata) {
	out.Status, out.Year, out.PublicationRun = nil, nil, nil
	if s := storage.PublicationStatus(meta.Status()); s != storage.PublicationUnknown {
		out.Status = new(apiv1.PublicationStatus(s))
	}
	if start := meta.StartDate(); start.Year != 0 {
		out.Year = &start.Year
		run := metadata.ToSeriesJSON(meta).PublicationRun
		// no end date: "- Present" only while it's still releasing (MangaDex has no end dates)
		if meta.EndDate().Year == 0 && meta.Status() != metadata.StatusReleasing {
			run = strings.TrimSuffix(run, " - Present")
		}
		out.PublicationRun = zeroNil(run)
	}
}

// boundPublication puts the status and dates of the manga's AniList binding in the info
// (MangaDex has no end dates, AniList does), cached; the provider's stay when it has none or
// AniList can't be had.
func boundPublication(ctx context.Context, c *libmangal.Client, info *apiv1.MangaInfo, bindings []storage.Binding) *apiv1.MangaInfo {
	// the default (or primary) AniList binding first, else the first one
	i := slices.IndexFunc(bindings, func(b storage.Binding) bool {
		return b.Source == metadata.IDCodeAnilist && (b.Default || b.Primary)
	})
	if i < 0 {
		i = slices.IndexFunc(bindings, func(b storage.Binding) bool { return b.Source == metadata.IDCodeAnilist })
	}
	if i < 0 {
		return info
	}
	meta, err := client.BoundMetadata(ctx, c, metadata.IDCodeAnilist, bindings[i].ID)
	if err != nil {
		log.Debug("provider manga dates: %s", err)
		return info
	}
	if meta.StartDate().Year == 0 && storage.PublicationStatus(meta.Status()) == storage.PublicationUnknown {
		return info
	}
	if info == nil {
		info = &apiv1.MangaInfo{Genres: []string{}, Tags: []string{}}
	}
	setPublication(info, meta)
	info.DatesFrom = new(client.SourceName(metadata.IDCodeAnilist))
	return info
}

// GetProviderManga implements apiv1.StrictServerInterface.
func (a *API) GetProviderManga(ctx context.Context, request apiv1.GetProviderMangaRequestObject) (apiv1.GetProviderMangaResponseObject, error) {
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.GetProviderMangaResponseObject, error) {
		m, err := providerManga(ctx, c, request.Params.MangaId, deref(request.Params.Q))
		if err != nil {
			return nil, err
		}
		provider, mangaID := c.Info().ID, m.Info().ID
		out := apiv1.GetProviderManga200JSONResponse{Provider: provider, Manga: toAPIManga(m), Info: providerMangaInfo(m)}
		svc, err := a.services(ctx)
		if err != nil {
			return nil, err
		}
		st := svc.Env().Storage
		bindings, err := st.Bindings().Get(provider, mangaID)
		if err != nil {
			return nil, err
		}
		out.Bindings = core.BindingsOf(bindings)
		out.Info = boundPublication(ctx, c, out.Info, bindings)
		watches, err := a.Manager().List(ctx)
		if err != nil {
			return nil, err
		}
		for _, w := range watches {
			if w.Provider == provider && w.MangaID == mangaID {
				out.Watch = &w.ID
			}
		}
		if key, err := svc.Env().Resolve(storage.TrackKey{Provider: provider, MangaID: mangaID}); err != nil {
			return nil, err
		} else if key.Manga != 0 {
			out.Library = &key.Manga
		}
		return out, nil
	})
}

// MatchProviderManga implements apiv1.StrictServerInterface.
func (a *API) MatchProviderManga(ctx context.Context, request apiv1.MatchProviderMangaRequestObject) (apiv1.MatchProviderMangaResponseObject, error) {
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.MatchProviderMangaResponseObject, error) {
		none := apiv1.MatchProviderManga200JSONResponse{}
		m, err := providerManga(ctx, c, request.Params.MangaId, "")
		if err != nil {
			return nil, err
		}
		svc, err := a.services(ctx)
		if err != nil {
			return nil, err
		}
		have, err := svc.Env().Storage.Bindings().Get(c.Info().ID, m.Info().ID)
		if err != nil || len(have) > 0 {
			return none, err
		}
		b, found, err := client.MatchBinding(ctx, c, m)
		if err != nil || !found {
			return none, err
		}
		return apiv1.MatchProviderManga200JSONResponse(core.BindingsOf([]storage.Binding{b})), nil
	})
}

// ListProviderMangaCovers implements apiv1.StrictServerInterface.
func (a *API) ListProviderMangaCovers(ctx context.Context, request apiv1.ListProviderMangaCoversRequestObject) (apiv1.ListProviderMangaCoversResponseObject, error) {
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.ListProviderMangaCoversResponseObject, error) {
		covers, err := c.MangaCoversContext(ctx, request.Params.MangaId)
		if errors.Is(err, libmangal.ErrMangaCoversUnsupported) {
			return nil, badRequest("%s", err)
		}
		if err != nil {
			return nil, providerError(err)
		}
		return append(apiv1.ListProviderMangaCovers200JSONResponse{}, covers...), nil
	})
}

// ListProviderChapters implements apiv1.StrictServerInterface.
func (a *API) ListProviderChapters(ctx context.Context, request apiv1.ListProviderChaptersRequestObject) (apiv1.ListProviderChaptersResponseObject, error) {
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.ListProviderChaptersResponseObject, error) {
		cached := deref(request.Params.Cached)
		lookup := ctx
		if cached {
			lookup = loader.Offline(ctx)
		}
		m, err := providerManga(lookup, c, request.Params.MangaId, deref(request.Params.Q))
		if cached && err != nil {
			return apiv1.ListProviderChapters204Response{}, nil
		}
		if err != nil {
			return nil, err
		}
		// the list every user shares for a few minutes, else asked of the site past its cache;
		// cached: else the provider's cached one, never asking the site
		var (
			chapters []mangadata.Chapter
			listed   client.Listing
			ok       bool
		)
		if cached {
			if chapters, listed, ok = client.KeptChapters(lookup, c, m); !ok {
				return apiv1.ListProviderChapters204Response{}, nil
			}
		} else if !deref(request.Params.Fresh) {
			var at time.Time
			if chapters, at, ok = client.ListedChapters(c, m.Info().ID); ok {
				listed = client.ListingOf(c, m.Info().ID, at)
			}
		}
		if !ok {
			if chapters, err = client.MangaChapters(libmangal.Fresh(ctx), c, m); err != nil {
				return nil, providerError(err)
			}
			listed = client.ListingOf(c, m.Info().ID, time.Now())
		}
		svc, err := a.services(ctx)
		if err != nil {
			return nil, err
		}
		files, err := svc.Library.ChapterFiles(ctx, core.ChapterFilesReq{Provider: c.Info(), MangaID: m.Info().ID, MetadataIDs: storage.MangaMetadataIDs(m)})
		if err != nil {
			return nil, err
		}
		headers := apiv1.ListProviderChapters200ResponseHeaders{Age: new(int(time.Since(listed.At).Seconds())), MangalCache: &listed.Cache}
		if !listed.Until.IsZero() {
			headers.MangalExpiresIn = new(max(0, int(time.Until(listed.Until).Seconds())))
		}
		key, err := svc.Env().Resolve(storage.TrackKey{Provider: c.Info().ID, MangaID: m.Info().ID})
		if err != nil {
			return nil, err
		}
		reading, err := readingAt(ctx, svc, key)
		if err != nil {
			return nil, err
		}
		// the library's volumes, for a manga in it
		lib := svc.Env().Storage.Library()
		lm, inLibrary, err := lib.MangaBySource(c.Info().ID, m.Info().ID)
		if err != nil {
			return nil, err
		}
		var tags storage.VolumeTags
		if inLibrary {
			downloads, err := lib.Downloads(lm.ID)
			if err != nil {
				return nil, err
			}
			if tags, err = lib.VolumeTags(lm.ID, downloads); err != nil {
				return nil, err
			}
		}
		out := apiv1.ListProviderChapters200JSONResponse{Body: []apiv1.ProviderChapter{}, Headers: headers}
		for i, state := range core.ProviderChapterStates(chapters, files) {
			info := chapters[i].Info()
			pc := apiv1.ProviderChapter{Volume: selector.PositionOf(chapters[i]).Volume, Number: info.Number, Title: info.Title, Reads: state.Reads.Count}
			pc.Reading = reading(pc.Volume, pc.Number, state.Reads)
			if inLibrary {
				pc.LibraryVolume = new(tags.In(pc.Number, pc.Volume))
			}
			if info.URL != "" {
				pc.Url = &info.URL
			}
			if info.Unavailable != "" {
				pc.Unavailable = &info.Unavailable
			}
			if info.ExternalURL != "" {
				pc.ExternalUrl = &info.ExternalURL
			}
			if state.Downloaded {
				pc.Downloaded, pc.Path = true, &state.Download.Path
				if state.Download.Size > 0 {
					pc.Size = &state.Download.Size
				}
			}
			if state.VolumeExtra {
				pc.VolumeExtra = new(true)
			}
			if state.VolumesRestart {
				pc.VolumesRestart = new(true)
			}
			if state.Next {
				pc.Next = new(true)
			}
			out.Body = append(out.Body, pc)
		}
		return out, nil
	})
}

// ListFormats implements apiv1.StrictServerInterface.
func (a *API) ListFormats(context.Context, apiv1.ListFormatsRequestObject) (apiv1.ListFormatsResponseObject, error) {
	out := apiv1.ListFormats200JSONResponse{}
	for _, f := range libmangal.FormatValues() {
		format := apiv1.Format{Name: f.String()}
		if ext := f.Extension(); ext != "" {
			format.Extension = &ext
		}
		out = append(out, format)
	}
	return out, nil
}

// ProxyImage implements apiv1.StrictServerInterface.
func (a *API) ProxyImage(ctx context.Context, request apiv1.ProxyImageRequestObject) (apiv1.ProxyImageResponseObject, error) {
	if a.Browser == nil {
		return nil, newAPIError(http.StatusServiceUnavailable, CodeUnavailable, "no image proxy here")
	}
	data, contentType, err := a.Browser.Image(ctx, request.Params.Url, deref(request.Params.Referer))
	if err != nil {
		return nil, err
	}
	return apiv1.ProxyImage200ImageResponse{Body: bytes.NewReader(data), ContentType: contentType, ContentLength: int64(len(data)),
		Headers: apiv1.ProxyImage200ResponseHeaders{CacheControl: new(iconCache)}}, nil
}

// ListBindings implements apiv1.StrictServerInterface.
func (a *API) ListBindings(ctx context.Context, request apiv1.ListBindingsRequestObject) (apiv1.ListBindingsResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := svc.Bindings.List(ctx, deref(request.Params.Provider), deref(request.Params.MangaId))
	if err != nil {
		return nil, err
	}
	return apiv1.ListBindings200JSONResponse(core.BindingsOf(list)), nil
}

// ListReadChapters implements apiv1.StrictServerInterface.
func (a *API) ListReadChapters(ctx context.Context, request apiv1.ListReadChaptersRequestObject) (apiv1.ListReadChaptersResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	reads, err := svc.History.ReadSet(ctx, storage.TrackKey{Manga: deref(p.LibraryManga), Provider: deref(p.Provider), MangaID: deref(p.MangaId)})
	if err != nil {
		return nil, err
	}
	out := apiv1.ListReadChapters200JSONResponse{}
	for _, n := range slices.Sorted(maps.Keys(reads)) {
		for _, r := range slices.SortedFunc(slices.Values(reads[n]), func(a, b storage.Read) int { return cmp.Compare(a.Volume, b.Volume) }) {
			out = append(out, apiconv.Read(r))
		}
	}
	return out, nil
}

// ListHistory implements apiv1.StrictServerInterface.
func (a *API) ListHistory(ctx context.Context, request apiv1.ListHistoryRequestObject) (apiv1.ListHistoryResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	p := request.Params
	reads, err := svc.History.List(ctx, "", deref(p.MangaId))
	if err != nil {
		return nil, err
	}
	list := make([]apiv1.Read, 0, len(reads))
	counts := filterCounts{}
	providers := map[string]bool{}
	for _, r := range reads {
		providers[r.Provider] = true
		if !counts.count([]filterCol{{"provider", []string{r.Provider},
			(p.Provider == nil || slices.Contains(*p.Provider, r.Provider)) && !slices.Contains(deref(p.HideProvider), r.Provider)}}) {
			continue
		}
		list = append(list, apiconv.Read(r))
	}
	err = sortBy(list, string(deref(p.Sort)), map[string]sortCol[apiv1.Read]{
		"manga":    textCol(func(r apiv1.Read) string { return r.MangaTitle }),
		"chapter":  numCol(func(r apiv1.Read) float32 { return r.Chapter }),
		"provider": textCol(func(r apiv1.Read) string { return r.Provider }),
		"times":    numCol(func(r apiv1.Read) int { return r.Count }),
		"last":     numCol(func(r apiv1.Read) int64 { return r.Last.UnixNano() }),
	})
	if err != nil {
		return nil, err
	}
	return apiv1.ListHistory200JSONResponse{Total: len(list), Reads: page(list, p.Limit, p.Offset),
		Providers: slices.Sorted(maps.Keys(providers)), Counts: (*apiv1.FilterCounts)(&counts)}, nil
}

// seesRisky is true for an admin: the risky keys (config.IsRisky) don't exist for anyone
// else, not even listed.
func seesRisky(ctx context.Context) bool {
	id, ok := identityOf(ctx)
	return ok && id.admin()
}

func noConfigKey(key string) error {
	return newAPIError(http.StatusNotFound, "not_found", "no config key %q", key)
}

// ListConfig implements apiv1.StrictServerInterface.
func (a *API) ListConfig(ctx context.Context, _ apiv1.ListConfigRequestObject) (apiv1.ListConfigResponseObject, error) {
	entries, err := core.NewConfig().List(ctx)
	if err != nil {
		return nil, err
	}
	admin := seesRisky(ctx)
	out := apiv1.ListConfig200JSONResponse{}
	for _, e := range entries {
		if e.Risky && !admin {
			continue
		}
		out = append(out, apiconv.Config(e))
	}
	return out, nil
}

// restartNeeded is config.RestartNeeded as the request may see it.
func restartNeeded(ctx context.Context) []string {
	keys := config.RestartNeeded()
	if seesRisky(ctx) {
		return keys
	}
	return slices.DeleteFunc(keys, config.IsRisky)
}

// SetConfig implements apiv1.StrictServerInterface: writes the key where it's stored.
// Only an admin (scope admin); secrets aren't set over HTTP.
func (a *API) SetConfig(ctx context.Context, request apiv1.SetConfigRequestObject) (apiv1.SetConfigResponseObject, error) {
	key := request.Key
	_, user := config.UserSettingOf(key)
	if !config.Exists(key) && !user {
		core.LoadProviderSettings()
	}
	if !user && (!config.Exists(key) || config.IsRisky(key) && !seesRisky(ctx)) {
		return nil, noConfigKey(key)
	}
	if config.IsSecret(key) {
		return nil, newAPIError(http.StatusForbidden, CodeForbidden, "%s isn't set over HTTP (it's set on the server's machine, or in the accounts)", key)
	}
	if config.MachineOnly(key) {
		return nil, newAPIError(http.StatusForbidden, CodeForbidden, "%s isn't set over HTTP: a program the server runs is set in its mangal.toml", key)
	}
	body := deref(request.Body)
	if body.Value == nil {
		return nil, badRequest("value is needed")
	}
	e, err := core.NewConfig().Set(ctx, key, body.Value)
	if errors.Is(err, core.ErrInvalid) {
		return nil, badRequest("%w", err)
	}
	if err != nil {
		return nil, err
	}
	log.Info("config %s = %v set through the API (applies: %s)", key, e.Value, e.Applies)
	return apiv1.SetConfig200JSONResponse(apiconv.Config(e)), nil
}

// SetMySetting implements apiv1.StrictServerInterface: one of the user's own settings
// (config.UserSettings), by anyone with the setting's permission; any other key isn't one.
func (a *API) SetMySetting(ctx context.Context, request apiv1.SetMySettingRequestObject) (apiv1.SetMySettingResponseObject, error) {
	s, ok := config.UserSettingOf(request.Key)
	if !ok {
		return nil, newAPIError(http.StatusNotFound, "not_found", "no user setting %q", request.Key)
	}
	if who, ok := identityOf(ctx); ok && !slices.Contains(who.Scopes, s.Perm) {
		return nil, newAPIError(http.StatusForbidden, "forbidden", "%s needs the %s permission", s.Key, s.Perm)
	}
	body := deref(request.Body)
	if body.Value == nil {
		return nil, badRequest("value is needed")
	}
	e, err := core.NewConfig().Set(ctx, request.Key, body.Value)
	if errors.Is(err, core.ErrInvalid) {
		return nil, badRequest("%w", err)
	}
	if err != nil {
		return nil, err
	}
	return apiv1.SetMySetting200JSONResponse(apiconv.Config(e)), nil
}

// GetMyUIPref implements apiv1.StrictServerInterface: the user's own, anyone may.
func (a *API) GetMyUIPref(ctx context.Context, request apiv1.GetMyUIPrefRequestObject) (apiv1.GetMyUIPrefResponseObject, error) {
	raw, err := core.UIPref(ctx, request.Key)
	if errors.Is(err, core.ErrInvalid) {
		return nil, badRequest("%w", err)
	}
	if err != nil {
		return nil, err
	}
	var value any
	if raw != nil {
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
	}
	return apiv1.GetMyUIPref200JSONResponse{Value: value}, nil
}

// SetMyUIPref implements apiv1.StrictServerInterface.
func (a *API) SetMyUIPref(ctx context.Context, request apiv1.SetMyUIPrefRequestObject) (apiv1.SetMyUIPrefResponseObject, error) {
	raw, err := json.Marshal(deref(request.Body).Value)
	if err != nil {
		return nil, badRequest("%w", err)
	}
	if err := core.SetUIPref(ctx, request.Key, raw); errors.Is(err, core.ErrInvalid) {
		return nil, badRequest("%w", err)
	} else if err != nil {
		return nil, err
	}
	return apiv1.SetMyUIPref204Response{}, nil
}

// ListMySearches implements apiv1.StrictServerInterface: the user's own, as their UI preferences.
func (a *API) ListMySearches(ctx context.Context, request apiv1.ListMySearchesRequestObject) (apiv1.ListMySearchesResponseObject, error) {
	list, err := core.RecentSearches(ctx, string(request.Kind))
	if err != nil {
		return nil, searchError(err)
	}
	return apiv1.ListMySearches200JSONResponse(orEmpty(list)), nil
}

// AddMySearch implements apiv1.StrictServerInterface.
func (a *API) AddMySearch(ctx context.Context, request apiv1.AddMySearchRequestObject) (apiv1.AddMySearchResponseObject, error) {
	if err := core.AddSearch(ctx, string(request.Kind), deref(request.Body).Query); err != nil {
		return nil, searchError(err)
	}
	return apiv1.AddMySearch204Response{}, nil
}

// RemoveMySearches implements apiv1.StrictServerInterface.
func (a *API) RemoveMySearches(ctx context.Context, request apiv1.RemoveMySearchesRequestObject) (apiv1.RemoveMySearchesResponseObject, error) {
	if err := core.RemoveSearches(ctx, string(request.Kind), request.Params.Q); err != nil {
		return nil, searchError(err)
	}
	return apiv1.RemoveMySearches204Response{}, nil
}

func searchError(err error) error {
	if errors.Is(err, core.ErrInvalid) {
		return badRequest("%w", err)
	}
	return err
}

// ListConfigHistory implements apiv1.StrictServerInterface.
func (a *API) ListConfigHistory(ctx context.Context, request apiv1.ListConfigHistoryRequestObject) (apiv1.ListConfigHistoryResponseObject, error) {
	key := deref(request.Params.Key)
	admin := seesRisky(ctx)
	if key != "" && config.IsRisky(key) && !admin {
		return apiv1.ListConfigHistory200JSONResponse{}, nil
	}
	changes, err := core.NewConfig().History(ctx, key, deref(request.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := apiv1.ListConfigHistory200JSONResponse{}
	for _, c := range changes {
		if !admin && config.IsRisky(c.Key) {
			continue
		}
		out = append(out, apiv1.ConfigChange{Id: c.ID, Key: c.Key, Old: c.Old, New: c.New, Who: c.Who, At: c.At})
	}
	return out, nil
}

// UndoConfigChange implements apiv1.StrictServerInterface.
func (a *API) UndoConfigChange(ctx context.Context, request apiv1.UndoConfigChangeRequestObject) (apiv1.UndoConfigChangeResponseObject, error) {
	cfg := core.NewConfig()
	// a risky key's change doesn't exist for anyone else (only an admin gets here anyway)
	changes, err := cfg.History(ctx, "", 0)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(changes, func(c core.ConfigChange) bool { return c.ID == request.Id })
	if i < 0 || config.IsRisky(changes[i].Key) && !seesRisky(ctx) {
		return nil, newAPIError(http.StatusNotFound, "not_found", "no settings change %d", request.Id)
	}
	e, err := cfg.Undo(ctx, request.Id)
	if errors.Is(err, core.ErrInvalid) {
		return nil, badRequest("%w", err)
	}
	if err != nil {
		return nil, err
	}
	log.Info("config %s set back to %v through the API (undo of change %d)", e.Key, e.Value, request.Id)
	return apiv1.UndoConfigChange200JSONResponse(apiconv.Config(e)), nil
}

// ListAccounts implements apiv1.StrictServerInterface.
func (a *API) ListAccounts(ctx context.Context, _ apiv1.ListAccountsRequestObject) (apiv1.ListAccountsResponseObject, error) {
	accounts, err := core.NewAccounts().List(ctx, core.AccountsOptions{Cached: true})
	if err != nil {
		return nil, err
	}
	list := apiv1.ListAccounts200JSONResponse{}
	for _, e := range accounts {
		acc := apiv1.Account{Service: e.Service, Status: e.Status, Checked: optTime(e.Checked), Expires: optTime(e.Expires)}
		for _, f := range []struct {
			v string
			p **string
		}{{e.Provider, &acc.Provider}, {e.User, &acc.User}, {e.URL, &acc.Url}, {e.Error, &acc.Error}} {
			if f.v != "" {
				v := f.v
				*f.p = &v
			}
		}
		if len(e.Details) != 0 {
			acc.Details = &e.Details
		}
		if e.StatusCode != "" {
			acc.StatusCode = &e.StatusCode
		}
		if len(e.DetailCodes) != 0 {
			codes := slices.Clone(e.DetailCodes)
			acc.DetailCodes = &codes
		}
		list = append(list, acc)
	}
	return list, nil
}
