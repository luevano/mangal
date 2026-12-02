package core

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/storage"
)

func texts(t *testing.T, c *Core, user string) []string {
	t.Helper()
	list, err := c.notifications(user).List(false)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range list {
		out = append(out, n.Level+" "+n.Text)
	}
	return out
}

// a change applied is the notification of whoever applied it, nobody else's
func TestNotifyChanges(t *testing.T) {
	c, _ := testCore(t)
	ana := WithHistoryUser(context.Background(), "ana")
	if err := c.env.Storage.History().Of("ana").Record(storage.Read{Provider: "p", MangaID: "a", Chapter: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.Apply(ana, HistoryClearReq{Provider: "p"}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	// nothing to do and a bad request are answered at once
	_, _ = c.Changes.Apply(ana, HistoryClearReq{Provider: "p"}, ApplyOpts{})
	_, _ = c.Changes.Apply(ana, HistoryClearReq{MangaID: "a"}, ApplyOpts{})
	if got := texts(t, c, "ana"); len(got) != 1 || got[0] != "success Forget the read chapters of p" {
		t.Errorf("ana's %q", got)
	}
	if got := texts(t, c, "bob"); len(got) != 0 {
		t.Errorf("bob's %q", got)
	}
}

// a job is notified to who started it; with nobody, on a server to the managers (only
// what failed or found something), else to this machine's user
func TestNotifyJobs(t *testing.T) {
	c, _ := testCore(t)
	for _, u := range []storage.User{{Name: "boss", Perms: Scopes}, {Name: "reader", Perms: []string{ScopeRead, ScopeProgress}}} {
		if err := c.env.Storage.Users().Add(u); err != nil {
			t.Fatal(err)
		}
	}
	run := func(c *Core, specs ...jobs.Spec) {
		t.Helper()
		m := jobs.New(context.Background())
		defer m.Shutdown(time.Second)
		NotifyJobs(m, c)
		for _, spec := range specs {
			j := m.Add(spec)
			for {
				changed := m.Changed()
				if j, _ = m.Get(j.ID); !j.Status.Active() {
					break
				}
				<-changed
			}
		}
		// the deferred Shutdown waits for the jobs' Notify
	}
	ok := func(context.Context, *jobs.Progress) error { return nil }
	fail := func(context.Context, *jobs.Progress) error { return errors.New("drive not mounted") }

	run(c, jobs.Spec{Kind: jobs.KindDownload, Title: "Berserk: chapter 1", User: "reader", Run: ok},
		jobs.Spec{Kind: jobs.KindScan, Title: "library scan", Run: fail})
	if got := texts(t, c, "reader"); len(got) != 1 || got[0] != "success Downloaded Berserk: chapter 1" {
		t.Errorf("reader's %q", got)
	}
	// nobody started it here: this machine's user (the first admin)
	if got := texts(t, c, "boss"); len(got) != 1 || got[0] != "error Library scan: drive not mounted" {
		t.Errorf("boss's %q", got)
	}

	server := &Core{env: c.env}
	server.env.Server = true
	run(server, jobs.Spec{Kind: jobs.KindScan, Title: "library scan", Run: ok}, jobs.Spec{Kind: jobs.KindHealth, Title: "network health check", Run: fail})
	if got := texts(t, c, "boss"); len(got) != 2 || got[0] != "error Network health check: drive not mounted" {
		t.Errorf("boss's %q", got)
	}
	if list, _ := c.notifications("boss").List(false); !list[0].Server || list[1].Server {
		t.Errorf("server tags %+v", list)
	}
	if got := texts(t, c, "reader"); len(got) != 1 {
		t.Errorf("reader got the server's: %q", got)
	}
}

// each user reads, marks and clears their own only
func TestNotificationsOwn(t *testing.T) {
	c, _ := testCore(t)
	ana, bob := WithHistoryUser(context.Background(), "ana"), WithHistoryUser(context.Background(), "bob")
	added, err := c.notifications("ana").Add(storage.LevelError, "Downloaded nothing", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	n := c.Notifications
	if list, _ := n.List(bob, false); len(list) != 0 {
		t.Errorf("bob sees ana's: %+v", list)
	}
	if _, err := n.Clear(ana, NotificationsPick{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty pick: %v", err)
	}
	if k, _ := n.Clear(bob, NotificationsPick{All: true}); k != 0 {
		t.Errorf("bob cleared %d", k)
	}
	if k, _ := n.Mark(bob, NotificationsPick{IDs: []int64{added.ID}}, true); k != 0 {
		t.Errorf("bob marked %d", k)
	}
	if k, _ := n.Mark(ana, NotificationsPick{IDs: []int64{added.ID}}, true); k != 1 {
		t.Errorf("marked %d", k)
	}
	if u, _ := n.Unread(ana); u != 0 {
		t.Errorf("unread %d", u)
	}
}
