package storage

import (
	"database/sql"
	"fmt"
	"slices"

	"github.com/luevano/libmangal"
)

// OldID is a provider id still in the database that is now an old id of a provider
// (in its libmangal.ProviderInfo.History).
type OldID struct {
	Old, New, Name string
	// Sources is how many library mangas were downloaded from the old id.
	Sources int
	// Downloads is how many downloaded chapters use the old id.
	Downloads int
	// Reads is how many read chapters use the old id.
	Reads int
	// Watches is how many watches use the old id, WatchRuns how many of their checks.
	Watches, WatchRuns int
	// Bindings is how many metadata bindings use the old id.
	Bindings int
	// Tracking is how many trackings of mangas outside the library use the old id.
	Tracking int
	// Cache is how many cache entries use the old id (dropped when migrating).
	Cache int
}

// FindOldIDs lists the provider ids in the databases that are old ids of the loaders.
func (s Storage) FindOldIDs(loaders []libmangal.ProviderLoader) ([]OldID, error) {
	return FindOldIDs(s.Cache, s.Data, loaders)
}

// MigrateOldIDs moves the data of the old ids to their new ids, see MigrateOldIDs.
func (s Storage) MigrateOldIDs(oldIDs []OldID) error {
	return MigrateOldIDs(s.Cache, s.Data, oldIDs)
}

// FindOldIDs lists the provider ids in the databases that are old ids of the loaders.
func FindOldIDs(cache, data *DB, loaders []libmangal.ProviderLoader) ([]OldID, error) {
	var candidates []string
	for _, loader := range loaders {
		for _, alias := range loader.Info().History {
			// a current id (also an alias that kept it) isn't old
			if _, a, ok := libmangal.FindLoader(loaders, alias.ID); ok && a != nil && !slices.Contains(candidates, alias.ID) {
				candidates = append(candidates, alias.ID)
			}
		}
	}
	slices.Sort(candidates)

	var oldIDs []OldID
	for _, id := range candidates {
		loader, _, _ := libmangal.FindLoader(loaders, id)
		old := OldID{Old: id, New: loader.Info().ID, Name: loader.Info().Name}
		if err := data.QueryRow(`SELECT count(*) FROM library_sources WHERE provider = ?`, id).Scan(&old.Sources); err != nil {
			return nil, fmt.Errorf("count the library sources of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM downloads WHERE provider = ?`, id).Scan(&old.Downloads); err != nil {
			return nil, fmt.Errorf("count the downloads of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM reads WHERE provider = ?`, id).Scan(&old.Reads); err != nil {
			return nil, fmt.Errorf("count the reads of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM watches WHERE provider = ?`, id).Scan(&old.Watches); err != nil {
			return nil, fmt.Errorf("count the watches of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM watch_runs WHERE provider = ?`, id).Scan(&old.WatchRuns); err != nil {
			return nil, fmt.Errorf("count the watch runs of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM metadata_bindings WHERE provider = ?`, id).Scan(&old.Bindings); err != nil {
			return nil, fmt.Errorf("count the metadata bindings of %s: %w", id, err)
		}
		if err := data.QueryRow(`SELECT count(*) FROM tracking_sources WHERE provider = ?`, id).Scan(&old.Tracking); err != nil {
			return nil, fmt.Errorf("count the tracking of %s: %w", id, err)
		}
		n, err := countProviderRows(cache, id)
		if err != nil {
			return nil, fmt.Errorf("count the cache of %s: %w", id, err)
		}
		old.Cache = n
		if old.Sources+old.Downloads+old.Reads+old.Watches+old.WatchRuns+old.Bindings+old.Tracking+old.Cache != 0 {
			oldIDs = append(oldIDs, old)
		}
	}
	return oldIDs, nil
}

// MigrateOldIDs moves the library sources, downloads (and their titles' provider), reads, reader positions, watches, metadata bindings,
// tracking and dismissed health findings of each old id to its new id and drops
// its cache entries (they're rebuilt under the new id).
func MigrateOldIDs(cache, data *DB, oldIDs []OldID) error {
	err := data.InTx(func(tx *sql.Tx) error {
		for _, id := range oldIDs {
			// before the sources: a source moving to the new id takes the new id's tracking
			if err := migrateTracking(tx, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			// a source already under the new id wins
			if _, err := tx.Exec(`DELETE FROM library_sources WHERE provider = ? AND manga_id IN (SELECT manga_id FROM library_sources WHERE provider = ?)`, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if _, err := tx.Exec(`UPDATE library_sources SET provider = ? WHERE provider = ?`, id.New, id.Old); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if _, err := tx.Exec(`UPDATE downloads SET provider = ? WHERE provider = ?`, id.New, id.Old); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if _, err := tx.Exec(`UPDATE downloads SET title_provider = ? WHERE title_provider = ?`, id.New, id.Old); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if err := migrateReads(tx, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if err := migrateWatches(tx, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if err := migrateBindings(tx, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
			if err := migrateIgnores(tx, id.Old, id.New); err != nil {
				return fmt.Errorf("migrate %s: %w", id.Old, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return cache.InTx(func(tx *sql.Tx) error {
		for _, id := range oldIDs {
			for _, table := range CacheTables {
				if _, err := tx.Exec(`DELETE FROM `+table+` WHERE `+providerRows, id.Old); err != nil {
					return fmt.Errorf("drop the cache of %s: %w", id.Old, err)
				}
			}
		}
		return nil
	})
}
