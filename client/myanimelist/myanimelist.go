// Package myanimelist is the MyAnimeList metadata provider shared by every client, and its
// login. It needs the client id of a MyAnimeList API client, saved with the logins
// (cache.Auth.SetMyAnimeListClient).
package myanimelist

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/myanimelist"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	mlog "github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/util/cache"
	"golang.org/x/oauth2"
)

const (
	// refreshBefore is how long before the token expires it's refreshed (they last ~31 days).
	refreshBefore = 7 * 24 * time.Hour
)

// ErrNotConfigured is MyAnimeList without a client id.
var ErrNotConfigured = errors.New("not configured: set the client id of a MyAnimeList API client (accounts)")

var (
	mal      *myanimelist.MyAnimeList
	provider *metadata.ProviderWithCache
	// providerID is the client id provider was made with, a new one makes a new provider
	providerID string
	malLock    sync.Mutex

	account *logins.Account

	// httpClient is swapped in tests
	httpClient = loader.HTTPClient
)

func init() {
	account = logins.New(logins.Service{
		Name:         "myanimelist",
		History:      cache.MyAnimeListAuthHistory,
		LoggedOut:    func() (bool, error) { return logins.Auth().MyAnimeListLoggedOut() },
		SetLoggedOut: func(out bool) error { return logins.Auth().SetMyAnimeListLoggedOut(out) },
		DeleteToken:  func(user string) error { return logins.Auth().DeleteMyAnimeListAuthData(user) },
		Check:        checkLogin,
		Drop: func() error {
			m, err := client()
			if errors.Is(err, ErrNotConfigured) {
				return nil
			}
			if err != nil || !m.Authenticated() {
				return err
			}
			return m.Logout()
		},
	})
}

// Configured is true when MyAnimeList can be used: enabled (metadata.myanimelist.enabled),
// with a saved client id.
func Configured() bool {
	if !config.Metadata.MyAnimeList.Enabled.Get() {
		return false
	}
	id, _, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		mlog.Warn("myanimelist client: %s", err)
	}
	return id != ""
}

// MyAnimeList is the MyAnimeList metadata provider shared by every client, ErrNotConfigured
// without a client id. It makes no request: EnsureLogin logs in with the saved user.
func MyAnimeList() (*metadata.ProviderWithCache, error) {
	_, p, err := current()
	return p, err
}

// current is the client and the provider made with the saved client id.
func current() (*myanimelist.MyAnimeList, *metadata.ProviderWithCache, error) {
	malLock.Lock()
	defer malLock.Unlock()
	// the client id can change during the run (the TUI, another process for mangal serve)
	id, _, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		return nil, nil, fmt.Errorf("get the myanimelist client: %w", err)
	}
	if provider != nil && id == providerID {
		return mal, provider, nil
	}
	if id == "" {
		return nil, nil, ErrNotConfigured
	}

	m, p, err := build(id)
	if err != nil {
		return nil, nil, err
	}
	mal, provider, providerID = m, p, id
	return mal, provider, nil
}

// build is a MyAnimeList instance with the client id, and its concrete client.
func build(id string) (*myanimelist.MyAnimeList, *metadata.ProviderWithCache, error) {
	opts := myanimelist.DefaultOptions()
	opts.ClientID = id
	opts.HTTPClient = httpClient()
	m, err := myanimelist.NewMAL(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("create myanimelist: %w", err)
	}

	cacheOpts := metadata.DefaultProviderWithCacheOptions()
	cacheOpts.Provider = &guarded{MyAnimeList: m}
	cacheOpts.CacheStore = logins.Store
	// mangal binds provider mangas (client/bindings.go), not titles
	cacheOpts.NoTitleBindings = true
	cacheOpts.MatchScore = config.Metadata.MatchScore.Get
	p, err := metadata.NewProviderWithCache(cacheOpts)
	if err != nil {
		return nil, nil, fmt.Errorf("create myanimelist: %w", err)
	}
	// logged before any client sets its logger too (e.g. library commands)
	p.Logger().SetOnLog(mlog.ProviderHook("myanimelist"))
	return m, p, nil
}

// accounts are the instances of other mangal users' accounts, by MyAnimeList user.
var accounts sync.Map

// ForAccount is a MyAnimeList instance logged in as the saved account (a mangal user's
// other than the local one: their reads sync there), made once per process.
func ForAccount(ctx context.Context, user string) (*metadata.ProviderWithCache, error) {
	if p, ok := accounts.Load(user); ok {
		return p.(*metadata.ProviderWithCache), nil
	}
	id, _, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		return nil, fmt.Errorf("get the myanimelist client: %w", err)
	}
	if id == "" {
		return nil, ErrNotConfigured
	}
	var token oauth2.Token
	found, err := logins.Auth().GetMyAnimeListAuthData(user, &token)
	if err != nil {
		return nil, fmt.Errorf("get login of %q: %w", user, err)
	}
	if !found {
		return nil, fmt.Errorf("%q: %w", user, ErrUserNotFound)
	}
	if (Login{Expires: token.Expiry, token: token}).Expired() {
		return nil, &ExpiredError{User: user, On: token.Expiry}
	}
	m, p, err := build(id)
	if err != nil {
		return nil, err
	}
	if err := logInSaved(ctx, m, user, token); err != nil {
		if rejected(err) {
			return nil, &ExpiredError{User: user, On: time.Now()}
		}
		return nil, fmt.Errorf("log in %q: %w", user, err)
	}
	p2, _ := accounts.LoadOrStore(user, p)
	return p2.(*metadata.ProviderWithCache), nil
}

