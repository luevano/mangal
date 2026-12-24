package core

import (
	"archive/zip"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/readers"
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/afs"
	"github.com/luevano/mangal/v5/util/cache"
)

// Readers are the readers (Komga, Kavita: client/readers) the ctx's user reads the library on.
// What was read there is marked read here, never the other way, and nothing is ever unmarked.
type Readers interface {
	// List is every reader mangal can ask, connected or not.
	List(ctx context.Context) ([]ReaderConn, error)
	// Connect keeps the reader's address and API key, once it answers them.
	Connect(ctx context.Context, req ReaderConnect) (ReaderConn, error)
	Disconnect(ctx context.Context, reader string) error
	// Sync marks what was read there since the last sync.
	Sync(ctx context.Context, reader string, opts ReaderSyncOptions) (ReaderSync, error)
}

// ReaderConn is a reader and the ctx's user's connection to it.
type ReaderConn struct {
	Reader string `json:"reader"`
	Name   string `json:"name"`
	// URL is "" when it isn't connected.
	URL     string `json:"url,omitempty"`
	Account string `json:"account,omitempty"`
	// NamesOnly is when it only tells the files' names: some may not be told apart.
	NamesOnly bool `json:"names_only,omitempty"`
	// NoTrackers is when what's read there doesn't count on the trackers.
	NoTrackers bool       `json:"no_trackers,omitempty"`
	Last       *ReaderRun `json:"last,omitempty"`
}

// ReaderRun is how a reader's last sync went.
type ReaderRun struct {
	At time.Time `json:"at"`
	// Marked are the chapters marked read, Unmatched the books not found in the library.
	Marked    int    `json:"marked"`
	Unmatched int    `json:"unmatched"`
	Error     string `json:"error,omitempty"`
}

// ReaderConnect connects a reader; without a Key the one it has stays.
type ReaderConnect struct {
	Reader     string `json:"reader"`
	URL        string `json:"url"`
	Key        string `json:"key,omitempty"`
	NoTrackers bool   `json:"no_trackers,omitempty"`
}

// ReaderSyncOptions are a sync's.
type ReaderSyncOptions struct {
	// All is everything ever read there, not only since the last sync.
	All bool `json:"all,omitempty"`
	// Plan only says what it would mark.
	Plan bool `json:"plan,omitempty"`
}

// ReaderSync is what a sync marked read.
type ReaderSync struct {
	// Books are the files read there, whole or in part.
	Books  int           `json:"books"`
	Mangas []ReaderManga `json:"mangas"`
	Marked int           `json:"marked"`
	// Unmatched are the first files not found in the library, of UnmatchedCount.
	Unmatched      []string `json:"unmatched"`
	UnmatchedCount int      `json:"unmatched_count"`
	// Synced are the trackers told, TrackerError why some weren't.
	Synced       []string `json:"synced,omitempty"`
	TrackerError string   `json:"tracker_error,omitempty"`
}

// ReaderManga is a manga's chapters a sync marks read.
type ReaderManga struct {
	Manga    int64     `json:"manga"`
	Title    string    `json:"title"`
	Chapters []float32 `json:"chapters"`
}

// maxUnmatched are the files a sync names.
const maxUnmatched = 100

type localReaders struct{ core *Core }

// readerSynced is what the cache keeps of a connection's syncs; the last read it saw is the
// login's (ReaderLogin.Until).
type readerSynced struct {
	Last ReaderRun `json:"last"`
}

func (r localReaders) auth() cache.Auth { return cache.AuthFrom(r.core.env.Storage, nil) }

func (r localReaders) synced(user, reader string) (storage.KV, string) {
	return storage.KV{DB: r.core.env.Storage.Cache, Table: storage.TableOther, Owner: storage.OwnerMangal + "/readers"}, user + "/" + reader
}

func (r localReaders) List(ctx context.Context) ([]ReaderConn, error) {
	user := HistoryUser(ctx)
	conns, err := r.auth().Readers(user)
	if err != nil {
		return nil, err
	}
	out := make([]ReaderConn, len(readers.Kinds))
	for i, k := range readers.Kinds {
		out[i] = ReaderConn{Reader: k.ID, Name: k.Name}
		c, ok := conns[k.ID]
		if !ok {
			continue
		}
		out[i].URL, out[i].Account, out[i].NamesOnly, out[i].NoTrackers = c.URL, c.Account, c.NamesOnly, c.NoTrackers
		var s readerSynced
		kv, key := r.synced(user, k.ID)
		if found, err := kv.Get(key, &s); err != nil {
			return nil, err
		} else if found {
			out[i].Last = &s.Last
		}
	}
	return out, nil
}

