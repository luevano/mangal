package accounts

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/tui/base"
)

// TestRemoteTrackerLogin: i on a tracker starts its login on the server, the address is
// shown and what's pasted finishes it, or the login ending in the browser (a wait); o logs
// out; the rest is the server machine's.
func TestRemoteTrackerLogin(t *testing.T) {
	var logins []map[string]any
	var logout, waited string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/me/accounts/anilist/login":
			var b map[string]any
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b["wait"] == true {
				_, _ = w.Write([]byte(waited))
				return
			}
			logins = append(logins, b)
			_, _ = w.Write([]byte(`{"url":"https://anilist.example/authorize"}`))
		case "/api/v1/me/accounts/anilist/logout":
			logout = "anilist"
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rc, err := remote.New(remote.Options{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	base.CurrentRemote = &base.Remote{URL: srv.URL, Client: rc, Perms: []string{core.ScopeRead, core.ScopeProgress}}
	t.Cleanup(func() { base.CurrentRemote = nil })
	t.Setenv("PATH", t.TempDir()) // no browser opens

	ctx := context.Background()
	s := New(false).(*state)
	// nothing to list first: the cursor still lands on the first row after
	s.Update(ctx, usersMsg{})
	s.Update(ctx, loadedMsg{
		{Service: "AniList", User: "nick", Metadata: metadata.IDSourceAnilist},
		{Service: "Kitsu", Metadata: metadata.IDSourceKitsu},
		{Service: "MangaPlus"},
	})
	settle := func(cmd tea.Cmd) {
		for _, m := range base.Drain(cmd) {
			s.Update(ctx, m)
		}
	}
	waited = `{"waiting":true}`
	settle(press(s, "i"))
	if !s.Inputting() || !strings.Contains(s.View(), "anilist.example/authorize") {
		t.Fatalf("no paste form:\n%s", s.View())
	}
	press(s, "the code")
	settle(press(s, "enter"))
	if len(logins) != 2 || logins[0]["paste"] != nil || logins[1]["paste"] != "the code" {
		t.Errorf("logins %v", logins)
	}
	if s.Inputting() {
		t.Error("the form stays")
	}

	// the login ends in the browser: the form closes by itself
	waited = `{"account":"nick"}`
	var notices []string
	var follow func(cmd tea.Cmd, depth int)
	follow = func(cmd tea.Cmd, depth int) {
		for _, m := range base.Drain(cmd) {
			if d, ok := m.(trackerDoneMsg); ok {
				notices = append(notices, d.notice)
			}
			if depth > 0 {
				follow(s.Update(ctx, m), depth-1)
			}
		}
	}
	follow(press(s, "i"), 2)
	if s.Inputting() || !slices.Contains(notices, "Logged in as nick") {
		t.Errorf("the form stays after the login ended: %v %q", s.Inputting(), notices)
	}
	settle(press(s, "o"))
	if logout != "anilist" {
		t.Error("o doesn't log out")
	}

	press(s, "down")
	press(s, "i")
	if !s.Inputting() || s.formKind != formTrackerPassword {
		t.Errorf("kitsu asks for a password: %v %v", s.Inputting(), s.formKind)
	}
	press(s, "esc")

	press(s, "down")
	if msg, ok := press(s, "i")().(base.NotificationMsg); !ok || !strings.Contains(msg.Message, "on the server's machine") {
		t.Errorf("mangaplus: %#v", msg)
	}
}

// TestRemoteAPIClient: e on a tracker or its API clients row sets the server's API client, for an admin only; the
// form has the client id, an empty secret keeps the saved one.
func TestRemoteAPIClient(t *testing.T) {
	var put map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v1/accounts/clients":
			_, _ = w.Write([]byte(`[{"source":"anilist","name":"AniList","configured":true,"id":"12","secret":true,"redirect":"pin",` +
				`"redirectUrl":"https://anilist.co/api/v2/oauth/pin","registerUrl":"https://anilist.co/settings/developer"}]`))
		case r.URL.Path == "/api/v1/accounts/clients/anilist" && r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&put)
			_, _ = w.Write([]byte(`{"source":"anilist","name":"AniList","configured":true,"secret":true,"redirectUrl":"","registerUrl":""}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	rc, err := remote.New(remote.Options{URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	base.CurrentRemote = &base.Remote{URL: srv.URL, Client: rc, Perms: []string{core.ScopeRead, core.ScopeProgress}}
	t.Cleanup(func() { base.CurrentRemote = nil })

	ctx := context.Background()
	s := New(false).(*state)
	s.Update(ctx, usersMsg{})
	s.Update(ctx, loadedMsg{{Service: "AniList", Metadata: metadata.IDSourceAnilist}})
	settle := func(cmd tea.Cmd) {
		for _, m := range base.Drain(cmd) {
			s.Update(ctx, m)
		}
	}
	if settle(press(s, "e")); s.Inputting() {
		t.Fatal("not an admin, the form opens")
	}
	base.CurrentRemote.Perms = append(base.CurrentRemote.Perms, core.ScopeAdmin)
	settle(press(s, "e"))
	if s.formKind != formAPIClient || !strings.Contains(s.View(), "oauth/pin") {
		t.Fatalf("no client form:\n%s", s.View())
	}
	settle(press(s, "enter"))
	if put["id"] != "12" || put["secret"] != nil {
		t.Errorf("put %v", put)
	}

	// the API clients are a section of their own, e on a row opens its form too
	settle(s.loadClients(ctx))
	if v := s.View(); !strings.Contains(v, "API clients") || !strings.Contains(v, "secret saved, redirect pin") {
		t.Fatalf("no clients section:\n%s", v)
	}
	press(s, "down")
	put = nil
	settle(press(s, "e"))
	if s.formKind != formAPIClient {
		t.Fatalf("form %d on the client row", s.formKind)
	}
	settle(press(s, "enter"))
	if put["id"] != "12" {
		t.Errorf("put %v", put)
	}
}
