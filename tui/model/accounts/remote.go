package accounts

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/samber/lo"
	"github.com/skratchdot/open-golang/open"
)

// A remote TUI logs its user into their trackers on the server, as the web UI: AniList and
// MyAnimeList answer an address to open, what its page ends on is pasted (or the login ends
// by itself through the server's callback, waited for); Kitsu and MangaUpdates take a name and password. The other accounts are set on the server's machine.

// trackerStartedMsg is a login started, waiting for its paste.
type trackerStartedMsg struct{ source, url string }

// trackerDoneMsg reloads the accounts and says what changed.
type trackerDoneMsg struct{ notice string }

// trackerWaitMsg is how a wait for a started login answered: the account when it ended
// (in the browser), nothing while it runs.
type trackerWaitMsg struct {
	source, account string
	err             error
}

// apiClientMsg is the server's API client of a tracker, its form opens.
type apiClientMsg core.APIClient

// clientsMsg are the server's API clients.
type clientsMsg []core.APIClient

// loadClients loads a remote server's API clients, for an admin; nothing otherwise.
func (s *state) loadClients(ctx context.Context) tea.Cmd {
	if base.CurrentRemote == nil || !base.Can(core.ScopeAdmin) {
		return nil
	}
	accounts := base.CurrentRemote.Client.Services().Accounts
	return base.Load(ctx, i18n.T("tui.accounts.loading_clients", nil), func(ctx context.Context) (clientsMsg, error) {
		return accounts.APIClients(ctx)
	}, func(m clientsMsg) tea.Msg { return m })
}

// selectedClient is the API client of the selected row.
func (s *state) selectedClient() (core.APIClient, bool) {
	ref, ok := s.selectedRef()
	if !ok || ref.kind != rowClient {
		return core.APIClient{}, false
	}
	return s.clients[ref.i], true
}

// remoteClient is true on a remote server's AniList or MyAnimeList row or API client row,
// for an admin: the server's API client every user's login goes through.
func (s *state) remoteClient() bool {
	if _, ok := s.selectedClient(); ok {
		return true
	}
	entry, ok := s.selected()
	return ok && base.CurrentRemote != nil && base.Can(core.ScopeAdmin) &&
		(entry.Metadata == metadata.IDSourceAnilist || entry.Metadata == metadata.IDSourceMyAnimeList)
}

// apiClientForm loads the server's API client of the row's tracker, then opens its form.
func (s *state) apiClientForm(ctx context.Context) tea.Cmd {
	if c, ok := s.selectedClient(); ok {
		return func() tea.Msg { return apiClientMsg(c) }
	}
	entry, _ := s.selected()
	source := remote.TrackerSource(entry.Metadata)
	accounts := base.CurrentRemote.Client.Services().Accounts
	return base.Load(ctx, i18n.T("tui.accounts.loading_client", nil), func(ctx context.Context) (apiClientMsg, error) {
		clients, err := accounts.APIClients(ctx)
		if err != nil {
			return apiClientMsg{}, err
		}
		for _, c := range clients {
			if c.Source == source {
				return apiClientMsg(c), nil
			}
		}
		return apiClientMsg{}, fmt.Errorf("the server has no API client of %s", entry.Service)
	}, func(m apiClientMsg) tea.Msg { return m })
}

// saveAPIClient saves the form's API client on the server: an empty id removes it, an
// empty secret keeps the saved one, "-" none.
func (s *state) saveAPIClient(ctx context.Context, source, id, secret string) tea.Cmd {
	var keep *string
	switch secret {
	case "":
	case "-":
		keep = new("")
	default:
		keep = &secret
	}
	accounts := base.CurrentRemote.Client.Services().Accounts
	return base.Load(ctx, i18n.T("tui.accounts.saving_client", nil), func(ctx context.Context) (trackerDoneMsg, error) {
		notice := i18n.T("tui.accounts.saved_server_client", nil)
		if id == "" {
			notice = i18n.T("tui.accounts.removed_server_client", nil)
		}
		return trackerDoneMsg{notice: notice}, accounts.SetAPIClient(ctx, source, id, keep)
	}, func(m trackerDoneMsg) tea.Msg { return m })
}

// remoteTracker is true on a remote server's row of a tracker the user is logged into.
func (s *state) remoteTracker() bool {
	entry, ok := s.selected()
	return ok && base.CurrentRemote != nil && entry.Metadata != 0 && entry.User != ""
}