func (r localReaders) Connect(ctx context.Context, req ReaderConnect) (ReaderConn, error) {
	kind, err := readerKind(req.Reader)
	if err != nil {
		return ReaderConn{}, err
	}
	url, err := readers.CleanURL(req.URL)
	if err != nil {
		return ReaderConn{}, invalid("%s", err)
	}
	user := HistoryUser(ctx)
	conns, err := r.auth().Readers(user)
	if err != nil {
		return ReaderConn{}, err
	}
	old := conns[kind.ID]
	key := strings.TrimSpace(req.Key)
	if key == "" {
		// never sent to another address than the one it was given for
		if old.Key == "" || old.URL != url {
			return ReaderConn{}, invalid("give the API key (%s's user settings)", kind.Name)
		}
		key = old.Key
	}
	conn := readers.Conn{URL: url, Key: key}
	account, err := kind.New(conn).Account(ctx)
	if err != nil {
		return ReaderConn{}, invalid("%s at %s: %s", kind.Name, url, err)
	}
	login := cache.ReaderLogin{Conn: conn, Account: account.Name, NamesOnly: account.NamesOnly, NoTrackers: req.NoTrackers}
	if old.URL == url && old.Account == account.Name {
		login.Until = old.Until
	}
	err = r.auth().SetReader(user, kind.ID, &login)
	if err != nil {
		return ReaderConn{}, err
	}
	// another server or account: its reads from the start
	if old.URL != url || old.Account != account.Name {
		kv, k := r.synced(user, kind.ID)
		if err := kv.Delete(k); err != nil {
			return ReaderConn{}, err
		}
	}
	list, err := r.List(ctx)
	if err != nil {
		return ReaderConn{}, err
	}
	return list[slices.IndexFunc(list, func(c ReaderConn) bool { return c.Reader == kind.ID })], nil
}

func (r localReaders) Disconnect(ctx context.Context, reader string) error {
	kind, err := readerKind(reader)
	if err != nil {
		return err
	}
	kv, key := r.synced(HistoryUser(ctx), kind.ID)
	return errors.Join(r.auth().SetReader(HistoryUser(ctx), kind.ID, nil), kv.Delete(key))
}

func readerKind(id string) (readers.Kind, error) {
	kind, ok := readers.Find(id)
	if !ok {
		names := make([]string, len(readers.Kinds))
		for i, k := range readers.Kinds {
			names[i] = k.ID
		}
		return kind, &NotFoundError{What: fmt.Sprintf("no reader %q (%s)", id, strings.Join(names, ", "))}
	}
	return kind, nil
}

func (r localReaders) Sync(ctx context.Context, reader string, opts ReaderSyncOptions) (ReaderSync, error) {
	out := ReaderSync{Mangas: []ReaderManga{}, Unmatched: []string{}}
	kind, err := readerKind(reader)
	if err != nil {
		return out, err
	}
	user := HistoryUser(ctx)
	conns, err := r.auth().Readers(user)
	if err != nil {
		return out, err
	}
	conn, ok := conns[kind.ID]
	if !ok {
		return out, invalid("%s isn't connected", kind.Name)
	}
	kv, key := r.synced(user, kind.ID)
	var s readerSynced
	if _, err := kv.Get(key, &s); err != nil {
		return out, err
	}
	since := conn.Until
	if opts.All {
		since = time.Time{}
	}
	until, err := r.sync(ctx, user, kind.New(conn.Conn), since, conn.NoTrackers, opts.Plan, &out)
	if err != nil {
		err = fmt.Errorf("%s at %s: %w", kind.Name, conn.URL, err)
	}
	if opts.Plan || ctx.Err() != nil {
		return out, err
	}
	s.Last = ReaderRun{At: r.core.env.Now(), Marked: out.Marked, Unmatched: out.UnmatchedCount}
	if err != nil {
		s.Last.Error = err.Error()
	} else if until.After(conn.Until) {
		err = r.sawUntil(user, kind.ID, conn, until)
	}
	return out, errors.Join(err, kv.Set(key, s))
}

