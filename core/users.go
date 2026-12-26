package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/alexedwards/argon2id"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// The permissions of the users and the API tokens (docs: Permissions). Some imply
// others (Permission.Implies), read is always there; admin is everything.
const (
	ScopeRead     = "read"
	ScopeProgress = "progress"
	ScopeZip      = "zip"
	ScopeBrowse   = "browse"
	ScopeOnline   = "online"
	ScopeDownload = "download"
	ScopeManage   = "manage"
	ScopeTokens   = "tokens"
	ScopeAdmin    = "admin"
)

// Permission is a permission and what it allows, as the CLI, the TUI and the web UI say it.
type Permission struct {
	Name string `json:"name"`
	Line string `json:"line"`
	// Implies are the permissions it brings along (read aside).
	Implies []string `json:"implies,omitempty"`
}

// Permissions are every permission, from the least to the most.
var Permissions = []Permission{
	{ScopeRead, "Browse the library and read the downloaded chapters (web reader, OPDS, files); see the watches, the jobs, the everyday settings and whether the server is fine. Nothing changes, no site is contacted.", nil},
	{ScopeProgress, "Keep your own reading position and read history, synced to your own AniList/Kitsu/MyAnimeList/MangaUpdates. Every user has it; an API token can go without (read-only).", nil},
	{ScopeZip, "Download a whole manga's chapters as one zip (single chapter files are read). Everyone had it until it came (2026-12); take it from a read-only token, an OPDS app's.", nil},
	{ScopeBrowse, "Search the providers and metadata sites: the server contacts the sites for you.", nil},
	{ScopeOnline, "Read chapters online without downloading them: the server gets each page from the site, within serve.online's limits. Whoever could search had it until it came (2026-12).", []string{ScopeBrowse}},
	{ScopeDownload, "Download chapters from a provider with the server's settings (where, names, format); retry and cancel your own downloads.", []string{ScopeBrowse}},
	{ScopeManage, "Run the watches and fix the library one manga at a time: retitle, merge, move to another provider, links, fill, mark, trash; scan, health checks and fixes, run a job now, undo those; see and cancel anyone's jobs.", []string{ScopeDownload}},
	{ScopeTokens, "Make your own API tokens (for an OPDS app, a script), never with more than you have.", nil},
	{ScopeAdmin, "Everything, including what changes the server: users and every token, every setting, the log, the server's accounts, provider updates, pausing the jobs, library-wide operations (rename, migrate, empty the trash, clear the read history).", []string{ScopeProgress, ScopeZip, ScopeOnline, ScopeManage, ScopeTokens}},
}

// Scopes are every permission's name.
var Scopes = func() []string {
	names := make([]string, len(Permissions))
	for i, p := range Permissions {
		names[i] = p.Name
	}
	return names
}()

// Role is a named set of permissions to pick from; a user's role isn't stored, it's the one
// their permissions match (else custom).
type Role struct {
	Name  string   `json:"name"`
	Line  string   `json:"line"`
	Perms []string `json:"perms"`
}

// Roles are the presets, Reader the default. tokens goes on top of any of them.
var Roles = []Role{
	{"reader", "Reads the library and keeps their place. Can't change anything or make the server contact a site.", []string{ScopeRead, ScopeProgress, ScopeZip}},
	{"downloader", "Also searches the providers, reads online and downloads chapters with the server's settings.", []string{ScopeRead, ScopeProgress, ScopeZip, ScopeBrowse, ScopeOnline, ScopeDownload}},
	{"manager", "Also runs the watches and fixes the library: retitle, merge, move to another provider, fill gaps, trash.", []string{ScopeRead, ScopeProgress, ScopeZip, ScopeBrowse, ScopeOnline, ScopeDownload, ScopeManage}},
	{"admin", "Everything, including users, tokens, settings and operations on the whole library.", Scopes},
}

// RolePerms are the role's permissions.
func RolePerms(role string) ([]string, error) {
	for _, r := range Roles {
		if strings.EqualFold(r.Name, role) {
			return r.Perms, nil
		}
	}
	names := make([]string, len(Roles))
	for i, r := range Roles {
		names[i] = r.Name
	}
	return nil, invalid("%q isn't a role (%s)", role, strings.Join(names, ", "))
}

