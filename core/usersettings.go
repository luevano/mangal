package core

import (
	"encoding/json"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
)

// SetUserSetting sets the user's value of the setting (its default's type); its default
// unsets it (it follows the default then).
func SetUserSetting(st storage.Storage, user string, s config.UserSetting, value any) error {
	var text *string
	if value != s.Default {
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		text = new(string(b))
	}
	return st.UserSettings(user).Set(s.Key, text)
}

// uiPrefPrefix keeps the frontends' own preferences of a user (the web UI's columns) apart
// from the user settings in the same table: no config key starts with it.
const uiPrefPrefix = "web."

// uiPref is the user's preference of a frontend (JSON), ok false when unset.
func uiPref(st storage.Storage, user, key string) (value string, ok bool, err error) {
	return st.UserSettings(user).Get(uiPrefPrefix + key)
}

// setUIPref sets the user's preference of a frontend (JSON), nil unsets it.
func setUIPref(st storage.Storage, user, key string, value *string) error {
	return st.UserSettings(user).Set(uiPrefPrefix+key, value)
}
