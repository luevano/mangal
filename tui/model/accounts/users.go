package accounts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// The rows are in sections, as the web Accounts and Users pages: the trackers, the
// server's API clients (remote, admin), the other accounts, the users and the API tokens.
// One cursor goes through them all. On the users' rows n adds one (a token on the tokens'
// rows), e changes a user's permissions, i its password, o ends its logins, d removes
// (pressed twice).

type rowKind int

const (
	rowAccount rowKind = iota
	rowUser
	rowNoUsers
	rowToken
	rowNoTokens
	rowClient
)

type rowRef struct {
	kind rowKind
	i    int
}

// userForm is what the open form does.
type userForm int

const (
	formNone userForm = iota
	formAddUser
	formAddToken
	formPassword
	formPerms
	formTokenPerms
	formRename
	formTrackerPassword
	formTrackerPaste
	formAPIClient
)

type usersMsg struct {
	users  []core.User
	tokens []core.Token
	err    error
}

// tokenMadeMsg is a token made, its secret shown once.
type tokenMadeMsg struct {
	token  core.Token
	secret string
}

// section is a titled table of rows.
type section struct {
	title string
	cols  []table.Column
	refs  []rowRef
}

// sections are the rows by section, in their order on the screen; empty ones are left out.
func (s *state) sections() []section {
	remote := base.CurrentRemote != nil
	trackers := section{title: "Trackers", cols: accountCols}
	others := section{title: "Providers and services", cols: accountCols}
	if remote {
		trackers.title, others.title = "Your trackers", "The server's accounts"
	}
	for i, e := range s.entries {
		if e.Metadata != 0 {
			trackers.refs = append(trackers.refs, rowRef{rowAccount, i})
		} else {
			others.refs = append(others.refs, rowRef{rowAccount, i})
		}
	}
	clients := section{title: "API clients", cols: clientCols}
	for i := range s.clients {
		clients.refs = append(clients.refs, rowRef{rowClient, i})
	}
	users := section{title: "Users", cols: userCols}
	tokens := section{title: "API tokens", cols: tokenCols}
	if s.usersLoaded {
		showUsers, showTokens := usersShown()
		if showUsers {
			for i := range s.users {
				users.refs = append(users.refs, rowRef{rowUser, i})
			}
			if len(s.users) == 0 {
				users.refs = append(users.refs, rowRef{rowNoUsers, 0})
			}
		}
		if showTokens {
			for i := range s.tokens {
				tokens.refs = append(tokens.refs, rowRef{rowToken, i})
			}
			if len(s.tokens) == 0 {
				tokens.refs = append(tokens.refs, rowRef{rowNoTokens, 0})
			}
		}
	}
	return slices.DeleteFunc([]section{trackers, clients, others, users, tokens}, func(sec section) bool { return len(sec.refs) == 0 })
}

// refs are the rows in the cursor's order.
func (s *state) refs() []rowRef {
	var refs []rowRef
	for _, sec := range s.sections() {
		refs = append(refs, sec.refs...)
	}
	return refs
}

var (
	accountCols = []table.Column{
		{Title: "Service", Width: 13},
		{Title: "User", Width: 16},
		{Title: "Status", Width: 14},
		{Title: "Renews/expires", Width: 15},
		{Title: "Notes", Width: 38},
		{Title: "Checked", Width: 10},
	}
	userCols  = []table.Column{{Title: "Name", Width: 20}, {Title: "Role", Width: 18}, {Title: "Last login", Width: 60}}
	tokenCols = []table.Column{{Title: "Name", Width: 20}, {Title: "Role", Width: 18}, {Title: "Made", Width: 40}}
	// shortcut: a redirect URL wider than Notes is cut, its form shows it whole
	clientCols = []table.Column{{Title: "Tracker", Width: 13}, {Title: "Client", Width: 24}, {Title: "Notes", Width: 60}}
)

// usersShown says whether the users and the tokens are listed: on a remote server, only
// what the permissions may see (nothing is asked that would be refused).
func usersShown() (users, tokens bool) {
	return base.Can(core.ScopeAdmin), base.Can(core.ScopeTokens)
}

