// Package connections is the TUI's picker of what it's connected to: this machine or a mangal
// serve. Switching ends the screens of one backend and starts at home on the other.
package connections

import (
	"cmp"
	"context"
	"fmt"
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
		return "  └─ not logged in"
	case i.isLogin:
		title := "  ├─ " + i.login.Name
		if i.last {
			title = "  └─ " + i.login.Name
		}
		if i.used {
			title += "  (used)"
		}
		if i.current {
			title += "  (in use)"
		}
		return title
	case i.conn.Address == "":
		return mark(config.LocalConnection, i.current)
	}
	return mark(i.conn.Label(), i.current)
}

func mark(title string, current bool) string {
	if current {
		return title + "  (in use)"
	}
	return title
}

func (i item) Description() string {
	switch {
	case i.none:
		return "   i logs in"
	case i.isLogin:
		return "   " + cmp.Or(i.login.Role, "?") + " · " + cmp.Or(i.login.TokenName, "saved by 5.29.2: who it is isn't known")
	case i.conn.Address == "":
		return "this machine"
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
		choose: util.Bind("switch", "enter"),
	}
	s.Screen = list.NewScreen(list.New(2, 1, "connection", "connections", items(current, login), func(i item) _list.DefaultItem { return i }), s.keyMap)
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

func (s *state) Title() base.Title { return base.Title{Text: "Connections"} }

func (s *state) Subtitle() string {
	if s.why != "" {
		return "not connected"
	}
	if s.current == "" {
		return "on this machine"
	}
	on := "on " + remote.Name(s.current)
	if s.login != "" {
		on += " as " + s.login
	}
	return on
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
		return base.Load(ctx, "Removing "+conn.Label(), func(ctx context.Context) (tea.Msg, error) {
			notices, err := remote.Remove(ctx, conn.Address, warn)
			if err != nil {
				return nil, err
			}
			return savedMsg{notice: strings.Join(append([]string{"Removed " + conn.Label()}, notices...), "; ")}, nil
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
				return base.Notify("Already on this machine")
			}
			return base.SwitchTo(config.LocalConnection, "")
		}
		if s.why == "" && i.conn.Address == s.current && (!i.isLogin || i.login.Name == s.login) {
			return base.Notify("Already on " + label)
		}
		if !remote.IsAdded(i.conn.Address) {
			return base.SwitchTo(i.conn.Address, "")
		}
		return base.SwitchTo(label, i.login.Name)
	case i.conn.Address == "" && (key.Matches(keyMsg, s.remove) || key.Matches(keyMsg, s.rename)):
		return base.NotifyWarning("This machine is always there, as local")
	case i.conn.Address == "" && (key.Matches(keyMsg, s.logIn) || key.Matches(keyMsg, s.logOut)):
		return base.NotifyWarning("This machine has no login")
	case !remote.IsAdded(i.conn.Address) && (key.Matches(keyMsg, s.remove) || key.Matches(keyMsg, s.rename) || key.Matches(keyMsg, s.logIn) || key.Matches(keyMsg, s.logOut)):
		return base.NotifyWarning(i.conn.Address + " isn't added: n adds it")
	case key.Matches(keyMsg, s.remove):
		if i.conn.Address == s.current {
			return base.NotifyWarning(label + " is in use: switch to another first")
		}
		conn := i.conn
		s.Confirm.AskDelete("Remove", fmt.Sprintf("Log out of %s and remove it?", label), s.View(), func() tea.Msg { return removeMsg{conn: conn} })
		return nil
	case key.Matches(keyMsg, s.logOut):
		user := i.login.Name
		if !i.isLogin {
			l, ok, err := remote.Used(i.conn, "")
			if err != nil || !ok {
				return base.NotifyWarning(label + " has no login to log out")
			}
			user = l.Name
		}
		if i.conn.Address == s.current && user == s.login {
			return base.NotifyWarning(user + " is the login in use: switch to another first")
		}
		address := i.conn.Address
		return base.Load(ctx, "Logging out "+user+" of "+label, func(ctx context.Context) (tea.Msg, error) {
			notice, err := remote.Logout(ctx, address, user, warn)
			if err != nil {
				return nil, err
			}
			return savedMsg{notice: sentence(notice)}, nil
		}, func(m tea.Msg) tea.Msg { return m })
	case key.Matches(keyMsg, s.logIn):
		s.open(formLogin, i.conn.Address, loginFields(label)...)
		s.form.SetSubmit("log in")
		return s.form.Focus(0)
	case key.Matches(keyMsg, s.rename):
		s.open(formRename, i.conn.Address, huhform.Text("Name", i.conn.Name, "a nickname, empty: it goes by its address", validName))
		s.form.SetSubmit("rename")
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
	user := "empty to paste an API token (from mangal token add on " + server + ")"
	if server == "" {
		user = "optional: empty with no password adds it without a login, empty with a token logs in with that API token"
	}
	return []*huhform.Field{
		huhform.Text("User", "", user, nil),
		huhform.Secret("Password or token", "", "the password isn't kept, the server answers with this device's token", nil),
		huhform.Text("Device", host, "this device's name there, its token is tui@<device> (with a user)", func(v string) error {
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
	address := huhform.Text("Address", "", "https://mangal.example.com, http://nas.lan:6977", func(v string) error {
		_, err := remote.NormalizeURL(v)
		return err
	})
	name := huhform.Text("Name", "", "a nickname (optional), else it goes by its address", validName)
	s.open(formAdd, "", append([]*huhform.Field{address, name}, loginFields("")...)...)
	s.form.SetSubmit("add")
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
		return func() tea.Msg { return savedMsg{notice: "Renamed " + old + " to " + conn.Label()} }
	case formLogin:
		cr := remote.Credentials{User: f[0].Value(), Secret: f[1].Raw(), Device: f[2].Value()}
		if err := cr.Check(target); err != nil {
			s.err = err.Error()
			return nil
		}
		return s.send(ctx, "Logging in to "+remote.Name(target), func(ctx context.Context) (string, error) {
			conn, l, err := remote.Login(ctx, target, cr, warn)
			return "Logged in to " + conn.Label() + " as " + l.Name, err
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
	return s.send(ctx, "Adding "+url, func(ctx context.Context) (string, error) {
		conn, l, err := remote.Add(ctx, url, name, cr, warn)
		if cr == nil {
			return "Added " + conn.Label() + ": i logs in", err
		}
		return "Added " + conn.Label() + ", logged in as " + l.Name, err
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
