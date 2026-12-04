package serve

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
)

// TestV1RefreshProviderManga: a refresh asks the provider past its cache, once per
// providers.refresh_cooldown; a failed one doesn't count.
func TestV1RefreshProviderManga(t *testing.T) {
	saved := config.Providers.RefreshCooldown.Get()
	t.Cleanup(func() { config.Providers.RefreshCooldown.Set(saved) })
	if err := config.Providers.RefreshCooldown.Set("30m"); err != nil {
		t.Fatal(err)
	}
	s, _ := newReaderServer(t)
	refresh := func(id string) (int, http.Header, ErrorResponse) {
		t.Helper()
		resp, err := http.Post(s.URL+"/api/v1/providers/reader/manga/refresh?manga_id="+id, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var e ErrorResponse
		if resp.StatusCode != http.StatusNoContent {
			json.NewDecoder(resp.Body).Decode(&e)
		}
		return resp.StatusCode, resp.Header, e
	}

	readerFresh.Store(false)
	if code, _, e := refresh("m"); code != http.StatusNoContent || !readerFresh.Load() {
		t.Fatalf("refresh: %d %+v, fresh %t", code, e, readerFresh.Load())
	}
	if code, h, e := refresh("m"); code != http.StatusTooManyRequests || e.Code != CodeRateLimited ||
		h.Get("Retry-After") == "" || !strings.Contains(e.Error, "can be refreshed again in 30m") {
		t.Errorf("again: %d %v %+v", code, h, e)
	}
	for range 2 {
		if code, _, e := refresh("gone"); code != http.StatusNotFound {
			t.Errorf("gone: %d %+v", code, e)
		}
	}

	if err := config.Providers.RefreshCooldown.Set("0"); err != nil {
		t.Fatal(err)
	}
	if code, _, e := refresh("m"); code != http.StatusNoContent {
		t.Errorf("no cooldown: %d %+v", code, e)
	}
}