func (s *state) trackerLogin(ctx context.Context, r *base.Remote, entry core.Account) tea.Cmd {
	source := remote.TrackerSource(entry.Metadata)
	switch {
	case source == "":
		return base.Notify(i18n.T("tui.accounts.set_on_server", map[string]string{"service": entry.Service}))
	case entry.Metadata == metadata.IDSourceKitsu, entry.Metadata == metadata.IDSourceMangaUpdates:
		s.target = source
		name := huhform.Text(i18n.T("tui.accounts.name", nil), "", "", required)
		password := huhform.Secret(i18n.T("tui.accounts.password", nil), "", "", required)
		return s.openForm(formTrackerPassword, name, password)
	}
	return base.Load(ctx, i18n.T("tui.accounts.starting_login", nil), func(ctx context.Context) (trackerStartedMsg, error) {
		started, err := r.Client.TrackerLogin(ctx, source, apiv1.TrackerLogin{})
		return trackerStartedMsg{source: source, url: lo.FromPtr(started.Url)}, err
	}, func(m trackerStartedMsg) tea.Msg { return m })
}

// trackerWait waits once for the started login (a long request), the paste form stays.
func trackerWait(ctx context.Context, source string) tea.Cmd {
	rc := base.CurrentRemote.Client
	return func() tea.Msg {
		r, err := rc.TrackerLogin(ctx, source, apiv1.TrackerLogin{Wait: new(true)})
		return trackerWaitMsg{source: source, account: lo.FromPtr(r.Account), err: err}
	}
}

func (s *state) trackerLoginCmd(ctx context.Context, source string, login apiv1.TrackerLogin) tea.Cmd {
	rc := base.CurrentRemote.Client
	return base.Load(ctx, i18n.T("tui.accounts.logging_in", nil), func(ctx context.Context) (trackerDoneMsg, error) {
		_, err := rc.TrackerLogin(ctx, source, login)
		return trackerDoneMsg{notice: i18n.T("tui.accounts.logged_in", nil)}, err
	}, func(m trackerDoneMsg) tea.Msg { return m })
}

func (s *state) trackerLogout(ctx context.Context) tea.Cmd {
	entry, _ := s.selected()
	source, rc := remote.TrackerSource(entry.Metadata), base.CurrentRemote.Client
	return base.Load(ctx, i18n.T("tui.accounts.logging_out", nil), func(ctx context.Context) (trackerDoneMsg, error) {
		return trackerDoneMsg{notice: i18n.T("tui.accounts.logged_out_of", map[string]string{"service": entry.Service})}, rc.TrackerLogout(ctx, source)
	}, func(m trackerDoneMsg) tea.Msg { return m })
}

// updateTracker handles the tracker logins' messages, false when msg isn't one.
func (s *state) updateTracker(ctx context.Context, msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case trackerStartedMsg:
		s.target, s.loginURL = msg.source, msg.url
		form := s.openForm(formTrackerPaste, huhform.Text(i18n.T("tui.accounts.paste", nil), "", i18n.T("tui.accounts.paste_hint", nil), required))
		return tea.Batch(form, func() tea.Msg {
			// the address is on the screen and copied if no browser opens
			_ = open.Start(msg.url)
			return base.NotificationMsg{Message: util.CopyNotice(msg.url, i18n.T("tui.accounts.copied_login_address", nil))}
		}, trackerWait(ctx, msg.source)), true
	case trackerWaitMsg:
		// the paste form was left or sent: its own answer says how it went
		if s.formKind != formTrackerPaste || s.target != msg.source {
			return nil, true
		}
		if msg.err == nil && msg.account == "" {
			return trackerWait(ctx, msg.source), true
		}
		s.formKind, s.inputting = formNone, false
		if msg.err != nil {
			return func() tea.Msg { return msg.err }, true
		}
		return func() tea.Msg {
			return trackerDoneMsg{notice: i18n.T("tui.accounts.logged_in_as", map[string]string{"account": msg.account})}
		}, true
	case apiClientMsg:
		s.target, s.loginURL = msg.Source, i18n.T("tui.accounts.register_at", map[string]string{"register": msg.RegisterURL, "redirect": msg.RedirectURL})
		hint := i18n.T("tui.accounts.optional", nil)
		if msg.Secret {
			hint = i18n.T("tui.accounts.keeps_saved", nil)
		}
		return s.openForm(formAPIClient, huhform.Text(i18n.T("tui.accounts.client_id", nil), msg.ID, i18n.T("tui.accounts.empty_removes_client", nil), nil), huhform.Secret(i18n.T("tui.accounts.client_secret", nil), "", hint, nil)), true
	case clientsMsg:
		s.clients = msg
		s.setRows()
		return nil, true
	case trackerDoneMsg:
		return tea.Batch(base.Notify(msg.notice), s.load(ctx, false), s.loadClients(ctx)), true
	}
	return nil, false
}
