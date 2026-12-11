package client

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// App is what client keeps of the app uses of it: mangal's databases (the provider
// registry's library index and locks, the downloads' records and bindings, the reads'
// tracking) and its library operations. core gives its own (Use), where it builds its Env.
type App struct {
	Storage func() (storage.Storage, error)
	// Operation runs do as an operation "mangal library undo" can undo (core.Ops.Run) and
	// returns the snapshot.
	Operation func(ctx context.Context, kind, summary string, do func(library.Journal) error) (snapshot string, err error)
}

var app atomic.Pointer[App]

// Use makes client work with the app's databases and operations.
func Use(a App) {
	app.Store(&a)
	logins.Use(a.Storage)
	loader.Use(a.Storage)
}

// Stores are the databases Use gave.
func Stores() (storage.Storage, error) {
	a := app.Load()
	if a == nil || a.Storage == nil {
		return storage.Storage{}, errors.New("no databases: core gives them (client.Use)")
	}
	return a.Storage()
}

func stores() (storage.Storage, error) { return Stores() }

// auth is the saved logins and secrets of the databases Use gave.
func auth() cache.Auth { return cache.AuthFrom(stores()) }

// Operation runs do as the app's library operation (Use), returns the snapshot.
func Operation(ctx context.Context, kind, summary string, do func(library.Journal) error) (string, error) {
	a := app.Load()
	if a == nil || a.Operation == nil {
		return "", errors.New("no library operations: core gives them (client.Use)")
	}
	return a.Operation(ctx, kind, summary, do)
}

// localUser is the user mangal on this machine is (cache.LocalUserOf).
func localUser() (string, error) {
	st, err := stores()
	if err != nil {
		return "", err
	}
	return cache.LocalUserOf(st)
}

func libraryStore() (storage.Library, error) {
	st, err := stores()
	return st.Library(), err
}

func bindingsStore() (storage.Bindings, error) {
	st, err := stores()
	return st.Bindings(), err
}

func watchesStore() (storage.Watches, error) {
	st, err := stores()
	return st.Watches(), err
}
