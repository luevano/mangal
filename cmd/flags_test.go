package cmd

import (
	"fmt"
	"testing"
)

// a flag's shorthand clashing with an inherited one (the global -v) panics as the command
// starts, which calling the command directly in a test never shows
func TestNoShorthandClash(t *testing.T) {
	for _, c := range runnable(rootCmd) {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: %s", c.CommandPath(), fmt.Sprint(r))
				}
			}()
			c.InheritedFlags()
			c.Flags()
		}()
	}
}
