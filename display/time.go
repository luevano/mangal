// Package display is how the CLI and the TUI show the app's data to people: labels,
// lines and times. The packages under core never import it: they return data.
package display

import (
	"sync/atomic"
	"time"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
)

// zone is where Time shows times, nil until known.
var zone atomic.Pointer[time.Location]

// UseZone makes the TUI and CLI show times in the IANA zone (a server's
// DisplayTimezone, remote.Client.Timezone), "" or an unknown one in this machine's.
func UseZone(name string) {
	loc, err := time.LoadLocation(name)
	if err != nil || name == "" {
		loc = time.Local
	}
	zone.Store(loc)
}

// ResetZone makes Time read this machine's setting again (back on local).
func ResetZone() { zone.Store(nil) }

// Time is t in the zone the TUI and CLI show times in: UseZone's, else this machine's
// user's client.DisplayTimezone (read once).
func Time(t time.Time) time.Time {
	loc := zone.Load()
	if loc == nil {
		user, _ := core.LocalUser()
		UseZone(client.DisplayTimezone(user))
		loc = zone.Load()
	}
	return t.In(loc)
}
