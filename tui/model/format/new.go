package format

import (
	"image/color"

	_list "charm.land/bubbles/v2/list"
	"charm.land/lipgloss/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/theme/style"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/help"
	"github.com/luevano/mangal/v5/tui/model/list"
)

func New(accentColor color.Color) *Model {
	list := list.New(
		2, 0,
		i18n.T("tui.format.item", nil), i18n.T("tui.format.items", nil),
		libmangal.FormatValues(),
		func(format libmangal.Format) _list.DefaultItem {
			return &item{format: format}
		},
	)
	list.SetAccentColor(accentColor)

	t := lipgloss.NewStyle().
		Background(accentColor).
		Padding(0, 1).
		Margin(0, 1, 1, 1).
		Render(i18n.T("tui.format.title", nil))
	// rendered here: at init the icons aren't configured yet
	sep = style.Bold.Warning.Padding(0, 1).Render(icon.Separator.Raw())

	h := help.New()
	h.ShowAll = true
	_keyMap := newKeyMap()
	// what's only the server's admin's isn't offered on a server
	if r := base.CurrentRemote; r != nil && !r.CanConfig() {
		_keyMap.setDownload.SetEnabled(false)
		_keyMap.setBoth.SetEnabled(false)
	}
	return &Model{
		list:  list,
		title: t,
		help:  h.View(_keyMap),
		// fits the formats
		size:   base.Size{Width: 24, Height: 12},
		keyMap: _keyMap,
	}
}
