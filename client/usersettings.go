package client

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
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
	st, err := Stores()
	if err != nil {
		return s.Default, false, err
	}
	return UserSettingOf(st, user, s)
}

// UserSettingOf is UserSettingValue in the databases st.
func UserSettingOf(st storage.Storage, user string, s config.UserSetting) (value any, set bool, err error) {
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
