package serve

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/spf13/afero"
)

// pageCache is how long the browser keeps a page or a cover.
const pageCache = "private, max-age=3600"

// GetLibraryCover implements apiv1.StrictServerInterface.
func (a *API) GetLibraryCover(ctx context.Context, request apiv1.GetLibraryCoverRequestObject) (apiv1.GetLibraryCoverResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	m, err := c.Library.Manga(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	fsys := c.Env().FS
	for _, name := range library.CoverFiles {
		p := filepath.Join(m.Path(), name)
		data, err := afero.ReadFile(fsys, p)
		if err != nil {
			continue
		}
		return apiv1.GetLibraryCover200ImageResponse{Body: bytes.NewReader(data), ContentType: mime.TypeByExtension(filepath.Ext(name)),
			ContentLength: int64(len(data)), Headers: apiv1.GetLibraryCover200ResponseHeaders{CacheControl: new(pageCache)}}, nil
	}
	return nil, newAPIError(http.StatusNotFound, watch.CodeNotFound, "%s has no cover", m.Title)
}

// libraryChapter is the downloaded chapter of the library manga at path, or its version
// (an id, when not nil): only a file the library recorded as the manga's is read.
func (a *API) libraryChapter(ctx context.Context, id int64, path string, version *int64) (*pages.Chapter, storage.Download, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, storage.Download{}, err
	}
	m, err := c.Library.Manga(ctx, id)
	if err != nil {
		return nil, storage.Download{}, err
	}
	downloads, err := c.Library.Downloads(ctx, m.ID)
	if err != nil {
		return nil, storage.Download{}, err
	}
	path = libraryPath(path)
	i := slices.IndexFunc(downloads, func(d storage.Download) bool { return d.Path == path })
	if i < 0 {
		return nil, storage.Download{}, newAPIError(http.StatusNotFound, watch.CodeNotFound, "%s has no chapter %q", m.Title, path)
	}
	if version != nil {
		list, err := c.Versions.List(ctx, m.ID)
		if err != nil {
			return nil, storage.Download{}, err
		}
		j := slices.IndexFunc(list.Versions, func(v storage.Version) bool { return v.ID == *version && v.Download == path })
		if j < 0 {
			return nil, storage.Download{}, newAPIError(http.StatusNotFound, watch.CodeNotFound, "chapter %q has no version %d", path, *version)
		}
		if v := list.Versions[j]; v.File != "" {
			path = library.VersionPath(m.Path(), v)
		}
	}
	ch, err := pages.Open(c.Env().FS, path)
	if err != nil {
		return nil, downloads[i], unprocessable(err)
	}
	return ch, downloads[i], nil
}

func toAPIPages(format string, list []pages.Page) apiv1.ChapterPages {
	out := apiv1.ChapterPages{Format: format, Pages: []apiv1.ChapterPage{}}
	for i, p := range list {
		page := apiv1.ChapterPage{Index: i, Name: new(p.Name), Size: new(p.Size), Type: new(p.Type())}
		if p.Width > 0 && p.Height > 0 {
			page.Width, page.Height = new(p.Width), new(p.Height)
		}
		out.Pages = append(out.Pages, page)
	}
	return out
}

// ListChapterPages implements apiv1.StrictServerInterface.
func (a *API) ListChapterPages(ctx context.Context, request apiv1.ListChapterPagesRequestObject) (apiv1.ListChapterPagesResponseObject, error) {
	ch, dl, err := a.libraryChapter(ctx, request.Id, request.Params.Path, request.Params.Version)
	if err != nil {
		return nil, err
	}
	ch.ReadDimensions()
	// the headers are read: the chapter info comes with them
	if c, err := a.services(ctx); err == nil && request.Params.Version == nil {
		c.NoteChapterInfo(ch)
	}
	out := toAPIPages(ch.Format.String(), ch.Pages)
	// the page URLs carry it: after a version switch the same path is another file
	if info, err := ch.FS.Stat(ch.Path); err == nil {
		out.Key = new(fmt.Sprintf("%x-%x-%.8s", info.Size(), info.ModTime().UnixNano(), dl.Hash))
	}
	if ch.Format == libmangal.FormatPDF {
		out.Pdf = new(true)
	}
	return apiv1.ListChapterPages200JSONResponse(out), nil
}

