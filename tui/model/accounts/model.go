// Package accounts shows the accounts mangal can use: the Anilist, Kitsu, MyAnimeList and MangaUpdates
// logins, the providers' accounts (e.g. the MangaPlus subscription) and the Discord webhook;
// then the users who log into mangal serve and its API tokens (users.go).
package accounts

import (
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	mconfig "github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/anilist"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/model/kitsu"
	"github.com/luevano/mangal/v5/tui/model/mangaupdates"
	"github.com/luevano/mangal/v5/tui/model/myanimelist"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/util/cache"
)

var _ base.State = (*state)(nil)

type state struct {
	refresh bool
	entries []core.Account
	loaded  bool
	table   table.Model
	// secret is the form of the input
	secret *huhform.Form
	keys   keyMap

	inputting bool
	// discord is true when the input is the Discord webhook, else the MangaPlus secret
	discord bool

	// the users of mangal serve and its API tokens (users.go)
	users       []core.User
	tokens      []core.Token
	usersLoaded bool
	usersErr    string
	// usersSvc is core.NewUsers() when nil (tests set it)
	usersSvc core.Users
	form     *huhform.Form
	formKind userForm
	// target is the user the form changes, confirm the row a delete waits a second press for
	target, confirm string
	// loginURL is what a remote tracker login opened (remote.go)
	loginURL string
	// clients are a remote server's API clients, for an admin (remote.go)
	clients []core.APIClient
	width   int
}

type loadedMsg []core.Account

// New is the accounts screen, refresh fetches them the first time instead of using the
// cached ones.
func New(refresh bool) base.State {
	// moves the cursor through every section's rows (sections in users.go)
	t := table.New(table.WithColumns(accountCols), table.WithFocused(true))
	util.TableKeys(&t.KeyMap)
	util.FitTable(&t, style.Normal.Base)
	return &state{
		refresh: refresh,
		table:   t,
		keys:    newKeyMap(),
	}
}

func (s *state) Key() string     { return "accounts" }
func (s *state) Backable() bool  { return !s.inputting }
func (s *state) Inputting() bool { return s.inputting }
func (s *state) Title() base.Title {
	return base.Title{Text: i18n.T("tui.accounts.title", nil)}
}
func (s *state) Status() string { return "" }
func (s *state) Resize(size base.Size) tea.Cmd {
	s.width = size.Width
	return nil
}

func (s *state) Subtitle() string {
	switch s.formKind {
	case formAddUser:
		return i18n.T("tui.accounts.sub_add_user", nil)
	case formAddToken:
		return i18n.T("tui.accounts.sub_add_token", nil)
	case formPassword:
		return i18n.T("tui.accounts.sub_password", map[string]string{"target": s.target})
	case formPerms:
		return i18n.T("tui.accounts.sub_perms", map[string]string{"target": s.target})
	case formRename:
		return i18n.T("tui.accounts.sub_rename", map[string]string{"target": s.target})
	case formTokenPerms:
		return i18n.T("tui.accounts.sub_token_perms", map[string]string{"target": s.target})
	case formTrackerPassword:
		return i18n.T("tui.accounts.sub_tracker_password", nil)
	case formTrackerPaste:
		return i18n.T("tui.accounts.sub_tracker_paste", nil)
	case formAPIClient:
		return i18n.T("tui.accounts.sub_api_client", nil)
	}
	if s.inputting && s.discord {
		return i18n.T("tui.accounts.sub_webhook", nil)
	}
	if s.inputting {
		return i18n.T("tui.accounts.sub_secret", nil)
	}
	if r := base.CurrentRemote; r != nil {
		return i18n.T("tui.accounts.sub_remote", map[string]string{"host": r.Host()})
	}
	return i18n.T("tui.accounts.sub_cached", map[string]string{"key": s.keys.refresh.Help().Key})
}

