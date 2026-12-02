package base

import (
	"fmt"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// The readable time of a notification, the same rule as the web UI's (stores/toasts.ts):
// a minimum plus the time to read it (~1000 characters a minute, slow reading), longer
// for a warning or an error, at most notificationMax.
const (
	notificationMin     = 4 * time.Second
	notificationPerChar = 60 * time.Millisecond
	notificationMax     = 30 * time.Second
)

const (
	levelInfo    = "info"
	levelWarning = "warning"
	levelError   = "error"
)

// NewNotifications makes the notifications screen (set by the tui package), nil disables
// its key.
var NewNotifications func() State

// readableDuration is how long text stays: the rule, or at least asked when longer.
func readableDuration(text, level string, asked time.Duration) time.Duration {
	d := notificationMin + time.Duration(utf8.RuneCountInString(text))*notificationPerChar
	if level != levelInfo {
		d = d * 3 / 2
	}
	return max(min(d, notificationMax), asked)
}

// notify shows message to the right of the title and status, at least for duration (the
// readable time when longer). One replaced while shown is counted in the header's hint.
// It isn't kept: what's worth keeping core keeps (the notifications screen).
func (m *model) notify(message, level string, duration time.Duration) tea.Cmd {
	if m.notification != "" {
		m.notificationsHidden++
	}
	m.notification = message
	m.notificationID++
	id := m.notificationID
	return tea.Tick(readableDuration(message, level, duration), func(time.Time) tea.Msg {
		return notificationTimeoutMsg{id: id}
	})
}

// notificationHeader is the notification shown, with how many it replaced before they
// timed out and the key that lists them.
func (m *model) notificationHeader() string {
	if m.notificationsHidden == 0 {
		return m.notification
	}
	return fmt.Sprintf("(+%d, %s) %s", m.notificationsHidden, m.keyMap.notifications.Help().Key, m.notification)
}

func (m *model) showNotifications() tea.Cmd {
	m.notificationsHidden = 0
	return m.pushState(NewNotifications())
}
