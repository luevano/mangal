package client

import (
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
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
