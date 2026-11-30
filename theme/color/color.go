package color

import (
	"image/color"
	"sync/atomic"

	"charm.land/lipgloss/v2"
)

var (
	// Available as styles, too
	Accent     = lipgloss.Color("#EB5E28")
	Secondary  = LightDark(lipgloss.Color("#A49FA5"), lipgloss.Color("#777777"))
	Background = lipgloss.Color("#252422")
	Success    = LightDark(lipgloss.Color("#2E8B57"), lipgloss.Color("#7EC699"))
	Warning    = LightDark(lipgloss.Color("#A8790A"), lipgloss.Color("#EBCA89"))
	Error      = LightDark(lipgloss.Color("#C62828"), lipgloss.Color("#E05252"))
	Loading    = LightDark(lipgloss.Color("#6E6A6F"), lipgloss.Color("#A49FA5"))
	Viewport   = lipgloss.Color("#008080")

	// Available only as colors
	Bright = lipgloss.Color("#FEFEFE")

	// Publication status tags' backgrounds, the web's badge colors
	Releasing      = lipgloss.Color("#198754")
	Finished       = lipgloss.Color("#0D6EFD")
	Hiatus         = lipgloss.Color("#FFC107")
	Cancelled      = lipgloss.Color("#DC3545")
	NotYetReleased = lipgloss.Color("#6F42C1")

	// Metadata provider colors
	Provider     = lipgloss.Color("#f26f63")
	Anilist      = lipgloss.Color("#02A9FF") // #1E2630
	MyAnimeList  = lipgloss.Color("#2E51A2")
	Kitsu        = lipgloss.Color("#F75239") // #312631
	MangaUpdates = lipgloss.Color("#F28A2E") // no clear code available
	AnimePlanet  = lipgloss.Color("#A72A2D") // #1C3867 #2E4F83 #F69330 #E65448 #A72A2D // not exact
)

// light is false until SetDark says the terminal's background is light: dark is the
// default when it's unknown, as in lipgloss.
var light atomic.Bool

// fixed is a theme that isn't "auto": SetDark doesn't change it.
var fixed atomic.Bool

// SetDark sets whether the terminal's background is dark, for the LightDark colors. The
// TUI sets it from tea.BackgroundColorMsg, the CLI from lipgloss.HasDarkBackground. A
// "dark" or "light" theme (SetTheme) ignores it.
func SetDark(dark bool) {
	if !fixed.Load() {
		light.Store(!dark)
	}
}

// SetTheme is the config's theme: "dark" or "light" colors, else ("auto") the ones for the
// terminal's background, as SetDark sets it.
func SetTheme(theme string) {
	fixed.Store(theme == "dark" || theme == "light")
	if fixed.Load() {
		light.Store(theme == "light")
	}
}

// IsDark is whether the terminal's background is dark (the default).
func IsDark() bool {
	return !light.Load()
}

// LightDark is a color for each background, picked when it's rendered: the styles are
// package values made before the background is known.
func LightDark(onLight, onDark color.Color) color.Color {
	return adaptive{light: onLight, dark: onDark}
}

type adaptive struct {
	light, dark color.Color
}

// RGBA implements color.Color.
func (a adaptive) RGBA() (r, g, b, alpha uint32) {
	return lipgloss.LightDark(IsDark())(a.light, a.dark).RGBA()
}
