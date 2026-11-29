package color

import "testing"

func TestSetTheme(t *testing.T) {
	t.Cleanup(func() { SetTheme("auto"); SetDark(true) })
	SetDark(false)
	if IsDark() {
		t.Error("auto: a light background detected, still dark")
	}
	if Success.(adaptive).dark == Success.(adaptive).light {
		t.Error("success isn't adaptive")
	}
	SetTheme("dark")
	SetDark(false)
	if !IsDark() {
		t.Error("dark theme: changed by the detection")
	}
	SetTheme("light")
	if IsDark() {
		t.Error("light theme: dark")
	}
	SetTheme("auto")
	SetDark(true)
	if !IsDark() {
		t.Error("auto again: detection ignored")
	}
}
