package serve

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	lmlogger "github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/spf13/afero"
)

// a png's first bytes, enough for the content sniffing
var pngData = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

// newReaderServer is a server whose library has One-Punch Man's chapter 1 as a cbz, 2 as
// a folder and 3 as a pdf, a cover, and the reader's provider "reader".
func newReaderServer(t *testing.T) (*testServer, afero.Fs) {
	s := newTestServer(t, "")
	fsys := afero.NewMemMapFs()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"0002.png", "0001.png"} {
		w, _ := zw.Create(name)
		w.Write(pngData)
	}
	zw.Close()
	afero.WriteFile(fsys, "/lib/One-Punch Man/1.cbz", buf.Bytes(), 0o644)
	afero.WriteFile(fsys, "/lib/One-Punch Man/2/0001.png", pngData, 0o644)
	afero.WriteFile(fsys, "/lib/One-Punch Man/3.pdf", []byte("%PDF-1.4"), 0o644)
	afero.WriteFile(fsys, "/lib/One-Punch Man/cover.jpg", []byte("\xff\xd8\xff"), 0o644)
	for _, d := range []storage.Download{
		{Path: "/lib/One-Punch Man/1.cbz", Chapter: 1, Format: "CBZ"},
		{Path: "/lib/One-Punch Man/2", Chapter: 2, Format: "IMAGES"},
		{Path: "/lib/One-Punch Man/3.pdf", Chapter: 3, Format: "PDF"},
	} {
		d.Provider, d.MangaID, d.MangaTitle = "fake", "opm", "One-Punch Man"
		if err := s.src.library.RecordDownload("/lib", "One-Punch Man", d); err != nil {
			t.Fatal(err)
		}
	}
	s.api.Core = func(m watch.Manager) (*core.Core, error) {
		return core.New(context.Background(), core.Env{
			Storage: storage.Storage{Data: s.src.library.DB},
			FS:      fsys,
			Root:    func() string { return "/lib" },
			Modes:   func() library.Modes { return library.DefaultModes },
			Loaders: func() ([]libmangal.ProviderLoader, error) {
				return []libmangal.ProviderLoader{readerLoader{}}, nil
			},
			Watches:          func(context.Context) (watch.Manager, error) { return m, nil },
			ProviderChapters: readerChapters,
		})
	}
	return s, fsys
}

// readerChapters are the reader provider's chapters, as core's ProviderChapters.
func readerChapters(ctx context.Context, _, id, query, sel string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
	c, release, err := client.Hold(ctx, readerLoader{})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	manga, err := selector.Find(ctx, client.Searcher(c), id, query, sel)
	var chapters []mangadata.Chapter
	if err == nil {
		chapters, err = client.MangaChapters(ctx, c, manga)
	}
	if err != nil {
		release()
		return nil, nil, nil, nil, err
	}
	return c, manga, chapters, release, nil
}

