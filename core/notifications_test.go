package core

import (
	"context"
	"errors"
	"testing"
)

func TestNotifications(t *testing.T) {
	c, _ := testCore(t)
	ana, bob := WithHistoryUser(context.Background(), "ana"), WithHistoryUser(context.Background(), "bob")
	n := c.Notifications
	if _, err := n.Add(ana, "loud", "x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a made-up level: %v", err)
	}
	if _, err := n.Add(ana, "info", " "); !errors.Is(err, ErrInvalid) {
		t.Errorf("no text: %v", err)
	}
	added, err := n.Add(ana, "error", "Downloaded nothing")
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := n.List(bob, false); len(list) != 0 {
		t.Errorf("bob sees ana's: %+v", list)
	}
	// an empty pick is never all of them
	if _, err := n.Clear(ana, NotificationsPick{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty pick: %v", err)
	}
	if k, _ := n.Clear(bob, NotificationsPick{All: true}); k != 0 {
		t.Errorf("bob cleared %d", k)
	}
	if k, _ := n.Mark(ana, NotificationsPick{IDs: []int64{added.ID}}, true); k != 1 {
		t.Errorf("marked %d", k)
	}
	if u, _ := n.Unread(ana); u != 0 {
		t.Errorf("unread %d", u)
	}
	if list, _ := n.List(ana, false); len(list) != 1 || !list[0].Read || list[0].Text != "Downloaded nothing" {
		t.Errorf("list %+v", list)
	}
}
