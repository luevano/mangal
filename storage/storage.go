// Package storage keeps mangal's data in SQLite: a cache database (deleting it only loses
// cache) and a data database (title bindings, logins, search history, the library index).
//
// Both are opened once per process in WAL mode, so several mangal processes can use them
// at the same time.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/luevano/mangal/v5/log"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	// FilenameCache is the cache database, in the cache directory.
	FilenameCache = "cache.sqlite"
	// FilenameData is the data database, in the data directory.
	FilenameData = "mangal.sqlite"
)

// Cache tables, one per kind of data. They all have the kv shape (see kvTable).
const (
	TableMangaSearches    = "manga_searches"
	TableVolumes          = "volumes"
	TableChapters         = "chapters"
	TableMetadataSearches = "metadata_searches"
	TableMetadata         = "metadata"
	TableLuaHTTP          = "lua_http"
	TableOther            = "other"
)

// Data tables with the kv shape.
const (
	TableTitleBindings = "title_bindings"
	TableAuthTokens    = "auth_tokens"
	TableAuthHistory   = "auth_history"
	TableSearchHistory = "search_history"
)

// CacheTables are every cache table.
var CacheTables = []string{
	TableMangaSearches, TableVolumes, TableChapters,
	TableMetadataSearches, TableMetadata, TableLuaHTTP, TableOther,
}

// kvTable is a table of gob encoded values by owner (a provider id, a metadata provider, ...)
// and key. expires is a unix time, 0 for never.
func kvTable(name string) string {
	return `CREATE TABLE ` + name + ` (
	owner   TEXT NOT NULL,
	key     TEXT NOT NULL,
	value   BLOB NOT NULL,
	expires INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (owner, key)
) WITHOUT ROWID`
}

// Migration changes the schema of a database, in a transaction.
type Migration func(tx *sql.Tx) error

// sqlMigration runs the statements.
func sqlMigration(statements string) Migration {
	return func(tx *sql.Tx) error {
		_, err := tx.Exec(statements)
		return err
	}
}

// cacheMigrations are applied in order, the database's user_version is how many were.
var cacheMigrations = []Migration{sqlMigration(
	kvTable(TableMangaSearches) + ";" +
		kvTable(TableVolumes) + ";" +
		kvTable(TableChapters) + ";" +
		kvTable(TableMetadataSearches) + ";" +
		kvTable(TableMetadata) + ";" +
		kvTable(TableLuaHTTP) + ";" +
		kvTable(TableOther)),
}

