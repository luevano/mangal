package remote

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	neturl "net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Target says which backend: Remote (--remote, a connection's name or an address), else
// the connection key unless Local (--local); User, if set, the login used there.
type Target struct {
	Remote, User string
	Local        bool
	// Warn, if set, is told the client's warnings (a token over plain HTTP).
	Warn func(msg string)
}

// Connection is the target's connection (Lookup's), zero for this machine.
func (t Target) Connection() (config.Conn, error) {
	if t.Local {
		return config.Conn{}, nil
	}
	if t.Remote != "" {
		return Lookup(t.Remote)
	}
	return Lookup(config.Connection.Get())
}

// Address is the target's server, normalized, "" for this machine.
func (t Target) Address() (string, error) {
	c, err := t.Connection()
	return c.Address, err
}

// connections are the connections added, their addresses normalized.
func connections() []config.Conn {
	conns := slices.Clone(config.Connections.Get())
	for n, c := range conns {
		if url, err := NormalizeURL(c.Address); err == nil {
			conns[n].Address = url
		}
	}
	return conns
}

// Connections are the connections added, in their order, addresses normalized.
func Connections() []config.Conn { return connections() }

// Lookup is the connection of a value: local (zero), a connection's name (any case) or an
// address, normalized; an address no connection has is a connection of its own (ad hoc,
// IsAdded false).
func Lookup(value string) (config.Conn, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, config.LocalConnection) {
		return config.Conn{}, nil
	}
	conns := connections()
	if strings.ContainsAny(value, ":/") {
		url, err := NormalizeURL(value)
		if err != nil {
			return config.Conn{}, err
		}
		if n := slices.IndexFunc(conns, func(c config.Conn) bool { return c.Address == url }); n >= 0 {
			return conns[n], nil
		}
		return config.Conn{Address: url}, nil
	}
	if n := slices.IndexFunc(conns, func(c config.Conn) bool { return strings.EqualFold(c.Name, value) }); n >= 0 {
		return conns[n], nil
	}
	return config.Conn{}, fmt.Errorf("no connection %q: add it first", value)
}

// IsAdded is true when the server at url (normalized) is a connection.
func IsAdded(url string) bool {
	return slices.ContainsFunc(connections(), func(c config.Conn) bool { return c.Address == url })
}

// Added is Lookup's connection, refused for this machine and an address not added.
func Added(value string) (config.Conn, error) {
	c, err := Lookup(value)
	switch {
	case err != nil:
		return config.Conn{}, err
	case c.Address == "":
		return config.Conn{}, errors.New("that's this machine: a connection's name or address is needed")
	case !IsAdded(c.Address):
		return config.Conn{}, fmt.Errorf("%s isn't added: add it first", c.Address)
	}
	return c, nil
}

// Resolve is the server of a connection value (Lookup's), "" for this machine.
func Resolve(value string) (string, error) {
	c, err := Lookup(value)
	return c.Address, err
}

// Name is how to call the server at url: its connection's label, else its host.
func Name(url string) string {
	if n := slices.IndexFunc(connections(), func(c config.Conn) bool { return c.Address == url }); n >= 0 {
		return connections()[n].Label()
	}
	_, host, _ := strings.Cut(url, "://")
	return host
}

// auth is the logins saved on this machine, in core's databases.
func auth() cache.Auth {
	c, err := core.Default()
	if err != nil {
		return cache.AuthFrom(storage.Storage{}, err)
	}
	return c.Auth()
}

// SavedLogin is a login saved for a server, by the name it goes by there: its user's, or a
// pasted API token's name ("token" for one 5.29.2 saved).
type SavedLogin struct {
	Name string
	cache.RemoteLogin
}

// oldTokenLogin is the name of the token 5.29.2 saved for an address: who it is isn't known
// until the next login.
const oldTokenLogin = "token"

