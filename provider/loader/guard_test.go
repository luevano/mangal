package loader

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/meta"
	"github.com/luevano/mangal/v5/util/netguard"
)

func TestProviderClientsGuarded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	get := func(client *http.Client) error {
		resp, err := client.Get(server.URL)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	set := func(allow bool, mirrors map[string]string) {
		t.Helper()
		if err := config.Providers.Private.Allow.Set(allow); err != nil {
			t.Fatal(err)
		}
		if err := config.Providers.Mirrors.Set(mirrors); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { set(false, map[string]string{}) })
	t.Setenv("MANGAL_PROVIDERS_MANGAPLUS_SECRET_FILE", "")

	set(false, map[string]string{})
	clients := map[string]func() *http.Client{
		"mango": func() *http.Client { return mangoOptions().HTTPClient },
		"lua":   func() *http.Client { return LuaOptions(t.TempDir()).HTTPClient },
	}
	for name, client := range clients {
		if err := get(client()); !errors.Is(err, netguard.ErrRefused) {
			t.Errorf("%s: got %v, want refused", name, err)
		}
	}

	set(false, map[string]string{"mango-test": server.URL + "/"})
	for name, client := range clients {
		if err := get(client()); err != nil {
			t.Errorf("%s with the server as a mirror: %v", name, err)
		}
	}

	set(true, map[string]string{})
	for name, client := range clients {
		if err := get(client()); err != nil {
			t.Errorf("%s with providers.allow_private_addresses: %v", name, err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMangaDexUserAgent(t *testing.T) {
	var got string
	rt := mangaDexUserAgent{roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r.Header.Get("User-Agent")
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})}
	for _, c := range []struct{ url, ua, want string }{
		{"https://uploads.mangadex.org/covers/a/b.jpg", "Mozilla/5.0 Firefox", meta.AppName + "/" + meta.Version},
		{"https://mangadex.org/covers/a/b.jpg", "Mozilla/5.0 Firefox", meta.AppName + "/" + meta.Version},
		{"https://api.mangadex.org/manga", "mangodex", "mangodex"},
		{"https://notmangadex.org/x.jpg", "Mozilla/5.0 Firefox", "Mozilla/5.0 Firefox"},
	} {
		req, _ := http.NewRequest(http.MethodGet, c.url, nil)
		req.Header.Set("User-Agent", c.ua)
		if _, err := rt.RoundTrip(req); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s with %q: sent %q, want %q", c.url, c.ua, got, c.want)
		}
		if req.Header.Get("User-Agent") != c.ua {
			t.Errorf("%s: the caller's request changed", c.url)
		}
	}
}