// GetChapterPage implements apiv1.StrictServerInterface.
func (a *API) GetChapterPage(ctx context.Context, request apiv1.GetChapterPageRequestObject) (apiv1.GetChapterPageResponseObject, error) {
	ch, _, err := a.libraryChapter(ctx, request.Id, request.Params.Path, request.Params.Version)
	if err != nil {
		return nil, err
	}
	r, p, err := ch.Read(request.Page)
	switch {
	case errors.Is(err, pages.ErrNotFound):
		return nil, newAPIError(http.StatusNotFound, watch.CodeNotFound, "no page %d (%d pages)", request.Page, len(ch.Pages))
	case errors.Is(err, pages.ErrNoPages):
		return nil, badRequest("%s", err)
	case err != nil:
		return nil, err
	}
	// the strict server copies the body, then closes nothing
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		return nil, fmt.Errorf("read page %d of %s: %w", request.Page, filepath.Base(ch.Path), err)
	}
	return apiv1.GetChapterPage200ImageResponse{Body: bytes.NewReader(data), ContentType: p.Type(), ContentLength: int64(len(data)),
		Headers: apiv1.GetChapterPage200ResponseHeaders{CacheControl: new(pageCache)}}, nil
}

// GetChapterFile implements apiv1.StrictServerInterface: the file streamed (a folder
// zipped on the way).
func (a *API) GetChapterFile(ctx context.Context, request apiv1.GetChapterFileRequestObject) (apiv1.GetChapterFileResponseObject, error) {
	ch, _, err := a.libraryChapter(ctx, request.Id, request.Params.Path, request.Params.Version)
	if err != nil {
		return nil, err
	}
	var size int64
	if ch.Format != libmangal.FormatImages {
		if info, err := ch.FS.Stat(ch.Path); err == nil {
			size = info.Size()
		}
	}
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(ch.WriteFile(pw)) }()
	disposition := "attachment"
	if deref(request.Params.Inline) {
		disposition = "inline"
	}
	disposition = mime.FormatMediaType(disposition, map[string]string{"filename": ch.FileName()})
	return apiv1.GetChapterFile200AsteriskResponse{Body: pr, ContentType: ch.ContentType(), ContentLength: size,
		Headers: apiv1.GetChapterFile200ResponseHeaders{ContentDisposition: &disposition}}, nil
}

// onlinePages keeps the pages of the providers' chapters read lately, so each page
// request doesn't list them again.
type onlinePages struct {
	mu      sync.Mutex
	entries map[string]onlineEntry
}

type onlineEntry struct {
	pages []mangadata.Page
	at    time.Time
}

const (
	onlinePagesKept = 32
	onlinePagesTTL  = 30 * time.Minute
)

func (o *onlinePages) get(key string) ([]mangadata.Page, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	e, ok := o.entries[key]
	if !ok || time.Since(e.at) > onlinePagesTTL {
		return nil, false
	}
	return e.pages, true
}

func (o *onlinePages) add(key string, list []mangadata.Page) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.entries == nil {
		o.entries = map[string]onlineEntry{}
	}
	for len(o.entries) >= onlinePagesKept {
		oldest := ""
		for k, e := range o.entries {
			if oldest == "" || e.at.Before(o.entries[oldest].at) {
				oldest = k
			}
		}
		delete(o.entries, oldest)
	}
	o.entries[key] = onlineEntry{pages: list, at: time.Now()}
}

func onlineKey(provider, mangaID string, volume *float32, chapter float32) string {
	v := "any"
	if volume != nil {
		v = fmt.Sprint(*volume)
	}
	return fmt.Sprintf("%s\x00%s\x00%s\x00%g", provider, mangaID, v, chapter)
}

// openOnline counts the chapter as read online by the request's user, who may be past
// serve.online.chapters_per_hour.
func (a *API) openOnline(ctx context.Context, provider, mangaID string, volume *float32, chapter float32) error {
	id, _ := identityOf(ctx)
	return a.limits.open(id.user(), onlineKey(provider, mangaID, volume, chapter), config.Serve.OnlineChapters.Current(), time.Now())
}

