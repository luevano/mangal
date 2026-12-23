package cache

import (
	"strings"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
)

const CacheDBNameMangal = storage.OwnerMangal

const (
	BucketNameSearchHistory = storage.BucketSearchHistory
)

const (
	MangasSearchHistory  = "mangas"
	AnilistSearchHistory = "anilist"
)

// searchKeys are the search history's keys, each user's own (Searches).
var searchKeys = []string{MangasSearchHistory, AnilistSearchHistory, FillProviders}

// LocalUser is the user mangal on this machine is without a login (auth.user, else the
// first admin, else storage.DefaultUser).
func LocalUser() (string, error) {
	if user := config.Auth.User.Get(); user != "" {
		return user, nil
	}
	st, err := Storage()
	if err != nil {
		return "", err
	}
	return LocalUserOf(st)
}

// LocalUserOf is LocalUser over the databases st.
func LocalUserOf(st storage.Storage) (string, error) {
	if user := config.Auth.User.Get(); user != "" {
		return user, nil
	}
	admin, err := st.Users().FirstAdmin()
	if err != nil || admin == "" {
		return storage.DefaultUser, err
	}
	return admin, nil
}

// ClaimUserData moves what's a user's in the databases st (the search history, the logins:
// who's logged in, the logouts) from before 5.28 (nobody's) to the user's, or, with from
// set, from one user to another (a rename).
func ClaimUserData(st storage.Storage, from, user string) error {
	for _, set := range []struct {
		db, bucket string
		keys       []string
	}{
		{CacheDBNameMangal, BucketNameSearchHistory, searchKeys},
		{CacheDBNameMangalAuth, BucketNameAuthHistory, authKeys},
	} {
		store, err := StoreOf(st, set.db, set.bucket)
		if err != nil {
			return err
		}
		for _, key := range set.keys {
			old := key
			if from != "" {
				old = from + "/" + key
			}
			var v any
			switch {
			case key == FillProviders:
				v = new([]string)
			case set.bucket == BucketNameAuthHistory && strings.HasSuffix(key, "/logged_out"):
				v = new(bool)
			case set.bucket == BucketNameAuthHistory && strings.HasSuffix(key, scoreFormat):
				v = new(string)
			case set.bucket == BucketNameAuthHistory:
				v = new(UserHistory)
			default:
				v = new(Records)
			}
			found, err := store.Get(old, v)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			if err := store.Set(user+"/"+key, v); err != nil {
				return err
			}
			if err := store.Delete(old); err != nil {
				return err
			}
		}
	}
	return nil
}

// Searches are the local user's search histories in the databases st (SearchesOf).
type Searches struct {
	st   storage.Storage
	user string
	err  error
}

// SearchesOf are the local user's search histories in st.
func SearchesOf(st storage.Storage) Searches { return Searches{st: st} }

// SearchesOfUser are the user's search histories in st.
func SearchesOfUser(st storage.Storage, user string) Searches { return Searches{st: st, user: user} }

// SearchesFrom is SearchesOf, failing with err when it's set.
func SearchesFrom(st storage.Storage, err error) Searches { return Searches{st: st, err: err} }

func (s Searches) key(key string) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	if s.user != "" {
		return s.user + "/" + key, nil
	}
	user, err := LocalUserOf(s.st)
	return user + "/" + key, err
}

func (s Searches) get(key string, v any) (bool, error) {
	k, err := s.key(key)
	if err != nil {
		return false, err
	}
	store, err := StoreOf(s.st, CacheDBNameMangal, BucketNameSearchHistory)
	if err != nil {
		return false, err
	}
	return store.Get(k, v)
}

func (s Searches) set(key string, v any) error {
	k, err := s.key(key)
	if err != nil {
		return err
	}
	store, err := StoreOf(s.st, CacheDBNameMangal, BucketNameSearchHistory)
	if err != nil {
		return err
	}
	return store.Set(k, v)
}

// SetMangas stores the manga search history records.
func (s Searches) SetMangas(records Records) error { return s.set(MangasSearchHistory, records) }

// Mangas populates records from the manga search history.
func (s Searches) Mangas(records *Records) (bool, error) { return s.get(MangasSearchHistory, records) }

// SetAnilist stores the AniList search history records.
func (s Searches) SetAnilist(records Records) error { return s.set(AnilistSearchHistory, records) }

// Anilist populates records from the AniList search history.
func (s Searches) Anilist(records *Records) (bool, error) {
	return s.get(AnilistSearchHistory, records)
}

// FillProviders is the key of the providers a fill searched last (the TUI's choice).
const FillProviders = "fill-providers"

// SetFillProviders stores the provider ids a fill searched.
func (s Searches) SetFillProviders(ids []string) error { return s.set(FillProviders, ids) }

// FillProviders reads the provider ids a fill searched last, false when there are none.
func (s Searches) FillProviders(ids *[]string) (bool, error) { return s.get(FillProviders, ids) }
