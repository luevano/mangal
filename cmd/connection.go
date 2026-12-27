package cmd

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/meta"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var remoteArgs = struct {
	Remote string
	Local  bool
}{}

// remoteTarget is the command's backend: --remote, else the connection key unless --local.
func remoteTarget(cmd *cobra.Command) remote.Target {
	return remote.Target{Remote: remoteArgs.Remote, Local: remoteArgs.Local, Warn: remoteWarn(cmd)}
}

func remoteWarn(cmd *cobra.Command) func(string) {
	return func(msg string) { cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": msg})) }
}

// connectRemote is the client of the command's server, checked (the API version, the
// token), nil for this machine.
func connectRemote(cmd *cobra.Command) (*remote.Client, error) {
	rc, err := remote.Connect(ctxOf(cmd), remoteTarget(cmd))
	if rc != nil {
		display.UseZone(rc.Timezone)
	}
	return rc, err
}

// sayOn tells where a command acts, before its plan or answer: a saved connection makes every
// later command act there. On stderr, stdout stays what scripts read.
func sayOn(cmd *cobra.Command, rc *remote.Client) {
	cmd.PrintErrln(i18n.T("cli.connection.on", map[string]string{"name": rc.Name()}))
}

// newServices are the command's services: this machine's core, or the connection's server.
func newServices(cmd *cobra.Command) (core.Services, error) {
	rc, err := connectRemote(cmd)
	if err != nil {
		return core.Services{}, err
	}
	if rc != nil {
		sayOn(cmd, rc)
		return rc.Services(), nil
	}
	c, err := newCore()
	if err != nil {
		return core.Services{}, err
	}
	return c.Services, nil
}

// backend is what a command works on: this machine's core (app), or the connection's server
// (rc); Services are the one's in use.
type backend struct {
	core.Services
	app *core.Core
	rc  *remote.Client
}

// newBackend is the command's backend, a server's says "on nas".
func newBackend(cmd *cobra.Command) (backend, error) {
	rc, err := connectRemote(cmd)
	if err != nil {
		return backend{}, err
	}
	if rc != nil {
		sayOn(cmd, rc)
		return backend{Services: rc.Services(), rc: rc}, nil
	}
	app, err := newCore()
	if err != nil {
		return backend{}, err
	}
	return backend{Services: app.Services, app: app}, nil
}

// acquire is the client of the provider with the id: this machine's, or the server's, browsed
// through it.
func (b backend) acquire(ctx context.Context, cmd *cobra.Command, id string) (*libmangal.Client, error) {
	if b.rc != nil {
		loader, err := b.rc.Loader(ctx, id)
		if err != nil {
			return nil, err
		}
		return client.Acquire(ctx, loader)
	}
	c, warnings, err := client.AcquireByID(ctx, id)
	for _, w := range warnings {
		cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": w}))
	}
	return c, err
}

// search searches several providers at once.
func (b backend) search(ctx context.Context, cmd *cobra.Command, req core.SearchReq) <-chan core.SearchResult {
	if b.app != nil {
		return b.app.Search(ctx, req)
	}
	return core.SearchWith(ctx, req, func(ctx context.Context, provider, query string) (libmangal.ProviderInfo, []mangadata.Manga, error) {
		c, err := b.acquire(ctx, cmd, provider)
		if err != nil {
			return libmangal.ProviderInfo{}, nil, err
		}
		mangas, err := c.SearchMangasContext(ctx, query)
		return c.Info(), mangas, err
	})
}

// usersOf are the users and tokens the command manages: the connection's server's, else this
// machine's.
func usersOf(cmd *cobra.Command) (core.Users, bool, error) {
	rc, err := connectRemote(cmd)
	if err != nil {
		return nil, false, err
	}
	if rc != nil {
		sayOn(cmd, rc)
		return rc.Services().Users, true, nil
	}
	return core.NewUsers(), false, nil
}

func init() {
	f := rootCmd.PersistentFlags()
	f.StringVar(&remoteArgs.Remote, "remote", "", "For this run, the `mangal serve` to use (a connection's name or address), instead of the connection")
	f.BoolVar(&remoteArgs.Local, "local", false, "For this run, this machine, instead of the connection")
	rootCmd.MarkFlagsMutuallyExclusive("remote", "local")

	rootCmd.AddCommand(connectionCmd)
	connectionCmd.AddCommand(connectionLsCmd, connectionAddCmd, connectionLoginCmd, connectionLogoutCmd, connectionUseCmd, connectionRenameCmd, connectionRmCmd, connectionStatusCmd)
}

var connectionCmd = &cobra.Command{
	Use:     "connection",
	Aliases: []string{"remote"},
	Short:   "Pick the backend the TUI and the CLI use: this machine or a mangal serve",
	Long: `A frontend (the TUI, the CLI) has one connection: local (this machine) or a mangal serve.
A connection is a server's address, with a nickname if you give it one (else it goes by its
address), and any number of logins there: one per user, or a pasted API token. It uses one of
them, the one it was last logged in or switched to.

  mangal connection add <address> [--name N]      add a server (no login)
  mangal connection login <connection> [--user U] log in to it (another user: another login)
  mangal connection use <connection|local> [--user U]

"use" saves it for every later run (the key connection, MANGAL_CONNECTION for one process),
--remote <connection> and --local are for one run; <connection> is a nickname or an address.
mangal serve itself ignores it. The logins are saved apart from mangal.toml (with auth.keyring
in the OS keyring). remote.token (MANGAL_REMOTE_TOKEN) is sent only to the connection key's
server. Over plain HTTP to another machine a password is refused, a token can be read on the
way: a warning says so, use HTTPS (remote.ca_file for a private CA).`,
}

var connectionArgs = struct {
	User, Device, Name string
}{}

func init() {
	for _, c := range []*cobra.Command{connectionLoginCmd, connectionLogoutCmd, connectionUseCmd} {
		c.Flags().StringVarP(&connectionArgs.User, "user", "u", "", "The login: a user, or an API token's name")
	}
	connectionLoginCmd.Flags().Lookup("user").Usage = "Log in as this user (asked on a terminal, empty for an API token)"
	connectionLoginCmd.Flags().StringVar(&connectionArgs.Device, "device", "", "This device's name there, its token is tui@<device> (the hostname by default)")
	connectionAddCmd.Flags().StringVar(&connectionArgs.Name, "name", "", "A nickname for it (else it goes by its address)")
}

// connectionOf is the connection of the command's argument, else the one in use (an
// address not added too).
func connectionOf(cmd *cobra.Command, args []string) (config.Conn, error) {
	conn, err := remoteTarget(cmd).Connection()
	if len(args) == 1 {
		conn, err = remote.Lookup(args[0])
	}
	if err == nil && conn.Address == "" {
		err = errors.New("that's this machine: a connection's name or address is needed")
	}
	return conn, err
}

var connectionLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List the connections with their logins, the ones in use marked",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		current, err := remoteTarget(cmd).Connection()
		if err != nil {
			return err
		}
		inUse := func(on bool) string {
			if on {
				return "  " + i18n.T("cli.connection.in_use", nil)
			}
			return ""
		}
		w := cmd.OutOrStdout()
		fmt.Fprintf(w, "local  %s%s\n", i18n.T("cli.connection.this_machine", nil), inUse(current.Address == ""))
		conns := remote.Connections()
		if current.Address != "" && !remote.IsAdded(current.Address) {
			conns = append(conns, current)
		}
		for _, c := range conns {
			line := c.Label()
			if c.Name != "" {
				line += "  " + c.Address
			}
			if !remote.IsAdded(c.Address) {
				line += "  " + i18n.T("cli.connection.not_added", nil)
			}
			token, from, err := remote.Token(c, "")
			if err != nil {
				return err
			}
			if from == "remote.token" {
				line += "  remote.token"
			}
			fmt.Fprintln(w, line+inUse(c.Address == current.Address))
			logins, err := remote.Logins(c.Address)
			if err != nil {
				return err
			}
			if len(logins) == 0 && token == "" {
				fmt.Fprintln(w, "  └─ "+i18n.T("cli.connection.not_logged_in", nil))
				continue
			}
			tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
			for i, l := range logins {
				used := ""
				if from == l.Name {
					used = "\t" + i18n.T("cli.connection.used", nil)
				}
				fmt.Fprintf(tw, "  %s %s\t%s\t%s%s\n", branch(i == len(logins)-1), l.Name, cmp.Or(l.Role, "?"), cmp.Or(l.TokenName, i18n.T("cli.connection.login_unknown", nil)), used)
			}
			if err := tw.Flush(); err != nil {
				return err
			}
		}
		return nil
	},
}