// fetchOnline waits for the request's user's turn to fetch from the sites; done ends it.
func (a *API) fetchOnline(ctx context.Context) (done func(), err error) {
	id, _ := identityOf(ctx)
	return a.limits.fetch(ctx, id.user(), config.Serve.OnlinePerUser.Current(), config.Serve.OnlineTotal.Current())
}

// providerPages are the pages of the provider's chapter, listed through the client c.
func (a *API) providerPages(ctx context.Context, c *libmangal.Client, mangaID string, volume *float32, chapter float32) ([]mangadata.Page, error) {
	key := onlineKey(c.Info().ID, mangaID, volume, chapter)
	if list, ok := a.online.get(key); ok {
		return list, nil
	}
	m, err := providerManga(ctx, c, mangaID, "")
	if err != nil {
		return nil, err
	}
	chapters, err := client.MangaChapters(ctx, c, m)
	if err != nil {
		return nil, unprocessable(err)
	}
	i := slices.IndexFunc(chapters, func(ch mangadata.Chapter) bool {
		return ch.Info().Number == chapter && (volume == nil || ch.Volume().Info().Number == *volume)
	})
	if i < 0 {
		return nil, newAPIError(http.StatusNotFound, watch.CodeNotFound, "%s has no chapter %g", m.Info().Title, chapter)
	}
	list, err := c.ChapterPagesContext(ctx, chapters[i])
	if err != nil {
		return nil, unprocessable(fmt.Errorf("get pages of %q: %w", chapters[i], err))
	}
	a.online.add(key, list)
	return list, nil
}

// ListProviderPages implements apiv1.StrictServerInterface.
func (a *API) ListProviderPages(ctx context.Context, request apiv1.ListProviderPagesRequestObject) (apiv1.ListProviderPagesResponseObject, error) {
	p := request.Params
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.ListProviderPagesResponseObject, error) {
		if err := a.openOnline(ctx, c.Info().ID, p.MangaId, p.Volume, p.Chapter); err != nil {
			return nil, err
		}
		done, err := a.fetchOnline(ctx)
		if err != nil {
			return nil, err
		}
		defer done()
		list, err := a.providerPages(ctx, c, p.MangaId, p.Volume, p.Chapter)
		if err != nil {
			return nil, err
		}
		out := apiv1.ChapterPages{Format: "ONLINE", Pages: []apiv1.ChapterPage{}}
		for i, pg := range list {
			out.Pages = append(out.Pages, apiv1.ChapterPage{Index: i, Name: new(fmt.Sprintf("%04d%s", i+1, pg.Extension()))})
		}
		return apiv1.ListProviderPages200JSONResponse(out), nil
	})
}

// GetProviderPage implements apiv1.StrictServerInterface: the page through the provider
// (its headers and rate limit), kept in the image proxy's cache.
func (a *API) GetProviderPage(ctx context.Context, request apiv1.GetProviderPageRequestObject) (apiv1.GetProviderPageResponseObject, error) {
	p := request.Params
	return withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.GetProviderPageResponseObject, error) {
		if err := a.openOnline(ctx, c.Info().ID, p.MangaId, p.Volume, p.Chapter); err != nil {
			return nil, err
		}
		key := "page\x00" + onlineKey(c.Info().ID, p.MangaId, p.Volume, p.Chapter) + fmt.Sprintf("\x00%d", request.Page)
		cached := web.UncachedImage
		if a.Browser != nil {
			cached = a.Browser.CachedImage
		}
		data, contentType, err := cached(key, func() ([]byte, error) {
			done, err := a.fetchOnline(ctx)
			if err != nil {
				return nil, err
			}
			defer done()
			list, err := a.providerPages(ctx, c, p.MangaId, p.Volume, p.Chapter)
			if err != nil {
				return nil, err
			}
			if request.Page >= len(list) {
				return nil, newAPIError(http.StatusNotFound, watch.CodeNotFound, "no page %d (%d pages)", request.Page, len(list))
			}
			page, err := c.DownloadPageContext(ctx, list[request.Page])
			if err != nil {
				return nil, unprocessable(fmt.Errorf("get page %d: %w", request.Page+1, err))
			}
			return page.Image(), nil
		})
		if err != nil {
			return nil, err
		}
		return apiv1.GetProviderPage200ImageResponse{Body: bytes.NewReader(data), ContentType: contentType, ContentLength: int64(len(data)),
			Headers: apiv1.GetProviderPage200ResponseHeaders{CacheControl: new(pageCache)}}, nil
	})
}