func (s *testServer) get(t *testing.T, path string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := http.Get(s.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

// TestV1ReaderLibrary: the pages of a cbz and a folder, a pdf read whole, the file to
// download, the cover; only the manga's downloads are read.
func TestV1ReaderLibrary(t *testing.T) {
	s, _ := newReaderServer(t)
	q := func(p string) string { return "?path=" + url.QueryEscape(p) }

	var pages apiv1.ChapterPages
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/pages"+q("/lib/One-Punch Man/1.cbz"), "", &pages); code != http.StatusOK ||
		pages.Format != "CBZ" || len(pages.Pages) != 2 || *pages.Pages[0].Name != "0001.png" || pages.Pdf != nil {
		t.Fatalf("cbz pages %d %+v", code, pages)
	}
	code, h, body := s.get(t, "/api/v1/library/mangas/1/pages/1"+q("/lib/One-Punch Man/1.cbz"))
	if code != http.StatusOK || h.Get("Content-Type") != "image/png" || !bytes.Equal(body, pngData) || h.Get("Cache-Control") == "" {
		t.Errorf("cbz page %d %v", code, h)
	}
	if code, _, _ := s.get(t, "/api/v1/library/mangas/1/pages/2"+q("/lib/One-Punch Man/1.cbz")); code != http.StatusNotFound {
		t.Errorf("past the last page %d", code)
	}
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/pages"+q("/lib/One-Punch Man/2"), "", &pages); code != http.StatusOK ||
		pages.Format != "Images" || len(pages.Pages) != 1 {
		t.Errorf("folder pages %d %+v", code, pages)
	}
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/pages"+q("/lib/One-Punch Man/3.pdf"), "", &pages); code != http.StatusOK ||
		pages.Pdf == nil || !*pages.Pdf || len(pages.Pages) != 0 {
		t.Errorf("pdf pages %d %+v", code, pages)
	}
	code, h, body = s.get(t, "/api/v1/library/mangas/1/file"+q("/lib/One-Punch Man/3.pdf")+"&inline=1")
	if code != http.StatusOK || h.Get("Content-Type") != "application/pdf" || string(body) != "%PDF-1.4" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Errorf("pdf file %d %v %q", code, h, body)
	}
	code, h, body = s.get(t, "/api/v1/library/mangas/1/file"+q("/lib/One-Punch Man/2"))
	if code != http.StatusOK || h.Get("Content-Type") != "application/zip" || !strings.Contains(h.Get("Content-Disposition"), "filename=2.zip") {
		t.Errorf("folder file %d %v", code, h)
	}
	if r, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil || len(r.File) != 1 {
		t.Errorf("folder zip: %v", err)
	}
	// not a download of the manga
	for _, p := range []string{"/etc/passwd", "/lib/One-Punch Man/cover.jpg", "/lib/One-Punch Man/../One-Punch Man/1.cbz"} {
		if code, _, _ := s.get(t, "/api/v1/library/mangas/1/pages/0"+q(p)); code != http.StatusNotFound {
			t.Errorf("%s: %d", p, code)
		}
		if code, _, _ := s.get(t, "/api/v1/library/mangas/1/file"+q(p)); code != http.StatusNotFound {
			t.Errorf("%s file: %d", p, code)
		}
	}
	if code, _, _ := s.get(t, "/api/v1/library/mangas/1/pages"); code != http.StatusBadRequest {
		t.Errorf("no path: %d", code)
	}
	code, h, _ = s.get(t, "/api/v1/library/mangas/1/cover")
	if code != http.StatusOK || h.Get("Content-Type") != "image/jpeg" {
		t.Errorf("cover %d %v", code, h)
	}
	if code, _, _ := s.get(t, "/api/v1/library/mangas/9/cover"); code != http.StatusNotFound {
		t.Errorf("no manga's cover %d", code)
	}
}

// TestV1ReaderVersions: after another version is made the chapter's, its pages are read
// at the same path under another key (the page URLs' v); a version not in use is read by
// its id without switching
func TestV1ReaderVersions(t *testing.T) {
	s, fsys := newReaderServer(t)
	q := func(p string) string { return "?path=" + url.QueryEscape(p) }
	path := "/lib/One-Punch Man/1.cbz"
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"0001.png", "0002.png", "0003.png"} {
		w, _ := zw.Create(name)
		w.Write(pngData)
	}
	zw.Close()
	afero.WriteFile(fsys, "/lib/One-Punch Man/.versions/1-aa.cbz", buf.Bytes(), 0o644)
	lib := s.src.library
	orig, err := lib.AddVersion(storage.Version{Download: path, Kind: storage.VersionOriginal, Provider: "fake", Format: "CBZ", Pages: 2, Created: time.Unix(1, 0), Active: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := lib.AddVersion(storage.Version{Download: path, File: "1-aa.cbz", Kind: storage.VersionProvider, Provider: "q", Format: "CBZ", Pages: 3, Created: time.Unix(2, 0)})
	if err != nil {
		t.Fatal(err)
	}
	pagesOf := func(query string) apiv1.ChapterPages {
		t.Helper()
		var pages apiv1.ChapterPages
		if code := s.call(t, "GET", "/api/v1/library/mangas/1/pages"+q(path)+query, "", &pages); code != http.StatusOK || pages.Key == nil {
			t.Fatalf("pages%s: %d %+v", query, code, pages)
		}
		return pages
	}
	before := pagesOf("")
	if len(before.Pages) != 2 {
		t.Fatalf("chapter %+v", before)
	}
	if got := pagesOf(fmt.Sprintf("&version=%d", other.ID)); len(got.Pages) != 3 {
		t.Errorf("the other version read %d pages", len(got.Pages))
	}
	if code, _, body := s.get(t, "/api/v1/library/mangas/1/file"+q(path)+fmt.Sprintf("&version=%d", other.ID)); code != http.StatusOK || !bytes.Equal(body, buf.Bytes()) {
		t.Errorf("the other version's file %d", code)
	}

	var plan apiv1.ChangeResponse
	body := fmt.Sprintf(`{"version":%d}`, other.ID)
	if code := s.call(t, "POST", "/api/v1/library/mangas/1/versions/use", body, &plan); code != http.StatusOK || plan.Plan == nil {
		t.Fatalf("plan %d %+v", code, plan)
	}
	body = fmt.Sprintf(`{"version":%d,"expect":%q}`, other.ID, plan.Plan.Hash)
	if code := s.call(t, "POST", "/api/v1/library/mangas/1/versions/use?apply=1", body, &plan); code != http.StatusOK || !plan.Applied {
		t.Fatalf("apply %d %+v", code, plan)
	}
	after := pagesOf("")
	if len(after.Pages) != 3 || *after.Key == *before.Key {
		t.Errorf("after the switch: %d pages, key %s (was %s)", len(after.Pages), *after.Key, *before.Key)
	}
	if got := pagesOf(fmt.Sprintf("&version=%d", orig.ID)); len(got.Pages) != 2 {
		t.Errorf("the original read %d pages", len(got.Pages))
	}
}

// TestV1ReaderOnline: a provider's chapter's pages, through the provider.
func TestV1ReaderOnline(t *testing.T) {
	s, _ := newReaderServer(t)
	var pages apiv1.ChapterPages
	if code := s.call(t, "GET", "/api/v1/providers/reader/pages?manga_id=m&chapter=2", "", &pages); code != http.StatusOK ||
		pages.Format != "ONLINE" || len(pages.Pages) != 3 {
		t.Fatalf("pages %d %+v", code, pages)
	}
	code, h, body := s.get(t, "/api/v1/providers/reader/pages/2?manga_id=m&chapter=2")
	if code != http.StatusOK || h.Get("Content-Type") != "image/png" || !bytes.Equal(body, pngData) {
		t.Errorf("page %d %v", code, h)
	}
	if code, _, _ := s.get(t, "/api/v1/providers/reader/pages/3?manga_id=m&chapter=2"); code != http.StatusNotFound {
		t.Errorf("past the end %d", code)
	}
	if code, _, _ := s.get(t, "/api/v1/providers/reader/pages?manga_id=m&chapter=9"); code != http.StatusNotFound {
		t.Errorf("no chapter %d", code)
	}
	if code, _, _ := s.get(t, "/api/v1/providers/reader/pages?manga_id=m&chapter=1&volume=7"); code != http.StatusNotFound {
		t.Errorf("no such volume %d", code)
	}
}

// TestV1RecordRead: a read goes to the history with its library manga, its tracking
// counts it (client.TrackRead); a read scope isn't enough.
func TestV1RecordRead(t *testing.T) {
	s, _ := newReaderServer(t)
	if err := s.src.library.RememberMangaDir("/lib", "One-Punch Man", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{{Code: metadata.IDCodeAnilist, Raw: "21087"}}}); err != nil {
		t.Fatal(err)
	}
	gotManga := int64(-1)
	var gotKey storage.TrackKey
	var gotChapter float32
	trackRead = func(_ context.Context, _ storage.Storage, _ string, key storage.TrackKey, chapter float32, _ time.Time) ([]string, error) {
		gotKey, gotManga, gotChapter = key, key.Manga, chapter
		return []string{"AniList"}, nil
	}
	t.Cleanup(func() { trackRead = defaultTrackRead })
	var out apiv1.ReadResponse
	if code := s.call(t, "POST", "/api/v1/reads", `{"provider":"fake","manga_id":"opm","manga_title":"One-Punch Man","chapter":2,"chapter_title":"Two"}`, &out); code != http.StatusOK ||
		!out.Recorded || len(out.Synced) != 1 {
		t.Fatalf("read %d %+v", code, out)
	}
	if gotChapter != 2 || gotManga != 1 {
		t.Errorf("synced %v %v", gotChapter, gotManga)
	}
	reads, err := storage.History{DB: s.src.library.DB}.Of(localUser()).List("fake", "opm")
	if err != nil || len(reads) != 1 || reads[0].LibraryManga != 1 || reads[0].ChapterTitle != "Two" {
		t.Fatalf("history %v %+v", err, reads)
	}
	gotManga = -1
	if code := s.call(t, "POST", "/api/v1/reads", `{"provider":"fake","manga_id":"opm","chapter":2,"sync":false}`, &out); code != http.StatusOK || len(out.Synced) != 0 || gotManga != -1 {
		t.Errorf("no sync %d %+v", code, out)
	}
	if reads, _ := (storage.History{DB: s.src.library.DB}).Of(localUser()).List("fake", "opm"); len(reads) != 1 || reads[0].Count != 2 {
		t.Errorf("reads %+v", reads)
	}
	// an adopted folder's chapter without a provider manga: the library manga's read
	gotManga = -1
	if code := s.call(t, "POST", "/api/v1/reads", `{"chapter":3,"library_manga":1}`, &out); code != http.StatusOK ||
		!out.Recorded || out.Note != nil || gotManga != 1 {
		t.Errorf("scanned %d %+v %v", code, out, gotManga)
	}
	if set, _ := (storage.History{DB: s.src.library.DB}).Of(localUser()).ReadSet(storage.TrackKey{Manga: 1}); len(set) != 2 || set[3][0].Count != 1 {
		t.Errorf("library manga's reads %+v", set)
	}
	// a manga outside the library: tracked by its source
	if code := s.call(t, "POST", "/api/v1/reads", `{"provider":"fake","manga_id":"other","chapter":4}`, &out); code != http.StatusOK ||
		!out.Recorded || gotKey != (storage.TrackKey{Provider: "fake", MangaID: "other"}) {
		t.Errorf("outside the library %d %+v %+v", code, out, gotKey)
	}
	var e ErrorResponse
	if code := s.call(t, "POST", "/api/v1/reads", `{"provider":"fake","chapter":2}`, &e); code != http.StatusBadRequest {
		t.Errorf("no manga %d %+v", code, e)
	}
}

// readerLoader is a provider with one manga "m" of 2 chapters in volume 1, 3 pages each.
type readerLoader struct{}

func (readerLoader) String() string { return "reader" }
func (readerLoader) Info() libmangal.ProviderInfo {
	return libmangal.ProviderInfo{ID: "reader", Name: "reader", Version: "1.0.0"}
}
func (readerLoader) Load(context.Context) (libmangal.Provider, error) { return readerProvider{}, nil }

type readerProvider struct{}

// readerFresh is whether the last chapters were asked for under libmangal.Fresh,
// readerOffline under loader.Offline; readerLists counts the chapter lists asked.
var (
	readerFresh, readerOffline atomic.Bool
	readerLists                atomic.Int32
)

type (
	rManga   struct{ meta metadata.Metadata }
	rVolume  struct{}
	rChapter struct{ n float32 }
	rPage    struct {
		c rChapter
		i int
	}
)

func (*rManga) String() string                       { return "M" }
func (*rManga) Info() mangadata.MangaInfo            { return mangadata.MangaInfo{ID: "m", Title: "M"} }
func (m *rManga) Metadata() metadata.Metadata        { return m.meta }
func (m *rManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }
func (rVolume) String() string                       { return "1" }
func (rVolume) Info() mangadata.VolumeInfo           { return mangadata.VolumeInfo{Number: 1} }
func (rVolume) Manga() mangadata.Manga               { return &rManga{} }
func (c rChapter) String() string                    { return fmt.Sprint(c.n) }
func (c rChapter) Info() mangadata.ChapterInfo {
	return mangadata.ChapterInfo{Number: c.n, Title: fmt.Sprint(c.n)}
}
func (rChapter) Volume() mangadata.Volume           { return rVolume{} }
func (p rPage) String() string                      { return fmt.Sprint(p.i) }
func (rPage) Extension() string                     { return ".png" }
func (p rPage) Chapter() mangadata.Chapter          { return p.c }
func (readerProvider) String() string               { return "reader" }
func (readerProvider) Close() error                 { return nil }
func (readerProvider) Info() libmangal.ProviderInfo { return readerLoader{}.Info() }
func (readerProvider) SetLogger(*lmlogger.Logger)   {}
func (readerProvider) SearchMangas(context.Context, string) ([]mangadata.Manga, error) {
	return []mangadata.Manga{&rManga{}}, nil
}
func (readerProvider) MangaByID(_ context.Context, id string) (mangadata.Manga, bool, error) {
	if id == "down" {
		return nil, false, fmt.Errorf("site down")
	}
	return &rManga{}, id == "m", nil
}
func (readerProvider) MangaVolumes(context.Context, mangadata.Manga) ([]mangadata.Volume, error) {
	return []mangadata.Volume{rVolume{}}, nil
}
func (readerProvider) VolumeChapters(ctx context.Context, _ mangadata.Volume) ([]mangadata.Chapter, error) {
	readerFresh.Store(libmangal.IsFresh(ctx))
	readerOffline.Store(loader.IsOffline(ctx))
	readerLists.Add(1)
	return []mangadata.Chapter{rChapter{1}, rChapter{2}}, nil
}
func (readerProvider) ChapterPages(_ context.Context, c mangadata.Chapter) ([]mangadata.Page, error) {
	return []mangadata.Page{rPage{c.(rChapter), 0}, rPage{c.(rChapter), 1}, rPage{c.(rChapter), 2}}, nil
}
func (readerProvider) GetPageImage(context.Context, mangadata.Page) ([]byte, error) {
	return pngData, nil
}

func TestV1ReaderPosition(t *testing.T) {
	s := newTestServer(t, "")
	// the positions in the test's database, not the process's (-count)
	cacheDB, err := storage.OpenCache(filepath.Join(t.TempDir(), storage.FilenameCache))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cacheDB.Close() })
	s.api.Core = func(m watch.Manager) (*core.Core, error) {
		return core.New(context.Background(), core.Env{Storage: storage.Storage{Data: s.svc.Watches.DB, Cache: cacheDB},
			Watches: func(context.Context) (watch.Manager, error) { return m, nil }})
	}
	var pos apiv1.ReaderPosition
	if code := s.call(t, "GET", "/api/v1/reader/position?chapter=p:m:0:1", "", &pos); code != http.StatusOK || pos.Found == nil || *pos.Found {
		t.Fatalf("none saved: %d %+v", code, pos)
	}
	if code := s.call(t, "PUT", "/api/v1/reader/position", `{"chapter":"p:m:0:1","page":5,"updated":"2026-10-15T10:00:00Z"}`, &pos); code != http.StatusOK || pos.Page != 5 {
		t.Fatalf("put %d %+v", code, pos)
	}
	// another device that was offline: its older position doesn't win
	if code := s.call(t, "PUT", "/api/v1/reader/position", `{"chapter":"p:m:0:1","page":2,"updated":"2026-10-15T09:00:00Z"}`, &pos); code != http.StatusOK || pos.Page != 5 {
		t.Fatalf("older put %d %+v", code, pos)
	}
	if code := s.call(t, "GET", "/api/v1/reader/position?chapter=p:m:0:1", "", &pos); code != http.StatusOK || !*pos.Found || pos.Page != 5 || pos.Updated == nil {
		t.Fatalf("get %d %+v", code, pos)
	}
	if code := s.call(t, "PUT", "/api/v1/reader/position", `{"chapter":"","page":1}`, nil); code != http.StatusBadRequest {
		t.Errorf("no chapter: %d", code)
	}
}