// WithRole are the role's permissions (none for no role) and perms on top.
func WithRole(role string, perms []string) ([]string, error) {
	if role == "" {
		return perms, nil
	}
	rp, err := RolePerms(role)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(rp), perms...), nil
}

// RoleOf names the permissions: a role, "<role> + tokens", or "custom".
func RoleOf(perms []string) string {
	// what they imply: an older server's admin has no zip
	perms, _ = NormalizeScopes(perms)
	for _, extra := range [][]string{nil, {ScopeTokens}} {
		for _, r := range Roles {
			want, _ := NormalizeScopes(append(slices.Clone(r.Perms), extra...))
			if slices.Equal(want, perms) {
				if extra != nil && r.Name != "admin" {
					return r.Name + " + tokens"
				}
				return r.Name
			}
		}
	}
	return "custom"
}

// oldScopes are the permission names before 5.28 still taken on input.
var oldScopes = map[string][]string{"watch": {ScopeManage}, "write": {ScopeDownload, ScopeManage}}

// NormalizeScopes are the permissions checked, with what they imply, sorted as Scopes,
// with read when there's any.
func NormalizeScopes(scopes []string) ([]string, error) {
	var out []string
	var add func(s string)
	add = func(s string) {
		if slices.Contains(out, s) {
			return
		}
		out = append(out, s)
		for _, p := range Permissions {
			if p.Name == s {
				for _, i := range p.Implies {
					add(i)
				}
			}
		}
	}
	for _, s := range scopes {
		s = strings.TrimSpace(strings.ToLower(s))
		if s == "" {
			continue
		}
		if old, ok := oldScopes[s]; ok {
			for _, o := range old {
				add(o)
			}
			continue
		}
		if !slices.Contains(Scopes, s) {
			return nil, invalid("%q isn't a permission (%s)", s, strings.Join(Scopes, ", "))
		}
		add(s)
	}
	if len(out) != 0 {
		add(ScopeRead)
	}
	var sorted []string
	for _, s := range Scopes {
		if slices.Contains(out, s) {
			sorted = append(sorted, s)
		}
	}
	return sorted, nil
}

// UserScopes are a user's permissions (NormalizeScopes): every user has progress, their own
// reads are always theirs to record; none stays none (a user without permissions has none).
func UserScopes(perms []string) ([]string, error) {
	if len(perms) == 0 {
		return nil, nil
	}
	return NormalizeScopes(append(slices.Clone(perms), ScopeProgress))
}

// MigrateScopes are the permissions of before 5.28 in today's (storage.MigratePerms).
func MigrateScopes(old []string) []string { return storage.MigratePerms(old) }

// CapScopes are the permissions of scopes that have also has (a token can't have more than
// its owner).
func CapScopes(scopes, has []string) []string {
	return slices.DeleteFunc(slices.Clone(scopes), func(s string) bool { return !slices.Contains(has, s) })
}

// MinPasswordLen is the shortest password a user can get.
const MinPasswordLen = 8

// HashPassword is how a user's password is kept: argon2id (PHC string).
func HashPassword(password string) (string, error) {
	if len(password) < MinPasswordLen {
		return "", invalid("the password needs %d characters or more", MinPasswordLen)
	}
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}

// HashToken is how an API token is kept: the hex sha256.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewToken is a random token (API tokens, the server's local key).
func NewToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// reservedTokenNames can't be API tokens' names (the identities that aren't tokens).
var reservedTokenNames = []string{"local", "none"}

// CheckUserName refuses a name a user can't have.
func CheckUserName(name string) error {
	if name == "" || strings.TrimSpace(name) != name || strings.ContainsAny(name, ":\x00") {
		return invalid("%q can't be a user's name (no spaces around it, no ':')", name)
	}
	return nil
}

// ErrLastAdmin is a change that would leave no admin (nobody could manage the users from
// the web UI anymore).
var ErrLastAdmin = errors.New("it's the last admin")

