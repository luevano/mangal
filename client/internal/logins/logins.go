// Package logins is what the AniList, Kitsu and MyAnimeList clients share: the saved users,
// the logout that sticks across runs and the login of this process (once, serialized).
package logins

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	mlog "github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/philippgille/gokv"
)

var stores atomic.Pointer[func() (storage.Storage, error)]

// Use makes the logins use the databases core gives (through client.Use).
func Use(st func() (storage.Storage, error)) { stores.Store(&st) }

// Stores are the databases Use gave.
func Stores() (storage.Storage, error) {
	st := stores.Load()
	if st == nil || *st == nil {
		return storage.Storage{}, errors.New("no databases: core gives them (client.Use)")
	}
	return (*st)()
}

// Auth is the saved logins and secrets of the databases Use gave (failing without them).
func Auth() cache.Auth { return cache.AuthFrom(Stores()) }

// Store is the metadata cache store of the databases Use gave (cache.StoreOf).
func Store(dbName, bucketName string) (gokv.Store, error) {
	st, err := Stores()
	if err != nil {
		return nil, err
	}
	return cache.StoreOf(st, dbName, bucketName)
}

// LocalUser is the user mangal on this machine is (cache.LocalUserOf).
func LocalUser() (string, error) {
	st, err := Stores()
	if err != nil {
		return "", err
	}
	return cache.LocalUserOf(st)
}

// ErrUserNotFound is a user of the history without a saved login (it's removed from the history).
var ErrUserNotFound = errors.New("saved login not found")

// ServerCallback is the callback at path of the mangal serve at serve.url, the redirect of
// a tracker's "server" mode (its key in the errors).
func ServerCallback(key, path string) (string, error) {
	base := config.Serve.URL.Get()
	if base == "" {
		return "", fmt.Errorf("%s is server but serve.url isn't set: set it to the address the server is reached at", key)
	}
	return base + path, nil
}

// ExpiredError is a saved login that expired, or the service rejected.
type ExpiredError struct {
	User string
	On   time.Time
}

func (e *ExpiredError) Error() string {
	return fmt.Sprintf("the login of %q expired on %s, log in again", e.User, e.On.Format(time.DateOnly))
}

// Service is how a metadata service's logins are saved and checked.
type Service struct {
	// Name is the service's, in errors and logs (e.g. "anilist").
	Name string
	// History is its auth history key (the saved users).
	History string
	// LoggedOut and SetLoggedOut read and save the logout that sticks across runs.
	LoggedOut    func() (bool, error)
	SetLoggedOut func(bool) error
	// DeleteToken deletes the saved login of the user.
	DeleteToken func(user string) error
	// Check logs in with the last user's saved login, unless logged in already or it
	// expired. It runs holding the login lock.
	Check func(ctx context.Context) error
	// Drop logs this process out (no request), if it's logged in.
	Drop func() error
}

// Account is a service's saved logins and the login of this process.
type Account struct {
	Service

	// sem serializes the logins, a channel so waiting can be cancelled
	sem   chan struct{}
	tried bool

	errMu sync.Mutex
	err   error
}

// New is the account of the service.
func New(s Service) *Account {
	return &Account{Service: s, sem: make(chan struct{}, 1)}
}