// TestV1SearchByID: id gets the manga by its id, a "mid:" query too (deprecated).
func TestV1SearchByID(t *testing.T) {
	s, _ := newReaderServer(t)
	for _, q := range []string{"id=m", "q=mid:m"} {
		var mangas []apiv1.Manga
		if code := s.call(t, "GET", "/api/v1/providers/reader/search?"+q, "", &mangas); code != http.StatusOK || len(mangas) != 1 || mangas[0].Id != "m" {
			t.Errorf("%s: %d %+v", q, code, mangas)
		}
	}
	var mangas []apiv1.Manga
	if code := s.call(t, "GET", "/api/v1/providers/reader/search?id=x", "", &mangas); code != http.StatusOK || len(mangas) != 0 {
		t.Errorf("unknown id: %d %+v", code, mangas)
	}
	if code := s.call(t, "GET", "/api/v1/providers/reader/search", "", nil); code != http.StatusBadRequest {
		t.Errorf("no q or id: %d", code)
	}
}

// TestV1ProviderMangaGone: a manga the provider doesn't have (any more) is a 404
// not_found, its chapters too; another error of the provider a 422 with its reason.
func TestV1ProviderMangaGone(t *testing.T) {
	s, _ := newReaderServer(t)
	for _, path := range []string{"/api/v1/providers/reader/manga?manga_id=gone", "/api/v1/providers/reader/chapters?manga_id=gone"} {
		var e ErrorResponse
		if code := s.call(t, "GET", path, "", &e); code != http.StatusNotFound || e.Code != watch.CodeNotFound || e.Error != `no manga with id "gone" in reader` {
			t.Errorf("%s: %d %+v", path, code, e)
		}
	}
	var e ErrorResponse
	if code := s.call(t, "GET", "/api/v1/providers/reader/manga?manga_id=down", "", &e); code != http.StatusUnprocessableEntity || e.Code != CodeUnprocessable || !strings.Contains(e.Error, "site down") {
		t.Errorf("down: %d %+v", code, e)
	}
	if code := s.call(t, "GET", "/api/v1/providers/reader/manga?manga_id=m", "", nil); code != http.StatusOK {
		t.Errorf("there: %d", code)
	}
}

