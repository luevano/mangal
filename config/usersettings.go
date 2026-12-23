package config

// StoredUser is where a user setting is: each user's own, in the data database.
const StoredUser = "user"

// UserSetting is a setting each user has their own of, stored per user in the data database
// (storage.UserSettings): not in mangal.toml nor among the server's settings, no environment
// variable. A user sees and changes only theirs.
type UserSetting struct {
	Key string
	// Default is a bool, or a string for a text setting.
	Default     any
	Description string
	// Perm is the permission it needs (core.Scope*): without it the user can't change it,
	// and losing it resets theirs to the default.
	Perm string
	// Check validates a text setting's value.
	Check func(string) error
}

// permProgress is core.ScopeProgress: recording your reads.
const permProgress = "progress"

// DeviceZone is display.user_timezone's value for the viewer's own device zone, whatever
// display.timezone says.
const DeviceZone = "device"

var (
	UserReadLocal   = UserSetting{"read.history.local", true, "Save your reads in your read history.", permProgress, nil}
	UserReadAnilist = UserSetting{"read.history.anilist", true,
		"Sync your reading progress to AniList, for the mangas you track there (if you're logged in).", permProgress, nil}
	UserReadKitsu = UserSetting{"read.history.kitsu", true,
		"Sync your reading progress to Kitsu, for the mangas you track there (if you're logged in).", permProgress, nil}
	UserReadMyAnimeList = UserSetting{"read.history.myanimelist", true,
		"Sync your reading progress to MyAnimeList, for the mangas you track there (if you're logged in).", permProgress, nil}
	UserReadMangaUpdates = UserSetting{"read.history.mangaupdates", true,
		"Sync your reading progress to MangaUpdates, for the mangas you track there (if you're logged in).", permProgress, nil}
	UserReadAnilistOnDownload = UserSetting{"read.history.anilist_on_download", false,
		"Set your AniList reading progress when you download chapters too, as if read (tracked mangas, if you're logged in; never lowers it).", permProgress, nil}
	UserReadFromTrackers = UserSetting{"read.from_trackers", false,
		"Mark read, on a schedule (jobs.trackers), what your trackers say you read of the library mangas you track there. Nothing is marked unread or sent back.", permProgress, nil}
	UserTimezone = UserSetting{"display.user_timezone", "",
		"Your own time zone for every time shown (an IANA name like America/Mexico_City or UTC), over display.timezone; device for your device's own zone. Empty follows display.timezone.",
		"read", func(s string) error {
			if s == DeviceZone {
				return nil
			}
			return ValidateTimezone(s)
		}}
)

// UserSettings are every user setting.
var UserSettings = []UserSetting{UserTimezone, UserReadAnilist, UserReadAnilistOnDownload, UserReadFromTrackers, UserReadKitsu, UserReadLocal, UserReadMangaUpdates, UserReadMyAnimeList}

// UserSettingOf is the user setting with the key, false when it isn't one.
func UserSettingOf(key string) (UserSetting, bool) {
	for _, s := range UserSettings {
		if s.Key == key {
			return s, true
		}
	}
	return UserSetting{}, false
}
