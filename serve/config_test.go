package serve

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// TestV1ConfigAdmin: every user with read sees the settings but the risky ones (paths,
// network, security, the log, secrets), which only an admin sees; only an admin (or the
// server's own mangal) changes or undoes any; a startup key's change is "restart needed"
// until the server restarts; a change is undone from the history, once.
func TestV1ConfigAdmin(t *testing.T) {
	s, _, _ := newHealthServer(t)
	path := filepath.Join(t.TempDir(), "mangal.toml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	saved := config.Path
	if err := config.Load(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { config.Path = saved })
	addUser(t, s, "reader", "a long password", ScopeRead)
	addUser(t, s, "writer", "a long password", ScopeRead, ScopeDownload, ScopeManage)
	addUser(t, s, "admin", "a long password", Scopes...)
	h := s.handler(t)
	as := func(user string) func(method, path, body string, out any) int {
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":a long password"))
		return func(method, path, body string, out any) int {
			t.Helper()
			rec := do(h, method, path, body, "127.0.0.1:1", auth, nil)
			if out != nil && rec.Code == http.StatusOK {
				if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
					t.Fatal(err)
				}
			}
			return rec.Code
		}
	}
	asReader, asWriter, asAdmin := as("reader"), as("writer"), as("admin")
	keys := func(entries []apiv1.ConfigEntry) []string {
		var out []string
		for _, e := range entries {
			out = append(out, e.Key)
		}
		return out
	}

	hidden := []string{"serve.auth", "download.path", "download.mode_file_decimal", "log.level", "data.path", "providers.headless.flaresolverr_url"}
	for name, call := range map[string]func(string, string, string, any) int{"admin": asAdmin, "local": func(m, p, b string, o any) int { return s.call(t, m, p, b, o) }} {
		var all []apiv1.ConfigEntry
		if code := call("GET", "/api/v1/config", "", &all); code != http.StatusOK {
			t.Fatalf("%s's config %d", name, code)
		}
		for _, key := range hidden {
			if !slices.Contains(keys(all), key) {
				t.Errorf("%s doesn't see %s", name, key)
			}
		}
	}
	for name, call := range map[string]func(string, string, string, any) int{"reader": asReader, "writer": asWriter} {
		var some []apiv1.ConfigEntry
		if code := call("GET", "/api/v1/config", "", &some); code != http.StatusOK || len(some) == 0 {
			t.Fatalf("%s's config %d", name, code)
		}
		for _, e := range some {
			if config.IsRisky(e.Key) || slices.Contains(hidden, e.Key) || e.Secret {
				t.Errorf("the %s sees %s", name, e.Key)
			}
		}
		for _, key := range []string{"download.format", "watch.schedule", "jobs.check.enabled", "notification.tui"} {
			if !slices.Contains(keys(some), key) {
				t.Errorf("the %s doesn't see %s", name, key)
			}
		}
		sides := map[string]string{"icons": "client", "tui.skip_home": "client", "cli.colored_help": "client", "download.format": "server", "watch.schedule": "server"}
		for _, e := range some {
			if want, ok := sides[e.Key]; ok && (e.Side == nil || string(*e.Side) != want) {
				t.Errorf("%s: side %v, want %s", e.Key, e.Side, want)
			}
			delete(sides, e.Key)
		}
		if len(sides) != 0 {
			t.Errorf("the %s doesn't see %v", name, sides)
		}
		// no change of any setting, risky or not, a setting-like one neither
		for _, put := range []struct{ method, path, body string }{
			{"PUT", "/api/v1/config/download.skip_if_exists", `{"value":false}`},
			{"PUT", "/api/v1/config/download.path", `{"value":"/tmp/x"}`},
			{"PUT", "/api/v1/config/serve.port", `{"value":7000}`},
			{"PUT", "/api/v1/config/jobs.check.enabled", `{"value":false}`},
			{"POST", "/api/v1/config/history/1/undo", ""},
			{"PUT", "/api/v1/providers/fake/mirror", `{"mirror":""}`},
			{"PUT", "/api/v1/jobs/kinds/check/settings", `{"enabled":false}`},
		} {
			if code := call(put.method, put.path, put.body, nil); code != http.StatusForbidden {
				t.Errorf("%s %s by the %s: %d", put.method, put.path, name, code)
			}
		}
	}

	// a startup key: restart needed, for the admin only (it's risky too)
	var e apiv1.ConfigEntry
	if code := s.call(t, "PUT", "/api/v1/config/serve.session_lifetime", `{"value":"1h"}`, &e); code != http.StatusOK || e.Applies != "restart" || e.Restart == nil || !*e.Restart {
		t.Fatalf("serve.session_lifetime by the admin: %d %+v", code, e)
	}
	var st apiv1.Status
	if code := s.call(t, "GET", "/api/v1/status", "", &st); code != http.StatusOK || st.RestartNeeded == nil || !slices.Contains(*st.RestartNeeded, "serve.session_lifetime") {
		t.Errorf("admin's status %d %+v", code, st.RestartNeeded)
	}
	st = apiv1.Status{}
	if code := asWriter("GET", "/api/v1/status", "", &st); code != http.StatusOK || st.RestartNeeded != nil {
		t.Errorf("writer's status %d %+v", code, st.RestartNeeded)
	}
	e = apiv1.ConfigEntry{}
	if code := s.call(t, "PUT", "/api/v1/config/serve.session_lifetime", `{"value":"720h"}`, &e); code != http.StatusOK || e.Restart != nil {
		t.Errorf("back to the start value: %d %+v", code, e)
	}

	// history and undo
	if code := asAdmin("PUT", "/api/v1/config/download.skip_if_exists", `{"value":false}`, nil); code != http.StatusOK {
		t.Fatalf("download.skip_if_exists by the admin: %d", code)
	}
	if code := s.call(t, "PUT", "/api/v1/config/providers.headless.flaresolverr_url", `{"value":"http://x.example:8191/v1"}`, nil); code != http.StatusOK {
		t.Fatalf("flaresolverr by the local mangal: %d", code)
	}
	var history []apiv1.ConfigChange
	if code := asReader("GET", "/api/v1/config/history", "", &history); code != http.StatusOK || len(history) == 0 {
		t.Fatalf("reader's history %d %+v", code, history)
	}
	ids := map[string]int64{}
	for _, c := range history {
		if config.IsRisky(c.Key) {
			t.Errorf("the reader sees the change of %s", c.Key)
		}
		if _, ok := ids[c.Key]; !ok {
			ids[c.Key] = c.Id
		}
	}
	history = nil
	if code := asAdmin("GET", "/api/v1/config/history?key=providers.headless.flaresolverr_url", "", &history); code != http.StatusOK || len(history) == 0 {
		t.Fatalf("admin's history %d", code)
	}
	risky := history[0].Id
	if code := asWriter("POST", fmt.Sprintf("/api/v1/config/history/%d/undo", risky), "", nil); code != http.StatusForbidden {
		t.Errorf("undo of a risky change by a writer: %d", code)
	}
	if code := asAdmin("POST", fmt.Sprintf("/api/v1/config/history/%d/undo", risky), "", &e); code != http.StatusOK || e.Value != e.Default {
		t.Errorf("undo by the admin: %d %+v", code, e)
	}
	undo := fmt.Sprintf("/api/v1/config/history/%d/undo", ids["download.skip_if_exists"])
	if code := asWriter("POST", undo, "", nil); code != http.StatusForbidden {
		t.Errorf("undo by the writer: %d", code)
	}
	if code := s.call(t, "POST", undo, "", &e); code != http.StatusOK || e.Value != true {
		t.Errorf("undo by the local mangal: %d %+v", code, e)
	}
	if code := asAdmin("POST", undo, "", nil); code != http.StatusBadRequest {
		t.Errorf("the same undo again: %d", code)
	}
}