func (s *state) selectedRef() (rowRef, bool) {
	refs := s.refs()
	i := s.table.Cursor()
	if i < 0 || i >= len(refs) {
		return rowRef{}, false
	}
	return refs[i], true
}

// row is the cells of a row in its section's columns.
func (s *state) row(r rowRef) table.Row {
	switch r.kind {
	case rowAccount:
		return accountRow(s.entries[r.i])
	case rowUser:
		u := s.users[r.i]
		last := "never logged in"
		switch {
		case !u.Password:
			last = "no password: only this machine"
		case !u.LastLogin.IsZero():
			last = client.DisplayTime(u.LastLogin).Format(time.DateTime)
		}
		if u.Local && base.CurrentRemote != nil {
			last += ", the server's machine's user"
		} else if u.Local {
			last += ", this machine's user"
		}
		return table.Row{u.Name, u.Role, last}
	case rowNoUsers:
		notes := "none: " + s.keys.add.Help().Key + " adds one (the web UI's login)"
		if s.usersErr != "" {
			notes = s.usersErr
		}
		return table.Row{"no users", "", notes}
	case rowToken:
		t := s.tokens[r.i]
		made := client.DisplayTime(t.Created).Format(time.DateOnly)
		if t.Owner != "" {
			made += ", " + t.Owner + "'s"
		}
		return table.Row{t.Name, core.RoleOf(t.Scopes), made}
	case rowNoTokens:
		return table.Row{"no API tokens", "", "none: " + s.keys.add.Help().Key + " here makes one (for programs)"}
	case rowClient:
		c := s.clients[r.i]
		id, notes := c.ID, "redirect "+c.Redirect
		if id == "" {
			id = "none"
		}
		if c.Secret {
			notes = "secret saved, " + notes
		}
		return table.Row{c.Name, id, notes}
	}
	return nil
}

func (s *state) setRows() {
	var rows []table.Row
	for _, r := range s.refs() {
		rows = append(rows, s.row(r))
	}
	// the cursor's table: its rows are drawn by View in their sections
	s.table.SetRows(rows)
	s.table.SetHeight(len(rows) + 1)
	// no rows left the cursor at -1
	if s.table.Cursor() < 0 {
		s.table.SetCursor(0)
	}
}