// User is a user who logs into mangal serve.
type User struct {
	Name  string   `json:"name"`
	Perms []string `json:"perms"`
	// Admin has the admin permission (the users can be managed).
	Admin bool `json:"admin"`
	// Role is the role the permissions match (RoleOf).
	Role string `json:"role"`
	// Password is false for a user only mangal on this machine is (the default user
	// "mangal" until it gets one): they can't log in.
	Password bool `json:"password"`
	// Local is true when mangal on this machine (a server's, remotely) is this user.
	Local   bool      `json:"local,omitempty"`
	Created time.Time `json:"created"`
	// LastLogin is zero when the user never logged in.
	LastLogin time.Time `json:"last_login,omitzero"`
}

// Token is an API token (its secret is only known when made).
type Token struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	// Owner is the user who made it, empty for the server's (made from the CLI or by an
	// admin for nobody).
	Owner   string    `json:"owner,omitempty"`
	Created time.Time `json:"created"`
	// LastUsed and LastAddress are when and from which client address the server last took
	// it (to the minute), zero when never.
	LastUsed    time.Time `json:"last_used,omitzero"`
	LastAddress string    `json:"last_address,omitempty"`
}

// TokenScopes are the token's permissions (the ones before 5.28 migrated, zip added to
// those saved before it with read, online to those with browse: storage.MigrateZip and
// MigrateOnline for the tokens, which may be in the OS keyring).
func TokenScopes(t cache.ServeTokenEntry) []string {
	if t.Perms == nil {
		return MigrateScopes(t.Scopes)
	}
	perms := t.Perms
	if t.PermsVersion < cache.TokenPermsZip {
		perms = storage.MigrateZip(perms)
	}
	if t.PermsVersion < cache.TokenPermsOnline {
		perms = storage.MigrateOnline(perms)
	}
	scopes, _ := NormalizeScopes(perms)
	return scopes
}

// Users manages the users who log into mangal serve and its API tokens, in the data db.
type Users interface {
	List(ctx context.Context) ([]User, error)
	// Add adds a user; no perms makes the first user an admin, the others readers.
	Add(ctx context.Context, name, password string, perms []string) (User, error)
	SetPassword(ctx context.Context, name, password string) error
	SetPerms(ctx context.Context, name string, perms []string) error
	// Rename renames the user with everything of theirs (history, positions, tokens,
	// search history, auth.user); their logins end.
	Rename(ctx context.Context, name, to string) error
	// EndLogins ends the user's sessions (every browser and app).
	EndLogins(ctx context.Context, name string) error
	Remove(ctx context.Context, name string) error
	// UseLocal makes mangal on this machine (a server's, remotely) this user (auth.user).
	UseLocal(ctx context.Context, name string) error

	Tokens(ctx context.Context) ([]Token, error)
	// AddToken makes an API token owned by owner (empty for the server's), secret is
	// shown once; no scopes is read.
	AddToken(ctx context.Context, name, owner string, scopes []string) (tok Token, secret string, err error)
	SetTokenScopes(ctx context.Context, name string, scopes []string) error
	RemoveToken(ctx context.Context, name string) error
}

// NewUsers are the users and API tokens of this config's data db.
func NewUsers() Users { return localUsers{} }

// NewUsersOf are the users of the data db (the API tokens are this config's), for tests.
func NewUsersOf(users storage.Users) Users { return localUsers{users: &users} }

type localUsers struct {
	users *storage.Users
	// core is whose databases, Default when nil
	core *Core
}

// of is the core whose databases l has.
func (l localUsers) of() (*Core, error) {
	if l.core != nil {
		return l.core, nil
	}
	return Default()
}

// auth is the logins of l's databases.
func (l localUsers) auth() cache.Auth {
	c, err := l.of()
	if err != nil {
		return cache.AuthFrom(storage.Storage{}, err)
	}
	return c.Auth()
}

func (l localUsers) store() (storage.Users, error) {
	if l.users != nil {
		return *l.users, nil
	}
	c, err := l.of()
	if err != nil {
		return storage.Users{}, err
	}
	return c.env.Storage.Users(), nil
}