// Logins are the logins saved for the server at url, by name. The token 5.29.2 saved for
// the address becomes its login "token" on the first read.
func Logins(url string) ([]SavedLogin, error) {
	saved, err := auth().RemoteLogins(url)
	if err != nil {
		return nil, err
	}
	if len(saved) == 0 {
		old, err := auth().RemoteToken(url)
		if err != nil {
			return nil, err
		}
		if old != "" {
			saved = map[string]cache.RemoteLogin{oldTokenLogin: {Token: old}}
			if err := auth().SetRemoteLogins(url, saved); err != nil {
				return nil, err
			}
			if err := auth().SetRemoteToken(url, ""); err != nil {
				return nil, err
			}
		}
	}
	logins := make([]SavedLogin, 0, len(saved))
	for _, name := range slices.Sorted(maps.Keys(saved)) {
		logins = append(logins, SavedLogin{Name: name, RemoteLogin: saved[name]})
	}
	return logins, nil
}

// Used is the login the connection uses: user's if given, else the one it remembers, else
// its only one; ok false for none.
func Used(c config.Conn, user string) (l SavedLogin, ok bool, err error) {
	logins, err := Logins(c.Address)
	if err != nil {
		return SavedLogin{}, false, err
	}
	want := cmp.Or(user, c.User)
	if n := slices.IndexFunc(logins, func(l SavedLogin) bool { return l.Name == want }); n >= 0 {
		return logins[n], true, nil
	}
	if user != "" {
		return SavedLogin{}, false, fmt.Errorf("%s has no login %s: log in as them first", c.Label(), user)
	}
	if len(logins) == 1 {
		return logins[0], true, nil
	}
	return SavedLogin{}, false, nil
}

// Token is the token for the connection's login (user's, else the one it uses) and where
// it's from: remote.token when it's the connection key's and no user is asked for (never
// sent to a --remote elsewhere), else the login's name; "" for none.
func Token(c config.Conn, user string) (token, from string, err error) {
	if t := config.Remote.Token.Get(); t != "" && user == "" {
		if key, err := Lookup(config.Connection.Get()); err == nil && key.Address == c.Address {
			return t, "remote.token", nil
		}
	}
	l, ok, err := Used(c, user)
	if err != nil || !ok {
		return "", "", err
	}
	return l.Token, l.Name, nil
}

// Open is the client of the server at url with the token and the remote.* settings,
// nothing is sent yet.
func Open(url, token string, warn func(string)) (*Client, error) {
	timeout, err := time.ParseDuration(config.Remote.Timeout.Get())
	if err != nil {
		return nil, fmt.Errorf("remote.timeout: %w", err)
	}
	return New(Options{URL: url, Token: token, CAFile: config.Remote.CAFile.Get(), Timeout: timeout, Warn: warn})
}

// connectTimeout is how long a server may take to say it's there: an unreachable one tells
// the user soon, whatever remote.timeout allows a request.
const connectTimeout = 5 * time.Second

// Connect is the client of the target's server with its login's token, checked (the API's
// major version, the token), nil for this machine. config answers the server's keys from
// then on.
func Connect(ctx context.Context, t Target) (*Client, error) {
	conn, err := t.Connection()
	if err != nil || conn.Address == "" {
		return nil, err
	}
	token, from, err := Token(conn, t.User)
	if err != nil {
		return nil, err
	}
	c, err := Open(conn.Address, token, t.Warn)
	if err != nil {
		return nil, err
	}
	added := IsAdded(conn.Address)
	if added {
		c.Conn = conn.Label()
	}
	if from != "remote.token" {
		c.Login = from
	}
	handshake, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if _, err := c.Status(handshake); err != nil {
		return nil, &ConnectError{Name: c.Name(), Added: added, Err: err}
	}
	if err := c.ReadConfig(ctx); err != nil {
		return nil, err
	}
	// times show in the login's zone; this machine's when the server can't say
	me, err := c.Me(ctx)
	if err != nil {
		log.Warn("%s: display time zone: %s", c.Name(), err)
	}
	c.Timezone = deref(me.Timezone)
	return c, nil
}

// ShellArg is the value as a shell argument: quoted when it has to be.
func ShellArg(v string) string {
	if v == "" || strings.ContainsAny(v, " \t'\"$`\\") {
		return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
	}
	return v
}