// trackRead is client.TrackRead, swapped in tests.
var trackRead, defaultTrackRead = client.TrackRead, client.TrackRead

// RecordRead implements apiv1.StrictServerInterface.
func (a *API) RecordRead(ctx context.Context, request apiv1.RecordReadRequestObject) (apiv1.RecordReadResponseObject, error) {
	b := deref(request.Body)
	provider, mangaID := deref(b.Provider), deref(b.MangaId)
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	key, err := svc.Env().Resolve(storage.TrackKey{Manga: deref(b.LibraryManga), Provider: provider, MangaID: mangaID})
	if err != nil {
		return nil, err
	}
	if key.Manga != 0 {
		if _, err := svc.Library.Manga(ctx, key.Manga); err != nil {
			return nil, err
		}
	}
	a.readAhead(ctx, svc, key.Manga, selector.Position{Volume: deref(b.Volume), Number: b.Chapter})
	out := apiv1.RecordRead200JSONResponse{Synced: []string{}}
	if !client.UserSetting(core.HistoryUser(ctx), config.UserReadLocal) {
		out.Note = new("your read.history.local is off")
	} else {
		title := cmp.Or(deref(b.MangaTitle), mangaID)
		err := svc.Env().Storage.History().Of(core.HistoryUser(ctx)).Record(storage.Read{Provider: provider, MangaID: mangaID, MangaTitle: title,
			Volume: deref(b.Volume), Chapter: b.Chapter, ChapterTitle: deref(b.ChapterTitle), ChapterURL: deref(b.ChapterUrl),
			LibraryManga: key.Manga, Last: time.Now()})
		if err != nil {
			return nil, err
		}
		out.Recorded = true
	}
	if b.Sync == nil || *b.Sync {
		synced, err := trackRead(ctx, svc.Env().Storage, core.HistoryUser(ctx), key, b.Chapter, time.Now())
		out.Synced = append(out.Synced, synced...)
		if err != nil {
			out.Error = new(err.Error())
		}
	}
	log.Info("read %s chapter %g (from %s %q) through the API%s", key, b.Chapter, provider, mangaID, syncedNote(out.Synced))
	return out, nil
}

// MarkReads implements apiv1.StrictServerInterface.
func (a *API) MarkReads(ctx context.Context, request apiv1.MarkReadsRequestObject) (apiv1.MarkReadsResponseObject, error) {
	b := deref(request.Body)
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	req := core.MarkReadReq{LibraryManga: deref(b.LibraryManga), Provider: deref(b.Provider), MangaID: deref(b.MangaId), Chapters: b.Chapters,
		Unread: deref(b.Unread), NoSync: b.Sync != nil && !*b.Sync}
	m, err := svc.History.Mark(ctx, req)
	if err != nil {
		return nil, err
	}
	verb := "read"
	if req.Unread {
		verb = "unread"
	}
	log.Info("marked %d chapters %s (%s of %s %q, library manga %d) through the API%s", m.Changed, verb, req.Chapters, req.Provider, req.MangaID, req.LibraryManga, syncedNote(m.Synced))
	out := apiv1.MarkReads200JSONResponse{Chapters: m.Chapters, Changed: m.Changed, Synced: m.Synced}
	if out.Synced == nil {
		out.Synced = []string{}
	}
	if m.Error != "" {
		out.Error = &m.Error
	}
	return out, nil
}

func syncedNote(synced []string) string {
	if len(synced) == 0 {
		return ""
	}
	return " (synced to " + strings.Join(synced, ", ") + ")"
}

