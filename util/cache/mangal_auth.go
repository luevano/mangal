package cache

import (
	"github.com/philippgille/gokv"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/kitsu"
	"github.com/luevano/libmangal/metadata/mangaupdates"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/storage/legacy"
	"golang.org/x/oauth2"
)

const CacheDBNameMangalAuth = storage.OwnerMangalAuth

const (
	BucketNameAuthHistory         = storage.BucketAuthHistory
	BucketNameAnilistAuthData     = legacy.BucketAnilistAuth
	BucketNameMyAnimeListAuthData = legacy.BucketMyAnimeListAuth
)

const (
	AnilistAuthHistory     = "anilist"
	MyAnimeListAuthHistory = "myanimelist"
)

// Auth is the logins and secrets (tokens, API clients, webhooks) saved in the databases
// st: the ones core hands the metadata clients, the process's (Storage) elsewhere.
type Auth struct {
	st  storage.Storage
	err error
}

// AuthOf is the logins and secrets of the databases st.
func AuthOf(st storage.Storage) Auth { return Auth{st: st} }

// AuthFrom is AuthOf st, or with err an Auth whose every call fails with it (the
// databases couldn't be had).
func AuthFrom(st storage.Storage, err error) Auth { return Auth{st: st, err: err} }

func (a Auth) store(dbName, bucketName string) (gokv.Store, error) {
	if a.err != nil {
		return nil, a.err
	}
	return StoreOf(a.st, dbName, bucketName)
}

func (a Auth) get(dbName, bucketName, key string, v any) (bool, error) {
	store, err := a.store(dbName, bucketName)
	if err != nil {
		return false, err
	}
	return store.Get(key, v)
}

func (a Auth) set(dbName, bucketName, key string, v any) error {
	store, err := a.store(dbName, bucketName)
	if err != nil {
		return err
	}
	return store.Set(key, v)
}

// userKey is the local user's key ("david/anilist").
func (a Auth) userKey(key string) (string, error) {
	if a.err != nil {
		return "", a.err
	}
	user, err := LocalUserOf(a.st)
	return user + "/" + key, err
}

// SetAuthHistory will store the local user's accounts of the provider (LocalUser: each
// mangal user has their own).
func (a Auth) SetAuthHistory(provider string, userHistory UserHistory) error {
	k, err := a.userKey(provider)
	if err != nil {
		return err
	}
	return a.set(CacheDBNameMangalAuth, BucketNameAuthHistory, k, userHistory)
}

// GetAuthHistory will populate the local user's accounts of the provider.
func (a Auth) GetAuthHistory(provider string, userHistory *UserHistory) (bool, error) {
	k, err := a.userKey(provider)
	if err != nil {
		return false, err
	}
	return a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, k, userHistory)
}

// AuthAccount is the user's account of the provider (anilist, kitsu, myanimelist, mangaupdates) their
// reads sync to: the last one they logged into, empty after a logout or without one.
func (a Auth) AuthAccount(user, provider string) (string, error) {
	var out bool
	if _, err := a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider+"/logged_out", &out); err != nil || out {
		return "", err
	}
	var history UserHistory
	if _, err := a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider, &history); err != nil {
		return "", err
	}
	return history.Last(), nil
}

// authKeys are the keys of each user's logins (their accounts, the logouts).
var authKeys = []string{
	AnilistAuthHistory, KitsuAuthHistory, MyAnimeListAuthHistory, MangaUpdatesAuthHistory,
	anilistLoggedOut, kitsuLoggedOut, myAnimeListLoggedOut, mangaUpdatesLoggedOut,
	AnilistAuthHistory + scoreFormat, KitsuAuthHistory + scoreFormat, MyAnimeListAuthHistory + scoreFormat,
	MangaUpdatesAuthHistory + scoreFormat,
}

const scoreFormat = "/score_format"

// SetScoreFormat saves the user's score format on the provider (anilist, kitsu,
// myanimelist), as their account there has it.
func (a Auth) SetScoreFormat(user, provider string, format metadata.ScoreFormat) error {
	return a.set(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider+scoreFormat, string(format))
}

// ScoreFormat is the user's score format on the provider saved last, "" when unknown.
func (a Auth) ScoreFormat(user, provider string) (metadata.ScoreFormat, error) {
	var format string
	_, err := a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider+scoreFormat, &format)
	return metadata.ScoreFormat(format), err
}

func (a Auth) setLoggedOut(key string, out bool) error {
	k, err := a.userKey(key)
	if err != nil {
		return err
	}
	return a.set(CacheDBNameMangalAuth, BucketNameAuthHistory, k, out)
}