func userOf(u storage.User) User {
	perms, _ := UserScopes(u.Perms)
	if perms == nil {
		perms = []string{}
	}
	return User{Name: u.Name, Perms: perms, Admin: slices.Contains(perms, ScopeAdmin), Role: RoleOf(perms), Password: u.Hash != "", Created: u.Created, LastLogin: u.LastLogin}
}

func notFound(err error) error {
	if errors.Is(err, storage.ErrUserNotFound) {
		return &NotFoundError{What: err.Error()}
	}
	return err
}

func (l localUsers) List(context.Context) ([]User, error) {
	st, err := l.store()
	if err != nil {
		return nil, err
	}
	list, err := st.List()
	if err != nil {
		return nil, err
	}
	c, err := l.of()
	if err != nil {
		return nil, err
	}
	local, err := c.LocalUser()
	if err != nil {
		return nil, err
	}
	users := make([]User, len(list))
	for i, u := range list {
		users[i] = userOf(u)
		users[i].Local = u.Name == local
	}
	return users, nil
}

// UseLocal makes the user mangal on this machine (auth.user): their history, search
// history and tracker accounts from now on, this process' tracker logins included.
func (l localUsers) UseLocal(ctx context.Context, name string) error {
	users, err := l.store()
	if err != nil {
		return err
	}
	u, err := users.Get(name)
	if err != nil {
		return err
	}
	// a file key: made like "mangal config set" makes it
	if err := config.CreateFile(); err != nil {
		return err
	}
	if err := config.Auth.User.Write(u.Name); err != nil {
		return err
	}
	// the next login is the new user's saved account
	return errors.Join(anilist.ResetLoginContext(ctx), kitsu.ResetLoginContext(ctx), myanimelist.ResetLoginContext(ctx), mangaupdates.ResetLoginContext(ctx))
}

func (l localUsers) Add(ctx context.Context, name, password string, perms []string) (User, error) {
	if err := CheckUserName(name); err != nil {
		return User{}, err
	}
	st, err := l.store()
	if err != nil {
		return User{}, err
	}
	if _, err := st.Get(name); err == nil {
		return User{}, &RefusedError{Reasons: []string{fmt.Sprintf("there's a user %q already", name)}}
	} else if !errors.Is(err, storage.ErrUserNotFound) {
		return User{}, err
	}
	if len(perms) == 0 {
		list, err := st.List()
		if err != nil {
			return User{}, err
		}
		perms = Roles[0].Perms
		if len(list) == 0 {
			perms = []string{ScopeAdmin}
		}
	}
	if perms, err = UserScopes(perms); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	u := storage.User{Name: name, Hash: hash, Perms: perms, Created: time.Now()}
	if err := st.Add(u); err != nil {
		return User{}, err
	}
	return userOf(u), nil
}

