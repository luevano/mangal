package loader

import (
	"context"
	"net/http"
	"testing"
)

type okTransport struct{}

func (okTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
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