func (s *state) KeyMap() help.KeyMap {
	if s.inputting {
		return util.KeyMap{Short: []key.Binding{s.keys.save, s.keys.cancel}}
	}
	if keys := s.usersKeys(); keys != nil {
		return util.KeyMap{Short: append([]key.Binding{s.keys.refresh}, keys...)}
	}
	short := []key.Binding{s.keys.refresh, s.keys.login, s.keys.copy}
	if s.remoteTracker() {
		short = append(short, s.keys.logout)
	}
	if s.remoteClient() {
		short = append(short, s.keys.client)
	}
	return util.KeyMap{Short: short}
}

func (s *state) Init(ctx context.Context) tea.Cmd {
	return tea.Batch(s.load(ctx, s.refresh), s.loadUsers(ctx), s.loadClients(ctx))
}

func (s *state) load(ctx context.Context, refresh bool) tea.Cmd {
	label := i18n.T("tui.accounts.loading", nil)
	if refresh {
		label = i18n.T("tui.accounts.fetching", nil)
	}
	return base.Load(ctx, label, func(ctx context.Context) ([]core.Account, error) {
		svc, err := base.Services()
		if err != nil {
			return nil, err
		}
		return svc.Accounts.List(ctx, core.AccountsOptions{Refresh: refresh})
	}, func(entries []core.Account) tea.Msg { return loadedMsg(entries) })
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.updateUsers(ctx, msg); ok {
		return cmd
	}
	if cmd, ok := s.updateTracker(ctx, msg); ok {
		return cmd
	}
	if s.formKind != formNone {
		return s.updateForm(ctx, msg)
	}
	switch msg := msg.(type) {
	case loadedMsg:
		s.loaded = true
		s.entries = msg
		s.setRows()
		return nil
	case base.RestoredMsg:
		// e.g. after a login
		return tea.Batch(s.load(ctx, false), s.loadUsers(ctx), s.loadClients(ctx))
	case tea.KeyPressMsg:
		if s.inputting {
			return s.updateSecret(ctx, msg)
		}
		if cmd, ok := s.updateUsersKeys(ctx, msg); ok {
			return cmd
		}
		switch {
		case key.Matches(msg, s.keys.refresh):
			if base.Busy(ctx) {
				return nil
			}
			return s.load(ctx, true)
		case key.Matches(msg, s.keys.login):
			return s.login(ctx)
		case key.Matches(msg, s.keys.logout) && s.remoteTracker():
			return s.trackerLogout(ctx)
		case key.Matches(msg, s.keys.client) && s.remoteClient():
			return s.apiClientForm(ctx)
		case key.Matches(msg, s.keys.copy):
			entry, ok := s.selected()
			if !ok || entry.URL == "" {
				return nil
			}
			return copyCmd(entry.URL)
		}
	}
	if s.inputting {
		_, cmd := s.secret.Update(msg)
		return cmd
	}
	var cmd tea.Cmd
	s.table, cmd = s.table.Update(msg)
	return cmd
}

func copyCmd(url string) tea.Cmd {
	return func() tea.Msg {
		return base.NotificationMsg{Message: util.CopyNotice(url, i18n.T("tui.accounts.copied", map[string]string{"url": url}))}
	}
}

func (s *state) selected() (core.Account, bool) {
	ref, ok := s.selectedRef()
	if !ok || ref.kind != rowAccount {
		return core.Account{}, false
	}
	return s.entries[ref.i], true
}

func (s *state) login(ctx context.Context) tea.Cmd {
	entry, ok := s.selected()
	if !ok {
		return nil
	}
	if r := base.CurrentRemote; r != nil {
		return s.trackerLogin(ctx, r, entry)
	}
	switch {
	case entry.Metadata == metadata.IDSourceAnilist:
		return func() tea.Msg { return anilist.New() }
	case entry.Metadata == metadata.IDSourceKitsu:
		return func() tea.Msg { return kitsu.New() }
	case entry.Metadata == metadata.IDSourceMyAnimeList:
		return func() tea.Msg { return myanimelist.New() }
	case entry.Metadata == metadata.IDSourceMangaUpdates:
		return func() tea.Msg { return mangaupdates.New() }
	case entry.Secret:
		s.inputting, s.discord = true, false
		return s.openSecret(i18n.T("tui.accounts.service_secret", map[string]string{"service": entry.Service}))
	case entry.Discord:
		s.inputting, s.discord = true, true
		return s.openSecret(i18n.T("tui.accounts.discord_webhook", nil))
	}
	return base.Notify(i18n.T("tui.accounts.nothing_to_log_into", map[string]string{"service": entry.Service}))
}

