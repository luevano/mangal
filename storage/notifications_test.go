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
	first, err := david.Add(LevelInfo, "first", now)
	if err != nil {
		t.Fatal(err)
	}
	for i := range NotificationsKept {
		if _, err := david.Add(LevelError, "later", now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := guest.Add(LevelSuccess, "theirs", now); err != nil {
		t.Fatal(err)
	}

	list, err := david.List(false)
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
	if unread, _ := david.List(true); len(unread) != NotificationsKept-2 || unread[0].ID != list[2].ID {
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
	if theirs, _ := guest.List(false); len(theirs) != 1 || theirs[0].Text != "theirs" || theirs[0].Level != LevelSuccess {
		t.Errorf("another user's: %+v", theirs)
	}
}
