package myanimelist

import (
	"context"
	"fmt"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/myanimelist"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/util/cache"
	"golang.org/x/oauth2"
)

// ErrUserNotFound is a user of the history without a saved login (it's removed from the history).
var ErrUserNotFound = logins.ErrUserNotFound

// ExpiredError is a saved login that expired, or MyAnimeList rejected.
type ExpiredError = logins.ExpiredError

// Users are the users with a saved login, the last one logged in last.
func Users() ([]string, error) {
	return account.Users()
}

// withLogin runs the login holding the login lock, so EnsureLogin doesn't race it.
func withLogin(ctx context.Context, login func(*myanimelist.MyAnimeList) error) (metadata.User, error) {
	m, err := client()
	if err != nil {
		return nil, err
	}
	return account.Login(ctx, func() (metadata.User, error) {
		if err := login(m); err != nil {
			return nil, err
		}
		return m.User(), nil
	})
}

// ServerRedirect is the redirect of metadata.myanimelist.redirect = "server": serve.url's
// callback (oauth.MyAnimeListLoginOption.RedirectTo), "" in local mode.
func ServerRedirect() (string, error) {
	if config.Metadata.MyAnimeList.Redirect.Get() != "server" {
		return "", nil
	}
	return logins.ServerCallback("metadata.myanimelist.redirect", oauth.MyAnimeListCallbackPath)
}

// RedirectURL is the App Redirect URL the MyAnimeList API client must be registered with
// in the configured mode.
func RedirectURL() (string, error) {
	if to, err := ServerRedirect(); err != nil || to != "" {
		return to, err
	}
	return oauth.MyAnimeListServerCallbackURL, nil
}

// LoginNew authorizes mangal with the configured MyAnimeList API client in the browser,
// logs in and saves the login. Not with the server login, which needs a paste
// (LoginManual).
func LoginNew(ctx context.Context) (metadata.User, error) {
	if config.Metadata.MyAnimeList.Redirect.Get() == "server" {
		return nil, fmt.Errorf("metadata.myanimelist.redirect is server, the login needs a paste: %w", oauth.ErrNeedsPaste)
	}
	return loginNew(ctx, func(o *oauth.MyAnimeListLoginOption) error {
		return o.Authorize(oauthContext(ctx))
	})
}

// LoginManual is LoginNew showing the authorize url instead of opening it, the redirected
// address (or code) can be pasted, see oauth.Manual.
func LoginManual(ctx context.Context, manual oauth.Manual) (metadata.User, error) {
	return loginNew(ctx, func(o *oauth.MyAnimeListLoginOption) error {
		return o.AuthorizeManual(oauthContext(ctx), manual)
	})
}

func loginNew(ctx context.Context, authorize func(*oauth.MyAnimeListLoginOption) error) (metadata.User, error) {
	if _, err := MyAnimeList(); err != nil {
		return nil, err
	}
	id, secret, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		return nil, fmt.Errorf("get the myanimelist client: %w", err)
	}
	option, err := oauth.NewMyAnimeListLoginOption(id, secret)
	if err != nil {
		return nil, err
	}
	if option.RedirectTo, err = ServerRedirect(); err != nil {
		return nil, err
	}
	if err := authorize(option); err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	token := option.Token()

	u, err := withLogin(ctx, func(m *myanimelist.MyAnimeList) error {
		return m.Login(ctx, token.AccessToken)
	})
	if err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}
	if err := logins.Auth().SetMyAnimeListAuthData(u.Name(), token); err != nil {
		return nil, fmt.Errorf("save login of %q: %w", u.Name(), err)
	}
	return u, account.LoggedIn(ctx, u)
}

// LoginSaved logs in with the saved login of the user, refreshing it if needed. It returns
// ErrUserNotFound or an *ExpiredError when it can't.
func LoginSaved(ctx context.Context, user string) (metadata.User, error) {
	var token oauth2.Token
	found, err := logins.Auth().GetMyAnimeListAuthData(user, &token)
	if err != nil {
		return nil, fmt.Errorf("get login of %q: %w", user, err)
	}
	if !found {
		return nil, account.NotFound(user)
	}
	if (Login{Expires: token.Expiry, token: token}).Expired() {
		return nil, &ExpiredError{User: user, On: token.Expiry}
	}

	u, err := withLogin(ctx, func(m *myanimelist.MyAnimeList) error {
		return logInSaved(ctx, m, user, token)
	})
	if rejected(err) {
		return nil, &ExpiredError{User: user, On: time.Now()}
	}
	if err != nil {
		return nil, fmt.Errorf("log in %q: %w", user, err)
	}
	return u, account.LoggedIn(ctx, u)
}

// Logout is LogoutContext with context.Background.
func Logout() error {
	return LogoutContext(context.Background())
}

// LogoutContext logs out, also of the next runs: the saved login stays (a login picks it
// from the saved users) but isn't used on startup until the next login.
func LogoutContext(ctx context.Context) error {
	return account.Logout(ctx)
}

// Forget deletes the saved login of the user.
func Forget(user string) error {
	return account.Forget(user)
}

// LoginFor is LoginManual for the mangal user: the local user's is this process' login,
// another's an instance of its own (ForAccount).
func LoginFor(ctx context.Context, user string, manual oauth.Manual) (metadata.User, error) {
	if local, err := logins.LocalUser(); err != nil || local == user {
		if err != nil {
			return nil, err
		}
		return LoginManual(ctx, manual)
	}
	id, secret, err := logins.Auth().MyAnimeListClient()
	if err != nil {
		return nil, fmt.Errorf("get the myanimelist client: %w", err)
	}
	if id == "" {
		return nil, ErrNotConfigured
	}
	option, err := oauth.NewMyAnimeListLoginOption(id, secret)
	if err != nil {
		return nil, err
	}
	if option.RedirectTo, err = ServerRedirect(); err != nil {
		return nil, err
	}
	if err := option.AuthorizeManual(oauthContext(ctx), manual); err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	token := option.Token()
	m, p, err := build(id)
	if err != nil {
		return nil, err
	}
	if err := m.Login(ctx, token.AccessToken); err != nil {
		return nil, fmt.Errorf("log in: %w", err)
	}
	u := m.User()
	if err := logins.Auth().SetMyAnimeListAuthData(u.Name(), token); err != nil {
		return nil, fmt.Errorf("save login of %q: %w", u.Name(), err)
	}
	accounts.Store(u.Name(), p)
	return u, account.LoggedInFor(ctx, user, u.Name())
}

// LogoutFor logs the mangal user out of MyAnimeList (the local user: this process too).
func LogoutFor(ctx context.Context, user string) error {
	if local, err := logins.LocalUser(); err != nil || local == user {
		if err != nil {
			return err
		}
		return LogoutContext(ctx)
	}
	return logins.Auth().SetAuthLoggedOut(user, cache.MyAnimeListAuthHistory, true)
}