var dataMigrations = []Migration{
	sqlMigration(kvTable(TableTitleBindings) + ";" +
		kvTable(TableAuthTokens) + ";" +
		kvTable(TableAuthHistory) + ";" +
		kvTable(TableSearchHistory) + ";" +
		`CREATE TABLE manga_dirs (
	parent   TEXT NOT NULL,
	name     TEXT NOT NULL,
	provider TEXT NOT NULL,
	manga_id TEXT NOT NULL,
	info     BLOB NOT NULL,
	updated  INTEGER NOT NULL,
	PRIMARY KEY (parent, name)
);
CREATE INDEX manga_dirs_provider ON manga_dirs (provider)`),
	sqlMigration(`CREATE TABLE downloads (
	path          TEXT PRIMARY KEY,
	provider      TEXT NOT NULL,
	manga_id      TEXT NOT NULL,
	manga_title   TEXT NOT NULL,
	volume        REAL NOT NULL,
	chapter       REAL NOT NULL,
	chapter_title TEXT NOT NULL,
	chapter_url   TEXT NOT NULL,
	format        TEXT NOT NULL,
	pages         INTEGER NOT NULL,
	downloaded    INTEGER NOT NULL
);
CREATE INDEX downloads_manga ON downloads (provider, manga_id)`),
	migrateLibrary,
	sqlMigration(historyTable),
	sqlMigration(watchTables),
	sqlMigration(bindingsTable),
	sqlMigration(lockPurpose),
	sqlMigration(bindingsNoDefault),
	migrateWatchSchedules,
	sqlMigration(relinkTable),
	sqlMigration(runNewChapters),
	sqlMigration(watchRetry),
	sqlMigration(watchResumed),
	sqlMigration(sourceMoved),
	sqlMigration(journalTables),
	sqlMigration(watchSkip),
	sqlMigration(linkPicksTable),
	sqlMigration(libraryStatus),
	sqlMigration(healthIgnoresTable),
	sqlMigration(journalInterfered),
	sqlMigration(readerPositionsTable),
	sqlMigration(holdColumns),
	sqlMigration(usersTables),
	sqlMigration(downloadTitles),
	sqlMigration(sourceURL),
	sqlMigration(settingsTables),
	migratePerms,
	sqlMigration(historyUsers),
	sqlMigration(revisionsTable),
	sqlMigration(journalOrigin),
	sqlMigration(downloadPageFormat),
	sqlMigration(tokenUsesTable),
	sqlMigration(trackingTable),
	sqlMigration(trackingPending),
	sqlMigration(trackingCheck),
	sqlMigration(statusLowercase),
	fillOrigins0,
	historyByManga,
	fillLinks0,
	sqlMigration(statusUnknown),
	sqlMigration(downloadRecord),
	sqlMigration(holdJoin),
	sqlMigration(notificationsTable),
	sqlMigration(userSettingsTable),
	sqlMigration(trackingIDs),
	sqlMigration(trackingEntries),
	sqlMigration(readVolumes),
	sqlMigration(bindingsPrimary),
	sqlMigration(libraryDates),
	sqlMigration(statusNormalize),
	sqlMigration(bindingsOrigin),
	sqlMigration(downloadOriginNote),
	sqlMigration(storageDaysTable),
	sqlMigration(coversTable),
	sqlMigration(libraryState),
	sqlMigration(storageDaysCovers),
	sqlMigration(versionsTable),
	sqlMigration(chapterInfoTable),
	sqlMigration(processingColumn),
	sqlMigration(processPending),
	sqlMigration(processingProfilesTable),
	sqlMigration(notificationSubject),
	sqlMigration(profilesOwnerless),
	sqlMigration(versionOrigin),
	sqlMigration(profilesTokenOwners),
	migrateZipPerm,
	librarySlugs,
	sqlMigration(downloadGone),
	sqlMigration(journalSummaryCode),
	sqlMigration(storageDaysVersions),
	sqlMigration(libraryApart),
	sqlMigration(volumeTables),
	sqlMigration(volumeSites),
	sqlMigration(positionPages),
	sqlMigration(volumeMade),
	sqlMigration(volumeStrays),
	sqlMigration(trackerReadsTables),
	sqlMigration(coverTags),
	sqlMigration(volumeLanguages),
	sqlMigration(volumeRows),
	sqlMigration(coverIDs),
	migrateOnlinePerm,
	sqlMigration(aheadColumn),
}

// DB is an open SQLite database.
type DB struct {
	*sql.DB
	Path string
	// activity counts this process's writes that aren't library operations (downloads,
	// reads, watch checks and edits), see Mark
	activity *atomic.Int64
	// slugs is the data database's: InTx works out the changed library slugs
	slugs bool
}

// touch counts a write of this process that isn't a library operation's.
func (db *DB) touch() {
	if db.activity != nil {
		db.activity.Add(1)
	}
}

// Mark is how far the database's writes are, to tell later if others wrote since.
type Mark struct {
	version, activity int64
}

// Mark is how far the writes of others are now: other processes' commits
// (data_version: the process has one connection) and this process's downloads, reads and
// watch checks.
func (db *DB) Mark() (Mark, error) {
	var m Mark
	if err := db.QueryRow(`PRAGMA data_version`).Scan(&m.version); err != nil {
		return m, fmt.Errorf("data version: %w", err)
	}
	if db.activity != nil {
		m.activity = db.activity.Load()
	}
	return m, nil
}