var connectionAddCmd = &cobra.Command{
	Use:   "add <address>",
	Short: "Add a mangal serve as a connection (no login yet)",
	Long: `Add the mangal serve at the address as a connection, once it answers. It goes by its
address, or by --name's nickname. Then mangal connection login logs in to it.`,
	Example: `  mangal connection add https://mangal.example.com
  mangal connection add http://nas.lan:6977 --name nas`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, _, err := remote.Add(ctxOf(cmd), args[0], connectionArgs.Name, nil, remoteWarn(cmd))
		if err != nil {
			return err
		}
		label := conn.Label()
		if conn.Name != "" {
			label += " (" + conn.Address + ")"
		}
		cmd.Println(i18n.T("cli.connection.added", map[string]string{"connection": label, "command": "mangal connection login " + remote.ShellArg(conn.Label())}))
		return nil
	},
}

// askLogin asks for the login's user (on a terminal, unless --user), and its password or API
// token; --device's name is checked.
func askLogin(cmd *cobra.Command, url string) (remote.Credentials, error) {
	in := bufio.NewReader(cmd.InOrStdin())
	cr := remote.Credentials{User: connectionArgs.User, Device: connectionArgs.Device}
	var err error
	if _, tty := terminal(cmd.InOrStdin()); tty && cr.User == "" {
		if cr.User, err = readLine(cmd, in, i18n.T("cli.connection.ask_user", map[string]string{"url": url})+": ", false); err != nil {
			return cr, err
		}
	}
	if cr.User == "" {
		cr.Secret, err = readSecret(cmd, in, i18n.T("cli.connection.ask_token", map[string]string{"url": url})+": ")
		return cr, err
	}
	if err := remote.CheckPasswordAddress(url); err != nil {
		return cr, err
	}
	if cmd.Flags().Changed("device") {
		if err := core.CheckDeviceName(cr.Device); err != nil {
			return cr, err
		}
	}
	cr.Secret, err = readSecret(cmd, in, i18n.T("cli.connection.ask_password", map[string]string{"user": cr.User})+": ")
	return cr, err
}