func (l localUsers) SetPassword(_ context.Context, name, password string) error {
	st, err := l.store()
	if err != nil {
		return err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return notFound(st.SetHash(name, hash))
}

// keepsAdmin refuses a change of name's permissions (or its removal) that leaves no admin.
func keepsAdmin(name string, perms []string, removing bool) func([]storage.User) error {
	return func(list []storage.User) error {
		admins := 0
		isAdmin := false
		for _, u := range list {
			if userOf(u).Admin {
				admins++
				if strings.EqualFold(u.Name, name) {
					isAdmin = true
				}
			}
		}
		stays := !removing && slices.Contains(perms, ScopeAdmin)
		if isAdmin && admins == 1 && !stays {
			return &RefusedError{Reasons: []string{fmt.Sprintf("%s: %s", name, ErrLastAdmin)}}
		}
		return nil
	}
}

func (l localUsers) SetPerms(_ context.Context, name string, perms []string) error {
	perms, err := UserScopes(perms)
	if err != nil {
		return err
	}
	if len(perms) == 0 {
		return invalid("no permissions given (%s)", strings.Join(Scopes, ", "))
	}
	st, err := l.store()
	if err != nil {
		return err
	}
	if err := notFound(st.SetPermsChecked(name, perms, keepsAdmin(name, perms, false))); err != nil {
		return err
	}
	return resetUserSettings(storage.Storage{Data: st.DB}.UserSettings(name), perms)
}

// resetUserSettings unsets the user's own settings they no longer have the permission of:
// the default applies again.
func resetUserSettings(settings storage.UserSettings, perms []string) error {
	for _, s := range config.UserSettings {
		if !slices.Contains(perms, s.Perm) {
			if err := settings.Set(s.Key, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l localUsers) Rename(_ context.Context, name, to string) error {
	if err := CheckUserName(to); err != nil {
		return err
	}
	st, err := l.store()
	if err != nil {
		return err
	}
	u, err := st.Get(name)
	if err != nil {
		return notFound(err)
	}
	name = u.Name
	if err := st.Rename(name, to); errors.Is(err, storage.ErrUserExists) {
		return &RefusedError{Reasons: []string{fmt.Sprintf("there's a user %q already", to)}}
	} else if err != nil {
		return notFound(err)
	}
	err = l.auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		for i := range entries {
			if strings.EqualFold(entries[i].Owner, name) {
				entries[i].Owner = to
			}
		}
		return entries, nil
	})
	if err != nil {
		return err
	}
	c, err := l.of()
	if err != nil {
		return err
	}
	if err := cache.ClaimUserData(c.env.Storage, name, to); err != nil {
		return err
	}
	if err := l.auth().MoveReaders(name, to); err != nil {
		return err
	}
	if strings.EqualFold(config.Auth.User.Get(), name) {
		return config.Auth.User.Write(to)
	}
	return nil
}

func (l localUsers) EndLogins(_ context.Context, name string) error {
	st, err := l.store()
	if err != nil {
		return err
	}
	return notFound(st.EndSessions(name))
}

func (l localUsers) Remove(_ context.Context, name string) error {
	st, err := l.store()
	if err != nil {
		return err
	}
	if err := notFound(st.RemoveChecked(name, keepsAdmin(name, nil, true))); err != nil {
		return err
	}
	if err := l.auth().MoveReaders(name, ""); err != nil {
		return err
	}
	// its tokens go with it (they'd have nothing left anyway)
	return l.auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		return slices.DeleteFunc(entries, func(t cache.ServeTokenEntry) bool { return strings.EqualFold(t.Owner, name) }), nil
	})
}

func (l localUsers) Tokens(context.Context) ([]Token, error) {
	entries, err := l.auth().ServeTokens()
	if err != nil {
		return nil, err
	}
	st, err := l.store()
	if err != nil {
		return nil, err
	}
	users, err := st.List()
	if err != nil {
		return nil, err
	}
	uses, err := st.TokenUses()
	if err != nil {
		return nil, err
	}
	tokens := make([]Token, len(entries))
	for i, t := range entries {
		scopes := TokenScopes(t)
		if t.Device != "" {
			// a device's login has its user's permissions now
			scopes = nil
			if j := slices.IndexFunc(users, func(u storage.User) bool { return strings.EqualFold(u.Name, t.Owner) }); j >= 0 {
				scopes, _ = UserScopes(users[j].Perms)
			}
		}
		use := uses[t.Hash]
		tokens[i] = Token{Name: t.Name, Scopes: scopes, Owner: t.Owner, Created: t.Created, LastUsed: use.Used, LastAddress: use.Address}
	}
	return tokens, nil
}

func (l localUsers) AddToken(_ context.Context, name, owner string, scopes []string) (Token, string, error) {
	if slices.Contains(reservedTokenNames, name) || strings.TrimSpace(name) != name || name == "" {
		return Token{}, "", invalid("%q can't be a token's name", name)
	}
	if len(scopes) == 0 {
		scopes = []string{ScopeRead}
	}
	scopes, err := NormalizeScopes(scopes)
	if err != nil {
		return Token{}, "", err
	}
	secret, err := NewToken()
	if err != nil {
		return Token{}, "", err
	}
	e := cache.ServeTokenEntry{Name: name, Hash: HashToken(secret), Perms: scopes, PermsVersion: cache.TokenPermsOnline, Owner: owner, Created: time.Now()}
	err = l.auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		if slices.ContainsFunc(entries, func(t cache.ServeTokenEntry) bool { return t.Name == name }) {
			return nil, &RefusedError{Reasons: []string{fmt.Sprintf("there's a token %q already", name)}}
		}
		return append(entries, e), nil
	})
	if err != nil {
		return Token{}, "", err
	}
	return Token{Name: name, Scopes: scopes, Owner: owner, Created: e.Created}, secret, nil
}

