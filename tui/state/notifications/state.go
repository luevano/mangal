// Package notifications is the user's notifications, newest first: the results of what they
// did and the server's (core keeps them, in this machine's data or the server's).
package notifications

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/util/sanitize"
)

const when = "2006-01-02 15:04:05"

type item struct{ n storage.Notification }

// FilterValue has the category and the audience too: / filters by them ("health",
// "managers", "yours").
func (i *item) FilterValue() string {
	return i.n.Text + " " + i.n.Category + " " + i.n.Audience
}

func (i *item) Title() string {
	text, _, _ := strings.Cut(sanitize.Text(i.n.Text), "\n")
	if !i.n.Read {
		return "• " + text
	}
	return text
}

func (i *item) Description() string {
	read := i18n.T("tui.notifications.unread", nil)
	if i.n.Read {
		read = i18n.T("tui.notifications.read", nil)
	}
	from := i.n.Audience
	if from != storage.AudienceYours {
		from = i18n.T("tui.notifications.server_for", map[string]string{"audience": from})
	}
	category := i.n.Category
	if about := i.n.About(); about != "" {
		category += ": " + about
	}
	return fmt.Sprintf("%s · %s · %s · %s · %s", display.Time(i.n.At).Format(when), i.n.Level, category, from, read)
}

type state struct {
	list.Screen
	keys keyMap
}

type keyMap struct {
	open, read, unread, remove, clearAll key.Binding
}

type loadedMsg []_list.Item

// changedMsg is a change done: reload.
type changedMsg struct{}

// New is the notifications.
func New() base.State {
	s := &state{keys: keyMap{
		open:     util.Bind(i18n.T("tui.notifications.key_full_text", nil), "enter"),
		read:     base.KeyMarkRead,
		unread:   base.KeyMarkUnread,
		remove:   base.KeyDelete,
		clearAll: base.KeyClearAll,
	}}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.notifications.items", 1, nil), i18n.N("tui.notifications.items", 2, nil), []*item{}, func(i *item) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = confirm.NewDialog(40, color.Warning)
	return s
}

func (s *state) keyMap() help.KeyMap {
	return util.KeyMap{Short: []key.Binding{s.keys.open, s.keys.read, s.keys.unread, s.keys.remove, s.keys.clearAll}}
}

func (s *state) Key() string       { return "notifications" }
func (s *state) Title() base.Title { return base.Title{Text: i18n.T("tui.notifications.title", nil)} }
func (s *state) Subtitle() string {
	return i18n.T("tui.notifications.subtitle", map[string]string{"kept": strconv.Itoa(storage.NotificationsKept)})
}

func (s *state) Init(ctx context.Context) tea.Cmd { return s.reload(ctx) }

func notifications() (core.Notifications, error) {
	c, err := base.Services()
	if err != nil {
		return nil, err
	}
	return c.Notifications, nil
}

func (s *state) reload(ctx context.Context) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (loadedMsg, error) {
		n, err := notifications()
		if err != nil {
			return nil, err
		}
		list, err := n.List(ctx, storage.NotificationsFilter{})
		if err != nil {
			return nil, err
		}
		items := make(loadedMsg, len(list))
		for i, x := range list {
			items[i] = &item{n: x}
		}
		return items, nil
	}, func(items loadedMsg) tea.Msg { return items })
}

// change does f on the notifications, then reloads.
func (s *state) change(ctx context.Context, f func(context.Context, core.Notifications) error) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (changedMsg, error) {
		n, err := notifications()
		if err != nil {
			return changedMsg{}, err
		}
		return changedMsg{}, f(ctx, n)
	}, func(msg changedMsg) tea.Msg { return msg })
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case loadedMsg:
		return s.List.SetItemsKeep(msg)
	case changedMsg, base.RestoredMsg:
		return s.reload(ctx)
	case base.DBChangedMsg:
		if msg.Has(storage.RevNotifications) {
			return s.reload(ctx)
		}
		return nil
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		if key.Matches(msg, s.keys.clearAll) {
			if len(s.List.Items()) == 0 {
				return base.Notify(i18n.T("tui.notifications.empty", nil))
			}
			s.Confirm.AskDelete(i18n.T("plan.verb.clear", nil), i18n.T("tui.notifications.ask_clear", nil), s.View(), s.change(ctx, func(ctx context.Context, n core.Notifications) error {
				_, err := n.Clear(ctx, core.NotificationsPick{All: true})
				return err
			}))
			return nil
		}
		i, ok := s.List.SelectedItem().(*item)
		if !ok {
			break
		}
		pick := core.NotificationsPick{IDs: []int64{i.n.ID}}
		switch {
		case key.Matches(msg, s.keys.open):
			return base.Viewport(display.Time(i.n.At).Format(when)+" "+i.n.Level, sanitize.Text(i.n.Text), color.Viewport)
		case key.Matches(msg, s.keys.read), key.Matches(msg, s.keys.unread):
			read := key.Matches(msg, s.keys.read)
			return s.change(ctx, func(ctx context.Context, n core.Notifications) error {
				_, err := n.Mark(ctx, pick, read)
				return err
			})
		case key.Matches(msg, s.keys.remove):
			return s.change(ctx, func(ctx context.Context, n core.Notifications) error {
				_, err := n.Clear(ctx, pick)
				return err
			})
		}
	}
	return s.List.Update(msg)
}
