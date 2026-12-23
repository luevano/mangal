package serve

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func basic(name, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(name+":"+password))
}

// TestReaderRefused: a reader's token gets a 403 on every operation of the spec that needs
// more than a reader has, plan or apply ("a reader shouldn't be able to rm").
func TestReaderRefused(t *testing.T) {
	s := newTestServer(t, "")
	reader := core.Roles[0]
	if reader.Name != "reader" {
		t.Fatalf("the first role is %q", reader.Name)
	}
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{
			{Name: "reader", Hash: HashToken("r3ad"), Perms: reader.Perms},
			{Name: "manager", Hash: HashToken("m4nage"), Perms: []string{ScopeRead, ScopeBrowse, ScopeDownload, ScopeManage}},
		}, nil
	}
	h := s.handler(t)
	doc, err := openapi3.NewLoader().LoadFromData(web.Spec)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := web.Operations()
	if err != nil {
		t.Fatal(err)
	}
	const remote = "192.0.2.1:1"
	refused := map[string]bool{}
	for _, op := range ops {
		if op.Scope == ScopePublic || slices.Contains(reader.Perms, op.Scope) {
			continue
		}
		target := regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(op.Path, "1")
		query := url.Values{}
		if op.Plan {
			query.Set("apply", "true")
		}
		// what's missing is refused before the permission is looked at
		spec := doc.Paths.Find(strings.TrimPrefix(op.Path, "/api")).GetOperation(op.Method)
		for _, p := range spec.Parameters {
			if p.Value.In == "query" && p.Value.Required {
				query.Set(p.Value.Name, "1")
			}
		}
		if len(query) > 0 {
			target += "?" + query.Encode()
		}
		body := ""
		if spec.RequestBody != nil {
			body = "{}"
		}
		if rec := do(h, op.Method, target, body, remote, "Bearer r3ad", nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s (%s %s, needs %s): %d %s", op.ID, op.Method, target, op.Scope, rec.Code, rec.Body)
		}
		refused[op.ID] = true
	}
	for _, id := range []string{"deleteLibraryManga", "forgetLibraryMangas", "scanLibrary", "undoOp", "emptyTrash", "startDownload"} {
		if !refused[id] {
			t.Errorf("%s wasn't checked", id)
		}
	}
	// the check can tell: who may do it gets past it
	rec := do(h, "POST", "/api/v1/library/delete?apply=true", `{}`, remote, "Bearer m4nage", nil)
	if rec.Code == http.StatusForbidden {
		t.Errorf("a manager: %d %s", rec.Code, rec.Body)
	}
}