// tablesView draws the sections, each a titled table, the cursor's row selected.
func (s *state) tablesView() string {
	cursor := s.table.Cursor()
	var parts []string
	start := 0
	for _, sec := range s.sections() {
		rows := make([]table.Row, len(sec.refs))
		for i, r := range sec.refs {
			rows[i] = s.row(r)
		}
		styles := table.Styles{Header: style.Bold.Accent, Cell: style.Normal.Base, Selected: style.Normal.Base}
		inside := cursor >= start && cursor < start+len(rows)
		if inside {
			styles.Selected = style.Normal.Background.Background(color.Accent)
		}
		t := table.New(table.WithColumns(sec.cols), table.WithRows(rows), table.WithStyles(styles), table.WithHeight(len(rows)+1))
		util.FitTable(&t, style.Normal.Base)
		if inside {
			t.SetCursor(cursor - start)
		}
		if len(parts) != 0 {
			parts = append(parts, " ")
		}
		parts = append(parts, style.Bold.Base.Render(sec.title), t.View())
		start += len(rows)
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (s *state) usersService() core.Users {
	if s.usersSvc != nil {
		return s.usersSvc
	}
	if r := base.CurrentRemote; r != nil {
		return r.Services.Users
	}
	return core.NewUsers()
}

func (s *state) loadUsers(ctx context.Context) tea.Cmd {
	svc := s.usersService()
	return base.Load(ctx, "Loading the users", func(ctx context.Context) (usersMsg, error) {
		var m usersMsg
		listUsers, listTokens := usersShown()
		if listUsers {
			if m.users, m.err = svc.List(ctx); m.err != nil {
				return m, nil
			}
		}
		if listTokens {
			m.tokens, m.err = svc.Tokens(ctx)
		}
		return m, nil
	}, func(m usersMsg) tea.Msg { return m })
}

// userAction runs an action on the users and loads them again.
func (s *state) userAction(ctx context.Context, label string, work func(context.Context, core.Users) (tea.Msg, error)) tea.Cmd {
	svc := s.usersService()
	return base.Load(ctx, label, func(ctx context.Context) (tea.Msg, error) {
		return work(ctx, svc)
	}, func(m tea.Msg) tea.Msg { return m })
}

func done(message string) tea.Msg {
	return usersChangedMsg{notice: message}
}

// usersChangedMsg reloads the users and says what changed.
type usersChangedMsg struct{ notice string }

// custom is the role choice of a set of permissions of one's own.
const custom = "custom"

// roleOptions are the roles to pick, with what each allows, and custom.
func roleOptions() []huh.Option[string] {
	var opts []huh.Option[string]
	for _, r := range core.Roles {
		opts = append(opts, huh.NewOption(r.Name+": "+r.Line, r.Name))
	}
	return append(opts, huh.NewOption("custom: the permissions below (mangal user roles --all)", custom))
}

// roleFields are the role (← →), the permissions of a custom one and, with tokens, the
// tokens toggle, set to perms (none: role).
func roleFields(perms []string, role string, tokens bool) []*huhform.Field {
	listed := ""
	if len(perms) != 0 {
		role, _ = strings.CutSuffix(core.RoleOf(perms), " + tokens")
		if role == custom {
			listed = strings.Join(slices.DeleteFunc(slices.Clone(perms), func(p string) bool { return p == core.ScopeTokens }), ",")
		}
	}
	choice := huhform.Choice("Role", roleOptions(), role, "")
	hint := "for custom: " + strings.Join(core.Scopes, ", ")
	if tokens {
		// a user always has progress (core.UserScopes)
		listed = strings.Join(slices.DeleteFunc(strings.Split(listed, ","), func(p string) bool { return p == core.ScopeProgress }), ",")
		hint = "for custom: " + strings.Join(slices.DeleteFunc(slices.Clone(core.Scopes), func(p string) bool { return p == core.ScopeProgress }), ", ") + " (progress always)"
	}
	fields := []*huhform.Field{
		choice,
		huhform.Text("Permissions", listed, hint, func(v string) error {
			if choice.Choice() != custom {
				return nil
			}
			if err := required(v); err != nil {
				return err
			}
			_, err := core.NormalizeScopes(strings.Split(v, ","))
			return err
		}),
	}
	if tokens {
		fields = append(fields, huhform.Toggle("API tokens", slices.Contains(perms, core.ScopeTokens) && !slices.Contains(perms, core.ScopeAdmin), "can make their own (never with more than they have)"))
	}
	return fields
}

// permsOf are the permissions of roleFields.
func permsOf(fields []*huhform.Field) []string {
	var perms []string
	if role := fields[0].Choice(); role == custom {
		perms = strings.Split(fields[1].Value(), ",")
	} else {
		perms, _ = core.RolePerms(role)
		perms = slices.Clone(perms)
	}
	if len(fields) > 2 && fields[2].On() {
		perms = append(perms, core.ScopeTokens)
	}
	return perms
}

func validPassword(v string) error {
	if len(v) < core.MinPasswordLen {
		return fmt.Errorf("%d characters or more", core.MinPasswordLen)
	}
	return nil
}

func required(v string) error {
	if v == "" {
		return fmt.Errorf("required")
	}
	return nil
}

func (s *state) openForm(kind userForm, fields ...*huhform.Field) tea.Cmd {
	for _, f := range fields {
		f.SetWidth(50)
	}
	s.form, s.formKind, s.inputting = huhform.New(fields...), kind, true
	return s.form.Focus(0)
}

// updateUsersKeys handles the users' keys on their rows; false when the key isn't theirs.
func (s *state) updateUsersKeys(ctx context.Context, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	ref, ok := s.selectedRef()
	if !ok {
		return nil, false
	}
	confirmed := s.confirm != "" && key.Matches(msg, s.keys.remove)
	pending := s.confirm
	s.confirm = ""
	switch ref.kind {
	case rowUser:
		u := s.users[ref.i]
		switch {
		case key.Matches(msg, s.keys.add):
			return s.addUserForm(), true
		case key.Matches(msg, s.keys.edit):
			s.target = u.Name
			return s.openForm(formPerms, roleFields(u.Perms, "", true)...), true
		case key.Matches(msg, s.keys.login):
			s.target = u.Name
			return s.openForm(formPassword, huhform.Secret("New password", "", "its logins end", validPassword)), true
		case key.Matches(msg, s.keys.rename):
			s.target = u.Name
			return s.openForm(formRename, huhform.Text("New name", u.Name, "", func(v string) error {
				if err := required(v); err != nil {
					return err
				}
				return core.CheckUserName(v)
			})), true
		case key.Matches(msg, s.keys.beUser):
			where := "this machine"
			if base.CurrentRemote != nil {
				where = "the server's machine"
			}
			return s.userAction(ctx, "Switching the user", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
				return done("mangal on " + where + " is " + u.Name + " now: their history, searches and AniList/Kitsu/MyAnimeList"), svc.UseLocal(ctx, u.Name)
			}), true
		case key.Matches(msg, s.keys.logout):
			return s.userAction(ctx, "Ending the logins", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
				return done("Ended the logins of " + u.Name), svc.EndLogins(ctx, u.Name)
			}), true
		case key.Matches(msg, s.keys.remove):
			if !confirmed || pending != "user/"+u.Name {
				s.confirm = "user/" + u.Name
				return base.Notify(fmt.Sprintf("Press %s again to remove the user %s", s.keys.remove.Help().Key, u.Name)), true
			}
			return s.userAction(ctx, "Removing the user", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
				return done("Removed the user " + u.Name), svc.Remove(ctx, u.Name)
			}), true
		}
	case rowNoUsers:
		if key.Matches(msg, s.keys.add) {
			return s.addUserForm(), true
		}
	case rowToken:
		t := s.tokens[ref.i]
		switch {
		case key.Matches(msg, s.keys.add):
			return s.addTokenForm(), true
		case key.Matches(msg, s.keys.edit):
			s.target = t.Name
			return s.openForm(formTokenPerms, roleFields(t.Scopes, "", false)...), true
		case key.Matches(msg, s.keys.remove):
			if !confirmed || pending != "token/"+t.Name {
				s.confirm = "token/" + t.Name
				return base.Notify(fmt.Sprintf("Press %s again to remove the API token %s", s.keys.remove.Help().Key, t.Name)), true
			}
			return s.userAction(ctx, "Removing the token", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
				return done("Removed the API token " + t.Name), svc.RemoveToken(ctx, t.Name)
			}), true
		}
	case rowNoTokens:
		if key.Matches(msg, s.keys.add) {
			return s.addTokenForm(), true
		}
	}
	return nil, false
}

