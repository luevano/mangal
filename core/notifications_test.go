package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/storage"
)

func texts(t *testing.T, c *Core, user string) []string {
	t.Helper()
	list, err := c.notifications(user).List(storage.NotificationsFilter{})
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
	if list, _ := c.notifications("boss").List(storage.NotificationsFilter{}); list[0].Audience != storage.AudienceManagers || list[0].Category != storage.CategoryHealth ||
		list[1].Audience != storage.AudienceYours || list[1].Category != storage.CategoryJob {
		t.Errorf("audiences %+v", list)
	}
	if got := texts(t, c, "reader"); len(got) != 1 {
		t.Errorf("reader got the server's: %q", got)
	}
}

// each user reads, marks and clears their own only
func TestNotificationsOwn(t *testing.T) {
	c, _ := testCore(t)
	ana, bob := WithHistoryUser(context.Background(), "ana"), WithHistoryUser(context.Background(), "bob")
	added, err := c.notifications("ana").Add(storage.CategoryDownload, storage.LevelError, "Downloaded nothing", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	n := c.Notifications
	if list, _ := n.List(bob, storage.NotificationsFilter{}); len(list) != 0 {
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

// a health error is the managers' (the global checks' the admins') the first time it's
// found; warnings and a reader get none
func TestNotifyHealth(t *testing.T) {
	c, _ := testCore(t)
	for _, u := range []storage.User{{Name: "boss", Perms: Scopes}, {Name: "manager", Perms: []string{ScopeRead, ScopeManage}}, {Name: "reader", Perms: []string{ScopeRead, ScopeProgress}}} {
		if err := c.env.Storage.Users().Add(u); err != nil {
			t.Fatal(err)
		}
	}
	w1 := health.Finding{Check: "W1", Category: health.Watches, Severity: health.Error, Key: "W1/watch/1", Message: "Berserk's provider is gone"}
	a1 := health.Finding{Check: "A1", Category: health.Global, Severity: health.Error, Key: "A1/global", Message: "the AniList login expired"}
	warn := health.Finding{Check: "G1", Category: health.Gaps, Severity: health.Warning, Key: "G1/manga/2", Message: "a gap"}
	run := func(opts health.Options, findings ...health.Finding) {
		c.notifyHealth(opts, health.Report{Findings: findings})
	}
	run(health.Options{}, w1, a1, warn)
	run(health.Options{}, w1, a1, warn)
	// a run of other checks forgets nothing
	run(health.Options{Only: []string{"gaps"}}, warn)
	run(health.Options{}, w1, a1)
	if got := texts(t, c, "manager"); len(got) != 1 || got[0] != "error W1: Berserk's provider is gone" {
		t.Errorf("manager's %q", got)
	}
	if got := texts(t, c, "boss"); len(got) != 2 {
		t.Errorf("boss's %q", got)
	}
	if got := texts(t, c, "reader"); len(got) != 0 {
		t.Errorf("reader's %q", got)
	}
	// gone in a full run, then back: told again
	run(health.Options{}, a1)
	run(health.Options{}, w1, a1)
	if got := texts(t, c, "manager"); len(got) != 2 {
		t.Errorf("manager's after W1 came back %q", got)
	}
	if list, _ := c.notifications("boss").List(storage.NotificationsFilter{Audiences: []string{storage.AudienceAdmins}}); len(list) != 1 || list[0].Category != storage.CategoryHealth {
		t.Errorf("boss's admin ones %+v", list)
	}
}

// each producer says what its notification is about
func TestNotificationSubjects(t *testing.T) {
	c, _ := testCore(t)
	lib := c.env.Storage.Library()
	manga, err := lib.AddPlanned("/lib", "Berserk", storage.Source{Provider: "p", MangaID: "berserk", Title: "Berserk"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	latest := func(user string) storage.Notification {
		t.Helper()
		list, err := c.Notifications.List(WithHistoryUser(context.Background(), user), storage.NotificationsFilter{})
		if err != nil || len(list) == 0 {
			t.Fatalf("%s's: %v", user, err)
		}
		return list[0]
	}
	m := jobs.New(context.Background())
	defer m.Shutdown(time.Second)
	NotifyJobs(m, c)
	c.SetJobs(m)
	job := func(spec jobs.Spec) jobs.Job {
		t.Helper()
		spec.User = "ana"
		spec.Run = func(context.Context, *jobs.Progress) error { return nil }
		j := m.Add(spec)
		for {
			changed := m.Changed()
			if j, _ = m.Get(j.ID); !j.Status.Active() {
				break
			}
			<-changed
		}
		// Notify runs after the job's over
		for range 100 {
			if list, _ := c.notifications("ana").List(storage.NotificationsFilter{}); len(list) != 0 && list[0].Text == "Downloaded "+spec.Title || len(list) != 0 && list[0].Text == capitalize(spec.Title) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return j
	}
	ana := WithHistoryUser(context.Background(), "ana")
	tests := []struct {
		name string
		do   func() storage.Subject
	}{
		{"change", func() storage.Subject {
			if err := c.env.Storage.History().Of("ana").Record(storage.Read{Provider: "p", MangaID: "a", Chapter: 1}); err != nil {
				t.Fatal(err)
			}
			res, err := c.Changes.Apply(ana, HistoryClearReq{Provider: "p"}, ApplyOpts{})
			if err != nil {
				t.Fatal(err)
			}
			return storage.Subject{Kind: storage.SubjectOp, ID: fmt.Sprint(res.OpID)}
		}},
		{"library download", func() storage.Subject {
			job(jobs.Spec{Kind: jobs.KindDownload, Title: "Berserk: chapter 1", Providers: []string{"p"}, MangaID: "berserk"})
			return storage.Subject{Kind: storage.SubjectManga, ID: fmt.Sprint(manga)}
		}},
		{"provider download", func() storage.Subject {
			job(jobs.Spec{Kind: jobs.KindDownload, Title: "Vagabond: chapter 1", Providers: []string{"p"}, MangaID: "vagabond"})
			return storage.Subject{Kind: storage.SubjectProviderManga, ID: "vagabond", Of: "p"}
		}},
		{"job", func() storage.Subject {
			j := job(jobs.Spec{Kind: jobs.KindScan, Title: "library scan"})
			return storage.Subject{Kind: storage.SubjectJob, ID: fmt.Sprint(j.ID), Of: "scan"}
		}},
		{"processing failed", func() storage.Subject {
			c.processingFailed(manga, nil, "no upscaler")
			return storage.Subject{Kind: storage.SubjectManga, ID: fmt.Sprint(manga)}
		}},
		{"processing profile gone", func() storage.Subject {
			path := "/lib/Berserk/[0002.0] Chapter 2.cbz"
			if err := lib.RecordDownload("/lib", "Berserk", storage.Download{Path: path, Provider: "p", MangaID: "berserk", MangaTitle: "Berserk", Chapter: 2}); err != nil {
				t.Fatal(err)
			}
			if err := lib.SetProcessing(manga, `{"profile":999}`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lib.SetProcessing(manga, "") })
			c.processDownloads(context.Background(), []string{path})
			if n := latest(c.user(context.Background())); !strings.Contains(n.Text, "profile 999 is gone") {
				t.Errorf("text %q", n.Text)
			}
			return storage.Subject{Kind: storage.SubjectManga, ID: fmt.Sprint(manga)}
		}},
		{"undo", func() storage.Subject {
			if err := c.env.Storage.History().Of("ana").Record(storage.Read{Provider: "p", MangaID: "u", Chapter: 1}); err != nil {
				t.Fatal(err)
			}
			res, err := c.Changes.Apply(ana, HistoryClearReq{Provider: "p"}, ApplyOpts{})
			if err != nil {
				t.Fatal(err)
			}
			p, err := c.Changes.Plan(ana, UndoReq{ID: res.OpID})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.Changes.ApplyPlan(ana, p, ApplyOpts{}); err != nil {
				t.Fatal(err)
			}
			// about the operation undone, not the undo's own
			return storage.Subject{Kind: storage.SubjectOp, ID: fmt.Sprint(res.OpID)}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.do()
			user := "ana"
			if strings.HasPrefix(tt.name, "processing") {
				user = c.user(context.Background())
			}
			if got := latest(user); got.Subject != want || got.Gone {
				t.Errorf("subject %+v (gone %v), want %+v", got.Subject, got.Gone, want)
			}
		})
	}

	if err := c.env.Storage.Users().Add(storage.User{Name: "boss", Perms: Scopes}); err != nil {
		t.Fatal(err)
	}
	c.notifyHealth(health.Options{}, health.Report{Findings: []health.Finding{{Check: "W1", Severity: health.Error, Key: "W1/watch/1", Message: "gone"}}})
	if got := latest("boss"); got.Subject != (storage.Subject{Kind: storage.SubjectHealth, ID: "W1/watch/1"}) {
		t.Errorf("health %+v", got.Subject)
	}

	// a job the manager forgot is gone
	gone := jobs.New(context.Background())
	defer gone.Shutdown(time.Second)
	c.SetJobs(gone)
	list, _ := c.Notifications.List(ana, storage.NotificationsFilter{Categories: []string{storage.CategoryJob}})
	if len(list) != 1 || list[0].Subject.Kind != storage.SubjectJob || !list[0].Gone {
		t.Errorf("forgotten job %+v", list)
	}
	// no manager (the CLI's and the local TUI's core): it can't tell, so it isn't gone
	c.SetJobs(nil)
	if list, _ := c.Notifications.List(ana, storage.NotificationsFilter{Categories: []string{storage.CategoryJob}}); len(list) != 1 || list[0].Gone {
		t.Errorf("job without a manager %+v", list)
	}
}
