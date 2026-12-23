package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// LocalUser is the user mangal on this machine is without a login (auth.user, else the
// first admin, else storage.DefaultUser) in c's databases.
func (c *Core) LocalUser() (string, error) { return cache.LocalUserOf(c.env.Storage) }

// LocalUser is Default's LocalUser.
func LocalUser() (string, error) {
	c, err := Default()
	if err != nil {
		return "", err
	}
	return c.LocalUser()
}

// Searches are the local user's search histories in c's databases.
func (c *Core) Searches() cache.Searches { return cache.SearchesOf(c.env.Storage) }

// EnsureUsers makes sure everything recorded has a user: the user "mangal" when there's
// none, and the history and search history of before 5.28 given to the local user. The
// notice says what changed, empty if nothing did.
func (c *Core) EnsureUsers() (string, error) {
	st := c.env.Storage
	made, err := st.Users().EnsureOne()
	if err != nil {
		return "", err
	}
	user, err := cache.LocalUserOf(st)
	if err != nil {
		return "", err
	}
	claimed, err := st.Users().ClaimHistory(user)
	if err != nil {
		return "", err
	}
	if err := cache.ClaimUserData(st, "", user); err != nil {
		return "", err
	}
	seeded, err := seedTracking(st)
	if err != nil {
		return "", err
	}
	var notice string
	if made {
		notice = fmt.Sprintf("Added the user %q, an admin without a password: mangal on this machine is them. A password lets them log into the web UI; the users can rename them.", storage.DefaultUser)
	}
	if claimed > 0 {
		notice += fmt.Sprintf(" The read history so far is %s's now.", user)
	}
	if seeded > 0 {
		notice += " Reading progress syncs only for tracked mangas now: the ones read so far are tracked on the trackers read.history turns on, each manga's tracking changes it."
	}
	return strings.TrimSpace(notice), nil
}

// seedTracking tracks the mangas read so far on the trackers each user's read.history
// turns on, once (storage.SeedTracking): they synced before tracking was per manga. Not in
// incognito, whose settings are off for the run only.
func seedTracking(st storage.Storage) (int, error) {
	if config.Incognito {
		return 0, nil
	}
	// not on MangaUpdates, a tracker since: nothing of anyone's starts syncing there
	return st.SeedTracking(func(user string) []metadata.IDCode {
		return slices.DeleteFunc(client.EnabledTrackers(user), func(c metadata.IDCode) bool { return c == metadata.IDCodeMangaUpdates })
	})
}
