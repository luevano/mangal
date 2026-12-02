package base

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/util"
)

func TestReadableDuration(t *testing.T) {
	short, long := "Saved", strings.Repeat("x", 200)
	for _, c := range []struct {
		text, level string
		asked, want time.Duration
	}{
		{short, levelInfo, 0, notificationMin + 5*notificationPerChar},
		{long, levelInfo, 0, notificationMin + 200*notificationPerChar},
		{long, levelWarning, 0, (notificationMin + 200*notificationPerChar) * 3 / 2},
		{strings.Repeat("x", 2000), levelInfo, 0, notificationMax},
		{short, levelInfo, time.Minute, time.Minute},
		{short, levelInfo, time.Second, notificationMin + 5*notificationPerChar},
	} {
		if got := readableDuration(c.text, c.level, c.asked); got != c.want {
			t.Errorf("%d chars %s asked %s: %s, want %s", len(c.text), c.level, c.asked, got, c.want)
		}
	}
}

// every notification but a transient one is kept in the user's, alt+l opens them
func TestNotificationsKept(t *testing.T) {
	data, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	c, err := core.New(context.Background(), core.Env{Storage: storage.Storage{Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	oldCore, oldNew := Core, NewNotifications
	t.Cleanup(func() { Core, NewNotifications = oldCore, oldNew })
	Core = func() (*core.Core, error) { return c, nil }
	NewNotifications = func() State { return &fakeState{title: "Notifications"} }

	m := newModel(core.WithHistoryUser(context.Background(), "u"), &fakeState{title: "Home"}, false, nil)
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	t.Cleanup(func() { m.shutdown(time.Second) })
	for _, msg := range []tea.Msg{NotificationMsg{Message: "first"}, NotificationMsg{Message: "copied", Transient: true},
		NotificationMsg{Message: "second", Warning: true}, errors.New("broke")} {
		_, cmd := m.Update(msg)
		Drain(cmd)
	}
	// replaced while shown: the header says so
	if h := m.notificationHeader(); h != "(+2, alt+l) second" {
		t.Errorf("header %q", h)
	}
	list, err := storage.Notifications{DB: data, User: "u"}.List(false)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range list {
		got = append(got, n.Level+" "+n.Text)
	}
	if want := []string{"error broke", "warning second", "info first"}; !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}

	press(m, util.KeyPress("alt+l"))
	if m.state.Title().Text != "Notifications" {
		t.Errorf("alt+l opened %q", m.state.Title().Text)
	}
	if m.notificationsHidden != 0 {
		t.Errorf("hidden %d after opening them", m.notificationsHidden)
	}
}

func TestNotificationTimeout(t *testing.T) {
	m := newTestModel(t, &fakeState{title: "Home"})
	m.Update(NotificationMsg{Message: "a"})
	m.Update(NotificationMsg{Message: "b"})
	m.Update(notificationTimeoutMsg{id: m.notificationID - 1})
	if m.notification != "b" {
		t.Errorf("an old timeout hid %q", m.notification)
	}
	m.Update(notificationTimeoutMsg{id: m.notificationID})
	if m.notification != "" || m.notificationsHidden != 0 {
		t.Errorf("shown %q, hidden %d after its timeout", m.notification, m.notificationsHidden)
	}
}
