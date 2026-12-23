package client

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// A read chapter of a manga tracked on MangaUpdates reaches it, from the saved login and
// the manga's binding to the request.
func TestReadReachesMangaUpdates(t *testing.T) {
	var written []string
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old; _ = mangaupdates.Logout() })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		status, body := 200, `{}`
		switch path := strings.TrimPrefix(r.URL.Path, "/v1/"); {
		case path == "account/login":
			body = `{"status":"success","context":{"session_token":"tok","uid":7}}`
		case path == "account/profile":
			body = `{"user_id":7,"username":"me"}`
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			written = append(written, path+" "+string(b))
		case path == "lists/series/55099564912":
			status = 404
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	ctx := context.Background()
	st, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	user, err := cache.LocalUserOf(st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mangaupdates.LoginPassword(ctx, "me", "pw"); err != nil {
		t.Fatal(err)
	}
	key := storage.TrackKey{Provider: "p", MangaID: "one-piece"}
	if err := st.Bindings().Set(storage.Binding{Provider: key.Provider, MangaID: key.MangaID, Source: metadata.IDCodeMangaUpdates, ID: "55099564912"}); err != nil {
		t.Fatal(err)
	}
	if err := st.Tracking().Of(user).Set(storage.Track{TrackKey: key, Source: metadata.IDCodeMangaUpdates}); err != nil {
		t.Fatal(err)
	}

	sent, err := TrackRead(ctx, st, user, key, 12, time.Now())
	if err != nil || len(sent) != 1 || sent[0] != "MangaUpdates" {
		t.Fatalf("sent %v, %v", sent, err)
	}
	want := `lists/series [{"series":{"id":55099564912},"list_id":0,"status":{"volume":0,"chapter":12}}]`
	if len(written) != 1 || written[0] != want {
		t.Errorf("written %q, want %q", written, want)
	}
}
