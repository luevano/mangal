package serve

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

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
	path := func(p apiv1.ProcessingProfile) string { return "/api/v1/library/processing/profiles/" + strconv.FormatInt(p.Id, 10) }
	if rec := do(h, "PUT", path(global), `{"name":"G2","processing":{}}`, remote, mia, nil); rec.Code != http.StatusForbidden {
		t.Errorf("mia changes a global one: %d %s", rec.Code, rec.Body)
	}
	var list []apiv1.ProcessingProfile
	rec := do(h, "GET", "/api/v1/library/processing/profiles", "", remote, admin, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Id != global.Id {
		t.Errorf("another login sees mia's: %s %v", rec.Body, err)
	}
	if rec := do(h, "DELETE", path(own), "", remote, mia, nil); rec.Code != http.StatusNoContent {
		t.Errorf("mia removes hers: %d %s", rec.Code, rec.Body)
	}
}
