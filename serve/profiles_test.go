package serve

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// a global processing profile is an admin's to change, a manager's own is theirs only
func TestProcessingProfilePermissions(t *testing.T) {
	s := newTestServer(t, "s3cret")
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{{Name: "mias", Hash: HashToken("m1a"), Perms: []string{ScopeRead, ScopeBrowse, ScopeDownload, ScopeManage}, Owner: "mia"}}, nil
	}
	addUser(t, s, "mia", "a long password", ScopeRead, ScopeBrowse, ScopeDownload, ScopeManage)
	h := s.handler(t)
	const remote = "192.0.2.1:1234"
	admin, mia := "Bearer "+testLocalKey, "Bearer m1a"
	add := func(auth, body string, want int) apiv1.ProcessingProfile {
		t.Helper()
		rec := do(h, "POST", "/api/v1/library/processing/profiles", body, remote, auth, nil)
		var p apiv1.ProcessingProfile
		if rec.Code != want || want == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &p) != nil {
			t.Fatalf("add %s: %d %s, want %d", body, rec.Code, rec.Body, want)
		}
		return p
	}
	add(mia, `{"name":"G","global":true,"processing":{"split":true}}`, http.StatusForbidden)
	own := add(mia, `{"name":"Mine","processing":{"webp":true}}`, http.StatusOK)
	global := add(admin, `{"name":"G","global":true,"processing":{"split":true}}`, http.StatusOK)
	if own.Global || !global.Global {
		t.Errorf("own %+v global %+v", own, global)
	}
	path := func(p apiv1.ProcessingProfile) string {
		return "/api/v1/library/processing/profiles/" + strconv.FormatInt(p.Id, 10)
	}
	if rec := do(h, "PUT", path(global), `{"name":"G2","processing":{}}`, remote, mia, nil); rec.Code != http.StatusForbidden {
		t.Errorf("mia changes a global one: %d %s", rec.Code, rec.Body)
	}
	// a manager sees everyone's, gives a personal one to a user; global is an admin's
	var list []apiv1.ProcessingProfile
	rec := do(h, "GET", "/api/v1/library/processing/profiles", "", remote, admin, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 2 || list[1].Id != own.Id || deref(list[1].Mine) || deref(list[1].Owner) != "mia" {
		t.Errorf("the admin's list: %s %v", rec.Body, err)
	}
	add(mia, `{"name":"X","owner":"rex","processing":{}}`, http.StatusBadRequest)
	// the core's users (the test's logins are another db's)
	c, err := s.api.services(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Users.Add(t.Context(), "rex", "a long password", []string{ScopeRead}); err != nil {
		t.Fatal(err)
	}
	// the core's data is the package's: other tests count its users
	t.Cleanup(func() { _ = c.Users.Remove(context.Background(), "rex") })
	if rec := do(h, "PUT", path(own), `{"name":"Mine","global":true,"processing":{"webp":true}}`, remote, mia, nil); rec.Code != http.StatusForbidden {
		t.Errorf("mia makes hers global: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", path(own), `{"name":"Mine","owner":"nobody","processing":{"webp":true}}`, remote, mia, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("to nobody: %d %s", rec.Code, rec.Body)
	}
	var given apiv1.ProcessingProfile
	rec = do(h, "PUT", path(own), `{"name":"Mine","owner":"Rex","processing":{"webp":true}}`, remote, mia, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &given); rec.Code != http.StatusOK || err != nil || deref(given.Owner) != "rex" || given.Global {
		t.Errorf("given to rex: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "PUT", path(own), `{"name":"Mine","global":true,"processing":{"webp":true}}`, remote, admin, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &given); rec.Code != http.StatusOK || err != nil || !given.Global {
		t.Errorf("made global: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", path(own), "", remote, mia, nil); rec.Code != http.StatusForbidden {
		t.Errorf("mia removes a global one: %d %s", rec.Code, rec.Body)
	}
	own = add(mia, `{"name":"Mine","processing":{"webp":true}}`, http.StatusOK)
	if rec := do(h, "DELETE", path(own), "", remote, mia, nil); rec.Code != http.StatusNoContent {
		t.Errorf("mia removes hers: %d %s", rec.Code, rec.Body)
	}
}

// a token without an owner (the old serve.token's: admin; or an admin's for the server)
// has no user to own a profile: only global ones
func TestProcessingProfileTokenOfNobody(t *testing.T) {
	s := newTestServer(t, "s3cret")
	legacy := cache.ServeTokenEntry{Name: "config", Hash: HashToken("c0nf"), Scopes: config.ServeScopes}
	if !slices.Contains(core.TokenScopes(legacy), ScopeAdmin) {
		t.Fatalf("the old serve.token's scopes %v", core.TokenScopes(legacy))
	}
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{legacy, {Name: "bot", Hash: HashToken("b0t"), Perms: []string{ScopeRead, ScopeBrowse, ScopeDownload, ScopeManage}}}, nil
	}
	h := s.handler(t)
	const remote = "192.0.2.1:1234"
	for _, c := range []struct {
		auth, body string
		want       int
	}{
		{"Bearer c0nf", `{"name":"Own","processing":{}}`, http.StatusBadRequest},
		{"Bearer c0nf", `{"name":"Everyone's","global":true,"processing":{}}`, http.StatusOK},
		{"Bearer b0t", `{"name":"Own","processing":{}}`, http.StatusBadRequest},
		{"Bearer b0t", `{"name":"Bot's","global":true,"processing":{}}`, http.StatusForbidden},
	} {
		rec := do(h, "POST", "/api/v1/library/processing/profiles", c.body, remote, c.auth, nil)
		if rec.Code != c.want {
			t.Errorf("%s %s: %d %s, want %d", c.auth, c.body, rec.Code, rec.Body, c.want)
		}
		// the core's data is the package's
		var p apiv1.ProcessingProfile
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &p) == nil {
			t.Cleanup(func() {
				do(h, "DELETE", "/api/v1/library/processing/profiles/"+strconv.FormatInt(p.Id, 10), "", remote, "Bearer "+testLocalKey, nil)
			})
		}
	}
}
