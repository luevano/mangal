package client

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/kitsu"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Kitsu hides an adult manga (404) from requests without a login.
func TestKitsuAdultMangaWithLogin(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old; _ = kitsu.Logout() })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		status, body := 404, `{"errors":[{"title":"Record not found","code":"404","status":"404"}]}`
		if strings.HasSuffix(r.URL.Path, "/oauth/token") {
			status, body = 200, `{"access_token":"tok","refresh_token":"r","expires_in":2592000,"created_at":`+strconv.FormatInt(time.Now().Unix(), 10)+`}`
		}
		if r.Header.Get("Authorization") == "Bearer tok" {
			switch {
			case strings.HasSuffix(r.URL.Path, "/users"):
				status, body = 200, `{"data":[{"id":"7","type":"users","attributes":{"name":"me","slug":"me"}}]}`
			case strings.HasSuffix(r.URL.Path, "/manga/61807"):
				status, body = 200, `{"data":{"id":"61807","type":"manga","attributes":{"canonicalTitle":"Adult","ageRating":"R18"}}}`
			}
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	ctx := context.Background()
	if _, err := kitsu.LoginPassword(ctx, "me", "pw"); err != nil {
		t.Fatal(err)
	}
	// a new run: only the saved login
	kitsu.ResetLogin()
	meta, err := LinkMetadata(ctx, metadata.IDCodeKitsu, "61807")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Title() != "Adult" {
		t.Errorf("title %q", meta.Title())
	}
}
