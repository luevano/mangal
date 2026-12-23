// Package core is mangal's app services: what the CLI and the TUI (and later the serve
// API) do with the library, once. Every destructive change goes through Changes: a typed
// request, its Plan (lines, warnings, a hash), and Apply, which runs it as one undoable
// library operation (Ops: snapshot, journal) holding the library's lock, refusing
// a plan that went stale. The packages under it (client, library, storage, health) are
// the implementation; the UIs only adapt.
package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/provider/manager"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/template"
	"github.com/luevano/mangal/v5/util/afs"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/spf13/afero"
)

func init() {
	// what client keeps of the app works on the process' databases, core's default Env's
	client.Use(client.App{Storage: cache.Storage, Operation: OperationContext, Downloaded: collectAfterDownload, Process: processAfterDownload})
}

// MetadataFunc gets the metadata of groups of ids, each by its first id with some
// (client.MetadataByIDs and its Batch and Cached variants).
type MetadataFunc func(context.Context, [][]lmmeta.ID) ([]lmmeta.Metadata, error)

// Env is what the services work on. The zero fields are mangal's own: its databases, the
// OS file system, the configured download path, modes, providers and name templates,
// AniList's metadata. Built once per process (New), injectable for tests.
type Env struct {
	Storage storage.Storage
	FS      afero.Fs
	// Root is the download directory (download.path), read on each use.
	Root func() string
	// ProviderDirs is download.provider.create_dir.
	ProviderDirs func() bool
	// Modes are the file and folder modes of what's written.
	Modes func() library.Modes
	// BackupsDir is where the snapshots go, Backups how many are kept.
	BackupsDir string
	Backups    int
	// Loaders are the installed providers.
	Loaders func() ([]libmangal.ProviderLoader, error)
	// Watches are the watches (the running mangal serve's, else the local service),
	// connected when a change needs them.
	Watches func(ctx context.Context) (watch.Manager, error)
	// ProviderName, MangaName and ChapterName are the name templates.
	ProviderName func(libmangal.ProviderInfo) string
	MangaName    func(libmangal.NameInput) string
	ChapterName  func(libmangal.NameInput) string
	// Metadata is the AniList metadata of a manga's ids (cached, looked up when not),
	// MetadataBatch of many mangas', MetadataCached only the cached, MetadataFresh looked
	// up again (MetadataBatch under libmangal.Fresh).
	Metadata                                     func(context.Context, []lmmeta.ID) (lmmeta.Metadata, error)
	MetadataBatch, MetadataCached, MetadataFresh MetadataFunc
	// CheckLink is the metadata of a source's id, to check it before linking a library
	// manga to it (nil metadata: not checked).
	CheckLink func(ctx context.Context, code lmmeta.IDCode, id string) (lmmeta.Metadata, error)
	// IDChecker checks the guessed metadata ids of folders (its FS is the Env's).
	IDChecker func(ctx context.Context) (library.IDChecker, error)
	// BindMetadata is the metadata of a source's id to bind a provider's manga to.
	BindMetadata func(ctx context.Context, code lmmeta.IDCode, id string) (lmmeta.Metadata, error)
	// Cover is the image at a url (a metadata cover).
	Cover func(ctx context.Context, url string) ([]byte, error)
	// BackupFinder finds the Kitsu and MyAnimeList links of mangas linked to AniList (its
	// Files are the Env's).
	BackupFinder func() (library.BackupFinder, error)
	// SourceFinder finds MangaDex's manga of the library mangas without a source by their
	// AniList id (its Library is the Env's).
	SourceFinder func() (library.SourceFinder, error)
	// Checker is the health checker over the watches (healthDefaults, with the Env's
	// library, files, templates and metadata).
	Checker func(watch.Manager) (health.Checker, error)
	// AllChapters finds a provider's manga (selector.Find's id, query and selector) and
	// lists every one of its chapters, unavailable, retired and duplicate ones too.
	AllChapters func(ctx context.Context, provider, id, query, sel string) (libmangal.ProviderInfo, mangadata.Manga, []mangadata.Chapter, error)
	// ProviderChapters finds a provider's manga (selector.Find's id, query and selector)
	// with the provider's client, held until release, and lists its chapters (as the
	// screens list them).
	ProviderChapters func(ctx context.Context, provider, id, query, sel string) (c *libmangal.Client, manga mangadata.Manga, chapters []mangadata.Chapter, release func(), err error)
	// SearchProvider searches the query on the provider with the id (Core.Search).
	SearchProvider func(ctx context.Context, provider, query string) (libmangal.ProviderInfo, []mangadata.Manga, error)
	// ProviderManga is the provider's manga with the id (a search of title when the
	// provider can't get one by id), found false when the provider doesn't have it.
	ProviderManga func(ctx context.Context, provider, id, title string) (info libmangal.ProviderInfo, manga mangadata.MangaInfo, found bool, err error)
	// AddManga is the provider's manga to add to the library and, with match, the binding a
	// download would give it (client.MatchBinding), nil when none.
	AddManga func(ctx context.Context, provider, id string, match bool) (libmangal.ProviderInfo, mangadata.MangaInfo, *storage.Binding, error)
	// Sleep waits d, an error when ctx is done first (the pauses between lookups).
	Sleep func(ctx context.Context, d time.Duration) error
	// LogDir is the log files' directory.
	LogDir func() string
	// Now is the clock.
	Now func() time.Time
	// Server is mangal serve's: work without a login (its schedule) is its own, notified
	// to the managers.
	Server bool
}

