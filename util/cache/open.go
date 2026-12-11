package cache

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/storage/legacy"
)

var (
	openOnce sync.Once
	st       storage.Storage
	openErr  error
	notices  []string
)

// Open opens the cache and data databases (once per process) and converts the old
// cache files, if any.
func Open() error {
	_, err := Storage()
	return err
}

// Close closes the databases, if they were opened. Only when mangal exits.
func Close() error {
	var errs []error
	for _, db := range []*storage.DB{st.Cache, st.Data} {
		if db != nil {
			errs = append(errs, db.Close())
		}
	}
	return errors.Join(errs...)
}

// Notices are messages for the user from opening the storage (e.g. the old cache was
// converted), to show once.
func Notices() []string {
	return notices
}

// AddNotice adds a message to Notices, from what runs right after opening the storage
// (the settings import).
func AddNotice(notice string) {
	if !slices.Contains(notices, notice) {
		notices = append(notices, notice)
	}
}

// Storage is mangal's databases, opened once per process.
func Storage() (storage.Storage, error) {
	openOnce.Do(func() {
		var cacheDB, dataDB *storage.DB
		cacheDB, openErr = storage.OpenCache(filepath.Join(path.Cache(), storage.FilenameCache))
		if openErr != nil {
			return
		}
		dataDB, openErr = storage.OpenData(filepath.Join(path.Data(), storage.FilenameData))
		if openErr != nil {
			_ = cacheDB.Close()
			return
		}
		st = storage.Storage{Cache: cacheDB, Data: dataDB}
		if notice := legacy.Import(path.Cache(), dataDB); notice != "" {
			notices = append(notices, notice)
		}
		if notice := useKeyring(dataDB); notice != "" {
			notices = append(notices, notice)
		}
		if notice := moveConfigClient(dataDB); notice != "" {
			notices = append(notices, notice)
		}
		if notice := moveServeTokens(dataDB); notice != "" {
			notices = append(notices, notice)
		}
		if err := config.UseStore(st.Settings(keyring)); err != nil {
			notices = append(notices, fmt.Sprintf("Couldn't read the settings from the database, the defaults are used: %s", err))
		}
	})
	return st, openErr
}

// Settings are the settings stored in the data database (secrets with the logins).
func Settings() (storage.Settings, error) {
	s, err := Storage()
	return s.Settings(keyring), err
}

// SettingsOf are the settings stored in the databases st.
func SettingsOf(st storage.Storage) storage.Settings {
	return st.Settings(keyring)
}

// Watches are the watched mangas and their checks.
func Watches() (storage.Watches, error) {
	s, err := Storage()
	return s.Watches(), err
}
