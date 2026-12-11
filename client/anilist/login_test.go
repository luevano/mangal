package anilist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrg/xdg"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/util/cache"
	"golang.org/x/oauth2"
)

func TestMain(m *testing.M) {
	// keep the logins away from the user's databases
	dir, err := os.MkdirTemp("", "mangal-anilist-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("MANGAL_CACHE_PATH", filepath.Join(dir, "cache"))
	os.Setenv("MANGAL_AUTH_KEYRING", "false")
	xdg.DataHome = filepath.Join(dir, "data")
	httpClient = func() *http.Client { return &http.Client{Transport: fakeViewer{}} }
	logins.Use(cache.Storage)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestLogoutSticks(t *testing.T) {
	token := &oauth2.Token{AccessToken: "x", Expiry: time.Now().Add(time.Hour)}
	if err := logins.Auth().SetAnilistAuthData("me", token); err != nil {
		t.Fatal(err)
	}
	if err := account.UpdateUsers(func(h *cache.UserHistory) { h.Add("me") }); err != nil {
		t.Fatal(err)
	}
	if _, found, err := SavedLogin(); err != nil || !found {
		t.Fatalf("saved login before the logout: %v, %v", found, err)
	}

	if err := Logout(); err != nil {
		t.Fatal(err)
	}
	// what the next run would log in with
	if _, found, err := SavedLogin(); err != nil || found {
		t.Fatalf("saved login after the logout: %v, %v", found, err)
	}
	if users, _ := Users(); len(users) != 1 {
		t.Errorf("the user is still saved: %v", users)
	}
	if notice := LoginNotice(); notice != "" {
		t.Errorf("notice after the logout: %q", notice)
	}

	// a login (here as LoginSaved/LoginNew do after logging in) undoes it
	if err := logins.Auth().SetAnilistLoggedOut(false); err != nil {
		t.Fatal(err)
	}
	if _, found, err := SavedLogin(); err != nil || !found {
		t.Fatalf("saved login after logging in again: %v, %v", found, err)
	}
}

// fakeViewer answers every AniList API request with the user "me".
type fakeViewer struct{}

// A lookup by ids (MetadataByIDsBatch) gets the mangas of the ids below 100000, titled
// "manga <id>", and is counted in idRequests.
func (fakeViewer) RoundTrip(req *http.Request) (*http.Response, error) {
	body := `{"data":{"Viewer":{"id":1,"name":"me"}}}`
	var sent struct {
		Variables struct {
			IDs []int `json:"ids"`
		} `json:"variables"`
	}
	if req.Body != nil {
		_ = json.NewDecoder(req.Body).Decode(&sent)
	}
	if ids := sent.Variables.IDs; len(ids) != 0 {
		idRequests.Add(1)
		var media []string
		for _, id := range ids {
			if id < 100000 {
				media = append(media, fmt.Sprintf(`{"id":%d,"title":{"romaji":"manga %d"}}`, id, id))
			}
		}
		body = `{"data":{"Page":{"media":[` + strings.Join(media, ",") + `]}}}`
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

var idRequests atomic.Int32

func TestLoginNewSavesClient(t *testing.T) {
	pasted := make(chan string, 1)
	u, err := LoginManual(context.Background(), " the-id ", "", false, oauth.Manual{
		Pasted: pasted,
		Show: func(authURL string) {
			u, _ := url.Parse(authURL)
			state := u.Query().Get("state")
			pasted <- oauth.AnilistServerCallbackURL + "#access_token=tok&token_type=Bearer&expires_in=3600&state=" + state
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if u.Name() != "me" {
		t.Errorf("user %q", u.Name())
	}
	if id, secret, err := Client(); err != nil || id != "the-id" || secret != "" {
		t.Errorf("saved client %q %q, %v", id, secret, err)
	}
}

// TestLoginPin: AniList's pin page shows the token (no secret), pasted as is.
func TestLoginPin(t *testing.T) {
	pasted := make(chan string, 1)
	var shown string
	u, err := LoginManual(context.Background(), "the-id", "", true, oauth.Manual{
		Pasted: pasted,
		Show:   func(authURL string) { shown = authURL; pasted <- "tok" },
	})
	if err != nil || u.Name() != "me" || shown == "" {
		t.Fatalf("user %v, %v, shown %q", u, err, shown)
	}

	// the TUI's login can't take a paste
	t.Setenv("MANGAL_METADATA_ANILIST_REDIRECT", "pin")
	if !Pin() {
		t.Fatal("pin from the config")
	}
	if _, err := LoginNew(context.Background(), "the-id", ""); !errors.Is(err, oauth.ErrNeedsPaste) {
		t.Errorf("LoginNew with pin: %v", err)
	}
}

// TestResetLoginDropsTheSession: a logout elsewhere (a TUI while serve runs) logs this
// process out on the next EnsureLogin.
func TestResetLoginDropsTheSession(t *testing.T) {
	token := &oauth2.Token{AccessToken: "x", Expiry: time.Now().Add(time.Hour)}
	if err := logins.Auth().SetAnilistAuthData("me", token); err != nil {
		t.Fatal(err)
	}
	if err := account.UpdateUsers(func(h *cache.UserHistory) { h.Add("me") }); err != nil {
		t.Fatal(err)
	}
	if err := logins.Auth().SetAnilistLoggedOut(false); err != nil {
		t.Fatal(err)
	}
	ResetLogin()
	if err := EnsureLogin(context.Background()); err != nil {
		t.Fatal(err)
	}
	ani, _ := Anilist()
	if !ani.Authenticated() {
		t.Fatal("not logged in")
	}

	if err := logins.Auth().SetAnilistLoggedOut(true); err != nil {
		t.Fatal(err)
	}
	ResetLogin()
	if err := EnsureLogin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ani.Authenticated() {
		t.Error("still logged in after the logout elsewhere")
	}
}

// TestLoginServer: redirect mode server comes back to serve.url's callback, needs
// serve.url, and only a paste (the code the server's page shows) finishes it here.
func TestLoginServer(t *testing.T) {
	t.Setenv("MANGAL_METADATA_ANILIST_REDIRECT", "server")
	if _, err := LoginManual(context.Background(), "the-id", "s", false, oauth.Manual{Show: func(string) {}}); err == nil || !strings.Contains(err.Error(), "serve.url") {
		t.Errorf("without serve.url: %v", err)
	}
	t.Setenv("MANGAL_SERVE_URL", "https://mangal.example/")
	if u, err := RedirectURL(); u != "https://mangal.example/oauth/al/callback" || err != nil {
		t.Errorf("redirect url %q %v", u, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var shown string
	_, err := LoginManual(ctx, "the-id", "s", false, oauth.Manual{Pasted: make(chan string), Show: func(u string) { shown = u; cancel() }})
	if !errors.Is(err, context.Canceled) || !strings.Contains(shown, "redirect_uri=https%3A%2F%2Fmangal.example%2Foauth%2Fal%2Fcallback") {
		t.Errorf("shown %q, %v", shown, err)
	}
	if _, err := LoginNew(context.Background(), "the-id", ""); !errors.Is(err, oauth.ErrNeedsPaste) {
		t.Errorf("LoginNew with server: %v", err)
	}
}
