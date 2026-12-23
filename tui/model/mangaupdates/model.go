// Package kitsu is the MangaUpdates login screen (mangal mangaupdates, and from the accounts).
package mangaupdates

import (
	"context"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/login"
)

// New is the MangaUpdates login screen.
func New() base.State { return login.New(service) }

var service = login.Service{
	ID:     "mangaupdates",
	Name:   "MangaUpdates",
	Color:  color.MangaUpdates,
	Check:  mangaupdates.EnsureLogin,
	Status: status,
	Fields: []login.Input{
		{Label: i18n.T("tui.mangaupdates.user_name", nil), Required: true},
		// nothing keeps the password once the login is done
		{Label: i18n.T("tui.mangaupdates.password", nil), Secret: true, Required: true, Clear: true},
	},
	FormHint:   i18n.T("tui.mangaupdates.form_hint", nil),
	LoginLabel: i18n.T("tui.mangaupdates.logging_in", nil),
	LoginNew: func(ctx context.Context, values []string) (metadata.User, error) {
		return mangaupdates.LoginPassword(ctx, values[0], values[1])
	},
	Rejected: i18n.T("tui.mangaupdates.rejected", nil),
	LoginSaved: func(ctx context.Context, user string) error {
		_, err := mangaupdates.LoginSaved(ctx, user)
		return err
	},
	NotFound: mangaupdates.ErrUserNotFound,
	Expired:  login.ExpiredAs[*mangaupdates.ExpiredError],
	Logout:   mangaupdates.Logout,
	Forget:   mangaupdates.Forget,
}

// status reads the login state, nothing is requested.
func status(context.Context) (login.Status, error) {
	m, err := mangaupdates.MangaUpdates()
	if err != nil {
		return login.Status{}, err
	}
	users, err := mangaupdates.Users()
	if err != nil {
		return login.Status{}, err
	}
	var user metadata.User
	if m.Authenticated() {
		user = m.User()
	}
	return login.Status{User: user, Users: users}, nil
}