// positionKey is the manga, volume (0: none) and chapter of the web reader's chapter key:
// lib:<manga>:<path> (a library manga's file), or <provider>:<manga>:<volume>:<chapter>
// (read online; its library manga's chapter when the library has it).
func positionKey(svc *core.Core, key string) (storage.TrackKey, float32, float32, error) {
	if rest, ok := strings.CutPrefix(key, "lib:"); ok {
		id, path, _ := strings.Cut(rest, ":")
		manga, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return storage.TrackKey{}, 0, 0, badRequest("chapter %q: not a library manga", key)
		}
		downloads, err := svc.Env().Storage.Library().Downloads(manga)
		if err != nil {
			return storage.TrackKey{}, 0, 0, err
		}
		path = libraryPath(path)
		i := slices.IndexFunc(downloads, func(d storage.Download) bool { return d.Path == path })
		if i < 0 {
			return storage.TrackKey{}, 0, 0, newAPIError(http.StatusNotFound, watch.CodeNotFound, "chapter %q isn't in library manga %d", path, manga)
		}
		return storage.TrackKey{Manga: manga}, downloads[i].Volume, downloads[i].Chapter, nil
	}
	provider, rest, _ := strings.Cut(key, ":")
	i := strings.LastIndex(rest, ":")
	j := strings.LastIndex(rest[:max(i, 0)], ":")
	if i < 0 || j <= 0 || provider == "" {
		return storage.TrackKey{}, 0, 0, badRequest("chapter %q: not a reader chapter key", key)
	}
	n, err := strconv.ParseFloat(rest[i+1:], 32)
	var v float64
	if err == nil && rest[j+1:i] != "" {
		v, err = strconv.ParseFloat(rest[j+1:i], 32)
	}
	if err != nil {
		return storage.TrackKey{}, 0, 0, badRequest("chapter %q: %s", key, err)
	}
	k, err := svc.Env().Resolve(storage.TrackKey{Provider: provider, MangaID: rest[:j]})
	return k, float32(v), float32(n), err
}

// readingAt answers where each chapter of the manga was left, nil for one not half read.
func readingAt(ctx context.Context, svc *core.Core, key storage.TrackKey) (func(volume, chapter float32, read storage.Read) *apiv1.Reading, error) {
	positions, err := storage.ReaderPositions{DB: svc.Env().Storage.Data, User: core.HistoryUser(ctx)}.Of(key)
	if err != nil {
		return nil, err
	}
	return func(volume, chapter float32, read storage.Read) *apiv1.Reading {
		p, ok := core.ReadingAt(positions, volume, chapter, read)
		if !ok {
			return nil
		}
		out := &apiv1.Reading{Page: p.Page + 1}
		if p.Pages != 0 {
			out.Pages = &p.Pages
		}
		return out
	}, nil
}

func (a *API) GetReaderPosition(ctx context.Context, request apiv1.GetReaderPositionRequestObject) (apiv1.GetReaderPositionResponseObject, error) {
	if request.Params.Chapter == "" {
		return nil, badRequest("chapter is needed")
	}
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	key, volume, chapter, err := positionKey(svc, request.Params.Chapter)
	if err != nil {
		return nil, err
	}
	pos, found, err := storage.ReaderPositions{DB: svc.Env().Storage.Data, User: core.HistoryUser(ctx)}.Get(key, volume, chapter)
	if err != nil {
		return nil, err
	}
	out := apiv1.GetReaderPosition200JSONResponse{Chapter: request.Params.Chapter, Found: new(found)}
	if found {
		out.Page, out.Updated = pos.Page, new(pos.Updated)
	}
	return out, nil
}

