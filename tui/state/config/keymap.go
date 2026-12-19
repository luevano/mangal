package config

import (
	"charm.land/bubbles/v2/key"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/util"
)

type keyMap struct {
	expandAll,
	change,
	reset,
	save,
	cancel,
	add,
	editEntry,
	remove,
	up,
	down,
	close,
	history,
	undo key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		expandAll: base.KeyExpandAll,
		change:    base.KeyChange,
		reset:     base.KeyReset,
		save:      util.Bind(i18n.T("tui.config.key_save", nil), "enter"),
		cancel:    util.Bind(i18n.T("tui.config.key_cancel", nil), "esc"),
		add:       base.KeyAdd,
		editEntry: util.BindNamedKey("enter/e", i18n.T("tui.config.key_edit", nil), "enter", "e"),
		remove:    base.KeyRemove,
		up:        base.KeyUp,
		down:      base.KeyDown,
		close:     util.Bind(i18n.T("tui.config.key_done", nil), "esc"),
		history:   base.KeySettingsHistory,
		undo:      base.KeyUndo,
	}
}
