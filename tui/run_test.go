package tui

import (
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/tui/base"
)

// A flag's or the variable's run switches for the session and says why, never saves.
func TestSwitchInSession(t *testing.T) {
	t.Cleanup(func() { _ = config.Set(config.Connections.Key, []config.Conn{}) })
	if err := config.Set(config.Connections.Key, []config.Conn{{Address: "http://nas.lan", Name: "nas"}}); err != nil {
		t.Fatal(err)
	}
	next, notices := switchTo(remote.Target{Remote: "http://other.lan"}, base.SwitchMsg{Value: "nas", User: "kid"})
	if next.Remote != "nas" || next.User != "kid" || next.Local || len(notices) != 1 || !strings.Contains(notices[0], "this session") {
		t.Errorf("%+v %q", next, notices)
	}
	next, notices = switchTo(remote.Target{Local: true}, base.SwitchMsg{Value: config.LocalConnection})
	if next.Remote != "" || !next.Local || len(notices) != 1 {
		t.Errorf("%+v %q", next, notices)
	}
	if got := config.Connection.Get(); got != config.LocalConnection {
		t.Errorf("saved %q", got)
	}
}