// TestV1UserSettings: a user setting is listed with each user's own value; a reader changes
// only theirs (PUT /v1/me/settings), not the server's settings, and sees no admin key; an
// admin's change through either endpoint is only theirs.
func TestV1UserSettings(t *testing.T) {
	s, _, _ := newHealthServer(t)
	addUser(t, s, "reader", "a long password", ScopeRead, ScopeProgress)
	addUser(t, s, "admin", "a long password", Scopes...)
	h := s.handler(t)
	as := func(user string) func(method, path, body string, out any) int {
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":a long password"))
		return func(method, path, body string, out any) int {
			t.Helper()
			rec := do(h, method, path, body, "127.0.0.1:1", auth, nil)
			if out != nil && rec.Code == http.StatusOK {
				if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
					t.Fatal(err)
				}
			}
			return rec.Code
		}
	}
	asReader, asAdmin := as("reader"), as("admin")
	value := func(call func(string, string, string, any) int, key string) (any, apiv1.ConfigEntryStored) {
		t.Helper()
		var all []apiv1.ConfigEntry
		if code := call("GET", "/api/v1/config", "", &all); code != http.StatusOK {
			t.Fatalf("config %d", code)
		}
		for _, e := range all {
			if e.Key == key {
				return e.Value, e.Stored
			}
		}
		t.Fatalf("%s not listed", key)
		return nil, ""
	}

	// a setting needs its permission: read.history.* are progress's (every user has it, a
	// read-only token of theirs not)
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{{Name: "opds", Hash: HashToken("0pds"), Perms: []string{ScopeRead}, Owner: "reader"}}, nil
	}
	if rec := do(h, "PUT", "/api/v1/me/settings/read.history.kitsu", `{"value": false}`, "127.0.0.1:1", "Bearer 0pds", nil); rec.Code != http.StatusForbidden {
		t.Errorf("a token without progress set a read setting: %d", rec.Code)
	}
	if code := asReader("PUT", "/api/v1/me/settings/read.history.kitsu", `{"value": false}`, nil); code != http.StatusOK {
		t.Fatalf("reader's own %d", code)
	}
	if v, stored := value(asReader, "read.history.kitsu"); v != false || stored != "user" {
		t.Errorf("reader's kitsu %v %s", v, stored)
	}
	if v, _ := value(asAdmin, "read.history.kitsu"); v != true {
		t.Errorf("admin's kitsu %v, the reader's change leaked", v)
	}
	// not the server's settings, not through the admin endpoint, not a server key here
	if code := asReader("PUT", "/api/v1/config/download.format", `{"value": "pdf"}`, nil); code != http.StatusForbidden {
		t.Errorf("reader set download.format: %d", code)
	}
	if code := asReader("PUT", "/api/v1/config/read.history.kitsu", `{"value": true}`, nil); code != http.StatusForbidden {
		t.Errorf("reader through setConfig: %d", code)
	}
	if code := asReader("PUT", "/api/v1/me/settings/download.format", `{"value": "pdf"}`, nil); code != http.StatusNotFound {
		t.Errorf("server key as a user setting: %d", code)
	}
	if code := asReader("PUT", "/api/v1/me/settings/read.history.local", `{"value": "maybe"}`, nil); code != http.StatusBadRequest {
		t.Errorf("bad value: %d", code)
	}
	var some []apiv1.ConfigEntry
	asReader("GET", "/api/v1/config", "", &some)
	for _, e := range some {
		if config.IsRisky(e.Key) {
			t.Errorf("the reader sees %s", e.Key)
		}
	}
	// the admin's change, either way, is theirs
	if code := asAdmin("PUT", "/api/v1/config/read.history.local", `{"value": false}`, nil); code != http.StatusOK {
		t.Fatalf("admin's own %d", code)
	}
	if v, _ := value(asReader, "read.history.local"); v != true {
		t.Errorf("reader's local %v after the admin's change", v)
	}
	if v, _ := value(asAdmin, "read.history.local"); v != false {
		t.Errorf("admin's local %v", v)
	}
}

