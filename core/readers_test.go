package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/storage"
	"github.com/stretchr/testify/require"
)

type readBook struct {
	path        string
	page, pages int
	at          time.Time
}

// fakeReader answers as Komga and Kavita do, with the books' files under another root.
func fakeReader(t *testing.T, books *[]readBook) string {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) { require.NoError(t, json.NewEncoder(w).Encode(v)) }
	mux.HandleFunc("GET /api/v2/users/me", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"email": "me@example.com", "roles": []string{"ADMIN"}})
	})
	mux.HandleFunc("POST /api/v1/books/list", func(w http.ResponseWriter, _ *http.Request) {
		content := []any{}
		for _, b := range *books {
			content = append(content, map[string]any{"url": b.path, "seriesTitle": "M", "media": map[string]any{"pagesCount": b.pages},
				"readProgress": map[string]any{"page": b.page, "completed": b.page == b.pages, "readDate": b.at.Format("2006-01-02T15:04:05Z")}})
		}
		reply(w, map[string]any{"content": content, "last": true})
	})
	mux.HandleFunc("GET /api/Account", func(w http.ResponseWriter, _ *http.Request) { reply(w, map[string]any{"username": "me"}) })
	mux.HandleFunc("POST /api/Series/all-v2", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, []any{map[string]any{"id": 3, "latestReadDate": "2026-12-01T10:00:00.1234567"}})
	})
	mux.HandleFunc("GET /api/Series/volumes", func(w http.ResponseWriter, _ *http.Request) {
		chapters := []any{map[string]any{"pages": 9, "pagesRead": 0, "lastReadingProgressUtc": "0001-01-01T00:00:00", "files": []any{}}}
		for _, b := range *books {
			chapters = append(chapters, map[string]any{"pages": b.pages, "pagesRead": b.page, "lastReadingProgressUtc": b.at.Format("2006-01-02T15:04:05.0000000"),
				"files": []any{map[string]any{"filePath": b.path, "pages": b.pages}}})
		}
		reply(w, []any{map[string]any{"chapters": chapters}})
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// What's read on a reader is marked read here: a chapter's file when it's done, a volume's
// chapter by chapter, only what's new, and never what isn't surely the library's.
func TestReaders(t *testing.T) {
	for _, reader := range []string{"komga", "kavita"} {
		t.Run(reader, func(t *testing.T) {
			c, root := testCore(t)
			ctx := WithHistoryUser(context.Background(), "ana")
			m := addManga(t, c, "M", "p", "1", "M", 1, 2, 3, 4)
			other := addManga(t, c, "N", "p", "2", "N", 1)
			page := encodePNG(t, testArt(1))
			for _, id := range []int64{m.ID, other.ID} {
				for _, d := range downloadsOf(t, c, id) {
					writeTestCBZ(t, d.Path, page, page)
				}
			}
			_, err := c.Library.Scan(ctx, ScanOptions{})
			require.NoError(t, err)
			one := float32(1)
			_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 1}, {Number: 2}, {Number: 3}}, &one)
			require.NoError(t, err)
			req := LayoutReq{Mangas: []int64{m.ID}, Layout: &Layout{Kind: config.LayoutFiles, Format: "CBZ", Pack: true}, Incomplete: true}
			laid, err := c.Changes.Plan(ctx, req)
			require.NoError(t, err)
			_, err = c.Changes.ApplyPlan(ctx, laid, ApplyOpts{})
			require.NoError(t, err)
			files, err := c.env.Storage.Library().VolumeFiles(m.ID)
			require.NoError(t, err)
			require.Len(t, files, 1)

			there := func(p string) string {
				rel, err := filepath.Rel(root, p)
				require.NoError(t, err)
				return "/data/manga/" + filepath.ToSlash(rel)
			}
			at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
			books := []readBook{
				// a cover-less volume of 3 chapters of 2 pages, read into the third
				{there(filepath.Join(m.Path(), files[0].File)), 5, 6, at},
				{there(downloadsOf(t, c, other.ID)[0].Path), 1, 2, at},
				{"/data/manga/Elsewhere/x.cbz", 2, 2, at},
			}
			url := fakeReader(t, &books)
			_, err = c.Readers.Connect(ctx, ReaderConnect{Reader: reader, URL: url, Key: "bad"})
			require.ErrorIs(t, err, ErrInvalid)
			conn, err := c.Readers.Connect(ctx, ReaderConnect{Reader: reader, URL: url + "/", Key: "good"})
			require.NoError(t, err)
			require.Equal(t, url, conn.URL)
			// the key isn't sent to another address
			_, err = c.Readers.Connect(ctx, ReaderConnect{Reader: reader, URL: "http://other.example"})
			require.ErrorContains(t, err, "API key")

			plan, err := c.Readers.Sync(ctx, reader, ReaderSyncOptions{Plan: true})
			require.NoError(t, err)
			require.Equal(t, []ReaderManga{{Manga: m.ID, Title: "M", Chapters: []float32{1, 2}}}, plan.Mangas)
			require.Equal(t, []string{"/data/manga/Elsewhere/x.cbz"}, plan.Unmatched)
			read := func(user string) int {
				list, err := c.env.Storage.History().Of(user).List("", "")
				require.NoError(t, err)
				return len(list)
			}
			require.Zero(t, read("ana"))

			_, err = c.Readers.Sync(ctx, reader, ReaderSyncOptions{})
			require.NoError(t, err)
			require.Equal(t, 2, read("ana"))
			// marked unread here, it stays so until it's read there again
			_, err = c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "2", Unread: true, NoSync: true})
			require.NoError(t, err)
			res, err := c.Readers.Sync(ctx, reader, ReaderSyncOptions{})
			require.NoError(t, err)
			require.Zero(t, res.Marked)

			// also after the cache is cleared
			_, err = storage.KV{DB: c.env.Storage.Cache, Table: storage.TableOther, Owner: storage.OwnerMangal + "/readers"}.DB.Exec("DELETE FROM " + storage.TableOther)
			require.NoError(t, err)
			res, err = c.Readers.Sync(ctx, reader, ReaderSyncOptions{})
			require.NoError(t, err)
			require.Zero(t, res.Marked)
			// finished there when its file was another one: which chapters isn't known
			books[0].page, books[0].pages, books[0].at = 4, 4, at.Add(30*time.Minute)
			res, err = c.Readers.Sync(ctx, reader, ReaderSyncOptions{Plan: true})
			require.NoError(t, err)
			require.Zero(t, res.Marked)
			require.Contains(t, res.Unmatched, books[0].path)
			books[0].pages = 6

			// the job does it for the users who connected one
			books[0].page, books[0].at = 6, at.Add(time.Hour)
			require.NoError(t, storage.Users{DB: c.env.Storage.Data}.Add(storage.User{Name: "ana"}))
			mgr := jobs.New(context.Background())
			_, err = c.Kinds(mgr, KindsOptions{}).Run(context.Background(), jobs.KindReaders, false)
			require.NoError(t, err)
			require.Eventually(t, func() bool { return len(mgr.Active()) == 0 }, 10*time.Second, 10*time.Millisecond)
			require.Equal(t, 3, read("ana"))
			conns, err := c.Readers.List(ctx)
			require.NoError(t, err)
			for _, conn := range conns {
				if conn.Reader == reader {
					require.Equal(t, 2, conn.Last.Marked)
				}
			}

			require.NoError(t, c.Users.Rename(ctx, "ana", "eva"))
			_, err = c.Readers.Sync(WithHistoryUser(ctx, "eva"), reader, ReaderSyncOptions{Plan: true, All: true})
			require.NoError(t, err)
			require.NoError(t, c.Readers.Disconnect(WithHistoryUser(ctx, "eva"), reader))
			_, err = c.Readers.Sync(WithHistoryUser(ctx, "eva"), reader, ReaderSyncOptions{})
			require.ErrorContains(t, err, "isn't connected")
		})
	}
}

// A file is the library's only when its folder and name say so, and one alone does.
func TestReaderFilesFind(t *testing.T) {
	files := readerFiles{}
	for _, p := range []string{"/lib/A/Vol. 1/01.cbz", "/lib/B/Vol. 1/01.cbz", "/lib/C/02.cbz"} {
		files.add(&readerFile{path: p})
	}
	// a volume folder and name could be any manga's: its manga's folder has to match too
	files.add(&readerFile{manga: storage.Manga{Parent: "/lib", Dir: "D"}, path: "/lib/D/Vol. 2/03.cbz"})
	for path, want := range map[string]string{
		"/data/B/Vol. 1/01.cbz": "/lib/B/Vol. 1/01.cbz",
		`D:\manga\c\02.CBZ`:     "/lib/C/02.cbz",
		"Vol. 1/01.cbz":         "",
		"02.cbz":                "",
		"/data/X/02.cbz":        "",
		"/data/X/Vol. 2/03.cbz": "",
		"/data/D/Vol. 2/03.cbz": "/lib/D/Vol. 2/03.cbz",
	} {
		got := ""
		if f := files.find(path); f != nil {
			got = f.path
		}
		require.Equal(t, want, got, path)
	}
}
