package serve

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/spf13/afero"
)

// setZipConfig sets the serve.zip settings for the test.
func setZipConfig(t *testing.T, perUser, total int, rate int64) {
	t.Helper()
	p, n, r := config.Serve.ZipPerUser.Get(), config.Serve.ZipTotal.Get(), config.Serve.ZipRate.Get()
	t.Cleanup(func() {
		_ = config.Serve.ZipPerUser.Set(p)
		_ = config.Serve.ZipTotal.Set(n)
		_ = config.Serve.ZipRate.Set(r)
	})
	if err := config.Serve.ZipPerUser.Set(perUser); err != nil {
		t.Fatal(err)
	}
	if err := config.Serve.ZipTotal.Set(total); err != nil {
		t.Fatal(err)
	}
	if err := config.Serve.ZipRate.Set(rate); err != nil {
		t.Fatal(err)
	}
}

// slowZipServer is a reader server whose manga has a big chapter, so a zip at 1KB/s runs
// until it's cancelled.
func slowZipServer(t *testing.T) *testServer {
	s, fsys := newReaderServer(t)
	afero.WriteFile(fsys, "/lib/One-Punch Man/4.pdf", append([]byte("%PDF-1.4"), make([]byte, 200<<10)...), 0o644)
	if err := s.src.library.RecordDownload("/lib", "One-Punch Man", storage.Download{Path: "/lib/One-Punch Man/4.pdf", Chapter: 4, Format: "PDF",
		Provider: "fake", MangaID: "opm", MangaTitle: "One-Punch Man"}); err != nil {
		t.Fatal(err)
	}
	return s
}

// startZip starts a zip download that runs until cancel, once it holds a slot.
func (s *testServer) startZip(t *testing.T, auth string) (cancel func()) {
	t.Helper()
	before := s.zipsOpen()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/api/v1/library/mangas/1/zip", nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	go func() {
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	s.waitZips(t, before+1)
	return cancel
}

func (s *testServer) zipsOpen() int {
	s.api.zips.mu.Lock()
	defer s.api.zips.mu.Unlock()
	return s.api.zips.total
}

func (s *testServer) waitZips(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); s.zipsOpen() != n; {
		if time.Now().After(deadline) {
			t.Fatalf("%d zips open, want %d", s.zipsOpen(), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// zipStatus asks for the zip with the auth header, the status, error code and Retry-After.
func (s *testServer) zipStatus(t *testing.T, auth string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/api/v1/library/mangas/1/zip", nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var e ErrorResponse
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(b, &e)
	}
	return resp.StatusCode, e.Code, resp.Header.Get("Retry-After")
}

// TestZipLimits: one zip per user and three in all by default, refused with 429 and a code;
// a cancelled download frees its slot.
func TestZipLimits(t *testing.T) {
	setZipConfig(t, 1, 2, 1<<10)
	s := slowZipServer(t)
	cancel := s.startZip(t, "")
	if code, c, retry := s.zipStatus(t, ""); code != http.StatusTooManyRequests || c != CodeZipBusyUser || retry != "10" {
		t.Errorf("second zip of the user: %d %q retry %q", code, c, retry)
	}
	cancel()
	s.waitZips(t, 0)
	cancel = s.startZip(t, "")
	defer cancel()

	// another identity takes the second slot, a third one finds the server busy
	_ = config.Serve.ZipPerUser.Set(5)
	tokens := []string{"zip-a", "zip-b"}
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		var out []cache.ServeTokenEntry
		for _, tok := range tokens {
			out = append(out, cache.ServeTokenEntry{Name: tok, Hash: HashToken(tok), Perms: []string{ScopeRead, ScopeZip}, PermsVersion: cache.TokenPermsZip})
		}
		return out, nil
	}
	s.api.Auth.Forget()
	cancelB := s.startZip(t, "Bearer zip-a")
	defer cancelB()
	if code, c, _ := s.zipStatus(t, "Bearer zip-b"); code != http.StatusTooManyRequests || c != CodeZipBusyServer {
		t.Errorf("third zip: %d %q", code, c)
	}
	cancelB()
	s.waitZips(t, 1)
}

// TestZipFinishFrees: a zip that ends frees its slot.
func TestZipFinishFrees(t *testing.T) {
	setZipConfig(t, 1, 3, 0)
	s, _ := newReaderServer(t)
	for range 3 {
		if code, _, body := s.get(t, "/api/v1/library/mangas/1/zip"); code != http.StatusOK {
			t.Fatalf("zip %d %s", code, body)
		}
		s.waitZips(t, 0)
	}
}

// TestZipRate: the writer holds to its rate, a cancelled ctx ends the wait.
func TestZipRate(t *testing.T) {
	var buf bytes.Buffer
	w := newZipWriter(context.Background(), &buf, 200_000)
	start := time.Now()
	// the first 64KiB are the burst, the next 200KB take about a second
	if _, err := w.Write(make([]byte, 64<<10+200_000)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 700*time.Millisecond || took > 5*time.Second || w.n != 64<<10+200_000 {
		t.Errorf("took %s for %d bytes", took, w.n)
	}

	ctx, cancel := context.WithCancel(context.Background())
	w = newZipWriter(ctx, io.Discard, 1000)
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := w.Write(make([]byte, 100_000)); err == nil {
		t.Error("a cancelled write went on")
	}
}

// TestZipPermission: a zip needs the zip permission, a token saved before it with read has
// it; check answers 204 without streaming (the slot is free again).
func TestZipPermission(t *testing.T) {
	setZipConfig(t, 1, 3, 0)
	s, _ := newReaderServer(t)
	s.api.Auth.Tokens = func() ([]cache.ServeTokenEntry, error) {
		return []cache.ServeTokenEntry{
			{Name: "opds", Hash: HashToken("opds"), Perms: []string{ScopeRead, ScopeProgress}, PermsVersion: cache.TokenPermsZip},
			{Name: "old", Hash: HashToken("old"), Perms: []string{ScopeRead}},
			{Name: "zipper", Hash: HashToken("zipper"), Perms: []string{ScopeRead, ScopeZip}, PermsVersion: cache.TokenPermsZip},
		}, nil
	}
	s.api.Auth.Forget()
	check := func(token string) int {
		req, _ := http.NewRequest(http.MethodGet, s.URL+"/api/v1/library/mangas/1/zip?check=true", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for token, want := range map[string]int{"opds": http.StatusForbidden, "old": http.StatusNoContent, "zipper": http.StatusNoContent} {
		if code := check(token); code != want {
			t.Errorf("%s: %d, want %d", token, code, want)
		}
	}
	if s.zipsOpen() != 0 {
		t.Error("a check kept its slot")
	}
	// a single chapter's file stays read
	req, _ := http.NewRequest(http.MethodGet, s.URL+"/api/v1/library/mangas/1/file?path="+url.QueryEscape("/lib/One-Punch Man/3.pdf"), nil)
	req.Header.Set("Authorization", "Bearer opds")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("chapter file without zip: %v %v", resp, err)
	} else {
		resp.Body.Close()
	}
}