func (s *state) addUserForm() tea.Cmd {
	// a reader, the first user an admin
	role := "reader"
	if len(s.users) == 0 {
		role = "admin"
	}
	return s.openForm(formAddUser, append([]*huhform.Field{
		huhform.Text("Name", "", "", func(v string) error {
			if err := required(v); err != nil {
				return err
			}
			return core.CheckUserName(v)
		}),
		huhform.Secret("Password", "", "", validPassword),
	}, roleFields(nil, role, true)...)...)
}

func (s *state) addTokenForm() tea.Cmd {
	return s.openForm(formAddToken, append([]*huhform.Field{
		huhform.Text("Name", "", "what it's for: a script, an app", required),
	}, roleFields([]string{core.ScopeRead}, "", false)...)...)
}

// submitForm runs the form's action.
func (s *state) submitForm(ctx context.Context) tea.Cmd {
	f, kind, target := s.form, s.formKind, s.target
	s.formKind, s.inputting = formNone, false
	switch kind {
	case formAddUser:
		name, password := f.Fields[0].Value(), f.Fields[1].Value()
		perms := permsOf(f.Fields[2:])
		return s.userAction(ctx, "Adding the user", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			u, err := svc.Add(ctx, name, password, perms)
			return done(fmt.Sprintf("Added the user %s (%s)", u.Name, u.Role)), err
		})
	case formAddToken:
		name := f.Fields[0].Value()
		scopes := permsOf(f.Fields[1:])
		return s.userAction(ctx, "Making the token", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			t, secret, err := svc.AddToken(ctx, name, "", scopes)
			return tokenMadeMsg{token: t, secret: secret}, err
		})
	case formTokenPerms:
		scopes := permsOf(f.Fields)
		return s.userAction(ctx, "Changing the permissions", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			return done("Changed the permissions of the API token " + target), svc.SetTokenScopes(ctx, target, scopes)
		})
	case formRename:
		to := f.Fields[0].Value()
		return s.userAction(ctx, "Renaming the user", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			return done("Renamed " + target + " to " + to + ", its logins ended"), svc.Rename(ctx, target, to)
		})
	case formPassword:
		password := f.Fields[0].Value()
		return s.userAction(ctx, "Changing the password", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			return done("Changed the password of " + target + ", its logins ended"), svc.SetPassword(ctx, target, password)
		})
	case formTrackerPassword:
		return s.trackerLoginCmd(ctx, target, apiv1.TrackerLogin{Name: new(f.Fields[0].Value()), Password: new(f.Fields[1].Value())})
	case formTrackerPaste:
		return s.trackerLoginCmd(ctx, target, apiv1.TrackerLogin{Paste: new(f.Fields[0].Value())})
	case formAPIClient:
		return s.saveAPIClient(ctx, target, f.Fields[0].Value(), f.Fields[1].Value())
	case formPerms:
		perms := permsOf(f.Fields)
		return s.userAction(ctx, "Changing the permissions", func(ctx context.Context, svc core.Users) (tea.Msg, error) {
			return done("Changed the permissions of " + target + ", its logins have them now"), svc.SetPerms(ctx, target, perms)
		})
	}
	return nil
}