var connectionLoginCmd = &cobra.Command{
	Use:   "login <connection>",
	Short: "Log in to a connection: adds the login, or refreshes it; it's the one used from now on",
	Long: `Log in to the connection (its nickname or address; added with mangal connection add) with a
user and password, once: the server answers with this device's token (tui@<hostname>, or
--device's name; the user's permissions of the moment; it ends with the user's logins) and the
password isn't kept. A password is refused over plain HTTP except to this machine. With an empty
user, an API token is asked for and checked there. Without a terminal, stdin's line is the token,
or the password with --user. Each user (or token) is a login of its own: logging in again as
one replaces its login, as another adds one. The connection uses the new login from then on.`,
	Example: `  mangal connection login nas --user david
  mangal connection login https://mangal.example.com --user kid --device living-room
  echo "$TOKEN" | mangal connection login nas`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := remote.Added(args[0])
		if err != nil {
			return err
		}
		cr, err := askLogin(cmd, conn.Address)
		if err != nil {
			return err
		}
		conn, l, err := remote.Login(ctxOf(cmd), conn.Address, cr, remoteWarn(cmd))
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.connection.logged_in", map[string]string{"connection": conn.Label(), "name": l.Name, "role": l.Role, "token": l.TokenName}))
		return nil
	},
}