func (l localUsers) SetTokenScopes(_ context.Context, name string, scopes []string) error {
	scopes, err := NormalizeScopes(scopes)
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return invalid("no permissions given (%s)", strings.Join(Scopes, ", "))
	}
	return l.auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		i := slices.IndexFunc(entries, func(t cache.ServeTokenEntry) bool { return t.Name == name })
		if i < 0 {
			return nil, &NotFoundError{What: fmt.Sprintf("no token %q", name)}
		}
		if entries[i].Device != "" {
			return nil, &RefusedError{Reasons: []string{fmt.Sprintf("%s is a device's login, it has %s's permissions: change theirs", name, entries[i].Owner)}}
		}
		entries[i].Perms, entries[i].PermsVersion = scopes, cache.TokenPermsOnline
		return entries, nil
	})
}

func (l localUsers) RemoveToken(_ context.Context, name string) error {
	return l.auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		i := slices.IndexFunc(entries, func(t cache.ServeTokenEntry) bool { return t.Name == name })
		if i < 0 {
			return nil, &NotFoundError{What: fmt.Sprintf("no token %q", name)}
		}
		return slices.Delete(entries, i, i+1), nil
	})
}

// CheckDeviceName refuses what can't be a device's name (its token's is tui@<device>).
func CheckDeviceName(device string) error {
	if device == "" || strings.TrimSpace(device) != device || strings.ContainsFunc(device, unicode.IsControl) {
		return invalid("%q can't be a device's name", device)
	}
	return nil
}

// DevicePrefix goes before a device's name in its token's: tui@host.
const DevicePrefix = "tui@"

// DeviceToken makes the user's token for the device (its hostname), replacing the one they have
// there; it always has the user's permissions of the moment (perms is what it's made with) and
// lasts while their logins do (generation: a new password, a rename, ended logins). Someone
// else's token of that name stays: this one's name then says whose it is.
func (c *Core) DeviceToken(owner, device string, generation int64, perms []string) (Token, string, error) {
	if err := CheckDeviceName(device); err != nil {
		return Token{}, "", err
	}
	scopes, err := NormalizeScopes(perms)
	if err != nil {
		return Token{}, "", err
	}
	secret, err := NewToken()
	if err != nil {
		return Token{}, "", err
	}
	device = DevicePrefix + device
	e := cache.ServeTokenEntry{Name: device, Hash: HashToken(secret), Perms: scopes, Owner: owner, Created: time.Now(), Device: device, Generation: generation}
	err = c.Auth().UpdateServeTokens(func(entries []cache.ServeTokenEntry) ([]cache.ServeTokenEntry, error) {
		entries = slices.DeleteFunc(entries, func(t cache.ServeTokenEntry) bool { return t.Device == device && strings.EqualFold(t.Owner, owner) })
		taken := func(name string) bool {
			return slices.ContainsFunc(entries, func(t cache.ServeTokenEntry) bool { return t.Name == name })
		}
		if taken(e.Name) {
			e.Name = fmt.Sprintf("%s (%s)", device, owner)
			if taken(e.Name) {
				return nil, &RefusedError{Reasons: []string{fmt.Sprintf("there's a token %q already", e.Name)}}
			}
		}
		return append(entries, e), nil
	})
	if err != nil {
		return Token{}, "", err
	}
	return Token{Name: e.Name, Scopes: scopes, Owner: owner, Created: e.Created}, secret, nil
}

type historyUserKey struct{}

// WithHistoryUser makes the reads and reading positions of the ctx's work the user's
// (serve's logins).
func WithHistoryUser(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, historyUserKey{}, user)
}

// HistoryUser is whose reads the ctx's work has: serve's login, else the local user
// (LocalUser).
func HistoryUser(ctx context.Context) string {
	if user, ok := ctx.Value(historyUserKey{}).(string); ok {
		return user
	}
	user, _ := LocalUser()
	return user
}
