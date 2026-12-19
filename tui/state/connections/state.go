// Package connections is the TUI's picker of what it's connected to: this machine or a mangal
// serve. Switching ends the screens of one backend and starts at home on the other.
package connections

import (
	"cmp"
	"context"
	"os"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

// item is a row: this machine, a connection, or one of its logins (none: "not logged in")
// under it.
type item struct {
	// conn is the connection, zero for this machine
	conn config.Conn
	// login is the login's row (Name "" for the connection's, none for "not logged in")
	login         remote.SavedLogin
	isLogin, none bool
	// last: the connection's last login, the tree closes on it
	last bool
	// current: the connection in use (on a login's row: and it's that login), used: the
	// login the connection uses
	current, used bool
	// remoteToken: the connection key's remote.token is what it sends
	remoteToken bool
}

func (i item) FilterValue() string { return i.conn.Label() + " " + i.login.Name }

func (i item) Title() string {
	switch {
	case i.none:
		return "  └─ " + i18n.T("tui.connections.not_logged_in", nil)
	case i.isLogin:
		title := "  ├─ " + i.login.Name
		if i.last {
			title = "  └─ " + i.login.Name
		}
		if i.used {
			title += "  " + i18n.T("tui.connections.used", nil)
		}
		if i.current {
			title += "  " + i18n.T("tui.connections.in_use", nil)
		}
		return title
	case i.conn.Address == "":
		return mark(config.LocalConnection, i.current)
	}
	return mark(i.conn.Label(), i.current)
}

func mark(title string, current bool) string {
	if current {
		return title + "  " + i18n.T("tui.connections.in_use", nil)
	}
	return title
}

func (i item) Description() string {
	switch {
	case i.none:
		return "   " + i18n.T("tui.connections.key_logs_in", map[string]string{"key": base.KeyLogIn.Help().Key})
	case i.isLogin:
		return "   " + cmp.Or(i.login.Role, "?") + " · " + cmp.Or(i.login.TokenName, i18n.T("tui.connections.unknown_token", nil))
	case i.conn.Address == "":
		return i18n.T("tui.connections.this_machine", nil)
	case i.remoteToken:
		return i.conn.Address + " · remote.token"
	}
	return i.conn.Address
}

// items are this machine, then each connection with its logins under it; the connection in
// use is current (an ad-hoc address too), with login (its login's name) the row in use.
func items(current, login string) []item {
	rows := []item{{current: current == ""}}
	conns := remote.Connections()
	if current != "" && !remote.IsAdded(current) {
		conns = append(conns, config.Conn{Address: current})
	}
	for _, c := range conns {
		on := c.Address == current
		_, from, err := remote.Token(c, "")
		if err != nil {
			log.Warn("tui: the logins of %s: %s", c.Label(), err)
		}
		rows = append(rows, item{conn: c, current: on, remoteToken: from == "remote.token"})
		logins, err := remote.Logins(c.Address)
		if err != nil {
			log.Warn("tui: the logins of %s: %s", c.Label(), err)
		}
		if len(logins) == 0 {
			rows = append(rows, item{conn: c, none: true})
		}
		for j, l := range logins {
			rows = append(rows, item{conn: c, login: l, isLogin: true, last: j == len(logins)-1, used: l.Name == from, current: on && l.Name == login})
		}
	}
	return rows
}

// form is what the form fills.
type form int

const (
	formAdd form = iota + 1
	formLogin
	formRename
)

type state struct {
	list.Screen
	// current is the address in use, "" for this machine; login its login's name; why is
	// why the TUI opened here
	current, login, why string
	// form is what's being filled: a new connection, a login, a nickname; of the connection
	// target (its address)
	form   *huhform.Form
	kind   form
	target string
	err    string

	add, remove, logIn, logOut, rename, choose key.Binding
}

// New is the picker on the address in use ("" this machine) with that login; why says
// what's wrong with the connection when the TUI opens at it.
func New(current, login, why string) base.State {
	s := &state{
		current: current, login: login, why: why,
		add: base.KeyAdd, remove: base.KeyDelete, logIn: base.KeyLogIn, logOut: base.KeyLogOut, rename: base.KeyRename,
		choose: util.Bind(i18n.T("tui.connections.key_switch", nil), "enter"),
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.connections.items", 1, nil), i18n.N("tui.connections.items", 2, nil), items(current, login), func(i item) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = confirm.NewDialog(40, color.Warning)
	return s
}

func (s *state) keyMap() help.KeyMap {
	if s.form != nil {
		return util.KeyMap{Short: s.form.Keys()}
	}
	keys := []key.Binding{s.choose, s.add, s.remove, s.logIn, s.logOut, s.rename}
	return util.KeyMap{Short: keys, Full: [][]key.Binding{keys}}
}

func (s *state) Key() string { return "connections" }

func (s *state) Title() base.Title { return base.Title{Text: i18n.T("tui.connections.title", nil)} }

func (s *state) Subtitle() string {
	if s.why != "" {
		return i18n.T("tui.connections.not_connected", nil)
	}
	if s.current == "" {
		return i18n.T("tui.connections.on_this_machine", nil)
	}
	if s.login != "" {
		return i18n.T("tui.connections.on_as", map[string]string{"server": remote.Name(s.current), "user": s.login})
	}
	return i18n.T("tui.connections.on", map[string]string{"server": remote.Name(s.current)})
}

func (s *state) Backable() bool { return s.form == nil && s.Screen.Backable() }

func (s *state) Inputting() bool { return s.form != nil || s.Screen.Inputting() }

func (s *state) reload() tea.Cmd {
	rows := items(s.current, s.login)
	listItems := make([]_list.Item, len(rows))
	for n, r := range rows {
		listItems[n] = r
	}
	return s.List.SetItemsKeep(listItems)
}

// savedMsg says the connections changed: the form, if any, is done.
type savedMsg struct{ notice string }

type removeMsg struct{ conn config.Conn }

func warn(w string) { log.Warn("%s", w) }

// sentence is the notice with a capital.
func sentence(notice string) string { return strings.ToUpper(notice[:1]) + notice[1:] }

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case savedMsg:
		s.form = nil
		return tea.Batch(s.reload(), base.Notify(msg.notice))
	case removeMsg:
		conn := msg.conn
		return base.Load(ctx, i18n.T("tui.connections.removing", map[string]string{"server": conn.Label()}), func(ctx context.Context) (tea.Msg, error) {
			notices, err := remote.Remove(ctx, conn.Address, warn)
			if err != nil {
				return nil, err
			}
			return savedMsg{notice: strings.Join(append([]string{i18n.T("tui.connections.removed", map[string]string{"server": conn.Label()})}, notices...), "; ")}, nil
		}, func(m tea.Msg) tea.Msg { return m })
	case loginErrMsg:
		s.err = msg.err.Error()
		return nil
	}
	if s.form != nil {
		return s.updateForm(ctx, msg)
	}
	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok || s.List.Filtering() {
		return s.List.Update(msg)
	}
	i, selected := s.List.SelectedItem().(item)
	label := i.conn.Label()
	switch {
	case key.Matches(keyMsg, s.add):
		s.openAdd()
		return s.form.Focus(0)
	case !selected:
	case key.Matches(keyMsg, s.choose):
		if i.conn.Address == "" {
			if s.current == "" && s.why == "" {
				return base.Notify(i18n.T("tui.connections.already_local", nil))
			}
			return base.SwitchTo(config.LocalConnection, "")
		}
		if s.why == "" && i.conn.Address == s.current && (!i.isLogin || i.login.Name == s.login) {
			return base.Notify(i18n.T("tui.connections.already_on", map[string]string{"server": label}))
		}
		if !remote.IsAdded(i.conn.Address) {
			return base.SwitchTo(i.conn.Address, "")
		}
		return base.SwitchTo(label, i.login.Name)
	case i.conn.Address == "" && (key.Matches(keyMsg, s.remove) || key.Matches(keyMsg, s.rename)):
		return base.NotifyWarning(i18n.T("tui.connections.local_always", nil))
	case i.conn.Address == "" && (key.Matches(keyMsg, s.logIn) || key.Matches(keyMsg, s.logOut)):
		return base.NotifyWarning(i18n.T("tui.connections.local_no_login", nil))
	case !remote.IsAdded(i.conn.Address) && (key.Matches(keyMsg, s.remove) || key.Matches(keyMsg, s.rename) || key.Matches(keyMsg, s.logIn) || key.Matches(keyMsg, s.logOut)):
		return base.NotifyWarning(i18n.T("tui.connections.not_added", map[string]string{"server": i.conn.Address, "key": s.add.Help().Key}))
	case key.Matches(keyMsg, s.remove):
		if i.conn.Address == s.current {
			return base.NotifyWarning(i18n.T("tui.connections.in_use_switch", map[string]string{"server": label}))
		}
		conn := i.conn
		s.Confirm.AskDelete(i18n.T("plan.verb.remove", nil), i18n.T("tui.connections.ask_remove", map[string]string{"server": label}), s.View(), func() tea.Msg { return removeMsg{conn: conn} })
		return nil
	case key.Matches(keyMsg, s.logOut):
		user := i.login.Name
		if !i.isLogin {
			l, ok, err := remote.Used(i.conn, "")
			if err != nil || !ok {
				return base.NotifyWarning(i18n.T("tui.connections.no_login", map[string]string{"server": label}))
			}
			user = l.Name
		}
		if i.conn.Address == s.current && user == s.login {
			return base.NotifyWarning(i18n.T("tui.connections.login_in_use", map[string]string{"user": user}))
		}
		address := i.conn.Address
		return base.Load(ctx, i18n.T("tui.connections.logging_out", map[string]string{"user": user, "server": label}), func(ctx context.Context) (tea.Msg, error) {
			notice, err := remote.Logout(ctx, address, user, warn)
			if err != nil {
				return nil, err
			}
			return savedMsg{notice: sentence(notice)}, nil
		}, func(m tea.Msg) tea.Msg { return m })
	case key.Matches(keyMsg, s.logIn):
		s.open(formLogin, i.conn.Address, loginFields(label)...)
		s.form.SetSubmit(i18n.T("tui.connections.submit_log_in", nil))
		return s.form.Focus(0)
	case key.Matches(keyMsg, s.rename):
		s.open(formRename, i.conn.Address, huhform.Text(i18n.T("tui.connections.field_name", nil), i.conn.Name, i18n.T("tui.connections.field_name_rename", nil), validName))
		s.form.SetSubmit(i18n.T("tui.connections.submit_rename", nil))
		return s.form.Focus(0)
	}
	return s.List.Update(msg)
}