// the recent searches are each user's own: the newest first, one or all removed
func TestV1Searches(t *testing.T) {
	s, _, _ := newHealthServer(t)
	addUser(t, s, "reader", "a long password", ScopeRead)
	addUser(t, s, "admin", "a long password", Scopes...)
	h := s.handler(t)
	call := func(user, method, path, body string) (int, string) {
		t.Helper()
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":a long password"))
		rec := do(h, method, "/api/v1/me/searches/"+path, body, "127.0.0.1:1", auth, nil)
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	want := func(user, kind, list string) {
		t.Helper()
		if code, body := call(user, "GET", kind, ""); code != http.StatusOK || body != list {
			t.Errorf("%s's %s: %d %s, want %s", user, kind, code, body, list)
		}
	}
	want("reader", "mangas", `[]`)
	for _, q := range []string{"berserk", "akira", " berserk "} {
		if code, body := call("reader", "POST", "mangas", `{"query": "`+q+`"}`); code != http.StatusNoContent {
			t.Fatalf("add %q: %d %s", q, code, body)
		}
	}
	want("reader", "mangas", `["berserk","akira"]`)
	want("reader", "metadata", `[]`)
	want("admin", "mangas", `[]`)
	if code, _ := call("reader", "POST", "mangas", `{"query": "  "}`); code != http.StatusBadRequest {
		t.Errorf("an empty search: %d", code)
	}
	if code, _ := call("reader", "GET", "nope", ""); code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d", code)
	}
	_, _ = call("reader", "DELETE", "mangas?q=berserk", "")
	want("reader", "mangas", `["akira"]`)
	_, _ = call("reader", "DELETE", "mangas", "")
	want("reader", "mangas", `[]`)
}

// a web UI preference is each user's own, any JSON, none listed as a setting
func TestV1UIPrefs(t *testing.T) {
	s, _, _ := newHealthServer(t)
	addUser(t, s, "reader", "a long password", ScopeRead)
	addUser(t, s, "admin", "a long password", Scopes...)
	h := s.handler(t)
	call := func(user, method, path, body string) (int, string) {
		t.Helper()
		auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":a long password"))
		rec := do(h, method, path, body, "127.0.0.1:1", auth, nil)
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	const path = "/api/v1/me/ui/columns.library"
	if code, body := call("reader", "GET", path, ""); code != http.StatusOK || body != `{"value":null}` {
		t.Errorf("unset: %d %s", code, body)
	}
	if code, _ := call("reader", "PUT", path, `{"value": {"order": ["title", "status"], "hidden": ["ids"]}}`); code != http.StatusNoContent {
		t.Fatalf("set: %d", code)
	}
	if code, body := call("reader", "GET", path, ""); code != http.StatusOK || !strings.Contains(body, `"hidden":["ids"]`) {
		t.Errorf("reader's: %d %s", code, body)
	}
	if _, body := call("admin", "GET", path, ""); body != `{"value":null}` {
		t.Errorf("the reader's leaked: %s", body)
	}
	if code, _ := call("reader", "PUT", "/api/v1/me/ui/Bad%20Key", `{"value": 1}`); code != http.StatusBadRequest {
		t.Errorf("a bad key: %d", code)
	}
	if code, _ := call("reader", "PUT", path, `{"value": null}`); code != http.StatusNoContent {
		t.Errorf("unset: %d", code)
	}
	if _, body := call("reader", "GET", path, ""); body != `{"value":null}` {
		t.Errorf("after unset: %s", body)
	}
}
