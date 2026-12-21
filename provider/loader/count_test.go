package loader

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type okTransport struct{}

func (okTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

type sentTransport struct{ n int }

func (s *sentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.n++
	return okTransport{}.RoundTrip(r)
}

// only the requests made with the counting context count
func TestCountRequests(t *testing.T) {
	client := &http.Client{Transport: countRequests{okTransport{}}}
	ctx, n := CountRequests(context.Background())
	for _, c := range []context.Context{ctx, ctx, context.Background()} {
		req, _ := http.NewRequestWithContext(c, http.MethodGet, "https://x.test", nil)
		if _, err := client.Do(req); err != nil {
			t.Fatal(err)
		}
	}
	if n.Load() != 2 {
		t.Errorf("counted %d, want 2", n.Load())
	}
}

// an outer count goes on inside an inner one; an offline request never reaches the transport
func TestOfflineAndNestedCounts(t *testing.T) {
	sent := &sentTransport{}
	client := &http.Client{Transport: countRequests{sent}}
	outer, n := CountRequests(context.Background())
	inner, m := CountRequests(outer)
	for _, c := range []context.Context{inner, Offline(inner)} {
		req, _ := http.NewRequestWithContext(c, http.MethodGet, "https://x.test", nil)
		_, err := client.Do(req)
		if offline := IsOffline(c); offline != errors.Is(err, ErrOffline) {
			t.Errorf("offline %t: %v", offline, err)
		}
	}
	if sent.n != 1 || n.Load() != 1 || m.Load() != 1 {
		t.Errorf("sent %d, counted %d and %d", sent.n, n.Load(), m.Load())
	}
}
