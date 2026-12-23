// Package readers asks the servers people read their library on (Komga, Kavita) what was read
// there. Another one is a Reader and its line in Kinds: nothing else knows them apart.
package readers

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/meta"
)

// ErrKey is an API key the reader refuses.
var ErrKey = errors.New("it refuses the API key")

// Reader is a reader's server, as the user of the API key.
type Reader interface {
	// Account is who the key is of.
	Account(ctx context.Context) (Account, error)
	// Books are the files read, whole or in part, after since (zero: ever).
	Books(ctx context.Context, since time.Time) ([]Book, error)
}

// Account is a user of a reader.
type Account struct {
	Name string
	// NamesOnly is when it only tells this user the files' names, not where they are.
	NamesOnly bool
}

// Book is a file of the reader with something read.
type Book struct {
	// Path is the file's as the reader has it: the library may be mounted elsewhere there.
	Path string
	// Page is how many of its Pages are read, Done when the reader counts it as read.
	Page, Pages int
	Done        bool
	At          time.Time
}

// Conn is where a reader is.
type Conn struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// Kind is a reader mangal can ask.
type Kind struct {
	ID, Name string
	New      func(Conn) Reader
}

// Kinds are the readers mangal can ask.
var Kinds = []Kind{
	{"komga", "Komga", func(c Conn) Reader { return komga{newAPI(c)} }},
	{"kavita", "Kavita", func(c Conn) Reader { return kavita{newAPI(c)} }},
}

// Find is the kind with the id.
func Find(id string) (Kind, bool) {
	i := slices.IndexFunc(Kinds, func(k Kind) bool { return k.ID == id })
	if i < 0 {
		return Kind{}, false
	}
	return Kinds[i], true
}

// CleanURL is the address as it's kept, an error when it isn't one.
func CleanURL(s string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("%q isn't an address (http://host:port)", s)
	}
	if u.User != nil {
		return "", errors.New("the address can't have a login in it, give the API key")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

// api does a reader's requests. It isn't behind util/netguard: a reader is usually on the LAN.
type api struct {
	Conn
	client *http.Client
}

func newAPI(c Conn) api {
	return api{c, &http.Client{Timeout: time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// the key's header would go along
		if len(via) > 3 || req.URL.Host != via[0].URL.Host {
			return fmt.Errorf("it redirects to %s: give that address", req.URL.Host)
		}
		return nil
	}}}
}

// maxAnswer bounds an answer read into memory.
const maxAnswer = 64 << 20

// call sends in (nil: none) as JSON and reads the answer into out.
func (a api) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.URL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", a.Key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", meta.AppName+"/"+meta.Version)
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrKey
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%s answers %s", path, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(out); err != nil {
		return fmt.Errorf("%s doesn't answer as expected, is it the right address? (%w)", path, err)
	}
	return nil
}

const pageSize = 500

// komga is Komga's API (docs: <server>/swagger-ui, written against 1.30).
type komga struct{ api }

func (k komga) Account(ctx context.Context) (Account, error) {
	var u struct {
		Email string   `json:"email"`
		Roles []string `json:"roles"`
	}
	if err := k.call(ctx, http.MethodGet, "/api/v2/users/me", nil, &u); err != nil {
		return Account{}, err
	}
	if u.Email == "" {
		return Account{}, errors.New("it doesn't answer as Komga does")
	}
	return Account{Name: u.Email, NamesOnly: !slices.Contains(u.Roles, "ADMIN")}, nil
}