// TestOwnTokens: the tokens permission makes your own tokens, never with more than you
// have, and you only see and remove yours.
func TestOwnTokens(t *testing.T) {
	s := newTestServer(t, "")
	s.api.Users = core.NewUsersOf(storage.Users{DB: s.svc.Watches.DB})
	s.api.Auth.Tokens = cache.AuthFrom(cache.Storage()).ServeTokens
	addUser(t, s, "kid", "a long password", ScopeRead, ScopeBrowse, ScopeTokens)
	addUser(t, s, "guest", "a long password", ScopeRead)
	h := s.handler(t)
	kid, guest := basic("kid", "a long password"), basic("guest", "a long password")
	const remote = "192.0.2.1:1"

	if rec := do(h, "POST", "/api/v1/tokens", `{"name":"x"}`, remote, guest, nil); rec.Code != http.StatusForbidden {
		t.Errorf("without tokens: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/v1/tokens", `{"name":"x","role":"downloader"}`, remote, kid, nil); rec.Code != http.StatusForbidden {
		t.Errorf("more than kid has: %d %s", rec.Code, rec.Body)
	}
	rec := do(h, "POST", "/api/v1/tokens", `{"name":"kids","scopes":["browse"]}`, remote, kid, nil)
	var made apiv1.NewTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &made); rec.Code != http.StatusCreated || err != nil || deref(made.Token.Owner) != "kid" {
		t.Fatalf("kid's token: %d %s", rec.Code, rec.Body)
	}
	if _, _, err := s.api.Users.AddToken(t.Context(), "servers", "", []string{ScopeRead}); err != nil {
		t.Fatal(err)
	}
	var list []apiv1.Token
	rec = do(h, "GET", "/api/v1/tokens", "", remote, kid, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Name != "kids" {
		t.Errorf("kid sees %s", rec.Body)
	}
	if rec := do(h, "DELETE", "/api/v1/tokens/servers", "", remote, kid, nil); rec.Code != http.StatusNotFound {
		t.Errorf("someone else's: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/api/v1/tokens/servers", `{"scopes":["read"]}`, remote, kid, nil); rec.Code != http.StatusNotFound {
		t.Errorf("change someone else's: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/api/v1/tokens/kids", `{"role":"downloader"}`, remote, kid, nil); rec.Code != http.StatusForbidden {
		t.Errorf("change to more than kid has: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/api/v1/tokens/kids", `{"scopes":["read"]}`, remote, kid, nil); rec.Code != http.StatusNoContent {
		t.Errorf("change: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/v1/tokens", "", remote, kid, nil); !strings.Contains(rec.Body.String(), `"scopes":["read"]`) {
		t.Errorf("changed: %s", rec.Body)
	}
	if rec := do(h, "PATCH", "/api/v1/tokens/kids", `{"scopes":["read","browse"]}`, remote, kid, nil); rec.Code != http.StatusNoContent {
		t.Errorf("change back: %d %s", rec.Code, rec.Body)
	}
	// the token works as kid, with browse at most
	if rec := do(h, "GET", "/api/v1/watches", "", remote, "Bearer "+made.Secret, nil); rec.Code != http.StatusOK {
		t.Errorf("kid's token: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/api/v1/tokens/kids", "", remote, kid, nil); rec.Code != http.StatusNoContent {
		t.Errorf("remove: %d %s", rec.Code, rec.Body)
	}
}

// TestUserPositions: each user keeps their own reading position, admins the server's.
func TestUserPositions(t *testing.T) {
	s := newTestServer(t, "")
	addUser(t, s, "a", "a long password", ScopeRead, ScopeProgress)
	addUser(t, s, "b", "a long password", ScopeRead, ScopeProgress)
	h := s.handler(t)
	put := func(who string, page int) {
		body := fmt.Sprintf(`{"chapter":"p:m:0:1","page":%d}`, page)
		if rec := do(h, "PUT", "/api/v1/reader/position", body, "192.0.2.1:1", who, nil); rec.Code != http.StatusOK {
			t.Fatalf("put: %d %s", rec.Code, rec.Body)
		}
	}
	get := func(who string) int {
		var pos apiv1.ReaderPosition
		rec := do(h, "GET", "/api/v1/reader/position?chapter=p:m:0:1", "", "192.0.2.1:1", who, nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &pos); err != nil {
			t.Fatalf("get: %d %s", rec.Code, rec.Body)
		}
		return pos.Page
	}
	a, b := basic("a", "a long password"), basic("b", "a long password")
	put(a, 3)
	put(b, 5)
	if get(a) != 3 || get(b) != 5 || get("Bearer "+testLocalKey) != 0 {
		t.Errorf("positions a %d, b %d, server %d", get(a), get(b), get("Bearer "+testLocalKey))
	}
}

// TestHidePaths: the server's directories become library-relative paths or placeholders,
// and a relative chapter path is taken back.
func TestHidePaths(t *testing.T) {
	lib := path.Downloads()
	r := pathReplacer()
	in := `{"path":"` + filepath.Join(lib, "Manga", "1.cbz") + `","dir":"` + lib + `","db":"` + filepath.Join(path.Data(), "mangal.sqlite") + `"}`
	want := `{"path":"Manga/1.cbz","dir":"<library>","db":"<data>/mangal.sqlite"}`
	if got := r.Replace(in); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := libraryPath("Manga/1.cbz"); got != filepath.Join(lib, "Manga", "1.cbz") {
		t.Errorf("library path %s", got)
	}
}

// TestNoPasswordNoLogin: a user without a password (the default "mangal") can't log in.
func TestNoPasswordNoLogin(t *testing.T) {
	s := newTestServer(t, "")
	if _, err := (storage.Users{DB: s.svc.Watches.DB}).EnsureOne(); err != nil {
		t.Fatal(err)
	}
	h := s.handler(t)
	for _, password := range []string{"", "anything"} {
		if rec := do(h, "GET", "/api/v1/watches", "", "192.0.2.1:1", basic(storage.DefaultUser, password), nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%q: %d %s", password, rec.Code, rec.Body)
		}
	}
}

// TestMyAccounts: each user sees their own trackers; a paste without a started login is
// refused; logging out of a tracker is the user's alone.
func TestMyAccounts(t *testing.T) {
	s := newTestServer(t, "")
	addUser(t, s, "kid", "a long password", ScopeRead, ScopeProgress)
	if err := cache.AuthFrom(cache.Storage()).AddAuthAccount("kid", cache.KitsuAuthHistory, "kidsname"); err != nil {
		t.Fatal(err)
	}
	h := s.handler(t)
	kid := basic("kid", "a long password")
	var list []apiv1.TrackerAccount
	rec := do(h, "GET", "/api/v1/me/accounts", "", "192.0.2.1:1", kid, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 4 || list[1].Source != "kitsu" || deref(list[1].Account) != "kidsname" {
		t.Fatalf("kid's accounts %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/v1/me/accounts/anilist/login", `{"paste":"x"}`, "192.0.2.1:1", kid, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("paste without a login: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/v1/me/accounts/kitsu/logout", "", "192.0.2.1:1", kid, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("logout %d %s", rec.Code, rec.Body)
	}
	if account, _ := cache.AuthFrom(cache.Storage()).AuthAccount("kid", cache.KitsuAuthHistory); account != "" {
		t.Errorf("still logged in as %q", account)
	}
}

// TestRenameUser: an admin renames a user through the API, their reads follow.
func TestRenameUser(t *testing.T) {
	s := newTestServer(t, "")
	s.api.Users = core.NewUsersOf(storage.Users{DB: s.svc.Watches.DB})
	addUser(t, s, "kid", "a long password", ScopeRead, ScopeProgress)
	if err := (storage.History{DB: s.svc.Watches.DB, User: "kid"}).Record(storage.Read{Provider: "p", MangaID: "m", Chapter: 1}); err != nil {
		t.Fatal(err)
	}
	h := s.handler(t)
	if rec := do(h, "PATCH", "/api/v1/users/kid", `{"name":"teen"}`, "192.0.2.1:1", "Bearer "+testLocalKey, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("rename %d %s", rec.Code, rec.Body)
	}
	if reads, _ := (storage.History{DB: s.svc.Watches.DB, User: "teen"}).List("", ""); len(reads) != 1 {
		t.Errorf("teen's reads %+v", reads)
	}
	if rec := do(h, "GET", "/api/v1/watches", "", "192.0.2.1:1", basic("teen", "a long password"), nil); rec.Code != http.StatusOK {
		t.Errorf("teen logs in: %d %s", rec.Code, rec.Body)
	}
}

// TestUsersAlwaysProgress: a user stored without progress has it, an admin can't take it
// away; a read-only token of theirs still can't record reads.
func TestUsersAlwaysProgress(t *testing.T) {
	s := newTestServer(t, "")
	s.api.Users = core.NewUsersOf(storage.Users{DB: s.svc.Watches.DB})
	addUser(t, s, "old", "a long password", ScopeRead)
	h := s.handler(t)
	old := basic("old", "a long password")
	pos := `{"chapter":"p:m:0:1","page":2}`
	if rec := do(h, "PUT", "/api/v1/reader/position", pos, "192.0.2.1:1", old, nil); rec.Code != http.StatusOK {
		t.Errorf("a user without progress stored: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/api/v1/users/old", `{"perms":["read"]}`, "192.0.2.1:1", "Bearer "+testLocalKey, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("perms %d %s", rec.Code, rec.Body)
	}
	var users []apiv1.User
	rec := do(h, "GET", "/api/v1/users", "", "192.0.2.1:1", "Bearer "+testLocalKey, nil)
	if err := json.Unmarshal(rec.Body.Bytes(), &users); err != nil || len(users) != 1 || !slices.Equal(users[0].Perms, []string{ScopeRead, ScopeProgress}) {
		t.Errorf("perms read: %d %s", rec.Code, rec.Body)
	}
	secret := "0pds"
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{{Name: "opds", Hash: HashToken(secret), Perms: []string{ScopeRead}, Owner: "old"}}, nil
	}
	for _, call := range [][3]string{{"PUT", "/api/v1/reader/position", pos}, {"POST", "/api/v1/reads", `{"provider":"p","manga_id":"m","chapter":1}`}} {
		if rec := do(h, call[0], call[1], call[2], "192.0.2.1:1", "Bearer "+secret, nil); rec.Code != http.StatusForbidden {
			t.Errorf("read-only token %s %s: %d %s", call[0], call[1], rec.Code, rec.Body)
		}
	}
}
