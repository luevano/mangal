package storage

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// userSettingsTable: each user's own settings (values as JSON text, as settings'). The old
// server-wide read.history.* settings become every user's own, starting from their value
// (or their default then, which differs from the new one for kitsu and myanimelist); with
// no users yet they go to nobody, claimed with the history (ClaimHistory).
const userSettingsTable = `CREATE TABLE user_settings (
	user    TEXT NOT NULL,
	key     TEXT NOT NULL,
	value   TEXT NOT NULL,
	updated INTEGER NOT NULL,
	PRIMARY KEY (user, key)
) WITHOUT ROWID;
WITH old (key, value) AS (VALUES ('read.history.anilist', 'true'), ('read.history.local', 'true'), ('read.history.kitsu', 'false'),
	('read.history.myanimelist', 'false'), ('read.history.anilist_on_download', 'false')),
	users (name) AS (SELECT name FROM serve_users UNION ALL SELECT '' WHERE NOT EXISTS (SELECT 1 FROM serve_users))
INSERT INTO user_settings (user, key, value, updated)
	SELECT users.name, old.key, coalesce((SELECT value FROM settings WHERE key = old.key), old.value), CAST(strftime('%s', 'now') AS INTEGER) FROM users, old;
DELETE FROM settings WHERE key LIKE 'read.history.%'`

// UserSettings are a user's own settings, values as text (mangal stores JSON).
type UserSettings struct {
	DB   *DB
	User string
}

// UserSettings are the user's own settings.
func (s Storage) UserSettings(user string) UserSettings {
	return UserSettings{DB: s.Data, User: user}
}

// Get is the key's value, ok false when the user didn't set it.
func (u UserSettings) Get(key string) (value string, ok bool, err error) {
	err = u.DB.QueryRow(`SELECT value FROM user_settings WHERE user = ? AND key = ?`, u.User, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("setting %s of %q: %w", key, u.User, err)
	}
	return value, true, nil
}

// Set sets the key's value, nil unsets it (the default then).
func (u UserSettings) Set(key string, value *string) error {
	u.DB.touch()
	var err error
	if value == nil {
		_, err = u.DB.Exec(`DELETE FROM user_settings WHERE user = ? AND key = ?`, u.User, key)
	} else {
		_, err = u.DB.Exec(`INSERT INTO user_settings (user, key, value, updated) VALUES (?, ?, ?, ?)
ON CONFLICT (user, key) DO UPDATE SET value = excluded.value, updated = excluded.updated`, u.User, key, *value, unix(time.Now()))
	}
	if err != nil {
		return fmt.Errorf("set %s of %q: %w", key, u.User, err)
	}
	return nil
}
