package config

// StoredUser is where a user setting is: each user's own, in the data database.
const StoredUser = "user"

// UserSetting is a setting each user has their own of, stored per user in the data database
// (storage.UserSettings): not in mangal.toml nor among the server's settings, no environment
// variable. A user sees and changes only theirs.
type UserSetting struct {
	Key         string
	Default     bool
	Description string
}

var (
	UserReadLocal   = UserSetting{"read.history.local", true, "Save your reads in your read history."}
	UserReadAnilist = UserSetting{"read.history.anilist", true,
		"Sync your reading progress to AniList, for the mangas you track there (if you're logged in)."}
	UserReadKitsu = UserSetting{"read.history.kitsu", true,
		"Sync your reading progress to Kitsu, for the mangas you track there (if you're logged in)."}
	UserReadMyAnimeList = UserSetting{"read.history.myanimelist", true,
		"Sync your reading progress to MyAnimeList, for the mangas you track there (if you're logged in)."}
	UserReadAnilistOnDownload = UserSetting{"read.history.anilist_on_download", false,
		"Set your AniList reading progress when you download chapters too, as if read (tracked mangas, if you're logged in; never lowers it)."}
)

// UserSettings are every user setting.
var UserSettings = []UserSetting{UserReadAnilist, UserReadAnilistOnDownload, UserReadKitsu, UserReadLocal, UserReadMyAnimeList}

// UserSettingOf is the user setting with the key, false when it isn't one.
func UserSettingOf(key string) (UserSetting, bool) {
	for _, s := range UserSettings {
		if s.Key == key {
			return s, true
		}
	}
	return UserSetting{}, false
}