// sawUntil keeps the last read seen, unless the connection was changed meanwhile.
func (r localReaders) sawUntil(user, reader string, conn cache.ReaderLogin, until time.Time) error {
	conns, err := r.auth().Readers(user)
	if err != nil {
		return err
	}
	now, ok := conns[reader]
	if !ok || now.URL != conn.URL || now.Account != conn.Account {
		return nil
	}
	now.Until = until
	return r.auth().SetReader(user, reader, &now)
}

// sync marks the books read since, and is the last one's time.
func (r localReaders) sync(ctx context.Context, user string, from readers.Reader, since time.Time, noTrackers, plan bool, out *ReaderSync) (time.Time, error) {
	var until time.Time
	books, err := from.Books(ctx, since)
	if err != nil {
		return until, err
	}
	out.Books = len(books)
	if len(books) == 0 {
		return until, nil
	}
	files, err := r.files()
	if err != nil {
		return until, err
	}
	type marks struct {
		manga storage.Manga
		have  storage.ReadSet
		reads []storage.Read
		at    []time.Time
	}
	byManga := map[int64]*marks{}
	history := r.core.env.Storage.History().Of(user)
	for _, b := range books {
		if b.At.After(until) {
			until = b.At
		}
		f := files.find(b.Path)
		var reads []storage.Read
		if f != nil {
			reads = f.read(b)
		}
		// finished there, but another file than the one here (a volume made again since)
		if f == nil || b.Done && len(reads) == 0 {
			if out.UnmatchedCount++; len(out.Unmatched) < maxUnmatched {
				out.Unmatched = append(out.Unmatched, b.Path)
			}
			continue
		}
		m := byManga[f.manga.ID]
		if m == nil {
			m = &marks{manga: f.manga}
			if m.have, err = history.ReadSet(storage.TrackKey{Manga: f.manga.ID}); err != nil {
				return until, err
			}
			byManga[f.manga.ID] = m
		}
		for _, read := range reads {
			if _, ok := m.have.Get(read.Volume, read.Chapter); ok || slices.Contains(m.reads, read) {
				continue
			}
			m.reads, m.at = append(m.reads, read), append(m.at, b.At)
		}
	}
	for _, id := range slices.SortedFunc(maps.Keys(byManga), func(a, b int64) int {
		return strings.Compare(byManga[a].manga.Title, byManga[b].manga.Title)
	}) {
		m := byManga[id]
		if len(m.reads) == 0 {
			continue
		}
		var numbers []float32
		for i, read := range m.reads {
			numbers = append(numbers, read.Chapter)
			if plan {
				continue
			}
			if err := ctx.Err(); err != nil {
				return until, err
			}
			if _, err := history.MarkRead([]storage.Read{read}, m.at[i]); err != nil {
				return until, err
			}
		}
		slices.Sort(numbers)
		out.Marked += len(numbers)
		out.Mangas = append(out.Mangas, ReaderManga{Manga: id, Title: cmp.Or(m.manga.Title, m.manga.Dir), Chapters: numbers})
		if plan || noTrackers {
			continue
		}
		synced, err := trackRead(ctx, r.core.env.Storage, user, storage.TrackKey{Manga: id}, slices.Max(numbers), slices.MinFunc(m.at, time.Time.Compare))
		for _, t := range synced {
			if !slices.Contains(out.Synced, t) {
				out.Synced = append(out.Synced, t)
			}
		}
		if err != nil {
			// its rows wait for the next sync
			out.TrackerError = err.Error()
		}
	}
	return until, nil
}

// readerFile is a file of the library a reader may show: a chapter's, or a volume's.
type readerFile struct {
	manga storage.Manga
	path  string
	// parts are the path's, the last first
	parts []string
	// need are the parts that say it's this one: up to its manga's folder, "Vol. 1/01.cbz"
	// could be any manga's
	need int
	// chapters are the ones in it: a volume file says them itself when it's a zip (volume)
	chapters []storage.Read
	volume   bool
}

type readerFiles map[string][]*readerFile

func pathParts(p string) []string {
	parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
	slices.Reverse(parts)
	return parts
}