// writtenSince says who wrote to the database since the mark (other than a library
// operation of this process), "" when nobody did.
func (db *DB) writtenSince(m Mark) (string, error) {
	now, err := db.Mark()
	switch {
	case err != nil:
		return "", err
	case now.version != m.version:
		return "another mangal process changed the database while it ran", nil
	case now.activity != m.activity:
		return "a download, read or watch check changed the database while it ran", nil
	}
	return "", nil
}

// Open opens (creating it if needed) the database at path and applies the migrations.
func Open(path string, migrations []Migration) (*DB, error) {
	return open(path, migrations, "NORMAL", false)
}

// open with the synchronous mode: NORMAL can lose the last commits on an OS crash (never
// corrupts), FULL syncs every commit. backup copies the database into backups/ before
// migrating an existing one.
func open(path string, migrations []Migration, synchronous string, backup bool) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// immediate transactions take the write lock when they start, so two processes can't both
	// read a version (or row) and then write based on it
	dsn := "file:" + escapeURIPath(path) + "?_txlock=immediate&_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(" + synchronous + ")&_pragma=foreign_keys(1)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// writes are serialized anyway, one connection avoids busy errors inside the process
	sqlDB.SetMaxOpenConns(1)

	db := &DB{DB: sqlDB, Path: path, activity: new(atomic.Int64)}
	if err := db.migrate(migrations, backup); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return db, nil
}

// escapeURIPath escapes what SQLite's URI file names would read as the query, the fragment
// or an escape.
func escapeURIPath(path string) string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
}

// InTx runs f in a transaction, committed when f returns nil, rolled back otherwise.
func (db *DB) InTx(f func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if db.slugs {
		if err := refreshSlugs(tx); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// inSecureTx is InTx with secure_delete on: what the transaction frees (an old or deleted
// value) is zeroed in the file, and the WAL is truncated after it so no older copy stays
// there. For secrets; the pragma only lasts the transaction.
func (db *DB) inSecureTx(f func(*sql.Tx) error) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	defer func() { _, _ = conn.ExecContext(ctx, `PRAGMA secure_delete = OFF`) }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// another process reading keeps WAL frames: the secret is still erased in the file,
	// the next checkpoint clears the rest
	if _, err := conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		log.Warn("checkpoint %s after a secret write: %s", db.Path, err)
	}
	return nil
}

// querier is a *DB or a *sql.Tx.
type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// queryAll runs the query and scans every row.
func queryAll[T any](q querier, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, v)
	}
	return all, rows.Err()
}

