package core

import (
	"context"
	"slices"
	"strings"

	"github.com/luevano/mangal/v5/storage"
)

// Notifications are the ctx's user's notifications (HistoryUser): what the TUI and the web
// UI told them, results of actions and live events, the last storage.NotificationsKept.
type Notifications interface {
	// Add keeps a notification, unread.
	Add(ctx context.Context, level, text string) (storage.Notification, error)
	// List is the notifications, newest first: only the unread ones with unread.
	List(ctx context.Context, unread bool) ([]storage.Notification, error)
	// Unread is how many are unread.
	Unread(ctx context.Context) (int, error)
	// Mark marks the ones picked read (or unread), and is how many changed.
	Mark(ctx context.Context, pick NotificationsPick, read bool) (int, error)
	// Clear removes the ones picked, and is how many.
	Clear(ctx context.Context, pick NotificationsPick) (int, error)
}

// NotificationsPick are the notifications an action is on: the ids, or All.
type NotificationsPick struct {
	IDs []int64 `json:"ids,omitempty"`
	All bool    `json:"all,omitempty"`
}

// NotificationLevels are the levels a notification has.
var NotificationLevels = []string{storage.LevelInfo, storage.LevelSuccess, storage.LevelWarning, storage.LevelError}

// ids are the pick's ids for storage, nil for all; an empty pick is invalid (never all).
func (p NotificationsPick) ids() ([]int64, error) {
	if p.All {
		return nil, nil
	}
	if len(p.IDs) == 0 {
		return nil, invalid("no notifications picked: ids, or all")
	}
	return p.IDs, nil
}

type localNotifications struct {
	core *Core
}

func (n *localNotifications) of(ctx context.Context) storage.Notifications {
	return storage.Notifications{DB: n.core.env.Storage.Data, User: HistoryUser(ctx)}
}

func (n *localNotifications) Add(ctx context.Context, level, text string) (storage.Notification, error) {
	if !slices.Contains(NotificationLevels, level) {
		return storage.Notification{}, invalid("level %q: one of %s", level, strings.Join(NotificationLevels, ", "))
	}
	if strings.TrimSpace(text) == "" {
		return storage.Notification{}, invalid("a notification needs a text")
	}
	return n.of(ctx).Add(level, text, n.core.env.Now())
}

func (n *localNotifications) List(ctx context.Context, unread bool) ([]storage.Notification, error) {
	return n.of(ctx).List(unread)
}

func (n *localNotifications) Unread(ctx context.Context) (int, error) {
	return n.of(ctx).Unread()
}

func (n *localNotifications) Mark(ctx context.Context, pick NotificationsPick, read bool) (int, error) {
	ids, err := pick.ids()
	if err != nil {
		return 0, err
	}
	return n.of(ctx).Mark(ids, read)
}

func (n *localNotifications) Clear(ctx context.Context, pick NotificationsPick) (int, error) {
	ids, err := pick.ids()
	if err != nil {
		return 0, err
	}
	return n.of(ctx).Clear(ids)
}