// LocalServe is the client of this data's running mangal serve (its discovery file's address
// and key), nil when none runs; an error when it can't be used (another major API version).
func LocalServe(ctx context.Context) (*Client, error) {
	found, d, err := watch.Find(ctx, watch.DataDB())
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, nil
	}
	hc, err := watch.LocalClient(d.Address, 5*time.Minute)
	if err != nil {
		return nil, err
	}
	c, err := New(Options{URL: d.Address, Token: d.Key, Timeout: hc.Timeout})
	if err != nil {
		return nil, err
	}
	// its own certificate, when it has one
	c.HTTP.Transport = cmp.Or[http.RoundTripper](hc.Transport, c.HTTP.Transport)
	if _, err := c.Status(ctx); err != nil {
		return nil, fmt.Errorf("mangal serve at %s: %w", d.Address, err)
	}
	return c, nil
}

// writeConnection writes a connection key, creating the config file if needed.
func writeConnection(key string, value any) error {
	if err := config.CreateFile(); err != nil {
		return err
	}
	return config.WriteKey(key, value)
}

// saveConnection writes the connection (by its address) over the one it was, or adds it.
func saveConnection(c config.Conn) error {
	conns := connections()
	if n := slices.IndexFunc(conns, func(o config.Conn) bool { return o.Address == c.Address }); n >= 0 {
		conns[n] = c
	} else {
		conns = append(conns, c)
	}
	return writeConnection(config.Connections.Key, conns)
}

// checkName refuses a nickname another connection than the one at url has, or a bad one.
func checkName(url, name string) error {
	if err := config.ValidConnectionName(name); err != nil {
		return err
	}
	for _, c := range connections() {
		if c.Address != url && strings.EqualFold(c.Name, name) {
			return fmt.Errorf("%s is %s already: another name", name, c.Address)
		}
	}
	return nil
}

// Add adds the server at address as a connection, nicknamed name (optional): it must answer.
// With cr it's logged in too, and added only once the login works.
func Add(ctx context.Context, address, name string, cr *Credentials, warn func(string)) (config.Conn, SavedLogin, error) {
	url, err := NormalizeURL(address)
	if err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	if n := slices.IndexFunc(connections(), func(c config.Conn) bool { return c.Address == url }); n >= 0 {
		return config.Conn{}, SavedLogin{}, fmt.Errorf("%s is added already (%s): log in to it", url, connections()[n].Label())
	}
	if name != "" {
		if err := checkName(url, name); err != nil {
			return config.Conn{}, SavedLogin{}, err
		}
	}
	conn := config.Conn{Address: url, Name: name}
	if cr == nil {
		c, err := Open(url, "", warn)
		if err != nil {
			return config.Conn{}, SavedLogin{}, err
		}
		ctx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		// a server whose status needs a login answers 401: it's there
		if _, err := c.Status(ctx); err != nil && !errors.Is(err, ErrUnauthorized) {
			return config.Conn{}, SavedLogin{}, fmt.Errorf("%s: %w", url, err)
		}
		return conn, SavedLogin{}, saveConnection(conn)
	}
	l, err := obtain(ctx, url, *cr, warn)
	if err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	if err := saveLogin(url, l); err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	conn.User = l.Name
	if err := saveConnection(conn); err != nil {
		return config.Conn{}, SavedLogin{}, errors.Join(err, auth().SetRemoteLogins(url, nil))
	}
	return conn, l, nil
}

// saveLogin saves the login with the server's others, over the one of its name.
func saveLogin(url string, l SavedLogin) error {
	saved, err := auth().RemoteLogins(url)
	if err != nil {
		return err
	}
	saved[l.Name] = l.RemoteLogin
	return auth().SetRemoteLogins(url, saved)
}

// Login logs in to the connection (value: its name or address), adding the login or
// replacing the one of that user or token; the connection uses it from then on.
func Login(ctx context.Context, value string, cr Credentials, warn func(string)) (config.Conn, SavedLogin, error) {
	conn, err := Added(value)
	if err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	l, err := obtain(ctx, conn.Address, cr, warn)
	if err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	logins, err := Logins(conn.Address)
	if err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	if n := slices.IndexFunc(logins, func(o SavedLogin) bool { return o.Name == l.Name }); n >= 0 && logins[n].Token != l.Token {
		// another device's token of that login ends there (best effort)
		_, _ = removeOwnDevice(ctx, conn.Address, logins[n].Token, warn)
	}
	if err := saveLogin(conn.Address, l); err != nil {
		return config.Conn{}, SavedLogin{}, err
	}
	conn.User = l.Name
	return conn, l, saveConnection(conn)
}

