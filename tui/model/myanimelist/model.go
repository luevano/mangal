// Package myanimelist is the MyAnimeList login screen (mangal myanimelist, and from the
// accounts).
package myanimelist

import (
	"context"
	"errors"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/login"
)

// New is the MyAnimeList login screen.
func New() base.State { return login.New(service) }

var service = login.Service{
	ID:       "myanimelist",
	Name:     "MyAnimeList",
	Color:    color.MyAnimeList,
	Check:    check,
	Status:   status,
	FormHint: i18n.T("tui.myanimelist.form_hint", nil),
	FormView: func(key string) string {
		return i18n.T("tui.myanimelist.form_view", map[string]string{"key": key, "url": oauth.MyAnimeListServerLoginURL})
	},
	LoginLabel: i18n.T("tui.myanimelist.waiting", nil),
	LoginNew: func(ctx context.Context, _ []string) (metadata.User, error) {
		return myanimelist.LoginNew(ctx)
	},
	LoginSaved: func(ctx context.Context, user string) error {
		_, err := myanimelist.LoginSaved(ctx, user)
		return err
	},
	NotFound: myanimelist.ErrUserNotFound,
	Expired:  login.ExpiredAs[*myanimelist.ExpiredError],
	Logout:   myanimelist.Logout,
	Forget:   myanimelist.Forget,
	Client: &login.Client{
		Fields: []login.Input{
			{Label: i18n.T("tui.myanimelist.client_id", nil), RequiredUnsaved: true},
			{Label: i18n.T("tui.myanimelist.client_secret", nil), Placeholder: i18n.T("tui.myanimelist.client_secret_placeholder", nil), Secret: true},
		},
		Intro: []string{
			i18n.T("tui.myanimelist.intro", nil),
			i18n.T("tui.myanimelist.intro_2", nil),
			i18n.T("tui.myanimelist.intro_3", map[string]string{"url": oauth.MyAnimeListServerCallbackURL}),
		},
		Hint:      i18n.T("tui.myanimelist.hint", nil),
		HintSaved: i18n.T("tui.myanimelist.hint_saved", nil),
		Load: func() ([]string, error) {
			id, secret, err := myanimelist.Client()
			return []string{id, secret}, err
		},
		Save: func(_ context.Context, values []string) (string, error) {
			if err := myanimelist.SetClient(values[0], values[1]); err != nil {
				return "", err
			}
			if values[0] == "" {
				return i18n.T("tui.myanimelist.client_removed", nil), nil
			}
			return i18n.T("tui.myanimelist.client_saved", nil), nil
		},
	},
}

// check refreshes the login, without a client there's nothing to.
func check(ctx context.Context) error {
	if err := myanimelist.EnsureLogin(ctx); err != nil && !errors.Is(err, myanimelist.ErrNotConfigured) {
		return err
	}
	return nil
}

// status reads the login state, nothing is requested.
func status(context.Context) (login.Status, error) {
	m, err := myanimelist.MyAnimeList()
	if errors.Is(err, myanimelist.ErrNotConfigured) {
		return login.Status{NoClient: true}, nil
	}
	if err != nil {
		return login.Status{}, err
	}
	users, err := myanimelist.Users()
	if err != nil {
		return login.Status{}, err
	}
	var user metadata.User
	if m.Authenticated() {
		user = m.User()
	}
	return login.Status{User: user, Users: users}, nil
}