func (db *DB) migrate(migrations []Migration, backup bool) error {
	// an upgrade can take minutes: said before it starts, with a copy to go back to
	var current int
	if err := db.QueryRow("PRAGMA user_version").Scan(&current); err == nil && current > 0 && current < len(migrations) {
		msg := fmt.Sprintf("%s: migrating schema %d -> %d", db.Path, current, len(migrations))
		if backup {
			path, err := db.backup(current)
			if err != nil {
				return fmt.Errorf("back up before migrating: %w", err)
			}
			if path != "" {
				msg += fmt.Sprintf(", the old database is copied to %s (to go back: stop mangal, copy it over %s, run the old mangal)", path, db.Path)
			}
		}
		log.Info("%s", msg)
	}
	busy := 0
	from := -1
	for {
		start := time.Now()
		version, done, err := db.migrateOne(migrations)
		if from < 0 && err == nil {
			from = version
		}
		// a brand new file can be busy without waiting (busy_timeout doesn't apply) while
		// another process switches it to WAL; retrying is safe, the version is read again
		var sqliteErr *sqlite.Error
		if errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY && busy < 50 {
			busy++
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err == nil && !done && from > 0 {
			log.Info("%s: step %d/%d%s done in %s", db.Path, version+1, len(migrations), stepName(migrations[version]), time.Since(start).Round(time.Millisecond))
		}
		if err == nil && done && from > 0 && version > from {
			// a new file isn't news, an upgrade is (the start of a new mangal)
			log.Info("%s: schema %d -> %d", db.Path, from, version)
		}
		if err != nil || done {
			return err
		}
	}
}

// stepName is " (name)" of a named migration func, "" for an sqlMigration.
func stepName(m Migration) string {
	name := runtime.FuncForPC(reflect.ValueOf(m).Pointer()).Name()
	name = name[strings.LastIndex(name, ".")+1:]
	if name == "" || strings.HasPrefix(name, "func") {
		return ""
	}
	return " (" + name + ")"
}

// backup copies the database (VACUUM INTO, secrets included: it's the one to go back to)
// into backups/ next to it as a snapshot named after its schema, pruned like the others;
// "" when another process already migrated it.
func (db *DB) backup(schema int) (string, error) {
	// the write lock while copying: no process migrates before the copy is made
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return "", err
	}
	if version != schema {
		// another process migrated it, after its own copy
		return "", nil
	}
	dir := filepath.Join(filepath.Dir(db.Path), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path, err := newSnapshotFile(dir, fmt.Sprintf("schema%d", schema))
	if err != nil {
		return "", err
	}
	// the transaction holds db's only connection: the copy reads on another one
	src, err := sql.Open("sqlite", "file:"+escapeURIPath(db.Path)+"?_pragma=busy_timeout(10000)")
	if err == nil {
		_, err = src.Exec(`VACUUM INTO ?`, path)
		_ = src.Close()
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// migrateOne applies the next migration, if any, and is the version before it. The version
// is read inside the transaction, another process may have migrated while this one waited
// for the lock.
func (db *DB) migrateOne(migrations []Migration) (version int, done bool, err error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer func() {
		if err != nil || done {
			_ = tx.Rollback()
		}
	}()
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, false, err
	}
	if version > len(migrations) {
		return version, false, fmt.Errorf("schema version %d is newer than this mangal's %d", version, len(migrations))
	}
	if version == len(migrations) {
		return version, true, nil
	}
	if err := migrations[version](tx); err != nil {
		return version, false, fmt.Errorf("migration %d: %w", version+1, err)
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
		return version, false, err
	}
	return version, false, tx.Commit()
}

// OpenCache opens the cache database and removes its expired entries. It's only
// readable by the user (it has what the providers cached, logged in).
func OpenCache(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := privateFile(path); err != nil {
		return nil, err
	}
	db, err := Open(path, cacheMigrations)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	err = db.InTx(func(tx *sql.Tx) error {
		for _, table := range CacheTables {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE expires != 0 AND expires < ?`, now); err != nil {
				return fmt.Errorf("prune %s: %w", table, err)
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// OpenData opens the data database, only readable by the user: it has login tokens.
func OpenData(path string) (*DB, error) {
	if err := makePrivate(path); err != nil {
		return nil, err
	}
	// logins and the library: worth a sync per commit, WSL crashes do happen
	db, err := open(path, dataMigrations, "FULL", true)
	if err != nil {
		return nil, err
	}
	db.slugs = true
	return db, nil
}

// makePrivate makes the database (and its directory, when it's mangal's: data.path may
// be a folder of the user's) only accessible by the user, SQLite creates the -wal and -shm
// files with the database's permissions.
func makePrivate(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	ours := []string{filepath.Base(path), filepath.Base(path) + "-wal", filepath.Base(path) + "-shm", "backups"}
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return !slices.Contains(ours, e.Name()) }) {
		// MkdirAll's mode goes through the umask, and older mangals made it 0755
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return privateFile(path)
}

// privateFile creates the database file only readable by the user, or makes it so.
func privateFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		return err
	}
	_ = f.Close()
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(file, 0o600); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