func (a *Account) lock(ctx context.Context) error {
	select {
	case a.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *Account) unlock() { <-a.sem }

// Ensure logs in with the saved user once per process (see Check). A cancelled attempt is
// tried again by the next call.
func (a *Account) Ensure(ctx context.Context) error {
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	if a.tried {
		return nil
	}
	err := a.Check(ctx)
	if ctx.Err() == nil {
		a.tried = true
	}
	if err != nil {
		mlog.Warn("%s login: %s", a.Name, err)
	}
	return err
}

// CheckLogin runs Check holding the login lock.
func (a *Account) CheckLogin(ctx context.Context) error {
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	return a.Check(ctx)
}

// Reset logs this process out and makes the next Ensure log in again with the saved login
// (it changed, e.g. from a TUI while `mangal serve` runs).
func (a *Account) Reset(ctx context.Context) error {
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	a.tried = false
	return a.Drop()
}

// Login runs login holding the login lock (so Ensure doesn't race it), and is the user it
// logged in.
func (a *Account) Login(ctx context.Context, login func() (metadata.User, error)) (metadata.User, error) {
	if err := a.lock(ctx); err != nil {
		return nil, err
	}
	defer a.unlock()
	user, err := login()
	if err != nil {
		return nil, err
	}
	a.tried = true
	if user == nil {
		return nil, fmt.Errorf("%s returned no user", a.Name)
	}
	return user, nil
}

// Logout logs out, also of the next runs: the saved login stays (a login picks it from the
// saved users) but isn't used on startup until the next login.
func (a *Account) Logout(ctx context.Context) error {
	if err := a.lock(ctx); err != nil {
		return err
	}
	defer a.unlock()
	a.tried = true
	if err := a.SetLoggedOut(true); err != nil {
		return fmt.Errorf("save the logout: %w", err)
	}
	return a.Drop()
}

// SetErr keeps why the login of this run failed (Err), nil when it didn't or it was
// rejected (the login is marked expired then) or cancelled.
func (a *Account) SetErr(ctx context.Context, err error, rejected bool) {
	a.errMu.Lock()
	defer a.errMu.Unlock()
	a.err = nil
	if err != nil && !rejected && ctx.Err() == nil {
		a.err = err
	}
}

// Err is why the login couldn't be checked this run (e.g. offline).
func (a *Account) Err() error {
	a.errMu.Lock()
	defer a.errMu.Unlock()
	return a.err
}

// Users are the users with a saved login, the last one logged in last.
func (a *Account) Users() ([]string, error) {
	var history cache.UserHistory
	if _, err := Auth().GetAuthHistory(a.History, &history); err != nil {
		return nil, fmt.Errorf("get %s users: %w", a.Name, err)
	}
	return history.Get(), nil
}

// LastUser is the user of the startup login, empty after a logout or without users.
func (a *Account) LastUser() (string, error) {
	if out, err := a.LoggedOut(); err != nil || out {
		return "", err
	}
	users, err := a.Users()
	if err != nil || len(users) == 0 {
		return "", err
	}
	return users[len(users)-1], nil
}

// UpdateUsers changes the saved users.
func (a *Account) UpdateUsers(update func(*cache.UserHistory)) error {
	var history cache.UserHistory
	if _, err := Auth().GetAuthHistory(a.History, &history); err != nil {
		return fmt.Errorf("get %s users: %w", a.Name, err)
	}
	update(&history)
	if err := Auth().SetAuthHistory(a.History, history); err != nil {
		return fmt.Errorf("set %s users: %w", a.Name, err)
	}
	return nil
}

// NotFound drops the user without a saved login from the history, its error matches
// ErrUserNotFound.
func (a *Account) NotFound(user string) error {
	if err := a.UpdateUsers(func(h *cache.UserHistory) { h.Delete(user) }); err != nil {
		return err
	}
	return fmt.Errorf("%q: %w", user, ErrUserNotFound)
}

// OnLogin runs after a mangal user's new login to a service (its History key) was saved,
// set once at startup: the client sends the user's pending tracking there. It logs its own
// errors.
var OnLogin func(ctx context.Context, user, history string)

func loggedIn(ctx context.Context, user, history string) {
	if OnLogin != nil {
		OnLogin(ctx, user, history)
	}
}

// LoggedIn makes the user the last one, so it logs in on startup again.
func (a *Account) LoggedIn(ctx context.Context, u metadata.User) error {
	if err := a.UpdateUsers(func(h *cache.UserHistory) { h.Add(u.Name()) }); err != nil {
		return err
	}
	if err := a.SetLoggedOut(false); err != nil {
		return fmt.Errorf("save the login: %w", err)
	}
	if local, err := LocalUser(); err == nil {
		loggedIn(ctx, local, a.History)
	}
	return nil
}

// LoggedInFor saves the account as the mangal user's (another than the local one) login
// to the service.
func (a *Account) LoggedInFor(ctx context.Context, user, account string) error {
	if err := Auth().AddAuthAccount(user, a.History, account); err != nil {
		return err
	}
	loggedIn(ctx, user, a.History)
	return nil
}

// Forget deletes the saved login of the user.
func (a *Account) Forget(user string) error {
	if err := a.DeleteToken(user); err != nil {
		return fmt.Errorf("delete login of %q: %w", user, err)
	}
	return a.UpdateUsers(func(h *cache.UserHistory) { h.Delete(user) })
}
