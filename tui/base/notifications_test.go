package base

import (
	"strings"
	"testing"
	"time"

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

// one replaced while shown is counted in the header, alt+l opens the notifications
func TestNotificationsKey(t *testing.T) {
	old := NewNotifications
	t.Cleanup(func() { NewNotifications = old })
	NewNotifications = func() State { return &fakeState{title: "Notifications"} }
	m := newTestModel(t, &fakeState{title: "Home"})
	m.Update(NotificationMsg{Message: "first"})
	m.Update(NotificationMsg{Message: "second", Warning: true})
	if h := m.notificationHeader(); h != "(+1, alt+l) second" {
		t.Errorf("header %q", h)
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
