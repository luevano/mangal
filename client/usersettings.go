package client

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/util/cache"
)

// UserSetting is the user's value of the bool setting: theirs when set, else its default. Off
// for the whole run in incognito; a value that can't be read is the default (logged).
func UserSetting(user string, s config.UserSetting) bool {
	if config.Incognito {
		return false
	}
	v, _, err := UserSettingValue(user, s)
	if err != nil {
		log.Warn("%s", err)
	}
	b, _ := v.(bool)
	return b
}

// UserSettingValue is the user's value of the setting (its default's type), set false when
// it's the default.
func UserSettingValue(user string, s config.UserSetting) (value any, set bool, err error) {
	st, err := cache.Storage()
	if err != nil {
		return s.Default, false, err
	}
	text, ok, err := st.UserSettings(user).Get(s.Key)
	if err != nil || !ok {
		return s.Default, false, err
	}
	v := reflect.New(reflect.TypeOf(s.Default))
	if err := json.Unmarshal([]byte(text), v.Interface()); err != nil {
		return s.Default, false, fmt.Errorf("%s of %q: %q isn't a %T", s.Key, user, text, s.Default)
	}
	return v.Elem().Interface(), true, nil
}

// SetUserSetting sets the user's value of the setting (its default's type); its default
// unsets it (it follows the default then).
func SetUserSetting(user string, s config.UserSetting, value any) error {
	st, err := cache.Storage()
	if err != nil {
		return err
	}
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

// UIPref is the user's preference of a frontend (JSON), ok false when unset.
func UIPref(user, key string) (value string, ok bool, err error) {
	st, err := cache.Storage()
	if err != nil {
		return "", false, err
	}
	return st.UserSettings(user).Get(uiPrefPrefix + key)
}

// SetUIPref sets the user's preference of a frontend (JSON), nil unsets it.
func SetUIPref(user, key string, value *string) error {
	st, err := cache.Storage()
	if err != nil {
		return err
	}
	return st.UserSettings(user).Set(uiPrefPrefix+key, value)
}
