package viewport

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ help.KeyMap = (*KeyMap)(nil)

func newKeyMap(vieportKeyMap *viewport.KeyMap) KeyMap {
	return KeyMap{
		Viewport: vieportKeyMap,
		Copy:     util.Bind(i18n.T("tui.key.copy_content", nil), "c"),
		GoTop:    util.BindNamedKey("g/home", i18n.T("tui.key.go_to_start", nil), "g", "home"),
		GoBottom: util.BindNamedKey("G/end", i18n.T("tui.key.go_to_end", nil), "G", "end"),
		Back:     util.Bind(i18n.T("tui.key.close", nil), "esc"),
	}
}

// KeyMap implements help.KeyMap.
type KeyMap struct {
	// Viewport is the original viewport KeyMap
	Viewport *viewport.KeyMap

	Copy,
	GoTop,
	GoBottom,
	Back key.Binding
}

// ShortHelp implements help.keyMap.
func (k KeyMap) ShortHelp() []key.Binding {
	return append(k.back(), k.Copy, k.Viewport.Up, k.Viewport.Down)
}

// back is Back, none when a screen's viewport leaves esc to the screen.
func (k KeyMap) back() []key.Binding {
	if !k.Back.Enabled() {
		return nil
	}
	return []key.Binding{k.Back}
}

// FullHelp implements help.keyMap.
func (k KeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		append(k.back(), k.Copy),
		{
			k.Viewport.Up,
			k.Viewport.Down,
		},
		{
			k.GoTop,
			k.GoBottom,
		},
		{
			k.Viewport.HalfPageUp,
			k.Viewport.HalfPageDown,
		},
		{
			k.Viewport.PageUp,
			k.Viewport.PageDown,
		},
	}
}
