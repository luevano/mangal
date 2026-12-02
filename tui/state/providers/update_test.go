package providers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/provider/install"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/util"
)

func pressUpdate(t *testing.T) []tea.Msg {
	t.Helper()
	ctx := context.Background()
	s := New([]libmangal.ProviderLoader{fakeLoader{libmangal.ProviderInfo{ID: "a", Name: "Alpha"}}}).(*state)
	s.Resize(base.Size{Width: 80, Height: 20})
	var msgs []tea.Msg
	for _, msg := range base.Drain(s.Update(ctx, util.KeyPress("u"))) {
		if m, ok := msg.(updatedMsg); ok {
			msgs = append(msgs, base.Drain(s.Update(ctx, m))...)
			continue
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func notification(t *testing.T, msgs []tea.Msg) base.NotificationMsg {
	t.Helper()
	for _, msg := range msgs {
		if n, ok := msg.(base.NotificationMsg); ok {
			return n
		}
	}
	t.Fatalf("no notification in %#v", msgs)
	return base.NotificationMsg{}
}

func fakeUpdate(t *testing.T, results []install.UpdateResult, err error) *int {
	calls := new(int)
	old := updateProviders
	updateProviders = func(_ context.Context, status func(string)) (updatedMsg, error) {
		*calls++
		status("Counting objects: 50%")
		return updatedMsg{results: results}, err
	}
	t.Cleanup(func() { updateProviders = old })
	return calls
}

// u updates the providers, says what it did
func TestUpdateProviders(t *testing.T) {
	for _, c := range []struct {
		name    string
		results []install.UpdateResult
		err     error
		want    string
		warning bool
	}{
		{"up to date", []install.UpdateResult{{Dir: "saturno", Status: install.StatusUpToDate}, {Dir: "mine", Status: install.StatusSkipped}},
			nil, "Providers already up to date", false},
		{"updated", []install.UpdateResult{{Dir: "saturno", Status: install.StatusUpdated}, {Dir: "x", Status: install.StatusFailed, Err: errors.New("no remote")}},
			nil, "Updated saturno; x: no remote", true},
		{"failed", []install.UpdateResult{{Dir: "x", Status: install.StatusFailed, Err: errors.New("no remote")}},
			nil, "Update providers; x: no remote", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			fakeUpdate(t, c.results, c.err)
			n := notification(t, pressUpdate(t))
			if n.Message != c.want || n.Warning != c.warning {
				t.Errorf("got %+v, want %q", n, c.want)
			}
		})
	}
	t.Run("error", func(t *testing.T) {
		fakeUpdate(t, nil, errors.New("read providers dir: boom"))
		msgs := pressUpdate(t)
		if len(msgs) != 1 {
			t.Fatalf("msgs %#v", msgs)
		}
		if err, ok := msgs[0].(error); !ok || err.Error() != "read providers dir: boom" {
			t.Errorf("got %#v", msgs[0])
		}
	})
}

// on a server: its update, an admin's
func TestUpdateProvidersRemote(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/providers/update" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"providers":[{"dir":"saturno","status":"up to date"},{"dir":"mine","status":"failed","error":"no remote"}],"problems":["x: bad"]}`))
	}))
	defer srv.Close()
	rc, err := remote.Open(srv.URL, "t0ken", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.CurrentRemote = nil })

	base.CurrentRemote = &base.Remote{URL: srv.URL, Client: rc, Perms: []string{core.ScopeRead}}
	if n := notification(t, pressUpdate(t)); !n.Warning || calls != 0 {
		t.Errorf("reader: %+v, %d calls", n, calls)
	}

	base.CurrentRemote.Perms = []string{core.ScopeRead, core.ScopeAdmin}
	n := notification(t, pressUpdate(t))
	if want := "Update providers; mine: no remote; x: bad"; n.Message != want || !n.Warning || calls != 1 {
		t.Errorf("admin: %+v, %d calls", n, calls)
	}
}
