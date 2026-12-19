package cmd

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// notifications lists this machine's user's, newest first; read, unread and clear act on
// the ids given or every one
func TestNotifications(t *testing.T) {
	st, err := cache.Storage()
	if err != nil {
		t.Fatal(err)
	}
	user, err := cache.LocalUser()
	if err != nil {
		t.Fatal(err)
	}
	n := storage.Notifications{DB: st.Data, User: user}
	old, err := n.Add(storage.CategoryJob, storage.LevelInfo, "old one", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.AddAbout(storage.Subject{Kind: storage.SubjectManga, ID: "999999"}, storage.CategoryChange, storage.LevelSuccess, "new one", time.Now()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { notificationsArgs.All, notificationsArgs.Yes, notificationsArgs.Categories = false, false, nil })
	list := func() string {
		t.Helper()
		out, err := runCmd(t, notificationsCmd, func() error { return notificationsCmd.RunE(notificationsCmd, nil) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := list(); strings.Index(out, "new one") > strings.Index(out, "old one") || !strings.Contains(out, "* ") || !strings.Contains(out, "[manga 999999 (gone)]") {
		t.Fatalf("not newest first, unread: %s", out)
	}
	notificationsArgs.Categories = []string{storage.CategoryJob}
	if out := list(); strings.Contains(out, "new one") {
		t.Errorf("not only jobs: %s", out)
	}
	notificationsArgs.Categories = nil

	// other tests' notifications are this user's too
	before, _ := n.Unread()
	id := strconv.FormatInt(old.ID, 10)
	if out, err := runCmd(t, notificationsReadCmd, func() error { return notificationsReadCmd.RunE(notificationsReadCmd, []string{id}) }); err != nil || !strings.Contains(out, "marked 1 notification read") {
		t.Fatalf("read: %v %s", err, out)
	}
	if c, _ := n.Unread(); c != before-1 {
		t.Errorf("unread %d, was %d", c, before)
	}
	if _, err := runCmd(t, notificationsReadCmd, func() error { return notificationsReadCmd.RunE(notificationsReadCmd, nil) }); err == nil {
		t.Error("read nothing given")
	}
	notificationsArgs.All, notificationsArgs.Yes = true, true
	if out, err := runCmd(t, notificationsClearCmd, func() error { return notificationsClearCmd.RunE(notificationsClearCmd, nil) }); err != nil || !strings.Contains(out, "removed ") {
		t.Fatalf("clear: %v %s", err, out)
	}
}

// on a server connection they're the server's
func TestNotificationsOnAServer(t *testing.T) {
	asked := fakeAPI(t, map[string]string{
		"GET /notifications":       `{"total":1,"notifications":[{"id":7,"at":"2026-12-01T10:00:00Z","level":"success","category":"watch","audience":"everyone","text":"the server's","read":false}]}`,
		"POST /notifications/mark": `{"count":1}`,
	})
	if out, err := run(t, notificationsCmd); err != nil || !strings.Contains(out, "* 7") || !strings.Contains(out, "watch (everyone)  the server's") {
		t.Errorf("list: %q, %v", out, err)
	}
	if _, err := run(t, notificationsUnreadCmd, "7"); err != nil {
		t.Errorf("unread: %v", err)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `POST /notifications/mark {"ids":[7],"read":false}`) {
		t.Errorf("asked:\n%s", got)
	}
}