var connectionLogoutCmd = &cobra.Command{
	Use:   "logout <connection>",
	Short: "Drop one login of a connection (--user's, else the one it uses)",
	Long: `Forget a login of the connection: --user's (a user, or an API token's name), else the one it
uses. A device's login (a user's) is removed on the server first; when the server can't be
reached it's still forgotten here, its copy there stays until the next login. A pasted API token
stays valid on the server ("mangal token rm" there). The connection and its other logins stay.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		notice, err := remote.Logout(ctxOf(cmd), args[0], connectionArgs.User, remoteWarn(cmd))
		if err != nil {
			return err
		}
		cmd.Println(notice)
		return nil
	},
}

var connectionUseCmd = &cobra.Command{
	Use:   "use <connection|local>",
	Short: "Use this backend from now on (with --user's login), every later run too",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := remote.Use(args[0], connectionArgs.User); err != nil {
			return err
		}
		on := config.Connection.Get()
		if conn, err := remote.Lookup(on); err == nil && conn.Address != "" {
			if l, ok, err := remote.Used(conn, ""); err == nil && ok {
				on = i18n.T("cli.connection.as", map[string]string{"connection": on, "name": l.Name})
			}
		}
		cmd.Println(i18n.T("cli.connection.now_on", map[string]string{"connection": on}))
		if name, set := config.EnvVar(config.Connection.Key); set {
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.connection.env_overrides", map[string]string{"env": name})}))
		}
		return nil
	},
}

var connectionRenameCmd = &cobra.Command{
	Use:   "rename <connection> <name>",
	Short: "Give a connection a nickname (\"\" goes back to its address)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		old, err := remote.Added(args[0])
		if err != nil {
			return err
		}
		conn, err := remote.Rename(old.Address, args[1])
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.connection.renamed", map[string]string{"old": old.Label(), "new": conn.Label()}))
		if env, set := config.EnvVar(config.Connection.Key); set && strings.EqualFold(config.Connection.Get(), old.Label()) {
			cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.connection.env_still_says", map[string]string{"env": env, "connection": old.Label()})}))
		}
		return nil
	},
}

var connectionRmCmd = &cobra.Command{
	Use:   "rm <connection>",
	Short: "Log out of a connection and forget it",
	Long: `Log every login of the connection out (as connection logout: a device's token is removed on the
server, best effort) and forget it. Refused for the one in use.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		conn, err := remote.Added(args[0])
		if err != nil {
			return err
		}
		notices, err := remote.Remove(ctxOf(cmd), conn.Address, remoteWarn(cmd))
		for _, n := range notices {
			cmd.Println(n)
		}
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.connection.removed", map[string]string{"connection": conn.Label()}))
		return nil
	},
}

var connectionStatusCmd = &cobra.Command{
	Use:   "status [connection]",
	Short: "Show the backend the commands use and who the server takes the token for",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			if url, err := remoteTarget(cmd).Address(); err == nil && url == "" {
				cmd.Println(i18n.T("cli.connection.on_local", nil))
				return nil
			}
		}
		conn, err := connectionOf(cmd, args)
		if err != nil {
			return err
		}
		token, from, err := remote.Token(conn, "")
		if err != nil {
			return err
		}
		if from == "" {
			from = i18n.T("cli.connection.no_login", nil)
		}
		rc, err := remote.Open(conn.Address, token, remoteWarn(cmd))
		if err != nil {
			return err
		}
		if remote.IsAdded(conn.Address) {
			rc.Conn = conn.Label()
		}
		cmd.Println(i18n.T("cli.connection.status_server", map[string]string{"address": conn.Address, "name": rc.Name()}))
		cmd.Println(i18n.T("cli.connection.status_login", map[string]string{"login": from}))
		st, err := rc.Status(ctxOf(cmd))
		if err != nil {
			return fmt.Errorf("%s: %w", conn.Address, err)
		}
		version := "?"
		if st.Version != nil {
			version = *st.Version
		}
		cmd.Printf("mangal %s, API %s\n", version, st.ApiVersion)
		me, err := rc.Me(ctxOf(cmd))
		if err != nil {
			return fmt.Errorf("%s: %w", conn.Address, err)
		}
		cmd.Println(i18n.T("cli.connection.status_as", map[string]string{"kind": string(me.Kind), "name": me.Name, "scopes": strings.Join(me.Scopes, ", ")}))
		return nil
	},
}

