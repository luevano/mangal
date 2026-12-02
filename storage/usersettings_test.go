package storage

import (
	"path/filepath"
	"testing"
)

// the old server-wide read.history settings become each user's, from their values (the old
// defaults when unset); with no users, nobody's until claimed
func TestMigrateUserSettings(t *testing.T) {
	for _, users := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), FilenameData)
		old, err := Open(path, dataMigrations[:len(dataMigrations)-2])
		if err != nil {
			t.Fatal(err)
		}
		stmts := []string{`INSERT INTO settings (key, value, updated) VALUES ('read.history.anilist', 'false', 1), ('read.history.myanimelist', 'true', 1), ('download.format', '"cbz"', 1)`}
		if users {
			stmts = append(stmts, `INSERT INTO serve_users (name, hash, perms, created) VALUES ('david', '', 'admin', 1), ('ana', '', 'read', 2)`)
		}
		for _, stmt := range stmts {
			if _, err := old.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
		old.Close()
		data, err := OpenData(path)
		if err != nil {
			t.Fatal(err)
		}
		st := Storage{Data: data}
		want := map[string]string{"read.history.anilist": "false", "read.history.myanimelist": "true", "read.history.kitsu": "false",
			"read.history.local": "true", "read.history.anilist_on_download": "false"}
		names := []string{"david", "ana"}
		if !users {
			names = []string{""}
		}
		for _, user := range names {
			for key, value := range want {
				if got, ok, err := st.UserSettings(user).Get(key); err != nil || !ok || got != value {
					t.Errorf("users %t: %q %s = %q %t %v, want %s", users, user, key, got, ok, err, value)
				}
			}
		}
		var left int
		if err := data.QueryRow(`SELECT count(*) FROM settings WHERE key LIKE 'read.history.%'`).Scan(&left); err != nil || left != 0 {
			t.Errorf("server-wide left: %d %v", left, err)
		}
		if !users {
			if _, err := st.Users().ClaimHistory("david"); err != nil {
				t.Fatal(err)
			}
			if got, ok, _ := st.UserSettings("david").Get("read.history.anilist"); !ok || got != "false" {
				t.Errorf("claimed: %q %t", got, ok)
			}
		}
		if err := st.UserSettings("ana").Set("read.history.local", nil); err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := st.UserSettings("ana").Get("read.history.local"); ok {
			t.Error("unset kept")
		}
		data.Close()
	}
}
