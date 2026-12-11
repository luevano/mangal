package remote

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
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

func perms(role string) []string {
	p, _ := core.RolePerms(role)
	return p
}

// fakeServe is a server whose users have the password "pw": a device login's token is
// dev:<user>:<device>, api:<name> a pasted API token. deleted are the tokens that removed
// themselves.
func fakeServe(t *testing.T) (url string, deleted *[]string) {
	t.Helper()
	var gone []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/status":
			_, _ = w.Write([]byte(`{"api_version":"1.1.0","ok":true,"status":"ok"}`))
		case "POST /api/v1/auth/device":
			var login struct{ Name, Password, Device string }
			_ = json.NewDecoder(r.Body).Decode(&login)
			if login.Password != "pw" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"wrong password","code":"unauthorized"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"secret": "dev:" + login.Name + ":" + login.Device, "token": map[string]any{"name": "tui@" + login.Device}})
		case "GET /api/v1/auth/me":
			parts := strings.Split(token, ":")
			switch {
			case slices.Contains(gone, token):
			case len(parts) == 3 && parts[0] == "dev":
				_ = json.NewEncoder(w).Encode(map[string]any{"name": "tui@" + parts[2], "kind": "token", "device": parts[2], "owner": parts[1], "scopes": perms(map[bool]string{true: "admin", false: "reader"}[parts[1] == "david"]), "admin": false, "hide_unavailable": false})
				return
			case len(parts) == 2 && parts[0] == "api":
				_ = json.NewEncoder(w).Encode(map[string]any{"name": parts[1], "kind": "token", "scopes": perms("reader"), "admin": false, "hide_unavailable": false})
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"who are you","code":"unauthorized"}`))
		case "DELETE /api/v1/me/token":
			gone = append(gone, token)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &gone
}

// a server is added without a name (it goes by its address) and without a login; two users
// are two logins of it; the connection uses the last login, or the one picked; a nickname
// or the address name it
func TestLoginsPerConnection(t *testing.T) {
	tempConfig(t)
	url, deleted := fakeServe(t)
	ctx := t.Context()
	if _, _, err := Login(ctx, url, Credentials{User: "david", Secret: "pw", Device: "box"}, nil); err == nil || !strings.Contains(err.Error(), url+" isn't added: add it first") {
		t.Errorf("a login before it's added: %v", err)
	}
	conn, _, err := Add(ctx, url, "", nil, nil)
	if err != nil || conn.Label() != url {
		t.Fatalf("add: %+v %v", conn, err)
	}
	if _, _, err := Add(ctx, url+"/", "nas", nil, nil); err == nil || !strings.Contains(err.Error(), "added already") {
		t.Errorf("added twice: %v", err)
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	if _, _, err := Add(ctx, gone.URL, "", nil, nil); err == nil || len(Connections()) != 1 {
		t.Errorf("a server that doesn't answer: %v", err)
	}
	if _, err := Logout(ctx, url, "", nil); err == nil {
		t.Error("logged out of no login")
	}
	if _, _, err := Login(ctx, url, Credentials{User: "david", Secret: "wrong", Device: "box"}, nil); err == nil {
		t.Error("a wrong password")
	}
	if _, l, err := Login(ctx, url, Credentials{User: "david", Secret: "pw", Device: "box"}, nil); err != nil || l.Name != "david" || l.Role != "admin" || l.TokenName != "tui@box" {
		t.Fatalf("david: %+v %v", l, err)
	}
	conn, l, err := Login(ctx, url, Credentials{User: "kid", Secret: "pw", Device: "box"}, nil)
	if err != nil || l.Name != "kid" || l.Role != "reader" || conn.User != "kid" {
		t.Fatalf("kid: %+v %+v %v", conn, l, err)
	}
	if logins, _ := Logins(url); len(logins) != 2 || logins[0].Name != "david" || logins[1].Name != "kid" {
		t.Errorf("two users: %+v", logins)
	}
	if token, from, _ := Token(Connections()[0], ""); token != "dev:kid:box" || from != "kid" {
		t.Errorf("the last login is used: %q %q", token, from)
	}
	if token, _, _ := Token(Connections()[0], "david"); token != "dev:david:box" {
		t.Errorf("david's: %q", token)
	}
	if _, _, err := Token(Connections()[0], "nobody"); err == nil {
		t.Error("a login that isn't there")
	}
	if err := Use(url, "nobody"); err == nil {
		t.Error("used a login that isn't there")
	}
	if err := Use(url, "david"); err != nil || config.Connection.Get() != url || Connections()[0].User != "david" {
		t.Fatalf("use: %q %+v %v", config.Connection.Get(), Connections(), err)
	}

	if _, err := Rename(url, "home"); err != nil || config.Connection.Get() != "home" {
		t.Fatalf("rename: %q %v", config.Connection.Get(), err)
	}
	for _, value := range []string{"home", "HOME", url} {
		if c, err := Lookup(value); err != nil || c.Address != url || c.Name != "home" {
			t.Errorf("%s: %+v %v", value, c, err)
		}
	}
	other, _, err := Add(ctx, strings.Replace(url, "127.0.0.1", "localhost", 1), "Kids", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Rename(other.Address, "Home"); err == nil {
		t.Error("a nickname twice")
	}
	if _, err := Rename("home", ""); err != nil || config.Connection.Get() != url || Name(url) != url {
		t.Errorf("back to its address: %q %v", config.Connection.Get(), err)
	}

	if notice, err := Logout(ctx, url, "kid", nil); err != nil || !strings.Contains(notice, "removed there") || !slices.Equal(*deleted, []string{"dev:kid:box"}) {
		t.Errorf("logout kid: %q %v %v", notice, err, *deleted)
	}
	if _, err := Remove(ctx, url, nil); err == nil {
		t.Error("removed the one in use")
	}
	if err := Use(config.LocalConnection, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(ctx, url, nil); err != nil || len(*deleted) != 2 {
		t.Errorf("rm: %v %v", err, *deleted)
	}
	if logins, _ := Logins(url); len(logins) != 0 || len(Connections()) != 1 || Connections()[0].Name != "Kids" {
		t.Errorf("left: %+v %+v", logins, Connections())
	}
	if _, err := Remove(ctx, "kids", nil); err != nil || len(Connections()) != 0 {
		t.Errorf("rm by nickname: %v %+v", err, Connections())
	}
}

// the add form's way: logged in at once, added only when the login works
func TestAddWithLogin(t *testing.T) {
	tempConfig(t)
	url, _ := fakeServe(t)
	if _, _, err := Add(t.Context(), url, "nas", &Credentials{User: "david", Secret: "wrong", Device: "box"}, nil); err == nil || len(Connections()) != 0 {
		t.Fatalf("a wrong password added it: %v", err)
	}
	conn, l, err := Add(t.Context(), url, "nas", &Credentials{Secret: "api:script"}, nil)
	if err != nil || conn.User != "script" || l.User != "" || l.Role != "reader" {
		t.Fatalf("%+v %+v %v", conn, l, err)
	}
	if c, _ := Lookup("nas"); c.User != "script" {
		t.Errorf("%+v", c)
	}
	_ = cache.AuthFrom(cache.Storage()).SetRemoteLogins(url, nil)
}

// 5.29.2's connections (a table of names) and its token saved by address become a
// connection with that nickname and the login "token"
func TestOldDataMigrates(t *testing.T) {
	tempConfig(t)
	if err := config.Set(config.Connections.Key, map[string]any{"nas": "http://nas.lan:6977/"}); err != nil {
		t.Fatal(err)
	}
	if err := cache.AuthFrom(cache.Storage()).SetRemoteToken("http://nas.lan:6977", "old"); err != nil {
		t.Fatal(err)
	}
	conn, err := Lookup("nas")
	if err != nil || conn.Address != "http://nas.lan:6977" {
		t.Fatalf("%+v %v", conn, err)
	}
	if token, from, err := Token(conn, ""); token != "old" || from != "token" || err != nil {
		t.Errorf("%q %q %v", token, from, err)
	}
	if old, _ := cache.AuthFrom(cache.Storage()).RemoteToken("http://nas.lan:6977"); old != "" {
		t.Error("still by address")
	}
	_ = cache.AuthFrom(cache.Storage()).SetRemoteLogins("http://nas.lan:6977", nil)
}
