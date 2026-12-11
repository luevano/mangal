package loader

import (
	"errors"
	"sync/atomic"

	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/philippgille/gokv"
)

var stores atomic.Pointer[func() (storage.Storage, error)]

// Use makes the providers cache in and read their secrets from the databases core gives
// (through client.Use).
func Use(st func() (storage.Storage, error)) { stores.Store(&st) }

func databases() (storage.Storage, error) {
	st := stores.Load()
	if st == nil || *st == nil {
		return storage.Storage{}, errors.New("no databases: core gives them (client.Use)")
	}
	return (*st)()
}

// cacheStore is a provider's cache store in the databases Use gave (cache.StoreOf).
func cacheStore(dbName, bucketName string) (gokv.Store, error) {
	st, err := databases()
	if err != nil {
		return nil, err
	}
	return cache.StoreOf(st, dbName, bucketName)
}

func auth() cache.Auth { return cache.AuthFrom(databases()) }