// Credentials are a login's: a user's password (the server answers with this device's
// token, tui@<device>; device empty: this machine's hostname), or with no user an API token
// (mangal token add there).
type Credentials struct {
	User, Secret, Device string
}

// device is the device's name the login asks for, checked.
func (cr Credentials) device() (string, error) {
	device := cr.Device
	if device == "" {
		var err error
		if device, err = os.Hostname(); err != nil {
			return "", fmt.Errorf("this machine's name: %w", err)
		}
	}
	return device, core.CheckDeviceName(device)
}

// Check refuses what can't be sent to the server at url before anything is: no secret, a
// password over plain HTTP, a bad device name. Add and Login check it too.
func (cr Credentials) Check(url string) error {
	if cr.User == "" {
		if strings.TrimSpace(cr.Secret) == "" {
			return errors.New("no token: nothing saved")
		}
		return nil
	}
	if err := CheckPasswordAddress(url); err != nil {
		return err
	}
	if cr.Secret == "" {
		return errors.New("no password: nothing saved")
	}
	_, err := cr.device()
	return err
}

// obtain logs in on the server at url (checked): the device token for a user, else the
// API token checked there. The login is named by its user, a pasted token by its name.
func obtain(ctx context.Context, url string, cr Credentials, warn func(string)) (SavedLogin, error) {
	if err := cr.Check(url); err != nil {
		return SavedLogin{}, err
	}
	token := strings.TrimSpace(cr.Secret)
	if cr.User != "" {
		device, _ := cr.device()
		c, err := Open(url, "", warn)
		if err != nil {
			return SavedLogin{}, err
		}
		r, err := c.API.LoginDeviceWithResponse(ctx, apiv1.DeviceLogin{Name: cr.User, Password: cr.Secret, Device: device})
		if err != nil {
			return SavedLogin{}, fmt.Errorf("%s: %w", url, err)
		}
		added, err := answer(r.StatusCode(), r.Body, r.JSON201, r.JSONDefault)
		if err != nil {
			return SavedLogin{}, fmt.Errorf("%s: %w", url, err)
		}
		token = added.Secret
	}
	c, err := Open(url, token, warn)
	if err != nil {
		return SavedLogin{}, err
	}
	me, err := c.Me(ctx)
	if err != nil {
		return SavedLogin{}, fmt.Errorf("%s: %w", url, err)
	}
	if me.Kind != "token" {
		return SavedLogin{}, fmt.Errorf("%s doesn't take the token (it's %s there): nothing saved", url, me.Kind)
	}
	l := SavedLogin{Name: me.Name, RemoteLogin: cache.RemoteLogin{Token: token, TokenName: me.Name, Role: core.RoleOf(me.Scopes)}}
	if me.Owner != nil {
		l.User = *me.Owner
	}
	if cr.User != "" {
		l.Name = cmp.Or(l.User, cr.User)
	}
	return l, nil
}

// Rename sets the connection's nickname, "" goes back to its address; the connection key
// follows when it named it.
func Rename(value, name string) (config.Conn, error) {
	conn, err := Added(value)
	if err != nil {
		return config.Conn{}, err
	}
	if name != "" {
		if err := checkName(conn.Address, name); err != nil {
			return config.Conn{}, err
		}
	}
	old := conn.Label()
	conn.Name = name
	if err := saveConnection(conn); err != nil {
		return config.Conn{}, err
	}
	if strings.EqualFold(config.Connection.Get(), old) && old != conn.Label() {
		return conn, writeConnection(config.Connection.Key, conn.Label())
	}
	return conn, nil
}

// Use makes value (local, a connection's name or address) the connection from now on, with
// user's login when given.
func Use(value, user string) error {
	if c, err := Lookup(value); err == nil && c.Address == "" {
		return writeConnection(config.Connection.Key, config.LocalConnection)
	}
	conn, err := Added(value)
	if err != nil {
		return err
	}
	if user != "" {
		if _, _, err := Used(conn, user); err != nil {
			return err
		}
		conn.User = user
		if err := saveConnection(conn); err != nil {
			return err
		}
	}
	return writeConnection(config.Connection.Key, conn.Label())
}

