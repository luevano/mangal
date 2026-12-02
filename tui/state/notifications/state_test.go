package notifications

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/util"
)

func TestKeys(t *testing.T) {
	s := New().(*state)
	if keys := base.KeyCollisions(s.keyMap(), s.List.KeyMap.Browsing()...); len(keys) != 0 {
		t.Error(keys)
	}
	if bad := base.KeyInconsistencies(s.keyMap()); len(bad) != 0 {
		t.Error(bad)
	}
}

// y and Y mark the selected one read and unread, d deletes it, backspace clears all (asked)
func TestActions(t *testing.T) {
	ctx := core.WithHistoryUser(context.Background(), "u")
	data, err := storage.OpenData(filepath.Join(t.TempDir(), storage.FilenameData))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	kept := storage.Notifications{DB: data, User: "u"}
	for _, text := range []string{"Downloaded Berserk: 2 chapters", "Queued One Piece"} {
		if _, err := kept.Add(storage.CategoryDownload, storage.LevelInfo, text, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	c, err := core.New(ctx, core.Env{Storage: storage.Storage{Data: data}})
	if err != nil {
		t.Fatal(err)
	}
	old := base.Core
	t.Cleanup(func() { base.Core = old })
	base.Core = func() (*core.Core, error) { return c, nil }

	s := New().(*state)
	s.Resize(base.Size{Width: 100, Height: 30})
	run := func(msgs ...tea.Msg) {
		for len(msgs) != 0 {
			msg := msgs[0]
			msgs = append(msgs[1:], base.Drain(s.Update(ctx, msg))...)
		}
	}
	run(base.Drain(s.Init(ctx))...)
	if n := len(s.List.Items()); n != 2 {
		t.Fatalf("%d listed", n)
	}
	s.List.Select(0)
	if title := s.List.SelectedItem().(*item).Title(); title != "• Queued One Piece" {
		t.Errorf("newest first, unread: %q", title)
	}
	run(util.KeyPress("y"))
	if n, _ := kept.Unread(); n != 1 || s.List.Items()[0].(*item).Title() != "Queued One Piece" {
		t.Errorf("y: %d unread, %q", n, s.List.Items()[0].(*item).Title())
	}
	run(util.KeyPress("Y"))
	if n, _ := kept.Unread(); n != 2 {
		t.Errorf("Y: %d unread", n)
	}
	run(util.KeyPress("d"))
	if list, _ := kept.List(storage.NotificationsFilter{}); len(list) != 1 || len(s.List.Items()) != 1 {
		t.Errorf("d: %+v", list)
	}
	run(util.KeyPress("backspace"))
	if !s.Confirm.Active() || !strings.Contains(s.Confirm.View(), "Clear every notification") {
		t.Fatalf("no question:\n%s", s.Confirm.View())
	}
	run(util.KeyPress("y"))
	if list, _ := kept.List(storage.NotificationsFilter{}); len(list) != 0 || len(s.List.Items()) != 0 {
		t.Errorf("cleared: %+v", list)
	}
}

func TestServerTag(t *testing.T) {
	i := &item{n: storage.Notification{At: time.Unix(0, 0), Level: storage.LevelSuccess, Category: storage.CategoryWatch, Audience: storage.AudienceEveryone, Text: "Berserk: 2 new chapters"}}
	if d := i.Description(); !strings.Contains(d, "success · watch · server, for everyone · unread") {
		t.Errorf("description %q", d)
	}
	if !strings.Contains(i.FilterValue(), "watch") || !strings.Contains(i.FilterValue(), "everyone") {
		t.Errorf("filter value %q", i.FilterValue())
	}
}
