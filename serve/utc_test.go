package serve

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/web/apiv1"
)

func TestInUTC(t *testing.T) {
	type inner struct{ At time.Time }
	type outer struct {
		At    time.Time
		Ptr   *time.Time
		List  []inner
		Map   map[string]inner
		Any   any
		Plain string
	}
	zone := time.FixedZone("X", 3600)
	at := time.Date(2026, 12, 11, 10, 0, 0, 0, zone)
	in := outer{At: at, Ptr: &at, List: []inner{{at}}, Map: map[string]inner{"a": {at}}, Any: inner{at}, Plain: "p"}
	out := inUTC(in)
	for name, got := range map[string]time.Time{"at": out.At, "ptr": *out.Ptr, "list": out.List[0].At, "map": out.Map["a"].At, "any": out.Any.(inner).At} {
		if got.Location() != time.UTC || !got.Equal(at) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if out.Plain != "p" {
		t.Error("plain field lost")
	}
	// the original is shared with the server's state: untouched
	if at.Location() != zone || in.List[0].At.Location() != zone || in.Map["a"].At.Location() != zone {
		t.Error("the original changed")
	}
}

// TestV1Timezone: the API's times are UTC whatever the server's zone; display.timezone is the
// server's default (validated), display.user_timezone each user's over it, both in /v1/auth/me.
func TestV1Timezone(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("server", 5*3600)
	t.Cleanup(func() { time.Local = local })

	s, _, _ := newHealthServer(t)
	addUser(t, s, "reader", "a long password", ScopeRead)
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
	zone := func(call func(string, string, string, any) int) string {
		t.Helper()
		var me apiv1.Me
		if code := call("GET", "/api/v1/auth/me", "", &me); code != http.StatusOK {
			t.Fatalf("me %d", code)
		}
		return deref(me.Timezone)
	}

	if z := zone(asReader); z != "" {
		t.Errorf("default %q, want the device's", z)
	}
	if code := asAdmin("PUT", "/api/v1/config/display.timezone", `{"value":"Nowhere/Land"}`, nil); code != http.StatusBadRequest {
		t.Errorf("unknown zone: %d", code)
	}
	if code := asAdmin("PUT", "/api/v1/config/display.timezone", `{"value":"America/Mexico_City"}`, nil); code != http.StatusOK {
		t.Fatalf("set: %d", code)
	}
	t.Cleanup(func() { asAdmin("PUT", "/api/v1/config/display.timezone", `{"value":""}`, nil) })
	if z := zone(asReader); z != "America/Mexico_City" {
		t.Errorf("server's default %q", z)
	}
	if code := asReader("PUT", "/api/v1/me/settings/display.user_timezone", `{"value":"Bad/Zone"}`, nil); code != http.StatusBadRequest {
		t.Errorf("reader's unknown zone: %d", code)
	}
	if code := asReader("PUT", "/api/v1/me/settings/display.user_timezone", `{"value":"Asia/Tokyo"}`, nil); code != http.StatusOK {
		t.Fatalf("reader's own: %d", code)
	}
	if z := zone(asReader); z != "Asia/Tokyo" {
		t.Errorf("reader's %q", z)
	}
	if z := zone(asAdmin); z != "America/Mexico_City" {
		t.Errorf("admin's %q, the reader's leaked", z)
	}
	if code := asReader("PUT", "/api/v1/me/settings/display.user_timezone", `{"value":"device"}`, nil); code != http.StatusOK {
		t.Fatalf("reader's device: %d", code)
	}
	if z := zone(asReader); z != "" {
		t.Errorf("reader's device %q", z)
	}

	var history []apiv1.ConfigChange
	if code := asAdmin("GET", "/api/v1/config/history?key=display.timezone", "", &history); code != http.StatusOK || len(history) == 0 {
		t.Fatalf("history %d %d", code, len(history))
	}
	if history[0].At.Location() != time.UTC {
		t.Errorf("history time %v, not UTC", history[0].At)
	}
	rec := do(h, "GET", "/api/v1/config/history?key=display.timezone", "", "127.0.0.1:1", "Basic "+base64.StdEncoding.EncodeToString([]byte("admin:a long password")), nil)
	if body := rec.Body.String(); !strings.Contains(body, `Z"`) || strings.Contains(body, "+05:00") {
		t.Errorf("history not in UTC: %s", body)
	}
}
