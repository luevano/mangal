package config

import (
	"strings"

	mconfig "github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
)

// effect is when a change of a key applies, most apply at once: they're read when used.
type effect int

const (
	applyNow effect = iota
	// the providers keep the options they were loaded with
	applyReload
	// read once at startup
	applyRestart
	// captured by the chapter lists when they open
	applyNewScreens
	applyCLI
	applyIcons
	applyTheme
)

// effects by key, or by prefix for the ones ending in a dot.
var effects = []struct {
	key    string
	effect effect
}{
	{"icons", applyIcons},
	{"theme", applyTheme},
	{"tui.skip_home", applyRestart},
	{"tui.chapter.", applyNewScreens},
	{"cli.", applyCLI},
}

func effectOf(key string) effect {
	switch mconfig.Applies(key) {
	case "restart":
		return applyRestart
	case "reload":
		return applyReload
	}
	for _, e := range effects {
		if key == e.key || (strings.HasSuffix(e.key, ".") && strings.HasPrefix(key, e.key)) {
			return e.effect
		}
	}
	return applyNow
}

func (e effect) hint() string {
	switch e {
	case applyReload:
		return i18n.T("tui.config.applies_reload", nil)
	case applyRestart:
		return i18n.T("tui.config.applies_restart", nil)
	case applyNewScreens:
		return i18n.T("tui.config.applies_new_screens", nil)
	case applyCLI:
		return i18n.T("tui.config.applies_cli", nil)
	case applyIcons:
		return i18n.T("tui.config.applies_icons", nil)
	case applyTheme:
		return i18n.T("tui.config.applies_theme", nil)
	default:
		return ""
	}
}
