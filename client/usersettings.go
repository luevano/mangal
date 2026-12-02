package client

import (
	"encoding/json"
	"fmt"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/util/cache"
)

// UserSetting is the user's value of the setting: theirs when set, else its default. Off
// for the whole run in incognito; a value that can't be read is the default (logged).
func UserSetting(user string, s config.UserSetting) bool {
	if config.Incognito {
		return false
	}
	v, _, err := UserSettingValue(user, s)
	if err != nil {
		log.Warn("%s", err)
	}
	return v
}

// UserSettingValue is the user's value of the setting, set false when it's the default.
func UserSettingValue(user string, s config.UserSetting) (value, set bool, err error) {
	st, err := cache.Storage()
	if err != nil {
		return s.Default, false, err
	}
	text, ok, err := st.UserSettings(user).Get(s.Key)
	if err != nil || !ok {
		return s.Default, false, err
	}
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return s.Default, false, fmt.Errorf("%s of %q: %q isn't a bool", s.Key, user, text)
	}
	return value, true, nil
}

// SetUserSetting sets the user's value of the setting; its default unsets it (it follows
// the default then).
func SetUserSetting(user string, s config.UserSetting, value bool) error {
	st, err := cache.Storage()
	if err != nil {
		return err
	}
	var text *string
	if value != s.Default {
		text = new(fmt.Sprint(value))
	}
	return st.UserSettings(user).Set(s.Key, text)
}
