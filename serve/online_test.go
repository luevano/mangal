package serve

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/config"
)

// TestOnlineOpen: a user reads so many chapters an hour, others aside; one already open goes on.
func TestOnlineOpen(t *testing.T) {
	var o onlineLimits
	now := time.Now()
	for i, tc := range []struct {
		who, chapter string
		at           time.Duration
		refused      bool
	}{
		{"kid", "1", 0, false},
		{"kid", "2", 10 * time.Minute, false},
		{"kid", "3", 20 * time.Minute, true},
		{"kid", "1", 30 * time.Minute, false},
		{"ana", "3", 30 * time.Minute, false},
		{"kid", "3", 69 * time.Minute, true},
		{"kid", "3", 71 * time.Minute, false},
	} {
		err := o.open(tc.who, tc.chapter, 2, now.Add(tc.at))
		var api *apiError
		if (err != nil) != tc.refused || tc.refused && (!errors.As(err, &api) || api.status != http.StatusTooManyRequests) {
			t.Errorf("%d: %s opens %s: %v", i, tc.who, tc.chapter, err)
		}
	}
	if err := o.open("kid", "9", 0, now); err != nil {
		t.Errorf("no limit: %v", err)
	}
}

// TestOnlineFetch: past a user's or the server's requests at once the next one waits, until one
// ends or its own request does.
func TestOnlineFetch(t *testing.T) {
	var o onlineLimits
	ctx := context.Background()
	soon := func() context.Context {
		c, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
		t.Cleanup(cancel)
		return c
	}
	done, err := o.fetch(ctx, "kid", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.fetch(soon(), "kid", 1, 2); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("kid's second: %v", err)
	}
	if _, err := o.fetch(ctx, "ana", 1, 2); err != nil {
		t.Errorf("ana's first: %v", err)
	}
	if _, err := o.fetch(soon(), "bob", 1, 2); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("past the server's: %v", err)
	}
	got := make(chan error, 1)
	go func() {
		_, err := o.fetch(ctx, "kid", 1, 2)
		got <- err
	}()
	done()
	select {
	case err := <-got:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("still waiting after one ended")
	}
}

// TestOnlineLimitAPI: past the limit the pages and the images of another chapter are refused.
func TestOnlineLimitAPI(t *testing.T) {
	s, _ := newReaderServer(t)
	was := config.Serve.OnlineChapters.Get()
	t.Cleanup(func() { _ = config.Serve.OnlineChapters.Set(was) })
	if err := config.Serve.OnlineChapters.Set(1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"pages?manga_id=m&chapter=2", http.StatusOK},
		{"pages/0?manga_id=m&chapter=2", http.StatusOK},
		{"pages?manga_id=m&chapter=1", http.StatusTooManyRequests},
		{"pages/0?manga_id=m&chapter=1", http.StatusTooManyRequests},
	} {
		code, h, _ := s.get(t, "/api/v1/providers/reader/"+tc.path)
		if code != tc.want || code == http.StatusTooManyRequests && h.Get("Retry-After") == "" {
			t.Errorf("%s: %d %v", tc.path, code, h)
		}
	}
}