// TestV1MarkReads: a provider's chapters marked read, the chapters list continues after
// them; unread forgets them (core's tests have the tracking).
func TestV1MarkReads(t *testing.T) {
	s, _ := newReaderServer(t)
	var out apiv1.MarkReadsResult
	if code := s.call(t, "POST", "/api/v1/history/mark", `{"provider":"reader","manga_id":"m","chapters":"-1"}`, &out); code != http.StatusOK || out.Chapters != 1 || out.Changed != 1 {
		t.Fatalf("mark %d %+v", code, out)
	}
	var chapters []apiv1.ProviderChapter
	if code := s.call(t, "GET", "/api/v1/providers/reader/chapters?manga_id=m", "", &chapters); code != http.StatusOK || len(chapters) != 2 ||
		chapters[0].Reads != 1 || deref(chapters[0].Next) || !deref(chapters[1].Next) {
		t.Errorf("chapters %d %+v", code, chapters)
	}
	if code := s.call(t, "POST", "/api/v1/history/mark", `{"provider":"reader","manga_id":"m","chapters":"1","unread":true}`, &out); code != http.StatusOK || out.Changed != 1 {
		t.Errorf("unread %d %+v", code, out)
	}
	var e ErrorResponse
	if code := s.call(t, "POST", "/api/v1/history/mark", `{"chapters":"1"}`, &e); code != http.StatusBadRequest {
		t.Errorf("no manga %d %+v", code, e)
	}
}

