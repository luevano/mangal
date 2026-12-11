package serve

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// TestAPIClients: an admin reads, sets and removes the server's AniList and MyAnimeList API
// clients, s3cr3t is never answered; anyone else is refused; the AniList client follows
// metadata.anilist.redirect, which an admin sets too.
func TestAPIClients(t *testing.T) {
	s := newTestServer(t, "")
	path := filepath.Join(t.TempDir(), "mangal.toml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	saved := config.Path
	// a fresh config (the settings database kept) and no saved clients, on every run (-count)
	reset := func() {
		config.Reset()
		settings, err := cache.Settings()
		if err == nil {
			err = config.UseStore(settings)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	reset()
	t.Cleanup(func() { reset(); config.Path = saved })
	if err := config.Load(path); err != nil {
		t.Fatal(err)
	}
	clearClients := func() {
		if err := errors.Join(cache.AuthFrom(cache.Storage()).SetAnilistClient("", ""), cache.AuthFrom(cache.Storage()).SetMyAnimeListClient("", "")); err != nil {
			t.Fatal(err)
		}
	}
	clearClients()
	t.Cleanup(clearClients)
	addUser(t, s, "admin", "a long password", Scopes...)
	addUser(t, s, "manager", "a long password", ScopeRead, ScopeProgress, ScopeBrowse, ScopeDownload, ScopeManage, ScopeTokens)
	h := s.handler(t)
	admin, manager := basic("admin", "a long password"), basic("manager", "a long password")
	call := func(auth, method, path, body string) *http.Response {
		t.Helper()
		rec := do(h, method, path, body, "192.0.2.1:1", auth, nil)
		if strings.Contains(rec.Body.String(), "s3cr3t") {
			t.Errorf("%s %s answers s3cr3t: %s", method, path, rec.Body)
		}
		return rec.Result()
	}
	list := func() map[string]apiv1.APIClient {
		t.Helper()
		rec := do(h, "GET", "/api/v1/accounts/clients", "", "192.0.2.1:1", admin, nil)
		var l []apiv1.APIClient
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("list %d %s", rec.Code, rec.Body)
		}
		out := map[string]apiv1.APIClient{}
		for _, c := range l {
			out[string(c.Source)] = c
		}
		return out
	}

	if l := list(); len(l) != 2 || l["anilist"].Configured || l["myanimelist"].Configured || deref(l["anilist"].Redirect) != "local" {
		t.Fatalf("fresh %+v", l)
	}
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/api/v1/accounts/clients", ""},
		{"PUT", "/api/v1/accounts/clients/anilist", `{"id":"1"}`},
		{"DELETE", "/api/v1/accounts/clients/myanimelist", ""},
	} {
		if res := call(manager, r.method, r.path, r.body); res.StatusCode != http.StatusForbidden {
			t.Errorf("manager %s %s: %d", r.method, r.path, res.StatusCode)
		}
	}

	if res := call(admin, "PUT", "/api/v1/accounts/clients/myanimelist", `{"id":" abc ","secret":"s3cr3t"}`); res.StatusCode != http.StatusOK {
		t.Fatalf("set %d", res.StatusCode)
	}
	if id, secret, _ := cache.AuthFrom(cache.Storage()).MyAnimeListClient(); id != "abc" || secret != "s3cr3t" {
		t.Errorf("saved %q %q", id, secret)
	}
	// the same id without a secret keeps it, another id drops it
	call(admin, "PUT", "/api/v1/accounts/clients/myanimelist", `{"id":"abc"}`)
	if l := list()["myanimelist"]; !l.Configured || deref(l.Id) != "abc" || !l.Secret {
		t.Errorf("kept %+v", l)
	}
	call(admin, "PUT", "/api/v1/accounts/clients/myanimelist", `{"id":"def"}`)
	if l := list()["myanimelist"]; deref(l.Id) != "def" || l.Secret {
		t.Errorf("another id %+v", l)
	}
	if res := call(admin, "PUT", "/api/v1/accounts/clients/anilist", `{"id":""}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("empty id %d", res.StatusCode)
	}

	call(admin, "PUT", "/api/v1/accounts/clients/anilist", `{"id":"123","secret":"s3cr3t"}`)
	if res := call(admin, "PUT", "/api/v1/config/metadata.anilist.redirect", `{"value":"pin"}`); res.StatusCode != http.StatusOK {
		t.Fatalf("redirect %d", res.StatusCode)
	}
	if l := list()["anilist"]; deref(l.Id) != "123" || !l.Secret || deref(l.Redirect) != "pin" || l.RedirectUrl != "https://anilist.co/api/v2/oauth/pin" {
		t.Errorf("anilist %+v", l)
	}
	// server needs serve.url, then the clients' redirect URLs are its callbacks
	if res := call(admin, "PUT", "/api/v1/config/metadata.anilist.redirect", `{"value":"server"}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("server without serve.url %d", res.StatusCode)
	}
	for _, kv := range [][2]string{{"serve.url", "https://mangal.example/"}, {"metadata.anilist.redirect", "server"}, {"metadata.myanimelist.redirect", "server"}} {
		if res := call(admin, "PUT", "/api/v1/config/"+kv[0], `{"value":"`+kv[1]+`"}`); res.StatusCode != http.StatusOK {
			t.Fatalf("%s %d", kv[0], res.StatusCode)
		}
	}
	if l := list(); deref(l["anilist"].Redirect) != "server" || l["anilist"].RedirectUrl != "https://mangal.example/oauth/al/callback" ||
		deref(l["myanimelist"].Redirect) != "server" || l["myanimelist"].RedirectUrl != "https://mangal.example/oauth/mal/callback" {
		t.Errorf("server %+v", l)
	}
	if res := call(admin, "PUT", "/api/v1/config/serve.url", `{"value":""}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("serve.url cleared while used %d", res.StatusCode)
	}
	if res := call(manager, "PUT", "/api/v1/config/serve.url", `{"value":"https://evil.example"}`); res.StatusCode != http.StatusForbidden {
		t.Errorf("manager sets serve.url %d", res.StatusCode)
	}
	if res := call(admin, "PUT", "/api/v1/config/serve.url", `{"value":"mangal.example"}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad serve.url %d", res.StatusCode)
	}
	rec := do(h, "GET", "/api/v1/me/accounts", "", "192.0.2.1:1", admin, nil)
	if !strings.Contains(rec.Body.String(), `"ready":true`) {
		t.Errorf("not ready: %s", rec.Body)
	}

	if res := call(admin, "DELETE", "/api/v1/accounts/clients/anilist", ""); res.StatusCode != http.StatusNoContent {
		t.Errorf("remove %d", res.StatusCode)
	}
	if id, secret, _ := cache.AuthFrom(cache.Storage()).AnilistClient(); id != "" || secret != "" {
		t.Errorf("still saved %q %q", id, secret)
	}
	if res := call(admin, "PUT", "/api/v1/accounts/clients/kitsu", `{"id":"1"}`); res.StatusCode != http.StatusBadRequest {
		t.Errorf("kitsu %d", res.StatusCode)
	}
}

type fakeTrackerUser string

func (u fakeTrackerUser) String() string            { return string(u) }
func (u fakeTrackerUser) ID() int                   { return 1 }
func (u fakeTrackerUser) Name() string              { return string(u) }
func (u fakeTrackerUser) About() string             { return "" }
func (u fakeTrackerUser) Avatar() string            { return "" }
func (u fakeTrackerUser) URL() string               { return "" }
func (u fakeTrackerUser) Source() metadata.IDSource { return metadata.IDSourceAnilist }

// TestTrackerCallback: the server's callback (redirect mode server) needs no login, finishes
// the login whose state it has (its user's and tracker's, once), the others stay; an
// unknown state shows the code to paste; a wait answers how the login ended; an expired
// login's state is refused.
func TestTrackerCallback(t *testing.T) {
	s := newTestServer(t, "")
	s.api.trackers.login = func(source string) trackerLoginFunc {
		return func(ctx context.Context, user string, m oauth.Manual) (metadata.User, error) {
			m.Show("https://tracker.example/authorize?state=" + source + "-" + user + "-unguessable")
			select {
			case p := <-m.Pasted:
				v, _ := neturl.ParseQuery(p)
				if p == "good" || v.Get("code") == "good" || v.Get("access_token") == "tok" {
					return fakeTrackerUser(user + "-" + source), nil
				}
				return nil, errors.New("bad answer")
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	saved := trackerWaitFor
	trackerWaitFor = 50 * time.Millisecond
	t.Cleanup(func() { trackerWaitFor = saved })
	for _, u := range []string{"alice", "bob", "carol", "dave"} {
		addUser(t, s, u, "a long password", ScopeRead, ScopeProgress)
	}
	h := s.handler(t)
	// no credentials and no local key: a browser without a session
	anon, err := s.api.NewApp(AppOptions{Guard: s.api.Auth.guard(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 6977})})
	if err != nil {
		t.Fatal(err)
	}
	login := func(user, source, body string) apiv1.TrackerLoginResponse {
		t.Helper()
		rec := do(h, "POST", "/api/v1/me/accounts/"+source+"/login", body, "192.0.2.1:1", basic(user, "a long password"), nil)
		var r apiv1.TrackerLoginResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		if rec.Code != http.StatusOK && body != `{"wait":true}` {
			t.Fatalf("%s %s %s: %d %s", user, source, body, rec.Code, rec.Body)
		}
		return r
	}
	callback := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host, req.RemoteAddr = "127.0.0.1:6977", "192.0.2.9:1"
		if body != "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		anon.ServeHTTP(rec, req)
		return rec
	}

	if r := login("alice", "anilist", `{}`); !strings.Contains(deref(r.Url), "state=anilist-alice-") {
		t.Fatalf("alice %+v", r)
	}
	login("bob", "anilist", `{}`)
	if r := login("alice", "anilist", `{"wait":true}`); !deref(r.Waiting) {
		t.Errorf("alice not waiting %+v", r)
	}

	// unknown state, another tracker's: the code to paste, nobody logged in
	for _, path := range []string{"/oauth/al/callback?code=good&state=nobody", "/oauth/mal/callback?code=good&state=anilist-alice-unguessable"} {
		rec := callback("GET", path, "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<code>good</code>") || rec.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if r := login("alice", "anilist", `{"wait":true}`); !deref(r.Waiting) {
		t.Errorf("alice logged in by a wrong callback %+v", r)
	}

	// alice's state finishes alice's login only, once
	rec := callback("GET", "/oauth/al/callback?code=good&state=anilist-alice-unguessable", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Logged in to AniList as alice-anilist") {
		t.Errorf("callback %d %s", rec.Code, rec.Body)
	}
	if r := login("alice", "anilist", `{"wait":true}`); deref(r.Account) != "alice-anilist" {
		t.Errorf("alice wait %+v", r)
	}
	if rec := callback("GET", "/oauth/al/callback?code=good&state=anilist-alice-unguessable", ""); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "<code>") {
		t.Errorf("again %d %s", rec.Code, rec.Body)
	}
	if r := login("bob", "anilist", `{"wait":true}`); !deref(r.Waiting) {
		t.Errorf("bob %+v", r)
	}
	// the paste still finishes
	if r := login("bob", "anilist", `{"paste":"good"}`); deref(r.Account) != "bob-anilist" {
		t.Errorf("bob paste %+v", r)
	}

	// AniList's implicit grant: the fragment comes back as a POST
	login("dave", "anilist", `{}`)
	if rec := callback("GET", "/oauth/al/callback", ""); !strings.Contains(rec.Body.String(), "method: 'POST'") {
		t.Errorf("fragment page %s", rec.Body)
	}
	if rec := callback("POST", "/oauth/al/callback", "access_token=tok&state=anilist-dave-unguessable"); !strings.Contains(rec.Body.String(), "as dave-anilist") {
		t.Errorf("implicit %d %s", rec.Code, rec.Body)
	}

	// an expired login's state
	savedFor := trackerLoginFor
	trackerLoginFor = 10 * time.Millisecond
	t.Cleanup(func() { trackerLoginFor = savedFor })
	login("carol", "myanimelist", `{}`)
	rec = do(h, "POST", "/api/v1/me/accounts/myanimelist/login", `{"wait":true}`, "192.0.2.1:1", basic("carol", "a long password"), nil)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("expired wait %d %s", rec.Code, rec.Body)
	}
	if rec := callback("GET", "/oauth/mal/callback?code=good&state=myanimelist-carol-unguessable", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("expired callback %d %s", rec.Code, rec.Body)
	}
}

// TestV1Tracking: a library manga's tracking per tracker, on with exact values, off; a
// tracker without an id can't be turned on.
func TestV1Tracking(t *testing.T) {
	s, _ := newReaderServer(t)
	if err := s.src.library.RememberMangaDir("/lib", "One-Punch Man", libmangal.MangaDirInfo{MetadataIDs: []metadata.ID{{Code: metadata.IDCodeAnilist, Raw: "21087"}}}); err != nil {
		t.Fatal(err)
	}
	var list []core.Track
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/tracking", "", &list); code != http.StatusOK || len(list) != 3 ||
		list[0].Tracker != "anilist" || list[0].ID != "21087" || list[0].Tracked || list[1].ID != "" {
		t.Fatalf("list %d %+v", code, list)
	}
	var tr core.Track
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/anilist", `{"progress":5,"started":"2026-01-02"}`, &tr); code != http.StatusOK ||
		!tr.Tracked || tr.Progress != 5 || tr.Started != "2026-01-02" || tr.Synced {
		t.Fatalf("set %d %+v", code, tr)
	}
	var e ErrorResponse
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/kitsu", `{}`, &e); code != http.StatusBadRequest || !strings.Contains(e.Error, "link it first") {
		t.Errorf("no kitsu id %d %+v", code, e)
	}
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/anilist", `{"started":"02/01/2026"}`, &e); code != http.StatusBadRequest {
		t.Errorf("bad date %d %+v", code, e)
	}
	if code := s.call(t, "GET", "/api/v1/library/mangas/9/tracking", "", &e); code != http.StatusNotFound {
		t.Errorf("no manga %d", code)
	}
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/anilist", `{"status":"on_hold","score":70,"finished":"2026-02-01","private":true}`, &tr); code != http.StatusOK ||
		tr.Status != metadata.ListOnHold || tr.Score != 70 || tr.Finished != "2026-02-01" || !tr.Private || tr.ScoreFormat != metadata.ScoreAnilist100 || tr.ScoreLabel != "70" || len(tr.Statuses) != 6 {
		t.Errorf("entry %d %+v", code, tr)
	}
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/anilist", `{"score":101}`, &e); code != http.StatusBadRequest {
		t.Errorf("bad score %d %+v", code, e)
	}
	// there too, not logged in: refused, still tracked
	if code := s.call(t, "DELETE", "/api/v1/library/mangas/1/tracking/anilist?on_tracker=true", "", &e); code != http.StatusBadRequest || !strings.Contains(e.Error, "not logged in") {
		t.Errorf("off there %d %+v", code, e)
	}
	if code := s.call(t, "DELETE", "/api/v1/library/mangas/1/tracking/anilist", "", nil); code != http.StatusNoContent {
		t.Errorf("off %d", code)
	}
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/tracking", "", &list); code != http.StatusOK || list[0].Tracked {
		t.Errorf("after off %d %+v", code, list)
	}

	// not logged in: pending, nothing asked of the tracker (remote)
	if code := s.call(t, "PUT", "/api/v1/library/mangas/1/tracking/anilist", `{}`, &tr); code != http.StatusOK || !tr.Pending || tr.LibraryManga != 1 {
		t.Errorf("pending %d %+v", code, tr)
	}
	if code := s.call(t, "GET", "/api/v1/library/mangas/1/tracking?remote=true", "", &list); code != http.StatusOK || !list[0].Pending || list[0].Remote != nil || list[0].RemoteError != "" {
		t.Errorf("remote %d %+v", code, list)
	}
	var sync core.TrackSync
	if code := s.call(t, "POST", "/api/v1/library/mangas/1/tracking/sync", "", &sync); code != http.StatusOK || sync.Sent != 0 || sync.Pending != 1 {
		t.Errorf("sync %d %+v", code, sync)
	}

	// a provider's manga outside the library: by its source, with its binding's id
	if err := (storage.Bindings{DB: s.src.library.DB}).Set(storage.Binding{Provider: "fake", MangaID: "monster", Source: metadata.IDCodeKitsu, ID: "77"}); err != nil {
		t.Fatal(err)
	}
	list = nil
	if code := s.call(t, "GET", "/api/v1/providers/fake/tracking?manga_id=monster", "", &list); code != http.StatusOK || len(list) != 3 ||
		list[1].ID != "77" || list[1].Tracked || list[1].LibraryManga != 0 {
		t.Fatalf("provider list %d %+v", code, list)
	}
	tr = core.Track{}
	if code := s.call(t, "PUT", "/api/v1/providers/fake/tracking/kitsu?manga_id=monster", `{"progress":3}`, &tr); code != http.StatusOK || !tr.Tracked || tr.Progress != 3 || !tr.Pending {
		t.Errorf("provider set %d %+v", code, tr)
	}
	if code := s.call(t, "PUT", "/api/v1/providers/fake/tracking/anilist?manga_id=monster", `{}`, &e); code != http.StatusBadRequest || !strings.Contains(e.Error, "bind it first") {
		t.Errorf("provider unbound %d %+v", code, e)
	}
	if code := s.call(t, "POST", "/api/v1/providers/fake/tracking/sync?manga_id=monster", "", &sync); code != http.StatusOK || sync.Pending != 2 {
		t.Errorf("provider sync %d %+v", code, sync)
	}
	if code := s.call(t, "POST", "/api/v1/me/tracking/sync", "", &sync); code != http.StatusOK || sync.Pending != 2 {
		t.Errorf("my sync %d %+v", code, sync)
	}
	// the library manga's source: its library manga's
	list = nil
	if code := s.call(t, "GET", "/api/v1/providers/fake/tracking?manga_id=opm", "", &list); code != http.StatusOK || list[0].LibraryManga != 1 || !list[0].Tracked {
		t.Errorf("provider in the library %d %+v", code, list)
	}
	if code := s.call(t, "DELETE", "/api/v1/providers/fake/tracking/kitsu?manga_id=monster", "", nil); code != http.StatusNoContent {
		t.Errorf("provider off %d", code)
	}
}