func (e Env) withDefaults() (Env, error) {
	if e.Storage.Data == nil {
		st, err := cache.Storage()
		if err != nil {
			return e, err
		}
		e.Storage = st
	}
	if e.FS == nil {
		e.FS = afs.Afero
	}
	if e.Root == nil {
		e.Root = path.Downloads
	}
	if e.ProviderDirs == nil {
		e.ProviderDirs = config.Download.Provider.CreateDir.Get
	}
	if e.Modes == nil {
		e.Modes = client.LibraryModes
	}
	if e.Loaders == nil {
		e.Loaders = manager.Loaders
	}
	if e.Watches == nil {
		e.Watches = connectWatches
	}
	if e.ProviderName == nil {
		e.ProviderName = template.Provider
	}
	if e.MangaName == nil {
		e.MangaName = template.Manga
	}
	if e.ChapterName == nil {
		e.ChapterName = template.Chapter
	}
	if e.Metadata == nil {
		e.Metadata = client.MetadataByIDs
	}
	if e.MetadataBatch == nil {
		e.MetadataBatch = client.MetadataByIDsBatch
	}
	if e.MetadataCached == nil {
		e.MetadataCached = client.MetadataByIDsCached
	}
	if e.MetadataFresh == nil {
		batch := e.MetadataBatch
		e.MetadataFresh = func(ctx context.Context, ids [][]lmmeta.ID) ([]lmmeta.Metadata, error) {
			return batch(libmangal.Fresh(ctx), ids)
		}
	}
	if e.CheckLink == nil {
		e.CheckLink = client.LinkMetadata
	}
	if e.IDChecker == nil {
		e.IDChecker = idChecker
	}
	if e.BindMetadata == nil {
		e.BindMetadata = client.BindMetadata
	}
	if e.Cover == nil {
		e.Cover = client.Cover
	}
	if e.BackupFinder == nil {
		e.BackupFinder = client.LibraryBackups
	}
	if e.SourceFinder == nil {
		e.SourceFinder = client.LibrarySources
	}
	if e.Checker == nil {
		e.Checker = e.healthChecker
	}
	if e.AllChapters == nil {
		e.AllChapters = allChapters
	}
	if e.ProviderChapters == nil {
		e.ProviderChapters = providerChapters
	}
	if e.SearchProvider == nil {
		e.SearchProvider = searchProvider
	}
	if e.ProviderManga == nil {
		e.ProviderManga = providerManga
	}
	if e.AddManga == nil {
		e.AddManga = lookupAddManga
	}
	if e.Sleep == nil {
		e.Sleep = sleep
	}
	if e.LogDir == nil {
		e.LogDir = path.Logs
	}
	if e.Now == nil {
		e.Now = time.Now
	}
	return e, nil
}

// connectWatches is the running mangal serve's watches, else the local service.
func connectWatches(ctx context.Context) (watch.Manager, error) {
	return WatchManager(ctx, WatchOptions{})
}

