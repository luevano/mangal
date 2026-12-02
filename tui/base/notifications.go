package base

import (
	"fmt"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/log"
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
// its key and keeps none (a standalone window, a test).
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
// readable time when longer), and keeps it in the user's notifications unless transient (UI
// feedback). One replaced while shown is counted in the header's hint.
func (m *model) notify(message, level string, duration time.Duration, transient bool) tea.Cmd {
	var keep tea.Cmd
	if !transient {
		keep = m.keep(level, message)
	}
	if m.notification != "" {
		m.notificationsHidden++
	}
	m.notification = message
	m.notificationID++
	id := m.notificationID
	return tea.Batch(keep, tea.Tick(readableDuration(message, level, duration), func(time.Time) tea.Msg {
		return notificationTimeoutMsg{id: id}
	}))
}

// keep adds the notification to the user's (core.Notifications: this machine's data, or the
// server's).
func (m *model) keep(level, text string) tea.Cmd {
	if NewNotifications == nil {
		return nil
	}
	ctx := m.root
	return func() tea.Msg {
		s, err := Services()
		if err == nil && s.Notifications != nil {
			_, err = s.Notifications.Add(ctx, level, text)
		}
		if err != nil {
			log.Warn("tui: keep the notification: %s", err)
		}
		return nil
	}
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