func (a Auth) loggedOut(key string) (bool, error) {
	k, err := a.userKey(key)
	if err != nil {
		return false, err
	}
	var out bool
	_, err = a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, k, &out)
	return out, err
}

// SetAnilistAuthData will store the oauth2 Token for the username.
func (a Auth) SetAnilistAuthData(username string, token *oauth2.Token) error {
	return a.set(CacheDBNameMangalAuth, BucketNameAnilistAuthData, username, *token)
}

// GetAnilistAuthData will populate the given oauth2 Token for the username.
func (a Auth) GetAnilistAuthData(username string, token *oauth2.Token) (bool, error) {
	return a.get(CacheDBNameMangalAuth, BucketNameAnilistAuthData, username, token)
}

// DeleteAnilistAuthData will delete the oauth2 Token assigned for the username.
//
// Doesn't return an error if not found.
func (a Auth) DeleteAnilistAuthData(username string) error {
	store, err := a.store(CacheDBNameMangalAuth, BucketNameAnilistAuthData)
	if err != nil {
		return err
	}
	return store.Delete(username)
}

// ExpireAnilistAuthData marks the username's oauth2 Token as expired (Anilist rejected it),
// so it isn't tried again and the user is told to log in again.
func (a Auth) ExpireAnilistAuthData(username string) error {
	var token oauth2.Token
	found, err := a.GetAnilistAuthData(username, &token)
	if err != nil || !found {
		return err
	}
	token.Expiry = time.Now()
	return a.SetAnilistAuthData(username, &token)
}

// anilistLoggedOut is the auth history key saying the user logged out of Anilist: the saved
// login isn't used on startup until the next login.
const anilistLoggedOut = AnilistAuthHistory + "/logged_out"

// SetAnilistLoggedOut saves whether the user logged out of Anilist.
func (a Auth) SetAnilistLoggedOut(out bool) error { return a.setLoggedOut(anilistLoggedOut, out) }

// AnilistLoggedOut is true if the user logged out of Anilist (and didn't log in since).
func (a Auth) AnilistLoggedOut() (bool, error) { return a.loggedOut(anilistLoggedOut) }

// KitsuAuthHistory is the auth history of Kitsu, and the owner of its logins.
const KitsuAuthHistory = "kitsu"

// SetKitsuAuthData stores the Kitsu token of the username (never the password).
func (a Auth) SetKitsuAuthData(username string, token kitsu.Token) error {
	return a.set(CacheDBNameMangalAuth, KitsuAuthHistory, username, token)
}

// GetKitsuAuthData populates the Kitsu token of the username.
func (a Auth) GetKitsuAuthData(username string, token *kitsu.Token) (bool, error) {
	return a.get(CacheDBNameMangalAuth, KitsuAuthHistory, username, token)
}

// DeleteKitsuAuthData deletes the Kitsu token of the username, no error if not found.
func (a Auth) DeleteKitsuAuthData(username string) error {
	store, err := a.store(CacheDBNameMangalAuth, KitsuAuthHistory)
	if err != nil {
		return err
	}
	return store.Delete(username)
}

// ExpireKitsuAuthData marks the username's Kitsu token as expired (Kitsu rejected it, or its
// refresh): it isn't tried again and can't be refreshed.
func (a Auth) ExpireKitsuAuthData(username string) error {
	var token kitsu.Token
	found, err := a.GetKitsuAuthData(username, &token)
	if err != nil || !found {
		return err
	}
	token.RefreshToken = ""
	token.ExpiresIn = max(token.ExpiresIn, 1)
	token.CreatedAt = time.Now().Unix() - int64(token.ExpiresIn)
	return a.SetKitsuAuthData(username, token)
}

const kitsuLoggedOut = KitsuAuthHistory + "/logged_out"

// SetKitsuLoggedOut saves whether the user logged out of Kitsu.
func (a Auth) SetKitsuLoggedOut(out bool) error { return a.setLoggedOut(kitsuLoggedOut, out) }

// KitsuLoggedOut is true if the user logged out of Kitsu (and didn't log in since).
func (a Auth) KitsuLoggedOut() (bool, error) { return a.loggedOut(kitsuLoggedOut) }

// MangaUpdatesAuthHistory is the auth history of MangaUpdates, and the owner of its logins.
const MangaUpdatesAuthHistory = "mangaupdates"

// MangaUpdatesToken is a saved MangaUpdates session.
type MangaUpdatesToken struct {
	mangaupdates.Token
	// Expired is when MangaUpdates rejected the session, zero while it hasn't.
	Expired time.Time `json:"expired,omitzero"`
}