// inUse is true when the connection key is the connection.
func inUse(c config.Conn) bool {
	key, err := Lookup(config.Connection.Get())
	return err == nil && key.Address == c.Address
}

// Logout drops the connection's login (user's, else the one it uses), removing it on the
// server first when it's a device's; notice says what became of the server's copy. An
// unreachable server doesn't stop it: its copy stays until the next login.
func Logout(ctx context.Context, value, user string, warn func(string)) (notice string, err error) {
	conn, err := Added(value)
	if err != nil {
		return "", err
	}
	l, ok, err := Used(conn, user)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s: no login to drop, name the user", conn.Label())
	}
	notice = logout(ctx, conn, l, warn)
	saved, err := auth().RemoteLogins(conn.Address)
	if err != nil {
		return "", err
	}
	delete(saved, l.Name)
	if err := auth().SetRemoteLogins(conn.Address, saved); err != nil {
		return "", err
	}
	if conn.User == l.Name {
		conn.User = ""
		return notice, saveConnection(conn)
	}
	return notice, nil
}

// logout removes the login on the server when it's a device's, saying what became of it.
func logout(ctx context.Context, conn config.Conn, l SavedLogin, warn func(string)) string {
	label := l.Name + " on " + conn.Label()
	removed, err := removeOwnDevice(ctx, conn.Address, l.Token, warn)
	switch {
	case errors.Is(err, ErrUnauthorized):
		return "forgot " + label + " (the server no longer takes it)"
	case err != nil:
		return fmt.Sprintf("forgot %s; the server couldn't remove it (%s), its copy stays until the next login", label, err)
	case removed:
		return "logged out " + label + ": its device token was removed there and forgotten here"
	}
	return "forgot " + label + "; the token stays valid on the server (remove it there)"
}

// Remove logs every login of the connection out (best effort) and forgets it, refused
// while it's in use.
func Remove(ctx context.Context, value string, warn func(string)) (notices []string, err error) {
	conn, err := Added(value)
	if err != nil {
		return nil, err
	}
	if inUse(conn) {
		return nil, fmt.Errorf("%s is in use: use another first", conn.Label())
	}
	logins, err := Logins(conn.Address)
	if err != nil {
		return nil, err
	}
	for _, l := range logins {
		notices = append(notices, logout(ctx, conn, l, warn))
	}
	if err := auth().SetRemoteLogins(conn.Address, nil); err != nil {
		return notices, err
	}
	conns := slices.DeleteFunc(connections(), func(c config.Conn) bool { return c.Address == conn.Address })
	return notices, writeConnection(config.Connections.Key, conns)
}

// removeOwnDevice removes the token on the server if it's a device's login.
func removeOwnDevice(ctx context.Context, url, token string, warn func(string)) (removed bool, err error) {
	c, err := Open(url, token, warn)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	me, err := c.Me(ctx)
	if err != nil || me.Kind != "token" || me.Device == nil {
		return false, err
	}
	r, err := c.API.RemoveMyTokenWithResponse(ctx)
	if err != nil {
		return false, err
	}
	return true, done(r.StatusCode(), r.Body, r.JSONDefault)
}

// CheckPasswordAddress refuses sending a password to the server at url in the clear: over plain
// HTTP only to this machine. Asked before the password is, Login checks it too.
func CheckPasswordAddress(url string) error {
	u, err := neturl.Parse(url)
	if err != nil {
		return err
	}
	if u.Scheme == "http" && !loopback(u.Hostname()) {
		return fmt.Errorf("a password isn't sent to %s over plain HTTP, anyone on the way could read it: use HTTPS, or an API token (made on the server)", u.Host)
	}
	return nil
}

// ConnectError is a server Connect couldn't use: it didn't answer, or it refused the token
// (errors.Is ErrUnauthorized). Each frontend says what to do.
type ConnectError struct {
	// Name is the server's (its connection's label, else its address), Added true when
	// it's a saved connection.
	Name  string
	Added bool
	Err   error
}

func (e *ConnectError) Error() string { return e.Name + ": " + e.Err.Error() }

func (e *ConnectError) Unwrap() error { return e.Err }
