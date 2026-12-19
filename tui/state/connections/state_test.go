package connections

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/util/cache"
)

// tempConfig keeps the connections in a temp mangal.toml, never the user's.
func tempConfig(t *testing.T) {
	t.Helper()
	old := config.Path
	config.Path = filepath.Join(t.TempDir(), "mangal.toml")
	config.Reset()
	t.Cleanup(func() { config.Path = old; config.Reset() })
}

func TestKeys(t *testing.T) {
	s := New("", "", "").(*state)
	if keys := base.KeyCollisions(s.keyMap()); len(keys) != 0 {
		t.Error(keys)
	}
}

// fakeServe takes the password "pw" for any user: the device token dev:<user>, its role
// admin for david, reader for the others.
func fakeServe(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/status":
			_, _ = w.Write([]byte(`{"api_version":"1.1.0","ok":true,"status":"ok"}`))
		case "POST /api/v1/auth/device":
			var login struct{ Name, Password string }
			_ = json.NewDecoder(r.Body).Decode(&login)
			if login.Password != "pw" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"wrong password","code":"unauthorized"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"secret":"dev:` + login.Name + `","token":{"name":"tui@box"}}`))
		case "GET /api/v1/auth/me":
			user := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer dev:")
			scopes := `["read","progress","zip"]`
			if user == "david" {
				scopes = `["read","progress","zip","browse","download","manage","tokens","admin"]`
			}
			_, _ = w.Write([]byte(`{"name":"tui@box","kind":"token","device":"box","owner":"` + user + `","scopes":` + scopes + `,"admin":false,"hide_unavailable":false}`))
		case "DELETE /api/v1/me/token":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// the rows are a tree: local, then each connection and its logins (none: "not logged in")
func TestRows(t *testing.T) {
	tempConfig(t)
	url := fakeServe(t)
	if _, _, err := remote.Add(t.Context(), url, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := remote.Add(t.Context(), "http://two.lan", "two", nil, nil); err == nil {
		t.Fatal("added a server that doesn't answer")
	}
	for _, user := range []string{"david", "kid"} {
		if _, _, err := remote.Login(t.Context(), url, remote.Credentials{User: user, Secret: "pw", Device: "box"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = cache.AuthFrom(cache.Storage()).SetRemoteLogins(url, nil) })
	rows := items(url, "kid")
	if len(rows) != 4 || rows[0].Title() != "local" || rows[1].Title() != url+"  (in use)" ||
		rows[2].Title() != "  ├─ david" || rows[2].Description() != "   admin · tui@box" || rows[3].Title() != "  └─ kid  (used)  (in use)" {
		for _, r := range rows {
			t.Logf("%q %q", r.Title(), r.Description())
		}
		t.Fatal("rows")
	}

	s := New(url, "kid", "").(*state)
	enter := func(row int) tea.Msg {
		s.List.Select(row)
		return s.Update(context.Background(), util.KeyPress("enter"))()
	}
	if _, ok := enter(3).(base.SwitchMsg); ok {
		t.Error("switched to what's in use")
	}
	if m, ok := enter(2).(base.SwitchMsg); !ok || m.Value != url || m.User != "david" {
		t.Errorf("david's login: %#v", m)
	}
	if m, ok := enter(0).(base.SwitchMsg); !ok || m.Value != config.LocalConnection {
		t.Errorf("local: %#v", m)
	}
	// the login in use isn't logged out, another is
	s.List.Select(3)
	if m := s.Update(context.Background(), util.KeyPress("o"))(); !strings.Contains(m.(base.NotificationMsg).Message, "in use") {
		t.Errorf("%#v", m)
	}
	s.List.Select(2)
	for _, m := range base.Drain(s.Update(context.Background(), util.KeyPress("o"))) {
		s.Update(context.Background(), m)
	}
	if rows := items(url, "kid"); len(rows) != 3 || rows[2].login.Name != "kid" {
		t.Errorf("after the logout: %+v", rows)
	}

	// i adds a login to the row's connection, it's the one used
	s.List.Select(1)
	s.Update(context.Background(), util.KeyPress("i"))
	if s.form == nil || s.kind != formLogin || s.target != url {
		t.Fatal("no login form")
	}
	f := s.form.Fields
	f[0].SetValue("david")
	f[1].SetValue("pw")
	for _, m := range base.Drain(s.updateFormSubmit(context.Background())) {
		s.Update(context.Background(), m)
	}
	if rows := items(url, "kid"); len(rows) != 4 || !rows[2].used || rows[2].login.Name != "david" {
		t.Errorf("after the login: %+v", rows)
	}

	// alt+r gives it a nickname
	s.List.Select(1)
	s.Update(context.Background(), util.KeyPress("alt+r"))
	if s.form == nil || s.kind != formRename {
		t.Fatal("no rename form")
	}
	s.form.Fields[0].SetValue("home")
	base.Drain(s.updateFormSubmit(context.Background()))
	if rows := items(url, ""); rows[1].Title() != "home  (in use)" || rows[1].Description() != url {
		t.Errorf("renamed: %q %q", rows[1].Title(), rows[1].Description())
	}
}

// the picker the TUI opens at with a broken connection switches to what's "in use" too
func TestOpensWithTheError(t *testing.T) {
	s := New("http://gone.lan", "", "gone.lan: unreachable").(*state)
	if s.why == "" {
		t.Fatal("no error")
	}
	s.Resize(base.Size{Width: 80, Height: 20})
	if v := s.View(); !strings.Contains(v, "unreachable") {
		t.Errorf("%q", v)
	}
}

// the login form's user and password are refused over plain HTTP to another machine
// before sending
func TestLoginForm(t *testing.T) {
	tempConfig(t)
	if err := config.Set(config.Connections.Key, []config.Conn{{Address: "http://nas.lan:6977", Name: "nas"}}); err != nil {
		t.Fatal(err)
	}
	s := New("", "", "").(*state)
	s.List.Select(1)
	s.Update(context.Background(), util.KeyPress("i"))
	if s.form == nil || len(s.form.Fields) != 3 {
		t.Fatal("no login form")
	}
	if host, _ := os.Hostname(); s.form.Fields[2].Value() != host {
		t.Errorf("the device is %q, not the hostname", s.form.Fields[2].Value())
	}
	s.form.Fields[0].SetValue("david")
	s.form.Fields[1].SetValue("the password")
	if cmd := s.updateFormSubmit(context.Background()); cmd != nil || !strings.Contains(s.err, "plain HTTP") {
		t.Errorf("sent: %v, %q", cmd, s.err)
	}
}

// adding is one form: the server, a nickname and a login, all but the address optional;
// with a login it's added only once the login works
func TestAddForm(t *testing.T) {
	tempConfig(t)
	url := fakeServe(t)
	ctx := context.Background()
	s := New("", "", "").(*state)
	submit := func(address, name, user, password string) []tea.Msg {
		t.Helper()
		s.openAdd()
		f := s.form.Fields
		f[0].SetValue(address)
		f[1].SetValue(name)
		f[2].SetValue(user)
		f[3].SetValue(password)
		f[4].SetValue("box")
		return base.Drain(s.updateFormSubmit(ctx))
	}
	if msgs := submit("http://other.lan:6977", "", "david", "pw"); len(msgs) != 0 || !strings.Contains(s.err, "plain HTTP") {
		t.Errorf("sent: %v, %q", msgs, s.err)
	}
	msgs := submit(url, "home", "david", "wrong")
	if len(msgs) != 1 || len(config.Connections.Get()) != 0 {
		t.Fatalf("a wrong password: %#v, %v", msgs, config.Connections.Get())
	}
	s.Update(ctx, msgs[0])
	if !strings.Contains(s.err, "wrong password") || s.form == nil {
		t.Errorf("the form doesn't say why: %q", s.err)
	}
	msgs = submit(url, "home", "david", "pw")
	if len(msgs) != 1 {
		t.Fatalf("%#v", msgs)
	}
	s.Update(ctx, msgs[0])
	t.Cleanup(func() { _ = cache.AuthFrom(cache.Storage()).SetRemoteLogins(url, nil) })
	if s.form != nil {
		t.Error("the form stays")
	}
	if rows := items("", ""); len(rows) != 3 || rows[1].Title() != "home" || rows[2].Title() != "  └─ david  (used)" {
		t.Errorf("%+v", rows)
	}
	// no login: added alone
	other := strings.Replace(url, "127.0.0.1", "localhost", 1)
	for _, m := range submit(other, "", "", "") {
		s.Update(ctx, m)
	}
	if rows := items("", ""); len(rows) != 5 || rows[3].Title() != other || !rows[4].none {
		t.Errorf("%+v", rows)
	}
}