// openSecret opens an empty input of a secret.
func (s *state) openSecret(label string) tea.Cmd {
	field := huhform.Secret(label, "", "", nil)
	field.SetWidth(50)
	s.secret = huhform.New(field)
	return s.secret.Focus(0)
}

func (s *state) updateSecret(ctx context.Context, msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, s.keys.cancel):
		s.inputting = false
		return nil
	case key.Matches(msg, s.keys.save):
		s.inputting = false
		secret := s.secret.Fields[0].Value()
		if s.discord {
			return s.saveWebhook(ctx, secret)
		}
		// the keyring can take a while (D-Bus)
		return func() tea.Msg {
			if err := cache.AuthFrom(client.Stores()).SetMangaPlusSecret(secret); err != nil {
				return err
			}
			// the loaded providers keep the secret they started with
			return base.NotificationWithDurationMsg{
				Message:  i18n.T("tui.accounts.saved_next_run", nil),
				Duration: 3 * time.Second,
			}
		}
	}
	_, cmd := s.secret.Update(msg)
	return cmd
}

// saveWebhook saves the Discord webhook and reloads the rows.
func (s *state) saveWebhook(ctx context.Context, url string) tea.Cmd {
	if err := mconfig.ValidateWebhookURL(url); err != nil {
		return base.Notify(err.Error())
	}
	entries := slices.Clone(s.entries)
	return base.Load(ctx, i18n.T("tui.accounts.saving_webhook", nil), func(context.Context) ([]core.Account, error) {
		if err := cache.AuthFrom(client.Stores()).SetDiscordWebhook(url); err != nil {
			return nil, err
		}
		for i, e := range entries {
			if e.Discord {
				entries[i] = core.AccountOf(core.DiscordAccount())
			}
		}
		return entries, nil
	}, func(entries []core.Account) tea.Msg { return loadedMsg(entries) })
}

func (s *state) View() string {
	if !s.loaded {
		return ""
	}
	if s.formKind == formTrackerPaste || s.formKind == formAPIClient {
		return lipgloss.JoinVertical(lipgloss.Left, s.tablesView(), " ", lipgloss.NewStyle().Width(s.width).Render(s.loginURL), " ", s.form.View())
	}
	if s.formKind != formNone {
		return lipgloss.JoinVertical(lipgloss.Left, s.tablesView(), " ", s.form.View())
	}
	if s.inputting {
		return lipgloss.JoinVertical(lipgloss.Left, s.tablesView(), " ", s.secret.View())
	}
	return s.tablesView()
}

func accountRow(e core.Account) table.Row {
	expires := ""
	if !e.Expires.IsZero() {
		expires = display.Time(e.Expires).Format(time.DateOnly)
	}
	notes := strings.Join(e.Details, ", ")
	if e.Error != "" {
		notes = e.Error
	}
	return table.Row{e.Service, e.User, e.Status, expires, notes, util.Ago(e.Checked, time.Now())}
}

type keyMap struct {
	refresh,
	login,
	copy,
	add,
	edit,
	logout,
	client,
	remove,
	rename,
	beUser,
	save,
	cancel key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		refresh: base.KeyRefresh,
		login:   base.KeyAccountLogIn,
		copy:    base.KeyCopyURL,
		add:     base.KeyAdd,
		edit:    base.KeyEdit,
		logout:  base.KeyLogOut,
		client:  base.KeyAPIClient,
		remove:  base.KeyDelete,
		rename:  base.KeyRename,
		beUser:  base.KeyBeUser,
		save:    util.Bind(i18n.T("tui.key.save", nil), "enter"),
		cancel:  util.Bind(i18n.T("tui.key.cancel", nil), "esc"),
	}
}