// validName accepts a nickname, or none.
func validName(v string) error {
	if v == "" {
		return nil
	}
	return config.ValidConnectionName(v)
}

func (s *state) open(kind form, target string, fields ...*huhform.Field) {
	s.err, s.kind, s.target = "", kind, target
	s.form = huhform.New(fields...)
}

// loginFields are a login's: user, password or token, device; server "": the add form's,
// where the login is optional.
func loginFields(server string) []*huhform.Field {
	host, _ := os.Hostname()
	user := i18n.T("tui.connections.field_user_login", map[string]string{"server": server})
	if server == "" {
		user = i18n.T("tui.connections.field_user_add", nil)
	}
	return []*huhform.Field{
		huhform.Text(i18n.T("tui.connections.field_user", nil), "", user, nil),
		huhform.Secret(i18n.T("tui.connections.field_secret", nil), "", i18n.T("tui.connections.field_secret_about", nil), nil),
		huhform.Text(i18n.T("tui.connections.field_device", nil), host, i18n.T("tui.connections.field_device_about", nil), func(v string) error {
			if v == "" {
				return nil
			}
			return core.CheckDeviceName(v)
		}),
	}
}

// openAdd asks for a server and, optionally, a login: with one it's added once the login
// works.
func (s *state) openAdd() {
	address := huhform.Text(i18n.T("tui.connections.field_address", nil), "", i18n.T("tui.connections.field_address_about", nil), func(v string) error {
		_, err := remote.NormalizeURL(v)
		return err
	})
	name := huhform.Text(i18n.T("tui.connections.field_name", nil), "", i18n.T("tui.connections.field_name_add", nil), validName)
	s.open(formAdd, "", append([]*huhform.Field{address, name}, loginFields("")...)...)
	s.form.SetSubmit(i18n.T("tui.connections.submit_add", nil))
}