// guarded stops searching once MyAnimeList refused the client id: the first search says so,
// the next ones find nothing instead of failing every metadata search.
type guarded struct {
	*myanimelist.MyAnimeList
	refused atomic.Bool
}

func (g *guarded) Search(ctx context.Context, query string) ([]metadata.Metadata, error) {
	if g.refused.Load() {
		return nil, nil
	}
	mangas, err := g.MyAnimeList.Search(ctx, query)
	if errors.Is(err, myanimelist.ErrInvalidClientID) {
		g.refused.Store(true)
		return nil, fmt.Errorf("myanimelist refused the client id (accounts), not searched again until it changes: %w", err)
	}
	return mangas, err
}

func client() (*myanimelist.MyAnimeList, error) {
	m, _, err := current()
	return m, err
}

// oauthContext makes the oauth requests use mangal's http client.
func oauthContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, httpClient())
}

// EnsureLogin logs into MyAnimeList with the saved user once per process (see CheckLogin).
// A cancelled attempt is tried again by the next call.
func EnsureLogin(ctx context.Context) error {
	if _, err := MyAnimeList(); err != nil {
		return err
	}
	return account.Ensure(ctx)
}

// Login is the saved login of the last MyAnimeList user.
type Login struct {
	User    string
	Expires time.Time
	// Err is why the login couldn't be checked this run (e.g. offline).
	Err   error
	token oauth2.Token
}

// Expired is true once the token expired and can't be refreshed (MyAnimeList rejected it).
func (l Login) Expired() bool {
	return l.token.RefreshToken == "" && !l.Expires.IsZero() && time.Now().After(l.Expires)
}

// SavedLogin is the last user's saved login, read locally (no request). There's none after
// a logout, until the next login.
func SavedLogin() (Login, bool, error) {
	user, err := account.LastUser()
	if err != nil || user == "" {
		return Login{}, false, err
	}
	var token oauth2.Token
	found, err := logins.Auth().GetMyAnimeListAuthData(user, &token)
	if err != nil || !found {
		return Login{}, false, err
	}
	return Login{User: user, Expires: token.Expiry, Err: account.Err(), token: token}, true, nil
}

// CheckLogin logs into MyAnimeList with the saved login, unless it already is or the login
// expired. The token is refreshed when it expires soon, one MyAnimeList rejects is marked
// expired.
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
	account.SetErr(ctx, err, rejected(err))
	if err != nil {
		return fmt.Errorf("log in %q: %w", login.User, err)
	}
	return nil
}

// rejected is a token or refresh token MyAnimeList rejected.
func rejected(err error) bool {
	return errors.Is(err, metadata.ErrUnauthorized) || errors.Is(err, myanimelist.ErrRefreshRejected)
}

// logInSaved logs in with the saved token of the user, refreshed first when it expires
// soon, or when MyAnimeList rejects it. A rejected refresh marks the login expired.
func logInSaved(ctx context.Context, m *myanimelist.MyAnimeList, user string, token oauth2.Token) error {
	refreshed := false
	if token.RefreshToken != "" && !token.Expiry.IsZero() && time.Until(token.Expiry) < refreshBefore {
		if err := refresh(ctx, user, &token); err != nil {
			// offline: the token may still be good
			if rejected(err) || time.Now().After(token.Expiry) {
				return err
			}
		} else {
			refreshed = true
		}
	}

	err := m.Login(ctx, token.AccessToken)
	if errors.Is(err, metadata.ErrUnauthorized) && !refreshed && token.RefreshToken != "" {
		if err := refresh(ctx, user, &token); err != nil {
			return err
		}
		err = m.Login(ctx, token.AccessToken)
	}
	if errors.Is(err, metadata.ErrUnauthorized) {
		if err := logins.Auth().ExpireMyAnimeListAuthData(user); err != nil {
			return err
		}
	}
	return err
}

// refresh gets a new token with the refresh token and saves it. A rejected refresh marks
// the login expired.
func refresh(ctx context.Context, user string, token *oauth2.Token) error {
	id, secret, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		return fmt.Errorf("get the myanimelist client: %w", err)
	}
	fresh, err := myanimelist.RefreshTokenContext(oauthContext(ctx), id, secret, token.RefreshToken)
	if errors.Is(err, myanimelist.ErrRefreshRejected) {
		if err := logins.Auth().ExpireMyAnimeListAuthData(user); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	if fresh.RefreshToken == "" {
		fresh.RefreshToken = token.RefreshToken
	}
	if err := logins.Auth().SetMyAnimeListAuthData(user, fresh); err != nil {
		return fmt.Errorf("save the refreshed login: %w", err)
	}
	*token = *fresh
	return nil
}

// ResetLogin is ResetLoginContext with context.Background.
func ResetLogin() {
	if err := ResetLoginContext(context.Background()); err != nil {
		mlog.Warn("myanimelist logout: %s", err)
	}
}

// ResetLoginContext logs out of this process's session and makes the next EnsureLogin log
// in again with the saved login (it changed, e.g. from a TUI while `mangal serve` runs).
func ResetLoginContext(ctx context.Context) error {
	return account.Reset(ctx)
}

// SetClient saves the MyAnimeList API client, an empty id removes it. The next MyAnimeList
// uses it, and the saved login is tried again with it.
func SetClient(id, secret string) error {
	id, secret = strings.Join(strings.Fields(id), ""), strings.Join(strings.Fields(secret), "")
	if err := logins.Auth().SetMyAnimeListClient(id, secret); err != nil {
		return fmt.Errorf("save the myanimelist client: %w", err)
	}
	ResetLogin()
	return nil
}

// Client is the saved MyAnimeList API client, an empty id if none.
func Client() (id, secret string, err error) {
	return logins.Auth().MyAnimeListClient()
}
