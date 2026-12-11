package client

import (
	"sync/atomic"
	"time"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/util/cache"
)

// DisplayTimezone is the IANA zone the user's times are shown in: their
// display.user_timezone, else display.timezone; "" for the viewer's own device zone.
func DisplayTimezone(user string) string {
	v, _, err := UserSettingValue(user, config.UserTimezone)
	if err != nil {
		log.Warn("%s", err)
	}
	switch zone, _ := v.(string); zone {
	case "":
		return config.Display.Timezone.Get()
	case config.DeviceZone:
		return ""
	default:
		return zone
	}
}

// displayZone is where DisplayTime shows times, nil until known.
var displayZone atomic.Pointer[time.Location]

// UseDisplayZone makes the TUI and CLI show times in the IANA zone (a server's
// DisplayTimezone), "" or an unknown one in this machine's.
func UseDisplayZone(name string) {
	loc, err := time.LoadLocation(name)
	if err != nil || name == "" {
		loc = time.Local
	}
	displayZone.Store(loc)
}

// ResetDisplayZone makes DisplayTime read this machine's setting again (back on local).
func ResetDisplayZone() { displayZone.Store(nil) }

// DisplayTime is t in the zone the TUI and CLI show times in: UseDisplayZone's, else this
// machine's user's DisplayTimezone (read once).
func DisplayTime(t time.Time) time.Time {
	loc := displayZone.Load()
	if loc == nil {
		user, _ := cache.LocalUser()
		UseDisplayZone(DisplayTimezone(user))
		loc = displayZone.Load()
	}
	return t.In(loc)
}
