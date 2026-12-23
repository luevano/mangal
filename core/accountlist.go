package core

import (
	"context"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// AccountEntry is an account of the accounts view (Account is its API form).
type AccountEntry struct {
	libmangal.Account
	// Provider is the provider id, empty for metadata providers (e.g. Anilist).
	Provider string
	// Metadata is the metadata provider's source, zero for providers.
	Metadata metadata.IDSource
	// Checked is when the account was fetched, it may come from the cache.
	Checked time.Time
	// Err is why the account couldn't be fetched.
	Err error
	// Discord is the Discord webhook row (notifications).
	Discord bool
	// Secret is true when mangal saves a secret for the account (`mangal accounts`, the
	// TUI): mangoprovider's accounts take it from mangal's loader options.
	Secret bool
	// StatusCode and DetailCodes are mangal's Status and Details as codes of the wording
	// dictionary (a provider's own status has none).
	StatusCode  string
	DetailCodes []i18n.Msg
}

// status sets the status as a code.
func (e *AccountEntry) status(code string) {
	e.Status, e.StatusCode = i18n.T(code, nil), code
}

// detail adds a detail as a code.
func (e *AccountEntry) detail(code string, args map[string]string) {
	m := i18n.Msg{Code: code, Args: args}
	e.Details, e.DetailCodes = append(e.Details, m.String()), append(e.DetailCodes, m)
}

// accountsOf lists every account mangal can use, logged in or not: the Anilist, Kitsu,
// MyAnimeList and MangaUpdates logins and the accounts of the providers that have one, cached for accountsTTL
// unless refresh. A provider that can't be loaded is a row with the error.
func accountsOf(ctx context.Context, st storage.Storage, refresh bool) ([]AccountEntry, error) {
	entries := metadataAccounts(ctx, refresh)

	accounts := st.AccountsStore(client.AccountsTTL)
	loaders, err := loader.MangoLoaders()
	if err != nil {
		entries = append(entries, AccountEntry{Service: "Providers", Checked: time.Now(), Err: err})
	}
	lua, problems, err := loader.LuaLoaders()
	for _, p := range problems {
		log.Warn("skipped %s", p)
	}
	if err != nil {
		entries = append(entries, AccountEntry{Service: "Lua providers", Checked: time.Now(), Err: err})
	}
	for i, l := range append(loaders, lua...) {
		if a, ok := l.(interface{ HasAccount() bool }); ok && a.HasAccount() {
			entry := providerAccount(ctx, accounts, l, refresh)
			entry.Secret = i < len(loaders)
			entries = append(entries, entry)
		}
	}
	return append(entries, DiscordAccount()), nil
}

// accountsCached is accountsOf without asking the providers: their accounts as last
// fetched ("not checked" when not in the last accountsTTL). The metadata logins are
// checked once per process, as Accounts does.
func accountsCached(ctx context.Context) ([]AccountEntry, error) {
	entries := metadataAccounts(ctx, false)
	mango, err := loader.MangoLoaders()
	if err != nil {
		return nil, err
	}
	lua, _, err := loader.LuaLoaders()
	if err != nil {
		return nil, err
	}
	for i, l := range append(mango, lua...) {
		a, ok := l.(interface{ HasAccount() bool })
		if !ok || !a.HasAccount() {
			continue
		}
		info := l.Info()
		account, checked, found, err := client.CachedAccount(info.ID)
		entry := AccountEntry{Account: account, Provider: info.ID, Checked: checked, Err: err, Secret: i < len(mango)}
		if !found {
			entry.Account = libmangal.Account{Service: info.Name}
			entry.status("accounts.status.not_checked")
		}
		entries = append(entries, entry)
	}
	return append(entries, DiscordAccount()), nil
}

// DiscordAccount is the Discord webhook of the notifications: saved (mangal notify webhook),
// from the config or not set.
func DiscordAccount() AccountEntry {
	entry := AccountEntry{Service: "Discord", Discord: true, Checked: time.Now()}
	entry.status("accounts.status.not_set")
	saved, err := cache.AuthFrom(client.Stores()).DiscordWebhook()
	switch {
	case err != nil:
		entry.Err = err
	case saved != "":
		entry.status("accounts.status.webhook_set")
	case config.Notification.Discord.WebhookURL.Get() != "":
		entry.status("accounts.status.webhook_set")
		entry.detail("accounts.detail.from_key", map[string]string{"key": config.Notification.Discord.WebhookURL.Key})
	default:
		entry.detail("accounts.detail.sets_webhook", nil)
	}
	return entry
}

// metadataAccounts are the metadata providers' logins, by priority.
func metadataAccounts(ctx context.Context, refresh bool) []AccountEntry {
	return []AccountEntry{anilistAccount(ctx, refresh), kitsuAccount(ctx, refresh), myAnimeListAccount(ctx, refresh), mangaUpdatesAccount(ctx, refresh)}
}

func providerAccount(ctx context.Context, accounts storage.KV, pl libmangal.ProviderLoader, refresh bool) AccountEntry {
	id, name := pl.Info().ID, pl.Info().Name
	var cached client.CheckedAccount
	if found, err := accounts.Get(id, &cached); err == nil && found && !refresh {
		return AccountEntry{Account: cached.Account, Provider: id, Checked: cached.Checked}
	}

	entry := AccountEntry{Service: name, Provider: id, Checked: time.Now()}
	cl, err := client.Acquire(ctx, pl)
	if err == nil {
		var found bool
		entry.Account, found, err = cl.AccountContext(ctx)
		if err == nil && !found {
			entry.Account = libmangal.Account{Service: name}
			entry.status("accounts.status.no_account")
		}
	}
	if err != nil {
		entry.Account.Service, entry.Err = name, err
	} else if err := accounts.Set(id, client.CheckedAccount{Account: entry.Account, Checked: entry.Checked}); err != nil {
		entry.Err = err
	}
	return entry
}

// anilistAccount is the Anilist login, with when its token expires; refresh tries the
// saved login again if it couldn't be checked.
func anilistAccount(ctx context.Context, refresh bool) AccountEntry {
	ani, err := anilist.Anilist()
	if err != nil {
		return AccountEntry{Service: "AniList", Metadata: metadata.IDSourceAnilist, Checked: time.Now(), Err: err}
	}
	if refresh {
		_ = anilist.CheckLogin(ctx)
	} else {
		_ = anilist.EnsureLogin(ctx)
	}
	entry := AccountEntry{Account: metadata.AccountOf(ani), Metadata: metadata.IDSourceAnilist, Checked: time.Now()}
	entry.Service = "AniList"
	login, found, err := anilist.SavedLogin()
	switch {
	case err != nil:
		entry.Err = err
	case !found:
	case ani.Authenticated():
		entry.Expires = login.Expires
	case login.Expired():
		entry.User, entry.Expires = login.User, login.Expires
		entry.status("accounts.status.expired")
		entry.detail("accounts.detail.logs_in_again", nil)
	case login.Err != nil:
		entry.User, entry.Expires, entry.Err = login.User, login.Expires, login.Err
		entry.status("accounts.status.not_checked")
	}
	return entry
}

// savedLogin is a metadata provider's saved login, read locally.
type savedLogin struct {
	user    string
	expired bool
	// err is why the login couldn't be checked this run
	err error
}

// refreshedLogin is a metadata provider whose token is refreshed when it expires (so no
// expiry is shown), and that can be disabled in the config.
type refreshedLogin struct {
	service string
	source  metadata.IDSource
	enabled bool
	// enabledKey is the config key that disables it
	enabledKey    string
	provider      func() (*metadata.ProviderWithCache, error)
	ensure, check func(context.Context) error
	saved         func() (savedLogin, bool, error)
}

// account is the login's entry: a disabled provider shows its saved user without logging
// in; refresh tries the saved login again if it couldn't be checked.
func (r refreshedLogin) account(ctx context.Context, refresh bool) AccountEntry {
	p, err := r.provider()
	if err != nil {
		return AccountEntry{Service: r.service, Metadata: r.source, Checked: time.Now(), Err: err}
	}
	switch {
	case !r.enabled:
	case refresh:
		_ = r.check(ctx)
	default:
		_ = r.ensure(ctx)
	}
	entry := AccountEntry{Account: metadata.AccountOf(p), Metadata: r.source, Checked: time.Now()}
	login, found, err := r.saved()
	switch {
	case err != nil:
		entry.Err = err
	case !found, p.Authenticated():
	case login.expired:
		entry.User = login.user
		entry.status("accounts.status.expired")
		entry.detail("accounts.detail.logs_in_again", nil)
	case !r.enabled:
		entry.User = login.user
	case login.err != nil:
		entry.User, entry.Err = login.user, login.err
		entry.status("accounts.status.not_checked")
	}
	if !r.enabled {
		entry.status("accounts.status.disabled")
		entry.detail("accounts.detail.key_off", map[string]string{"key": r.enabledKey})
	}
	return entry
}

// kitsuAccount is the Kitsu login.
func kitsuAccount(ctx context.Context, refresh bool) AccountEntry {
	return refreshedLogin{
		service:    "Kitsu",
		source:     metadata.IDSourceKitsu,
		enabled:    config.Metadata.Kitsu.Enabled.Get(),
		enabledKey: config.Metadata.Kitsu.Enabled.Key,
		provider:   kitsu.Kitsu,
		ensure:     kitsu.EnsureLogin,
		check:      kitsu.CheckLogin,
		saved: func() (savedLogin, bool, error) {
			l, found, err := kitsu.SavedLogin()
			return savedLogin{user: l.User, expired: l.Expired(), err: l.Err}, found, err
		},
	}.account(ctx, refresh)
}

// mangaUpdatesAccount is the MangaUpdates login.
func mangaUpdatesAccount(ctx context.Context, refresh bool) AccountEntry {
	return refreshedLogin{
		service:    "MangaUpdates",
		source:     metadata.IDSourceMangaUpdates,
		enabled:    config.Metadata.MangaUpdates.Enabled.Get(),
		enabledKey: config.Metadata.MangaUpdates.Enabled.Key,
		provider:   mangaupdates.MangaUpdates,
		ensure:     mangaupdates.EnsureLogin,
		check:      mangaupdates.CheckLogin,
		saved: func() (savedLogin, bool, error) {
			l, found, err := mangaupdates.SavedLogin()
			return savedLogin{user: l.User, expired: l.Expired(), err: l.Err}, found, err
		},
	}.account(ctx, refresh)
}

// myAnimeListAccount is the MyAnimeList login, "not configured" without a client id.
func myAnimeListAccount(ctx context.Context, refresh bool) AccountEntry {
	id, _, err := cache.AuthFrom(client.Stores()).MyAnimeListClient()
	if err != nil || id == "" {
		entry := AccountEntry{
			Account:  libmangal.Account{Service: "MyAnimeList", URL: "https://myanimelist.net/"},
			Metadata: metadata.IDSourceMyAnimeList,
			Checked:  time.Now(),
		}
		entry.status("accounts.status.not_configured")
		if err != nil {
			entry.Details, entry.DetailCodes = []string{err.Error()}, []i18n.Msg{{}}
		} else {
			entry.detail("accounts.detail.sets_client_id", nil)
		}
		return entry
	}
	return refreshedLogin{
		service:    "MyAnimeList",
		source:     metadata.IDSourceMyAnimeList,
		enabled:    config.Metadata.MyAnimeList.Enabled.Get(),
		enabledKey: config.Metadata.MyAnimeList.Enabled.Key,
		provider:   myanimelist.MyAnimeList,
		ensure:     myanimelist.EnsureLogin,
		check:      myanimelist.CheckLogin,
		saved: func() (savedLogin, bool, error) {
			l, found, err := myanimelist.SavedLogin()
			return savedLogin{user: l.User, expired: l.Expired(), err: l.Err}, found, err
		},
	}.account(ctx, refresh)
}
