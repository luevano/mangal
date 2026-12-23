// Package mangaupdates is the MangaUpdates metadata provider shared by every client, and
// its login.
package mangaupdates

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/mangaupdates"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	mlog "github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/util/cache"
)

var (
	mu_    *mangaupdates.MangaUpdates
	muOnce = sync.OnceValues(newShared)

	account *logins.Account

	// httpClient is swapped in tests
	httpClient = loader.HTTPClient
)

func init() {
	account = logins.New(logins.Service{
		Name:         "mangaupdates",
		History:      cache.MangaUpdatesAuthHistory,
		LoggedOut:    func() (bool, error) { return logins.Auth().MangaUpdatesLoggedOut() },
		SetLoggedOut: func(out bool) error { return logins.Auth().SetMangaUpdatesLoggedOut(out) },
		DeleteToken:  func(user string) error { return logins.Auth().DeleteMangaUpdatesAuthData(user) },
		Check:        checkLogin,
		Drop: func() error {
			m, err := client()
			if err != nil || !m.Authenticated() {
				return err
			}
			return m.Logout()
		},
	})
}

// MangaUpdates is the MangaUpdates metadata provider shared by every client. It makes no
// request: EnsureLogin logs in with the saved user.
func MangaUpdates() (*metadata.ProviderWithCache, error) {
	return muOnce()
}

func newShared() (*metadata.ProviderWithCache, error) {
	p, m, err := build()
	if err != nil {
		return nil, err
	}
	// the login methods are only on the concrete client
	mu_ = m
	return p, nil
}

// build is a MangaUpdates instance and its concrete client.
func build() (*metadata.ProviderWithCache, *mangaupdates.MangaUpdates, error) {
	opts := mangaupdates.DefaultOptions()
	opts.HTTPClient = httpClient()
	m, err := mangaupdates.NewMangaUpdates(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("create mangaupdates: %w", err)
	}
	cacheOpts := metadata.DefaultProviderWithCacheOptions()
	cacheOpts.Provider = m
	cacheOpts.CacheStore = logins.Store
	// mangal binds provider mangas (client/bindings.go), not titles
	cacheOpts.NoTitleBindings = true
	cacheOpts.MatchScore = config.Metadata.MatchScore.Get
	p, err := metadata.NewProviderWithCache(cacheOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("create mangaupdates: %w", err)
	}
	p.Logger().SetOnLog(mlog.ProviderHook("mangaupdates"))
	return p, m, nil
}

func client() (*mangaupdates.MangaUpdates, error) {
	if _, err := MangaUpdates(); err != nil {
		return nil, err
	}
	return mu_, nil
}

// accounts are the instances of other mangal users' accounts, by MangaUpdates user.
var accounts sync.Map

// ForAccount is a MangaUpdates instance logged in as the saved account (a mangal user's
// other than the local one: their reads sync there), made once per process.
func ForAccount(ctx context.Context, user string) (*metadata.ProviderWithCache, error) {
	if p, ok := accounts.Load(user); ok {
		return p.(*metadata.ProviderWithCache), nil
	}
	token, found, err := saved(user)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%q: %w", user, ErrUserNotFound)
	}
	if !token.Expired.IsZero() {
		return nil, &ExpiredError{User: user, On: token.Expired}
	}
	p, m, err := build()
	if err != nil {
		return nil, err
	}
	if err := logInSaved(ctx, m, user, token); err != nil {
		if errors.Is(err, metadata.ErrUnauthorized) {
			return nil, &ExpiredError{User: user, On: time.Now()}
		}
		return nil, fmt.Errorf("log in %q: %w", user, err)
	}
	p2, _ := accounts.LoadOrStore(user, p)
	return p2.(*metadata.ProviderWithCache), nil
}

func saved(user string) (cache.MangaUpdatesToken, bool, error) {
	var token cache.MangaUpdatesToken
	found, err := logins.Auth().GetMangaUpdatesAuthData(user, &token)
	if err != nil {
		return token, false, fmt.Errorf("get login of %q: %w", user, err)
	}
	return token, found, nil
}

// logInSaved logs in with the saved session of the user. A rejected one marks the login
// expired: the password isn't kept, nothing renews it.
func logInSaved(ctx context.Context, m *mangaupdates.MangaUpdates, user string, token cache.MangaUpdatesToken) error {
	err := m.Login(ctx, token.SessionToken)
	if errors.Is(err, metadata.ErrUnauthorized) {
		if err := logins.Auth().ExpireMangaUpdatesAuthData(user); err != nil {
			return err
		}
	}
	return err
}

// Expire marks the account's login expired (MangaUpdates rejected its session while in
// use) and drops this process's logins of it.
func Expire(ctx context.Context, user string) error {
	if err := logins.Auth().ExpireMangaUpdatesAuthData(user); err != nil {
		return err
	}
	accounts.Delete(user)
	return account.Reset(ctx)
}

// EnsureLogin logs into MangaUpdates with the saved user once per process (see
// CheckLogin). A cancelled attempt is tried again by the next call.
func EnsureLogin(ctx context.Context) error {
	return account.Ensure(ctx)
}

// Login is the saved login of the last MangaUpdates user.
type Login struct {
	User string
	// ExpiredOn is when MangaUpdates rejected the session, zero while it hasn't: the API
	// gives sessions no expiry.
	ExpiredOn time.Time
	// Err is why the login couldn't be checked this run (e.g. offline).
	Err   error
	token cache.MangaUpdatesToken
}

// Expired is true once MangaUpdates rejected the session.
func (l Login) Expired() bool { return !l.ExpiredOn.IsZero() }

// SavedLogin is the last user's saved login, read locally (no request). There's none after
// a logout, until the next login.
func SavedLogin() (Login, bool, error) {
	user, err := account.LastUser()
	if err != nil || user == "" {
		return Login{}, false, err
	}
	token, found, err := saved(user)
	if err != nil || !found {
		return Login{}, false, err
	}
	return Login{User: user, ExpiredOn: token.Expired, Err: account.Err(), token: token}, true, nil
}

// CheckLogin logs into MangaUpdates with the saved login, unless it already is or the
// login expired.
func CheckLogin(ctx context.Context) error {
	return account.CheckLogin(ctx)
}

func checkLogin(ctx context.Context) error {
	m, err := client()
	if err != nil {
		return err
	}
	if m.Authenticated() {
		return nil
	}
	login, found, err := SavedLogin()
	if err != nil || !found || login.Expired() {
		return err
	}
	err = logInSaved(ctx, m, login.User, login.token)
	account.SetErr(ctx, err, errors.Is(err, metadata.ErrUnauthorized))
	if err != nil {
		return fmt.Errorf("log in %q: %w", login.User, err)
	}
	return nil
}

// ResetLogin is ResetLoginContext with context.Background.
func ResetLogin() {
	if err := ResetLoginContext(context.Background()); err != nil {
		mlog.Warn("mangaupdates logout: %s", err)
	}
}

// ResetLoginContext logs out of this process's session and makes the next EnsureLogin log
// in again with the saved login (it changed, e.g. from a TUI while `mangal serve` runs).
func ResetLoginContext(ctx context.Context) error {
	return account.Reset(ctx)
}
