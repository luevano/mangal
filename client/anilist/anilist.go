package anilist

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/anilist"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	mlog "github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/util/cache"
	"golang.org/x/oauth2"
)

// expiringSoon is how long before the login expires the notice starts.
const expiringSoon = 7 * 24 * time.Hour

var (
	anilistOnce = sync.OnceValues(newAnilist)

	account *logins.Account

	// httpClient is swapped in tests
	httpClient = loader.HTTPClient
)

func init() {
	account = logins.New(logins.Service{
		Name:         "anilist",
		History:      cache.AnilistAuthHistory,
		LoggedOut:    func() (bool, error) { return logins.Auth().AnilistLoggedOut() },
		SetLoggedOut: func(out bool) error { return logins.Auth().SetAnilistLoggedOut(out) },
		DeleteToken:  func(user string) error { return logins.Auth().DeleteAnilistAuthData(user) },
		Check:        checkLogin,
		Drop: func() error {
			ani, err := Anilist()
			if err != nil || !ani.Authenticated() {
				return err
			}
			return ani.Logout()
		},
	})
}

// Anilist is the AniList metadata provider shared by every client. It makes no request:
// EnsureLogin logs in with the saved user.
func Anilist() (*metadata.ProviderWithCache, error) {
	return anilistOnce()
}

// anilistOptions are the AniList options from the config.
func anilistOptions() anilist.Options {
	o := anilist.DefaultOptions()
	o.HTTPClient = httpClient()
	o.TagRankMin = config.Metadata.Anilist.TagRankMin.Get()
	return o
}

func newAnilist() (*metadata.ProviderWithCache, error) {
	ani, err := anilist.NewAnilist(anilistOptions())
	if err != nil {
		return nil, fmt.Errorf("create anilist: %w", err)
	}

	opts := metadata.DefaultProviderWithCacheOptions()
	opts.Provider = ani
	opts.CacheStore = logins.Store
	// mangal binds provider mangas (client/bindings.go), not titles
	opts.NoTitleBindings = true
	opts.MatchScore = config.Metadata.MatchScore.Get

	provider, err := metadata.NewProviderWithCache(opts)
	if err != nil {
		return nil, fmt.Errorf("create anilist: %w", err)
	}
	// logged before any client sets its logger too (e.g. library commands)
	provider.Logger().SetOnLog(mlog.ProviderHook("anilist"))
	return provider, nil
}

// EnsureLogin logs into AniList with the saved user once per process (see CheckLogin).
// A cancelled attempt is tried again by the next call.
func EnsureLogin(ctx context.Context) error {
	return account.Ensure(ctx)
}

// Login is the saved login of the last Anilist user.
type Login struct {
	User    string
	Expires time.Time
	// Err is why the login couldn't be checked this run (e.g. offline).
	Err   error
	token oauth2.Token
}

// Expired is true once the token's expiry passed, or Anilist rejected it (marked expired then).
func (l Login) Expired() bool {
	return !l.Expires.IsZero() && time.Now().After(l.Expires)
}

// SavedLogin is the last user's saved login, read locally (no request). There's none after
// a logout, until the next login.
func SavedLogin() (Login, bool, error) {
	user, err := account.LastUser()
	if err != nil || user == "" {
		return Login{}, false, err
	}
	var token oauth2.Token
	found, err := logins.Auth().GetAnilistAuthData(user, &token)
	if err != nil || !found {
		return Login{}, false, err
	}
	return Login{User: user, Expires: token.Expiry, Err: account.Err(), token: token}, true, nil
}

// CheckLogin logs into Anilist with the saved login, unless it already is or the login
// expired. A token Anilist rejects is marked expired.
func CheckLogin(ctx context.Context) error {
	return account.CheckLogin(ctx)
}

func checkLogin(ctx context.Context) error {
	ani, err := Anilist()
	if err != nil {
		return err
	}
	if ani.Authenticated() {
		return nil
	}
	login, found, err := SavedLogin()
	if err != nil || !found || login.Expired() {
		return err
	}

	err = ani.LoginContext(ctx, login.token.AccessToken)
	unauthorized := errors.Is(err, metadata.ErrUnauthorized)
	account.SetErr(ctx, err, unauthorized)
	if unauthorized {
		if err := logins.Auth().ExpireAnilistAuthData(login.User); err != nil {
			return err
		}
	}
	if err != nil {
		return fmt.Errorf("log in %q: %w", login.User, err)
	}
	return nil
}

// LoginNotice tells when the saved login expired or expires soon, empty otherwise.
// It's read locally: a token Anilist rejects shows up from the next run.
func LoginNotice() string {
	login, found, err := SavedLogin()
	if err != nil || !found || login.Expires.IsZero() {
		return ""
	}
	how := "log in again from the accounts; forgetting the user there stops this notice"
	switch {
	case login.Expired():
		return fmt.Sprintf("The Anilist login of %q expired on %s, %s.", login.User, login.Expires.Format(time.DateOnly), how)
	case time.Until(login.Expires) < expiringSoon:
		return fmt.Sprintf("The Anilist login of %q expires on %s, %s.", login.User, login.Expires.Format(time.DateOnly), how)
	}
	return ""
}

// ResetLogin is ResetLoginContext with context.Background.
func ResetLogin() {
	if err := ResetLoginContext(context.Background()); err != nil {
		mlog.Warn("anilist logout: %s", err)
	}
}

// ResetLoginContext logs out of this process's session and makes the next EnsureLogin log
// in again with the saved login (it changed, e.g. from a TUI while `mangal serve` runs).
func ResetLoginContext(ctx context.Context) error {
	return account.Reset(ctx)
}

// accounts are the instances of other mangal users' accounts, by AniList user.
var accounts sync.Map

// ForAccount is an AniList instance logged in as the saved account (a mangal user's other
// than the local one: their reads sync there), made once per process.
func ForAccount(ctx context.Context, user string) (*metadata.ProviderWithCache, error) {
	if p, ok := accounts.Load(user); ok {
		return p.(*metadata.ProviderWithCache), nil
	}
	var token oauth2.Token
	found, err := logins.Auth().GetAnilistAuthData(user, &token)
	if err != nil {
		return nil, fmt.Errorf("get login of %q: %w", user, err)
	}
	if !found {
		return nil, fmt.Errorf("%q: %w", user, ErrUserNotFound)
	}
	if !token.Expiry.IsZero() && time.Now().After(token.Expiry) {
		return nil, &ExpiredError{User: user, On: token.Expiry}
	}
	p, err := newAnilist()
	if err != nil {
		return nil, err
	}
	if err := p.LoginContext(ctx, token.AccessToken); err != nil {
		if errors.Is(err, metadata.ErrUnauthorized) {
			return nil, errors.Join(&ExpiredError{User: user, On: time.Now()}, logins.Auth().ExpireAnilistAuthData(user))
		}
		return nil, fmt.Errorf("log in %q: %w", user, err)
	}
	p2, _ := accounts.LoadOrStore(user, p)
	return p2.(*metadata.ProviderWithCache), nil
}