func (s *state) updateForm(ctx context.Context, msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		s.form, s.err = nil, ""
		return nil
	}
	submitted, cmd := s.form.Update(msg)
	if !submitted {
		return cmd
	}
	return s.updateFormSubmit(ctx)
}

// loginErrMsg is why the form's work wasn't done, shown under it.
type loginErrMsg struct{ err error }

// updateFormSubmit does the submitted form's work: a login, a new connection (with its
// login, if given), a nickname.
func (s *state) updateFormSubmit(ctx context.Context) tea.Cmd {
	f, target := s.form.Fields, s.target
	switch s.kind {
	case formRename:
		old := remote.Name(target)
		conn, err := remote.Rename(target, f[0].Value())
		if err != nil {
			s.err = err.Error()
			return nil
		}
		if r := base.CurrentRemote; r != nil && r.Client != nil && r.URL == target {
			r.Client.Conn = conn.Label()
		}
		return func() tea.Msg {
			return savedMsg{notice: i18n.T("tui.connections.renamed", map[string]string{"old": old, "new": conn.Label()})}
		}
	case formLogin:
		cr := remote.Credentials{User: f[0].Value(), Secret: f[1].Raw(), Device: f[2].Value()}
		if err := cr.Check(target); err != nil {
			s.err = err.Error()
			return nil
		}
		return s.send(ctx, i18n.T("tui.connections.logging_in", map[string]string{"server": remote.Name(target)}), func(ctx context.Context) (string, error) {
			conn, l, err := remote.Login(ctx, target, cr, warn)
			return i18n.T("tui.connections.logged_in", map[string]string{"server": conn.Label(), "user": l.Name}), err
		})
	}
	address, name := f[0].Value(), f[1].Value()
	url, err := remote.NormalizeURL(address)
	if err != nil {
		s.err = err.Error()
		return nil
	}
	var cr *remote.Credentials
	if f[2].Value() != "" || f[3].Raw() != "" {
		cr = &remote.Credentials{User: f[2].Value(), Secret: f[3].Raw(), Device: f[4].Value()}
		if err := cr.Check(url); err != nil {
			s.err = err.Error()
			return nil
		}
	}
	return s.send(ctx, i18n.T("tui.connections.adding", map[string]string{"server": url}), func(ctx context.Context) (string, error) {
		conn, l, err := remote.Add(ctx, url, name, cr, warn)
		if cr == nil {
			return i18n.T("tui.connections.added", map[string]string{"server": conn.Label(), "key": base.KeyLogIn.Help().Key}), err
		}
		return i18n.T("tui.connections.added_logged_in", map[string]string{"server": conn.Label(), "user": l.Name}), err
	})
}

// send runs the login, its refusal stays under the form.
func (s *state) send(ctx context.Context, label string, login func(context.Context) (string, error)) tea.Cmd {
	return base.Load(ctx, label, func(ctx context.Context) (tea.Msg, error) {
		notice, err := login(ctx)
		if err != nil {
			return loginErrMsg{err: err}, nil
		}
		return savedMsg{notice: notice}, nil
	}, func(m tea.Msg) tea.Msg { return m })
}

func (s *state) View() string {
	if s.form != nil {
		lines := []string{s.form.View()}
		if s.err != "" {
			lines = append(lines, "", style.Normal.Error.Render(s.err))
		}
		return s.Host.View(func() string { return lipgloss.JoinVertical(lipgloss.Left, lines...) })
	}
	if s.why == "" {
		return s.Screen.View()
	}
	return lipgloss.JoinVertical(lipgloss.Left, style.Normal.Error.Render(s.why), "", s.Screen.View())
}