// TestV1ChapterListShared: a manga's chapter list is asked of the site (past its cache) once
// and shared by every user for client.ChapterListFresh, its Age in the header; fresh asks
// again, an expired one is asked again, and a watch check's listing (fresh, through the shared
// client) fills it.
func TestV1ChapterListShared(t *testing.T) {
	s, _ := newReaderServer(t)
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{{Name: "other", Hash: HashToken("other"), Perms: []string{ScopeRead, ScopeBrowse}, PermsVersion: cache.TokenPermsZip}}, nil
	}
	s.api.Auth.Forget()
	list := func(auth, query string, asked int32) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, s.URL+"/api/v1/providers/reader/chapters?manga_id=m"+query, nil)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Age") == "" || readerLists.Load() != asked {
			t.Errorf("%q %s: %d, age %q, asked %d times, want %d", auth, query, resp.StatusCode, resp.Header.Get("Age"), readerLists.Load(), asked)
		}
	}
	readerLists.Store(0)
	list("", "&fresh=true", 1)
	if !readerFresh.Load() {
		t.Error("listed through the provider's cache")
	}
	list("", "", 1)
	list("Bearer other", "", 1)

	old := client.ChapterListFresh
	client.ChapterListFresh = 0
	list("", "", 2)
	client.ChapterListFresh = old

	ctx := context.Background()
	c, release, err := client.Hold(ctx, readerLoader{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.MangaChapters(libmangal.Fresh(ctx), c, &rManga{}); err != nil {
		t.Fatal(err)
	}
	release()
	list("Bearer other", "", 3)
}

// TestV1ChapterListCached: cached answers from the shared list, else from the provider's cache
// (asked offline) while the listing it kept is there, else 204; it never asks the site.
func TestV1ChapterListCached(t *testing.T) {
	s, _ := newReaderServer(t)
	list := func(query string, status int, cache string, asked int32) http.Header {
		t.Helper()
		resp, err := http.Get(s.URL + "/api/v1/providers/reader/chapters?manga_id=m" + query)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != status || resp.Header.Get("Mangal-Cache") != cache || readerLists.Load() != asked {
			t.Errorf("%s: %d, cache %q, asked %d times; want %d, %q, %d", query, resp.StatusCode, resp.Header.Get("Mangal-Cache"), readerLists.Load(), status, cache, asked)
		}
		return resp.Header
	}
	old := client.ChapterListFresh
	t.Cleanup(func() { client.ChapterListFresh = old })
	client.ChapterListFresh = 0
	// the listing an earlier test kept, in the process's cache db
	st, err := client.Stores()
	if err != nil {
		t.Fatal(err)
	}
	if listed, err := cache.StoreOf(st, "reader", "listed"); err != nil || listed.Delete("m") != nil {
		t.Fatal(err)
	}
	readerLists.Store(0)
	list("&cached=true", http.StatusNoContent, "", 0)

	list("&fresh=true", http.StatusOK, "provider", 1)
	h := list("&cached=true", http.StatusOK, "provider", 2)
	if !readerOffline.Load() || readerFresh.Load() {
		t.Error("the provider's cache wasn't asked offline")
	}
	if left, _ := strconv.Atoi(h.Get("Mangal-Expires-In")); left < 23*3600 || h.Get("Age") == "" {
		t.Errorf("age %q, expires in %q", h.Get("Age"), h.Get("Mangal-Expires-In"))
	}

	client.ChapterListFresh = old
	list("&fresh=true", http.StatusOK, "provider", 3)
	list("&cached=true", http.StatusOK, "provider", 3)
}
