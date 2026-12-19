package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNotifications(t *testing.T) {
	db, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	david, guest := Notifications{DB: db, User: "david"}, Notifications{DB: db, User: "guest"}
	now := time.Now()
	first, err := david.Add(CategoryChange, LevelInfo, "first", now)
	if err != nil {
		t.Fatal(err)
	}
	for i := range NotificationsKept {
		if _, err := david.Add(CategoryJob, LevelError, "later", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := guest.Add(CategoryDownload, LevelSuccess, "theirs", now); err != nil {
		t.Fatal(err)
	}

	list, err := david.List(NotificationsFilter{})
	if err != nil || len(list) != NotificationsKept {
		t.Fatalf("kept %d, %v", len(list), err)
	}
	if list[0].ID < list[1].ID || list[len(list)-1].ID == first.ID {
		t.Errorf("not newest first, or the oldest kept: %d, %d, last %d", list[0].ID, list[1].ID, list[len(list)-1].ID)
	}

	// someone else's ids change nothing of theirs
	if n, err := guest.Mark([]int64{list[0].ID}, true); n != 0 || err != nil {
		t.Errorf("marked %d of another user's, %v", n, err)
	}
	if n, err := david.Mark([]int64{list[0].ID, list[1].ID}, true); n != 2 || err != nil {
		t.Errorf("marked %d, %v", n, err)
	}
	if n, _ := david.Unread(); n != NotificationsKept-2 {
		t.Errorf("unread %d", n)
	}
	if unread, _ := david.List(NotificationsFilter{Unread: true}); len(unread) != NotificationsKept-2 || unread[0].ID != list[2].ID {
		t.Errorf("unread list %d", len(unread))
	}
	if n, _ := david.Mark(nil, true); n != NotificationsKept-2 {
		t.Errorf("marked all: %d", n)
	}
	if n, _ := david.Mark([]int64{list[0].ID}, false); n != 1 {
		t.Errorf("marked unread: %d", n)
	}

	if n, err := guest.Clear([]int64{list[0].ID}); n != 0 || err != nil {
		t.Errorf("cleared %d of another user's, %v", n, err)
	}
	if n, _ := david.Clear([]int64{list[0].ID}); n != 1 {
		t.Errorf("cleared %d", n)
	}
	if n, _ := david.Clear(nil); n != NotificationsKept-1 {
		t.Errorf("cleared all: %d", n)
	}
	if theirs, _ := guest.List(NotificationsFilter{}); len(theirs) != 1 || theirs[0].Text != "theirs" || theirs[0].Level != LevelSuccess {
		t.Errorf("another user's: %+v", theirs)
	}
}

// a server notification is a copy for each user with the permission (admins have them all)
func TestNotifyUsers(t *testing.T) {
	db, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := Users{DB: db}
	for name, perms := range map[string][]string{"reader": {"read", "progress"}, "manager": {"read", "manage"}, "boss": {"admin"}} {
		if err := users.Add(User{Name: name, Perms: perms}); err != nil {
			t.Fatal(err)
		}
	}
	if err := NotifyUsers(db, AudienceEveryone, CategoryWatch, LevelInfo, "2 new chapters of Berserk", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := NotifyUsers(db, AudienceManagers, CategoryJob, LevelError, "library scan: drive not mounted", time.Now()); err != nil {
		t.Fatal(err)
	}
	for user, want := range map[string]int{"reader": 1, "manager": 2, "boss": 2} {
		list, err := Notifications{DB: db, User: user}.List(NotificationsFilter{})
		if err != nil || len(list) != want || list[0].Audience == AudienceYours {
			t.Errorf("%s: %+v %v", user, list, err)
		}
	}
	// each reads their own copy
	reader := Notifications{DB: db, User: "reader"}
	if n, _ := reader.Mark(nil, true); n != 1 {
		t.Errorf("marked %d", n)
	}
	if n, _ := (Notifications{DB: db, User: "manager"}).Unread(); n != 2 {
		t.Errorf("manager's unread %d", n)
	}
}

func TestNotificationsFilter(t *testing.T) {
	db, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := (Users{DB: db}).Add(User{Name: "boss", Perms: []string{"admin"}}); err != nil {
		t.Fatal(err)
	}
	boss := Notifications{DB: db, User: "boss"}
	now := time.Now()
	if _, err := boss.Add(CategoryChange, LevelSuccess, "Merged", now); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{AudienceEveryone, AudienceManagers, AudienceAdmins} {
		if err := NotifyUsers(db, a, CategoryHealth, LevelError, a, now); err != nil {
			t.Fatal(err)
		}
	}
	count := func(f NotificationsFilter) int {
		list, err := boss.List(f)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if n := count(NotificationsFilter{Categories: []string{CategoryHealth}}); n != 3 {
		t.Errorf("health %d", n)
	}
	if n := count(NotificationsFilter{Categories: []string{CategoryHealth}, Audiences: []string{AudienceManagers, AudienceAdmins}}); n != 2 {
		t.Errorf("health of the managers and admins %d", n)
	}
	if n := count(NotificationsFilter{Audiences: []string{AudienceYours}}); n != 1 {
		t.Errorf("yours %d", n)
	}
	if err := NotifyUsers(db, AudienceYours, CategoryJob, LevelInfo, "x", now); err == nil {
		t.Error("yours isn't a group")
	}
}

// a health error is told once while it lasts, again after it went away
func TestHealthNotified(t *testing.T) {
	db, err := OpenData(filepath.Join(t.TempDir(), FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := HealthNotified{DB: db}
	all := func(string, bool) bool { return true }
	offline := func(_ string, network bool) bool { return !network }
	update := func(found map[string]bool, forgettable func(string, bool) bool) []string {
		t.Helper()
		fresh, err := h.Update(found, forgettable)
		if err != nil {
			t.Fatal(err)
		}
		return fresh
	}
	if fresh := update(map[string]bool{"W1/watch/1": false, "A2/provider/x": true}, all); len(fresh) != 2 {
		t.Errorf("first: %q", fresh)
	}
	if fresh := update(map[string]bool{"W1/watch/1": false}, offline); len(fresh) != 0 {
		t.Errorf("still there: %q", fresh)
	}
	if fresh := update(map[string]bool{"W1/watch/1": false}, offline); len(fresh) != 0 {
		t.Errorf("still there, again: %q", fresh)
	}
	// the network one wasn't checked offline: still told
	if fresh := update(map[string]bool{"A2/provider/x": true}, all); len(fresh) != 0 {
		t.Errorf("network one told again: %q", fresh)
	}
	// W1 went away in that run: told again when it's back
	if fresh := update(map[string]bool{"W1/watch/1": false}, all); len(fresh) != 1 || fresh[0] != "W1/watch/1" {
		t.Errorf("back: %q", fresh)
	}
}

// an older db's notifications keep an empty subject; a subject's gone when its item is
func TestNotificationSubject(t *testing.T) {
	path := filepath.Join(t.TempDir(), FilenameData)
	old, err := Open(path, dataMigrations[:61]) // before notificationSubject
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO notifications (user, at, level, category, audience, text) VALUES ('david', 1, 'info', 'watch', 'yours', 'old')`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO library_mangas (id, title, parent, dir) VALUES (7, 'Berserk', '/lib', 'Berserk')`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	db, err := OpenData(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n := Notifications{DB: db, User: "david"}
	about := []Subject{
		{Kind: SubjectManga, ID: "7"},
		{Kind: SubjectManga, ID: "8"},
		{Kind: SubjectWatch, ID: "3"},
		{Kind: SubjectOp, ID: "4"},
		{Kind: SubjectHealth, ID: "missing:manga:8"},
		{Kind: SubjectJob, ID: "2", Of: "scan"},
	}
	for _, s := range about {
		if _, err := n.AddAbout(s, CategoryJob, LevelInfo, s.Kind, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	list, err := n.List(NotificationsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	gone := []bool{false, false, true, true, true, false, false} // newest first
	for i, x := range list {
		if x.Gone != gone[i] {
			t.Errorf("%d %+v: gone %v", i, x.Subject, x.Gone)
		}
	}
	if last := list[len(list)-1]; last.Text != "old" || last.Subject != (Subject{}) {
		t.Errorf("the old one: %+v", last)
	}
	if list[0].Subject != about[len(about)-1] {
		t.Errorf("subject: %+v", list[0].Subject)
	}
}