func (k komga) Books(ctx context.Context, since time.Time) ([]Book, error) {
	status := func(s string) any {
		return map[string]any{"readStatus": map[string]string{"operator": "is", "value": s}}
	}
	search := map[string]any{"condition": map[string]any{"anyOf": []any{status("READ"), status("IN_PROGRESS")}}}
	var out []Book
	for page := 0; ; page++ {
		var list struct {
			Content []struct {
				URL         string `json:"url"`
				SeriesTitle string `json:"seriesTitle"`
				Deleted     bool   `json:"deleted"`
				Media       struct {
					Pages int `json:"pagesCount"`
				} `json:"media"`
				Progress *struct {
					Page      int       `json:"page"`
					Completed bool      `json:"completed"`
					ReadDate  time.Time `json:"readDate"`
				} `json:"readProgress"`
			} `json:"content"`
			Last bool `json:"last"`
		}
		// the last read first: the rest is older than since
		if err := k.call(ctx, http.MethodPost, fmt.Sprintf("/api/v1/books/list?page=%d&size=%d&sort=readProgress.readDate,desc", page, pageSize), search, &list); err != nil {
			return nil, err
		}
		for _, b := range list.Content {
			p := b.Progress
			if p == nil || b.Deleted {
				continue
			}
			if !p.ReadDate.After(since) {
				return out, nil
			}
			path := b.URL
			if !strings.ContainsAny(path, `/\`) {
				// all a user who isn't an admin gets; the series is the folder, unless renamed there
				path = b.SeriesTitle + "/" + path
			}
			out = append(out, Book{Path: path, Page: p.Page, Pages: b.Media.Pages, Done: p.Completed, At: p.ReadDate})
		}
		if list.Last || len(list.Content) == 0 {
			return out, nil
		}
	}
}

// kavita is Kavita's API (docs: <server>/swagger, written against 0.9).
type kavita struct{ api }

func (k kavita) Account(ctx context.Context) (Account, error) {
	var u struct {
		Username string `json:"username"`
	}
	if err := k.call(ctx, http.MethodGet, "/api/Account", nil, &u); err != nil {
		return Account{}, err
	}
	if u.Username == "" {
		return Account{}, errors.New("it doesn't answer as Kavita does")
	}
	return Account{Name: u.Username}, nil
}

// kavitaTime is a date with or without its zone (UTC).
type kavitaTime struct{ time.Time }

func (t *kavitaTime) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" || s == "" {
		return nil
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		at, err = time.Parse("2006-01-02T15:04:05", s)
	}
	// 0001-01-01 is never
	if at.Year() > 1 {
		t.Time = at
	}
	return err
}

func (k kavita) Books(ctx context.Context, since time.Time) ([]Book, error) {
	// read progress (20) greater than (1) 0%, all of it (1: and)
	filter := map[string]any{"statements": []any{map[string]any{"field": 20, "comparison": 1, "value": "0"}}, "combination": 1, "limitTo": 0}
	var ids []int
	for page := 1; ; page++ {
		var list []struct {
			ID         int        `json:"id"`
			LatestRead kavitaTime `json:"latestReadDate"`
		}
		if err := k.call(ctx, http.MethodPost, fmt.Sprintf("/api/Series/all-v2?PageNumber=%d&PageSize=%d", page, pageSize), filter, &list); err != nil {
			return nil, err
		}
		for _, s := range list {
			// it's in the server's own zone, unlike the chapters'
			if s.LatestRead.IsZero() || s.LatestRead.After(since.Add(-24*time.Hour)) {
				ids = append(ids, s.ID)
			}
		}
		if len(list) < pageSize {
			break
		}
	}
	var out []Book
	for _, id := range ids {
		var volumes []struct {
			Chapters []struct {
				Pages     int        `json:"pages"`
				PagesRead int        `json:"pagesRead"`
				At        kavitaTime `json:"lastReadingProgressUtc"`
				Files     []struct {
					Path  string `json:"filePath"`
					Pages int    `json:"pages"`
				} `json:"files"`
			} `json:"chapters"`
		}
		if err := k.call(ctx, http.MethodGet, fmt.Sprintf("/api/Series/volumes?seriesId=%d", id), nil, &volumes); err != nil {
			return nil, err
		}
		for _, v := range volumes {
			for _, ch := range v.Chapters {
				if ch.PagesRead == 0 || !ch.At.After(since) {
					continue
				}
				done := ch.PagesRead >= ch.Pages
				// one of several files is read page after page
				read := ch.PagesRead
				for _, f := range ch.Files {
					pages := cmp.Or(f.Pages, ch.Pages)
					if read > 0 {
						out = append(out, Book{Path: f.Path, Page: min(read, pages), Pages: pages, Done: done || read >= pages, At: ch.At.Time})
					}
					read -= pages
				}
			}
		}
	}
	return out, nil
}