func (a *API) PutReaderPosition(ctx context.Context, request apiv1.PutReaderPositionRequestObject) (apiv1.PutReaderPositionResponseObject, error) {
	b := deref(request.Body)
	if b.Chapter == "" || b.Page < 0 || deref(b.Pages) < 0 {
		return nil, badRequest("chapter and a page (0 or more) are needed")
	}
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	key, volume, chapter, err := positionKey(svc, b.Chapter)
	if err != nil {
		return nil, err
	}
	positions := storage.ReaderPositions{DB: svc.Env().Storage.Data, User: core.HistoryUser(ctx)}
	if err := positions.Set(storage.ReaderPosition{Manga: key, Volume: volume, Chapter: chapter, Page: b.Page, Pages: deref(b.Pages), Updated: deref(b.Updated)}); err != nil {
		return nil, err
	}
	pos, _, err := positions.Get(key, volume, chapter)
	if err != nil {
		return nil, err
	}
	a.readAhead(ctx, svc, key.Manga, selector.Position{Volume: volume, Number: chapter})
	return apiv1.PutReaderPosition200JSONResponse{Chapter: b.Chapter, Page: pos.Page, Updated: new(pos.Updated), Found: new(true)}, nil
}

// GetLibraryMangaZip implements apiv1.StrictServerInterface: the manga's downloaded
// chapters streamed as one stored zip (the files are compressed already), a folder of
// images as a zip inside. Chapters whose file is gone are left out.
func (a *API) GetLibraryMangaZip(ctx context.Context, request apiv1.GetLibraryMangaZipRequestObject) (apiv1.GetLibraryMangaZipResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	m, err := c.Library.Manga(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	downloads, err := c.Library.Downloads(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	fsys := c.Env().FS
	var chapters []*pages.Chapter
	for _, d := range downloads {
		ch, err := pages.Open(fsys, d.Path)
		if err != nil {
			continue
		}
		chapters = append(chapters, ch)
	}
	if len(chapters) == 0 {
		return nil, newAPIError(http.StatusNotFound, watch.CodeNotFound, "%s has no downloaded chapters", m.Title)
	}
	id, _ := identityOf(ctx)
	release, err := a.zips.take(id.user(), config.Serve.ZipPerUser.Current(), config.Serve.ZipTotal.Current())
	if err != nil {
		return nil, err
	}
	if deref(request.Params.Check) {
		release()
		return apiv1.GetLibraryMangaZip204Response{}, nil
	}
	root := m.Path()
	pr, pw := io.Pipe()
	w := newZipWriter(ctx, pw, config.Serve.ZipRate.Current())
	log.Info("zip of %q (%d) for %s: %d chapters", m.Title, m.ID, id, len(chapters))
	start := time.Now()
	// the copy to the client closes pr when it ends (a disconnect too), and ctx ends with
	// the request: either ends the writes, then the slot is free
	go func() {
		defer release()
		err := writeMangaZip(ctx, w, root, chapters)
		pw.CloseWithError(err)
		took := time.Since(start).Round(time.Millisecond)
		if err != nil {
			log.Warn("zip of %q (%d) for %s ended after %s in %s: %s", m.Title, m.ID, id, zipSize(w.n), took, err)
			return
		}
		log.Info("zip of %q (%d) for %s done: %s in %s", m.Title, m.ID, id, zipSize(w.n), took)
	}()
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(root) + ".zip"})
	return apiv1.GetLibraryMangaZip200ApplicationzipResponse{Body: pr, Headers: apiv1.GetLibraryMangaZip200ResponseHeaders{ContentDisposition: &disposition}}, nil
}

// writeMangaZip writes the chapters to w as a zip, each under its path from root.
func writeMangaZip(ctx context.Context, w io.Writer, root string, chapters []*pages.Chapter) error {
	zw := zip.NewWriter(w)
	names := map[string]bool{}
	for _, ch := range chapters {
		if err := ctx.Err(); err != nil {
			return err
		}
		name, err := filepath.Rel(root, ch.Path)
		if err != nil || strings.HasPrefix(name, "..") {
			name = filepath.Base(ch.Path)
		}
		if ch.Format == libmangal.FormatImages {
			name += ".zip"
		}
		name = filepath.ToSlash(name)
		// two downloads of one file
		if names[name] {
			continue
		}
		names[name] = true
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		if info, err := ch.FS.Stat(ch.Path); err == nil {
			header.Modified = info.ModTime()
		}
		out, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		if err := ch.WriteFile(out); err != nil {
			return fmt.Errorf("zip %s: %w", name, err)
		}
	}
	return zw.Close()
}

func localUser() string {
	user, _ := core.LocalUser()
	return user
}