func (f readerFiles) add(file *readerFile) {
	file.parts, file.need = pathParts(file.path), 2
	if in, err := filepath.Rel(file.manga.Path(), file.path); err == nil && filepath.IsLocal(in) {
		file.need = max(2, len(pathParts(in))+1)
	}
	key := strings.ToLower(file.parts[0])
	f[key] = append(f[key], file)
}

// find is the file at the reader's path: the one with the most of its end in common, at least
// its manga's folder and what's under it, nil for none or when several could be it.
func (f readerFiles) find(path string) *readerFile {
	parts := pathParts(path)
	if len(parts) < 2 {
		return nil
	}
	var best *readerFile
	most, tie := 1, false
	for _, file := range f[strings.ToLower(parts[0])] {
		n := 0
		for n < min(len(parts), len(file.parts)) && strings.EqualFold(parts[n], file.parts[n]) {
			n++
		}
		if n < file.need {
			continue
		}
		if n > most {
			best, most, tie = file, n, false
		} else if n == most {
			tie = best != nil
		}
	}
	if tie {
		return nil
	}
	return best
}

func readOf(m storage.Manga, d storage.Download) storage.Read {
	return storage.Read{Provider: d.Provider, MangaID: d.MangaID, MangaTitle: cmp.Or(d.MangaTitle, m.Title), Volume: d.Volume,
		Chapter: d.Chapter, ChapterTitle: d.ChapterTitle, ChapterURL: d.ChapterURL, LibraryManga: m.ID}
}

// files are the library's chapter and volume files.
func (r localReaders) files() (readerFiles, error) {
	lib := r.core.env.Storage.Library()
	mangas, err := lib.Mangas()
	if err != nil {
		return nil, err
	}
	out := readerFiles{}
	for _, m := range mangas {
		downloads, err := lib.Downloads(m.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range downloads {
			if _, _, packed := volfile.Split(d.Path); !packed && d.Gone.IsZero() {
				out.add(&readerFile{manga: m, path: d.Path, chapters: []storage.Read{readOf(m, d)}})
			}
		}
		volumes, err := lib.VolumeFiles(m.ID)
		if err != nil {
			return nil, err
		}
		if len(volumes) == 0 {
			continue
		}
		tags, err := lib.VolumeTags(m.ID, downloads)
		if err != nil {
			return nil, err
		}
		for _, v := range volumes {
			file := &readerFile{manga: m, path: filepath.Join(m.Path(), v.File), volume: true}
			for _, d := range downloads {
				if d.Gone.IsZero() && tags.Of(d) == v.Volume {
					file.chapters = append(file.chapters, readOf(m, d))
				}
			}
			out.add(file)
		}
	}
	return out, nil
}

// read are the file's chapters read in the book.
func (f *readerFile) read(b readers.Book) []storage.Read {
	if !f.volume {
		if b.Done {
			return f.chapters
		}
		return nil
	}
	manifest, ok, err := volumeManifest(f.path)
	if err != nil {
		log.Warn("what's in %s: %s", f.path, err)
	}
	if !ok {
		// a PDF or EPUB doesn't say where its chapters end
		if b.Done {
			return f.chapters
		}
		return nil
	}
	end := b.Pages
	for _, ch := range manifest.Chapters {
		end -= ch.Pages
	}
	// what's left are the covers in front; fewer pages than the chapters': another file there
	if end < 0 && (!b.Done || b.Pages > 0) {
		return nil
	}
	var out []storage.Read
	for _, ch := range manifest.Chapters {
		end += ch.Pages
		if b.Done || b.Page >= end {
			out = append(out, storage.Read{Provider: ch.Provider, MangaID: ch.MangaID, MangaTitle: f.manga.Title, Volume: ch.Volume,
				Chapter: ch.Number, ChapterTitle: ch.Title, ChapterURL: ch.URL, LibraryManga: f.manga.ID})
		}
	}
	return out
}

func volumeManifest(path string) (volfile.Manifest, bool, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".cbz" && ext != ".zip" {
		return volfile.Manifest{}, false, nil
	}
	f, err := afs.Afero.Open(path)
	if err != nil {
		return volfile.Manifest{}, false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return volfile.Manifest{}, false, err
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return volfile.Manifest{}, false, err
	}
	return volfile.ReadManifest(z)
}
