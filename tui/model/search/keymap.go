package search

import (
	"charm.land/bubbles/v2/key"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/util"
)

func newKeyMap() keyMap {
	return keyMap{
		confirm: util.Bind(i18n.T("tui.key.confirm", nil), "enter"),
		cancel:  util.Bind(i18n.T("tui.key.cancel", nil), "esc"),
	}
}

type keyMap struct {
	confirm,
	cancel key.Binding
}
