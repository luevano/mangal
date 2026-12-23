package mangaupdates

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/util/cache"
)

func TestMain(m *testing.M) {
	// keep the logins away from the user's databases
	dir, err := os.MkdirTemp("", "mangal-mu-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("MANGAL_CACHE_PATH", filepath.Join(dir, "cache"))
	os.Setenv("MANGAL_AUTH_KEYRING", "false")
	xdg.DataHome = filepath.Join(dir, "data")
	httpClient = func() *http.Client { return &http.Client{Transport: fake{}} }
	logins.Use(cache.Storage)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// dead is true once the fake refuses the session.
var dead bool

type fake struct{}

func (fake) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := 200, `{"user_id":7,"username":"me"}`
	switch {
	case strings.HasSuffix(r.URL.Path, "/account/login"):
		body = `{"status":"success","context":{"session_token":"tok","uid":7}}`
	case dead:
		status, body = 401, `{}`
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

// A session has no expiry: it's expired once MangaUpdates rejects it, and the password
// isn't there to renew it.
func TestRejectedSessionExpires(t *testing.T) {
	ctx := context.Background()
	if _, err := LoginPassword(ctx, "me", "pw"); err != nil {
		t.Fatal(err)
	}
	if l, found, err := SavedLogin(); err != nil || !found || l.Expired() {
		t.Fatalf("saved %+v %v %v", l, found, err)
	}
	// a new run with a dead session
	ResetLogin()
	dead = true
	if err := EnsureLogin(ctx); err == nil {
		t.Fatal("logged in with a dead session")
	}
	if l, _, _ := SavedLogin(); !l.Expired() {
		t.Error("not expired")
	}
}
