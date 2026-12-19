package util

import (
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
)

// Capitalize is s with its first letter upper case.
func Capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// Ago is how long before now t was, in its largest unit: "3m ago", "" for none.
func Ago(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	return i18n.T("tui.util.ago", map[string]string{"duration": display.ShortDuration(max(0, now.Sub(t)))})
}