// How a command works with the connection.
const (
	// connFollows: on a server it goes through the server
	connFollows = "follows"
	// connThisMachine: always this machine, whatever the connection
	connThisMachine = "this machine"
)

// commandClass is how every runnable command works with the connection, by its path without
// mangal (TestEveryCommandHasAClass), serverRefuses for what can't run on a server.
var commandClass = map[string]string{
	"": connFollows,

	"library rename": connFollows, "library mark": connFollows, "library rewrite-metadata": connFollows, "library cover ls": connFollows, "library cover fetch": connFollows, "library cover add": connFollows, "library cover use": connFollows, "library cover rm": connFollows, "library cover set": connFollows, "library cover precedence": connFollows, "library volume ls": connFollows, "library volume tag": connFollows, "library volume lookup": connFollows, "library volume sources": connFollows, "library volume set": connFollows, "library volume cover": connFollows, "library volume covers": connFollows, "library volume layout": connFollows, "library volume make": connFollows, "library version ls": connFollows, "library version use": connFollows, "library version rm": connFollows, "library version keep-original": connFollows, "library version processing": connFollows, "library processing profile ls": connFollows, "library processing profile add": connFollows, "library processing profile set": connFollows, "library processing profile rm": connFollows, "library version info": connFollows, "library version fetch": connFollows, "library version repack": connFollows, "library merge": connFollows, "library rm": connFollows,
	"library trash": connFollows, "library trash empty": connFollows, "library undo": connFollows, "library ls": connFollows,
	"library downloads": connFollows, "library scan": connFollows, "library hold": connFollows,
	"library bind": connFollows, "library fill": connFollows, "library retitle": connFollows, "library track": connFollows, "library track reads": connFollows, "library urls": connFollows, "library move": connFollows, "library source": connFollows,
	"library upgrade": connFollows, "library ids": connFollows, "library origin": connFollows, "library add": connFollows, "library ahead": connFollows,
	"read":      connFollows,
	"reader ls": connFollows, "reader connect": connFollows, "reader disconnect": connFollows, "reader sync": connFollows,
	"notifications": connFollows, "notifications read": connFollows, "notifications unread": connFollows, "notifications clear": connFollows,
	"migrate": connFollows, "history": connFollows, "history clear": connFollows, "history mark": connFollows, "health": connFollows, "health fix": connFollows, "health status": connFollows,
	"providers up": connFollows, "providers ls": connFollows, "providers disable": connFollows, "providers enable": connFollows, "logs": connFollows, "accounts": connFollows, "api": connFollows, "web": connFollows,
	"config info": connFollows, "config get": connFollows, "config set": connFollows, "config history": connFollows, "config undo": connFollows,
	"watch add": connFollows, "watch ls": connFollows, "watch rm": connFollows, "watch check": connFollows, "watch hold": connFollows,
	"watch log": connFollows, "watch move": connFollows, "watch pause": connFollows, "watch resume": connFollows, "watch set": connFollows, "watch stale": connFollows,
	"jobs": connFollows, "jobs run": connFollows, "jobs set": connFollows, "jobs pause": connFollows, "jobs resume": connFollows,
	"search": connFollows, "bind": connFollows, "bind ls": connFollows,
	"user add": connFollows, "user passwd": connFollows, "user perms": connFollows, "user rename": connFollows, "user use": connFollows,
	"user logout": connFollows, "user rm": connFollows, "user ls": connFollows, "user roles": connFollows,
	"token add": connFollows, "token perms": connFollows, "token ls": connFollows, "token rm": connFollows,

	"serve": connThisMachine, "serve token": connThisMachine, "connection ls": connThisMachine, "connection add": connThisMachine, "connection rm": connThisMachine, "connection rename": connThisMachine,
	"connection use": connThisMachine, "connection status": connThisMachine, "connection login": connThisMachine, "connection logout": connThisMachine,
	"config write": connThisMachine, "config edit": connThisMachine, "config clean": connThisMachine, "config export": connThisMachine, "config import": connThisMachine,
	"path": connThisMachine, "cache clear": connThisMachine, "version": connThisMachine, "templates funcs": connThisMachine,
	"templates exec": connThisMachine, "formats": connThisMachine, "script doc": connThisMachine, "providers new": connThisMachine,
	"anilist": connThisMachine, "anilist login": connFollows, "kitsu": connThisMachine, "myanimelist": connThisMachine, "mangaupdates": connThisMachine,
	"myanimelist login": connFollows, "myanimelist client": connFollows, "anilist client": connFollows,
	"inline json": connFollows, "inline download": connFollows, "script": connFollows,
}