// Services are the app's services, one interface per domain whose methods take a ctx and
// deal in plain data: a Core's (this machine), or a mangal serve's elsewhere
// (core/remote, which leaves nil what it doesn't have yet).
type Services struct {
	// Remote is the mangal serve's address, "" for this machine.
	Remote string
	// Changes plans and applies the destructive changes.
	Changes Changes
	// Library reads the library.
	Library       Library
	History       History
	Bindings      Bindings
	Journal       Journal
	Health        Health
	Logs          Logs
	Providers     Providers
	Config        Config
	Accounts      Accounts
	Users         Users
	Tracking      Tracking
	Notifications Notifications
	Metadata      Metadata
	Covers        Covers
	Volumes       Volumes
	Readers       Readers
	Versions      Versions
	// Watches are the watches: the running mangal serve's, else the local service.
	Watches func(ctx context.Context) (watch.Manager, error)
}

// Core is the services over an Env, this machine's; the jobs are whoever runs them
// (LocalJobs).
type Core struct {
	env Env
	ops Ops
	Services
	// jobs are the jobs the health status counts (SetJobs), nil for none
	jobs atomic.Pointer[jobs.Manager]
	// background is what it runs on its own (the pending processing), for tests to wait
	background sync.WaitGroup
	// previews are the repacks held in memory to compare before keeping them
	previews     *previewStore
	previewsOnce sync.Once
}

// New is the services over env (its zero fields mangal's own).
func New(_ context.Context, env Env) (*Core, error) {
	env, err := env.withDefaults()
	if err != nil {
		return nil, err
	}
	c := &Core{env: env, ops: Ops{Storage: env.Storage, BackupsDir: env.BackupsDir, Keep: env.Backups}}
	c.Changes = &changes{core: c}
	c.Library = &localLibrary{core: c}
	c.History = &localHistory{core: c}
	c.Bindings = &localBindings{core: c}
	c.Journal = &localJournal{core: c}
	c.Health = &localHealth{core: c}
	c.Logs = NewLogs(env.LogDir)
	c.Providers = NewProviders(env.Loaders)
	c.Config = localConfig{core: c}
	c.Accounts = localAccounts{core: c}
	c.Users = localUsers{core: c}
	c.Tracking = &localTracking{core: c}
	c.Notifications = &localNotifications{core: c}
	c.Metadata = localMetadata{}
	c.Covers = localCovers{core: c}
	c.Volumes = localVolumes{core: c}
	c.Readers = localReaders{core: c}
	c.Versions = localVersions{core: c}
	c.Watches = env.Watches
	return c, nil
}

var defaultCore = sync.OnceValues(func() (*Core, error) { return New(context.Background(), Env{}) })

// Default is the services over mangal's own databases, files and config, made once per
// process.
func Default() (*Core, error) {
	return defaultCore()
}

// Storage is the process' databases, Default's: there's one database per process
// (docs/core.md "Layers"), the code outside core reaches it here.
func Storage() (storage.Storage, error) {
	c, err := Default()
	if err != nil {
		return storage.Storage{}, err
	}
	return c.env.Storage, nil
}

// Env is the environment the services work on (the defaults filled in).
func (c *Core) Env() Env { return c.env }

// Auth is the logins and secrets saved in core's databases.
func (c *Core) Auth() cache.Auth { return cache.AuthOf(c.env.Storage) }

// files is the library over the download directory.
func (c *Core) files() library.Files {
	return library.Files{FS: c.env.FS, Library: c.env.Storage.Library(), Root: c.env.Root(), Modes: c.env.Modes()}
}

// existingFiles is files, an error when the download directory doesn't exist (a drive
// not mounted): nothing is planned on an empty one.
func (c *Core) existingFiles() (library.Files, error) {
	f := c.files()
	if err := existingDir(c.env.FS, f.Root); err != nil {
		return f, err
	}
	return f, nil
}

func (c *Core) undoer() library.Undoer {
	return library.Undoer{FS: c.env.FS, Journal: c.env.Storage.Journal(), Modes: c.env.Modes()}
}

// existingDir is nil when dir is an existing directory: the download path's errors of
// path.ExistingDownloads.
func existingDir(fsys afero.Fs, dir string) error {
	info, err := fsys.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %s (drive not mounted?)", path.ErrNoDownloads, dir)
	case err != nil:
		return fmt.Errorf("download path: %w", err)
	case !info.IsDir():
		return fmt.Errorf("download path %s isn't a directory", dir)
	}
	return nil
}