func (s *state) updateForm(ctx context.Context, msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok && key.Matches(k, s.keys.cancel) {
		s.formKind, s.inputting = formNone, false
		return nil
	}
	submitted, cmd := s.form.Update(msg)
	if submitted {
		return s.submitForm(ctx)
	}
	return cmd
}

// updateUsers handles the users' messages, false when msg isn't one.
func (s *state) updateUsers(ctx context.Context, msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case usersMsg:
		s.usersLoaded = true
		s.users, s.tokens, s.usersErr = msg.users, msg.tokens, ""
		if msg.err != nil {
			s.usersErr = msg.err.Error()
		}
		s.setRows()
		return nil, true
	case usersChangedMsg:
		return tea.Batch(base.Notify(msg.notice), s.loadUsers(ctx)), true
	case tokenMadeMsg:
		notice := util.CopyNotice(msg.secret, fmt.Sprintf("API token %s: %s (copied; it isn't shown again)", msg.token.Name, msg.secret))
		return tea.Batch(func() tea.Msg {
			return base.NotificationWithDurationMsg{Message: notice, Duration: time.Minute}
		}, s.loadUsers(ctx)), true
	}
	return nil, false
}

// usersKeys are the keys of the selected row, for the help.
func (s *state) usersKeys() []key.Binding {
	ref, ok := s.selectedRef()
	if !ok {
		return nil
	}
	switch ref.kind {
	case rowUser:
		return []key.Binding{s.keys.add, s.keys.edit, s.keys.login, s.keys.rename, s.keys.beUser, s.keys.logout, s.keys.remove}
	case rowToken:
		return []key.Binding{s.keys.add, s.keys.edit, s.keys.remove}
	case rowNoUsers, rowNoTokens:
		return []key.Binding{s.keys.add}
	case rowClient:
		return []key.Binding{s.keys.client}
	}
	return nil
}