// serverRefuses are the commands that can't run on a server, with why: never on this machine
// while the user believes they're on the server.
var serverRefuses = map[string]string{
	"notify webhook": "a webhook is a secret and secrets aren't sent over HTTP: set it on the server's machine",
	"providers add":  "it installs code on the server's machine, that's a terminal's job there",
	"providers rm":   "it removes code from the server's machine, that's a terminal's job there",
}

// requestFlags are the flags of server settings a command sends with its request on a
// server: they apply to that request only.
var requestFlags = map[string][]string{
	"inline download": {"language", "nsfw", "avoid-duplicate-chapters", "show-unavailable-chapters", "show-retired-chapters", "search-metadata"},
}

// commandKey is the command's entry in commandClass.
func commandKey(cmd *cobra.Command) string {
	return strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), meta.AppName))
}

// checkConnection refuses what the command can't do on its connection, before it does
// anything; warnings are what a server's connection makes pointless.
func checkConnection(cmd *cobra.Command) (warnings []string, err error) {
	path := commandKey(cmd)
	class := commandClass[path]
	if class == connThisMachine {
		if remoteArgs.Remote != "" {
			return nil, fmt.Errorf("mangal %s always runs on this machine: --remote doesn't apply", path)
		}
		return nil, nil
	}
	url, err := remoteTarget(cmd).Address()
	// the TUI opens at the picker with this
	if err != nil && !cmd.HasParent() {
		return nil, nil
	}
	if err != nil || url == "" {
		return nil, err
	}
	name := remote.Name(url)
	if why, ok := serverRefuses[path]; ok {
		return nil, fmt.Errorf("mangal %s doesn't run on %s: %s (--local for this machine)", path, name, why)
	}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if slices.Contains(requestFlags[path], f.Name) {
			return
		}
		if keys := f.Annotations[configKeyAnnotation]; err == nil && len(keys) == 1 && config.Side(keys[0]) != config.SideClient {
			err = fmt.Errorf("--%s: %s is %s's setting: an admin changes it there, then this runs with it", f.Name, keys[0], name)
		}
	})
	if err != nil {
		return nil, err
	}
	for _, key := range config.Keys() {
		if env, set := config.EnvVar(key); set && config.Side(key) == config.SideServer {
			warnings = append(warnings, fmt.Sprintf("%s has no effect on %s: %s is its setting", env, name, key))
		}
	}
	return warnings, nil
}

// branch draws a login under its connection in ls: the last one closes the tree.
func branch(last bool) string {
	if last {
		return "└─"
	}
	return "├─"
}
