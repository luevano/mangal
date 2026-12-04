package cmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/spf13/cobra"
)

const fakeStatus = `{"api_version":"1.1.0","ok":true,"status":"ok"}`

// fakeAPI is a connection to a server answering "METHOD /path" with the JSON; the requests it
// got, with their bodies, are in asked.
func fakeAPI(t *testing.T, answers map[string]string) *[]string {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")
		asked = append(asked, strings.TrimSpace(key+" "+string(body)))
		w.Header().Set("Content-Type", "application/json")
		answer, ok := answers[key]
		switch {
		case key == "GET /status":
			answer = fakeStatus
		case key == "GET /config":
			answer = "[]"
		case !ok:
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"not for you","code":"forbidden"}`))
			return
		}
		if answer == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// the jobs' endpoints
		if strings.HasSuffix(key, "/library/urls") || strings.HasSuffix(key, "/library/scan") || key == "POST /downloads" {
			w.WriteHeader(http.StatusAccepted)
		}
		if key == "POST /auth/device" {
			w.WriteHeader(http.StatusCreated)
		}
		if strings.HasPrefix(answer, "%PDF") {
			w.Header().Set("Content-Type", "application/pdf")
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { remoteArgs.Remote = "" })
	remoteArgs.Remote = srv.URL
	t.Cleanup(func() {
		s, err := cache.Settings()
		if err == nil {
			err = config.UseLocal(s)
		}
		if err != nil {
			t.Error(err)
		}
	})
	return &asked
}

// run runs the command, its stdout is the answer.
func run(t *testing.T, c *cobra.Command, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&errOut)
	c.SetContext(t.Context())
	t.Cleanup(func() { c.SetOut(nil); c.SetErr(nil) })
	err := c.RunE(c, args)
	return out.String(), err
}

// what's ported asks the server, its answer is what's printed, nothing is this machine's
func TestPortedCommands(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"GET /users":       `[{"name":"kid","perms":["read"],"role":"reader","password":true,"admin":false,"created":"2026-11-01T00:00:00Z","local":true}]`,
		"GET /tokens":      `[{"name":"tui@box","scopes":["read"],"role":"reader","owner":"kid","created":"2026-11-01T00:00:00Z"}]`,
		"DELETE /tokens/x": "",
		"GET /providers": `[{"id":"mango-mangadex","name":"MangaDex","version":"1","website":"https://mangadex.org","mirrors":["https://a.example"],"preferred":"https://a.example","disabled":false},` +
			`{"id":"mango-off","name":"Off","version":"1","disabled":true}]`,
		"PUT /providers/mango-off/disabled": `{"id":"mango-off","name":"Off","version":"1","disabled":false}`,
		"GET /bindings":                     `[{"provider":"p","manga_id":"m","source":"al","id":"30013","default":true}]`,
		"GET /permissions":                  `{"permissions":[{"name":"read","line":"the server's line"}],"roles":[{"name":"reader","line":"the server's role","perms":["read"]}]}`,
	})
	for _, tc := range []struct {
		name string
		cmd  *cobra.Command
		args []string
		want string
	}{
		{"user ls", userLsCmd, nil, "kid  reader: read"},
		{"token ls", tokenLsCmd, nil, "tui@box"},
		{"user roles", userRolesCmd, nil, "the server's role"},
	} {
		out, err := run(t, tc.cmd, tc.args...)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("%s: %q, %v", tc.name, out, err)
		}
	}
	if out, _ := run(t, userLsCmd); !strings.Contains(out, "the server's machine's user") {
		t.Errorf("user ls says this machine: %q", out)
	}
	if err := providersLsCmd.Flags().Set("mirrors", "true"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = providersLsCmd.Flags().Set("mirrors", "false") })
	if out, err := run(t, providersLsCmd); err != nil || !strings.Contains(out, "mango-mangadex") || !strings.Contains(out, "a.example (preferred)") {
		t.Errorf("providers ls: %q, %v", out, err)
	}
	if out, err := run(t, providersLsCmd); err != nil || !strings.Contains(out, "mango-off (disabled)") || strings.Contains(out, "mango-mangadex (disabled)") {
		t.Errorf("providers ls, disabled: %q, %v", out, err)
	}
	if _, err := run(t, providersEnableCmd, "mango-off"); err != nil {
		t.Errorf("providers enable: %v", err)
	}
	if out, err := run(t, bindLsCmd); err != nil || !strings.Contains(out, "AniList 30013") {
		t.Errorf("bind ls: %q, %v", out, err)
	}
	if _, err := run(t, tokenRmCmd, "x"); err != nil {
		t.Errorf("token rm: %v", err)
	}
	// a refusal is the server's, nothing happens here
	if _, err := run(t, userRmCmd, "kid"); err == nil || !strings.Contains(err.Error(), "not for you") {
		t.Errorf("user rm: %v", err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, "DELETE /tokens/x") || !strings.Contains(got, "DELETE /users/kid") ||
		!strings.Contains(got, "PUT /providers/mango-off/disabled") {
		t.Errorf("asked:\n%s", got)
	}
}

// a retitle's search is the server's
func TestRetitleOnAServer(t *testing.T) {
	retitled := `{"plan":{"kind":"retitle","summary":"retitle","hash":"h","lines":["a line"],"nothing":false,"detail":{"Provider":{"id":"p"},"From":{"title":"T"}}}}`
	asked := fakeAPI(t, map[string]string{
		"POST /library/mangas/12/retitle": retitled,
	})
	if err := libraryRetitleCmd.Flags().Set("from", "p"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { libraryRetitleArgs.From = "" })
	_, err := run(t, libraryRetitleCmd, "12", "Dark", "Gathering")
	got := strings.Join(*asked, "\n")
	if !strings.Contains(got, `"provider":"p"`) || !strings.Contains(got, `"query":"Dark Gathering"`) || !strings.Contains(got, `"selector":"exact"`) {
		t.Errorf("asked:\n%s\n%v", got, err)
	}
}

func TestLibraryURLsOnAServer(t *testing.T) {
	fakeAPI(t, map[string]string{
		"POST /library/urls": `{"id":3,"kind":"source-urls","title":"source urls","status":"done","providers":[],"added":"2026-11-01T00:00:00Z","message":"2 found, 0 gone, 0 failed"}`,
	})
	if out, err := run(t, libraryURLsCmd); err != nil || !strings.Contains(out, "2 found") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestScanCheckOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"POST /library/scan": `{"id":3,"kind":"scan","title":"library scan","status":"done","providers":[],"added":"2026-11-01T00:00:00Z","message":"0 chapters added, 2 folders' ids to check","lines":["A: alid-1 not found on AniList","B: no id"]}`,
	})
	libraryScanArgs.Check = true
	t.Cleanup(func() { libraryScanArgs.Check = false })
	out, err := run(t, libraryScanCmd)
	if err != nil || !strings.Contains(out, "ids to check") || !strings.Contains(out, "  A: alid-1 not found") || !strings.Contains(out, "  B: no id") {
		t.Errorf("%q, %v", out, err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `"check":true`) {
		t.Errorf("asked:\n%s", got)
	}
}

// a script on a server: its providers, its API and downloads, nothing written on this machine
func TestScriptOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"POST /downloads": `{"id":4,"kind":"download","title":"Frieren: chapter 1","status":"done","providers":["p"],"added":"2026-11-01T00:00:00Z",
			"results":[{"chapter":1,"title":"One","path":"/srv/manga/Frieren/One.cbz","status":"new"}]}`,
		"GET /providers":            `[{"id":"p","name":"P","version":"1"}]`,
		"GET /providers/p/search":   `[{"id":"m1","title":"Frieren"}]`,
		"GET /providers/p/chapters": `[{"number":1,"title":"One","url":"https://x/1","volume":1}]`,
		"GET /library/mangas":       `{"mangas":[{"id":1,"title":"Berserk"}]}`,
	})
	if err := scriptCmd.Flags().Set("string", `
local mangal = require("mangal")
local mangas = mangal.client.search_mangas("Frieren")
assert(mangas[1]:info().title == "Frieren")
assert(mangal.api.get("/library/mangas").mangas[1].title == "Berserk")
local chapters = mangal.client.volume_chapters(mangal.client.manga_volumes(mangas[1])[1])
local down = mangal.client.download_chapter(chapters[1]):info()
assert(down.path == "/srv/manga/Frieren/One.cbz" and down.status == "new", down.path)
local ok, e = pcall(mangal.anilist.bind_title_with_id, "Frieren", 1)
assert(not ok and string.find(tostring(e), "writes on this machine"), tostring(e))
`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		scriptArgs.String = ""
		scriptCmd.Flag("string").Changed = false
		scriptArgs.Provider = ""
	})
	scriptArgs.Provider = "p"
	if _, err := run(t, scriptCmd); err != nil {
		t.Fatalf("%v\n%v", err, *asked)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `"chapter_refs":[{"number":1,"title":"One","url":"https://x/1"}],"manga_id":"m1","provider":"p"`) {
		t.Errorf("asked:\n%s", got)
	}
}

func TestScriptMissingProviderOnAServer(t *testing.T) {
	fakeAPI(t, map[string]string{"GET /providers": `[]`})
	if err := scriptCmd.Flags().Set("string", `return`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		scriptArgs.String = ""
		scriptCmd.Flag("string").Changed = false
		scriptArgs.Provider = ""
	})
	scriptArgs.Provider = "gone"
	if _, err := run(t, scriptCmd); err == nil || !strings.Contains(err.Error(), `"gone"`) {
		t.Errorf("%v", err)
	}
}

// the manga to move to is found through the server, its id is what the server gets (a provider
// id of its own: the process keeps a client per provider)
func TestMoveOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"GET /library/mangas/12":   `{"manga":{"id":12,"title":"Frieren","chapters":1},"bindings":[],"marker":false,"missing":false}`,
		"GET /providers":           `[{"id":"pm","name":"PM","version":"1"}]`,
		"GET /providers/pm/search": `[{"id":"m1","title":"Frieren"}]`,
		"POST /library/move":       `{"plan":{"kind":"move","summary":"move","hash":"h","lines":["a line"],"nothing":false}}`,
	})
	out, err := run(t, libraryMoveCmd, "12", "pm")
	if err != nil || !strings.Contains(out, "a line") {
		t.Fatalf("%q, %v\n%v", out, err, *asked)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `"manga_id":"m1"`) || !strings.Contains(got, `"provider":"pm"`) {
		t.Errorf("asked:\n%s", got)
	}
}

// a server's API client: refused before the id and the secret are asked
func TestAPIClientRefusedFirst(t *testing.T) {
	asked := fakeAPI(t, nil)
	in := strings.NewReader("my-id\ns3cret\n")
	anilistClientCmd.SetIn(in)
	t.Cleanup(func() { anilistClientCmd.SetIn(nil) })
	if _, err := run(t, anilistClientCmd); err == nil || !strings.Contains(err.Error(), "not for you") {
		t.Errorf("anilist client: %v", err)
	}
	if in.Len() == 0 || strings.Contains(strings.Join(*asked, "\n"), "PUT") {
		t.Errorf("asked anyway: %q", *asked)
	}
}

// an upgrade is planned and applied by the server
func TestLibraryUpgradeOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"GET /library/mangas/12/upgrade": `{"schema":1,"kinds":[{"kind":"hash","what":"db records the content hash (db only)","chapters":2,"mangas":1}],"up_to_date":0,
			"mangas":[{"id":12,"title":"T","kinds":[{"kind":"hash","what":"db records the content hash (db only)","chapters":2,"ranges":"1-2"}]}]}`,
		"POST /library/upgrade": `{"applied":false,"plan":{"kind":"upgrade","summary":"upgrade 2 chapters of \"T\"","hash":"h","lines":["a line"]}}`,
	})
	if err := libraryUpgradeCmd.Flags().Set("apply", "true"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { libraryUpgradeArgs.Apply = false })
	out, _ := run(t, libraryUpgradeCmd, "12")
	got := strings.Join(*asked, "\n")
	if !strings.Contains(out, "chapters 1-2: db records the content hash") || !strings.Contains(got, `POST /library/upgrade`) || !strings.Contains(got, `"manga":12`) {
		t.Errorf("out:\n%s\nasked:\n%s", out, got)
	}
}

// library ids plans on the server
func TestLibraryIDsOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"POST /library/ids": `{"plan":{"kind":"id-lookup","summary":"look up","hash":"h","lines":["q: 2 chapters in 1 manga"],"nothing":false,"detail":{"chapters":2,"providers":[{"provider":"q","chapters":2,"mangas":1}]}}}`,
	})
	libraryIDsArgs.Providers = []string{"q"}
	t.Cleanup(func() { libraryIDsArgs.Providers = nil })
	out, err := run(t, libraryIDsCmd)
	if err != nil || !strings.Contains(out, "q: 2 chapters in 1 manga") {
		t.Errorf("%q, %v", out, err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `POST /library/ids {"providers":["q"]}`) {
		t.Errorf("asked:\n%s", got)
	}
}

// library origin plans on the server, the search or id going with the request
func TestLibraryOriginOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"POST /library/mangas/12/origin": `{"plan":{"kind":"origin","summary":"give","hash":"h","lines":["chapter 117 → q \"B\" (b)"],"nothing":false,"detail":{"provider":"q","manga_id":"b","title":"B","paths":["/x"]}}}`,
	})
	libraryOriginArgs.ID = "b"
	t.Cleanup(func() { libraryOriginArgs.ID = "" })
	out, err := run(t, libraryOriginCmd, "12", "q")
	if err != nil || !strings.Contains(out, `chapter 117 → q "B" (b)`) || !strings.Contains(out, "--apply") {
		t.Errorf("%q, %v", out, err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `POST /library/mangas/12/origin {"manga_id":"b","provider":"q","selector":"exact"}`) {
		t.Errorf("asked:\n%s", got)
	}
}