// SetMangaUpdatesAuthData stores the session of the username (never the password).
func (a Auth) SetMangaUpdatesAuthData(username string, token MangaUpdatesToken) error {
	return a.set(CacheDBNameMangalAuth, MangaUpdatesAuthHistory, username, token)
}

// GetMangaUpdatesAuthData populates the session of the username.
func (a Auth) GetMangaUpdatesAuthData(username string, token *MangaUpdatesToken) (bool, error) {
	return a.get(CacheDBNameMangalAuth, MangaUpdatesAuthHistory, username, token)
}

// DeleteMangaUpdatesAuthData deletes the session of the username, no error if not found.
func (a Auth) DeleteMangaUpdatesAuthData(username string) error {
	store, err := a.store(CacheDBNameMangalAuth, MangaUpdatesAuthHistory)
	if err != nil {
		return err
	}
	return store.Delete(username)
}

// ExpireMangaUpdatesAuthData marks the username's session as expired (MangaUpdates
// rejected it): it isn't tried again.
func (a Auth) ExpireMangaUpdatesAuthData(username string) error {
	var token MangaUpdatesToken
	found, err := a.GetMangaUpdatesAuthData(username, &token)
	if err != nil || !found {
		return err
	}
	token.Expired = time.Now()
	return a.SetMangaUpdatesAuthData(username, token)
}

const mangaUpdatesLoggedOut = MangaUpdatesAuthHistory + "/logged_out"

// SetMangaUpdatesLoggedOut saves whether the user logged out of MangaUpdates.
func (a Auth) SetMangaUpdatesLoggedOut(out bool) error {
	return a.setLoggedOut(mangaUpdatesLoggedOut, out)
}

// MangaUpdatesLoggedOut is true if the user logged out of MangaUpdates (and didn't log in since).
func (a Auth) MangaUpdatesLoggedOut() (bool, error) { return a.loggedOut(mangaUpdatesLoggedOut) }

// SetMyAnimeListAuthData stores the oauth2 Token of the username (with its refresh token).
func (a Auth) SetMyAnimeListAuthData(username string, token *oauth2.Token) error {
	return a.set(CacheDBNameMangalAuth, BucketNameMyAnimeListAuthData, username, *token)
}

// GetMyAnimeListAuthData populates the oauth2 Token of the username.
func (a Auth) GetMyAnimeListAuthData(username string, token *oauth2.Token) (bool, error) {
	return a.get(CacheDBNameMangalAuth, BucketNameMyAnimeListAuthData, username, token)
}

// DeleteMyAnimeListAuthData deletes the oauth2 Token of the username, no error if not found.
func (a Auth) DeleteMyAnimeListAuthData(username string) error {
	store, err := a.store(CacheDBNameMangalAuth, BucketNameMyAnimeListAuthData)
	if err != nil {
		return err
	}
	return store.Delete(username)
}

// ExpireMyAnimeListAuthData marks the username's oauth2 Token as expired (MyAnimeList rejected
// it, or its refresh): it isn't tried again and can't be refreshed.
func (a Auth) ExpireMyAnimeListAuthData(username string) error {
	var token oauth2.Token
	found, err := a.GetMyAnimeListAuthData(username, &token)
	if err != nil || !found {
		return err
	}
	token.RefreshToken = ""
	if token.Expiry.IsZero() || token.Expiry.After(time.Now()) {
		token.Expiry = time.Now()
	}
	return a.SetMyAnimeListAuthData(username, &token)
}

const myAnimeListLoggedOut = MyAnimeListAuthHistory + "/logged_out"

// SetMyAnimeListLoggedOut saves whether the user logged out of MyAnimeList.
func (a Auth) SetMyAnimeListLoggedOut(out bool) error {
	return a.setLoggedOut(myAnimeListLoggedOut, out)
}

// MyAnimeListLoggedOut is true if the user logged out of MyAnimeList (and didn't log in since).
func (a Auth) MyAnimeListLoggedOut() (bool, error) { return a.loggedOut(myAnimeListLoggedOut) }

// AddAuthAccount makes the account the user's current one of the provider (logged in).
func (a Auth) AddAuthAccount(user, provider, account string) error {
	var history UserHistory
	if _, err := a.get(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider, &history); err != nil {
		return err
	}
	history.Add(account)
	if err := a.set(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider, history); err != nil {
		return err
	}
	return a.SetAuthLoggedOut(user, provider, false)
}

// SetAuthLoggedOut saves whether the user logged out of the provider (their reads don't
// sync there until they log in again).
func (a Auth) SetAuthLoggedOut(user, provider string, out bool) error {
	return a.set(CacheDBNameMangalAuth, BucketNameAuthHistory, user+"/"+provider+"/logged_out", out)
}
