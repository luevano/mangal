package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/remote"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(userCmd)
}

var userCmd = &cobra.Command{
	Use:     "user",
	Aliases: []string{"users"},
	Short:   "Manage the users who log into mangal serve",
	Long: `The users log into mangal serve: the web UI's login page, or basic auth (name and
password) for OPDS readers. They're kept in the data db (passwords as argon2id hashes),
each with a role (reader, downloader, manager, admin) or their own set of permissions:
"mangal user roles --all" says what each allows. A running server sees changes within
seconds; a new password ends the user's logins, new permissions apply to them. No server needs to run:
they're changed in the data db of this config. There's always one: "mangal", an admin
without a password, is made when there's none (mangal on this machine is a user too, see
auth.user); a user without a password can't log in, "mangal user passwd" gives one. On a server
(the connection), the server's users, with an admin's login; a password isn't sent there over
plain HTTP, except to this machine.`,
	Args: cobra.NoArgs,
}

var userArgs = struct {
	Role  string
	Perms []string
}{}

// permsFlags are --role and --perms (added to the role's).
func permsFlags(cmd *cobra.Command, role *string, perms *[]string) {
	cmd.Flags().StringVar(role, "role", "", "A role: reader, downloader, manager, admin (mangal user roles)")
	cmd.Flags().StringSliceVar(perms, "perms", nil, "Permissions on top of the role, or instead of it: "+strings.Join(core.Scopes, ", "))
}

func init() {
	userCmd.AddCommand(userAddCmd)
	permsFlags(userAddCmd, &userArgs.Role, &userArgs.Perms)
}

var userAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a user",
	Long: `Add a user; the password is asked twice (without echo), or read from stdin (one line).
The first user is an admin, the others readers unless --role or --perms say. Every user has
progress (their own reads and trackers), whatever the permissions given.`,
	Example: `  mangal user add david
  mangal user add kid
  mangal user add friend --role downloader --perms tokens
  mangal user add guest --perms read`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := core.CheckUserName(args[0]); err != nil {
			return err
		}
		perms, err := core.WithRole(userArgs.Role, userArgs.Perms)
		if err != nil {
			return err
		}
		users, err := passwordUsers(cmd)
		if err != nil {
			return err
		}
		password, err := askPassword(cmd)
		if err != nil {
			return err
		}
		u, err := users.Add(ctxOf(cmd), args[0], password, perms)
		if err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.added", map[string]string{"name": strconv.Quote(u.Name), "role": u.Role, "perms": strings.Join(u.Perms, ", ")}))
		return nil
	},
}

func init() {
	userCmd.AddCommand(userPasswdCmd)
}

var userPasswdCmd = &cobra.Command{
	Use:   "passwd <name>",
	Short: "Change a user's password (their logins end)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		users, err := passwordUsers(cmd)
		if err != nil {
			return err
		}
		password, err := askPassword(cmd)
		if err != nil {
			return err
		}
		if err := users.SetPassword(ctxOf(cmd), args[0], password); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.password_changed", map[string]string{"name": strconv.Quote(args[0])}))
		return nil
	},
}

var userPermsArgs = struct {
	Role  string
	Perms []string
}{}

func init() {
	userCmd.AddCommand(userPermsCmd)
	permsFlags(userPermsCmd, &userPermsArgs.Role, &userPermsArgs.Perms)
}

var userPermsCmd = &cobra.Command{
	Use:   "perms <name> [permissions]",
	Short: "Set a user's role or permissions (their logins get them at once)",
	Long: `Set a user's role or permissions (their logins get them at once). Every user keeps
progress (their own reads and trackers); an API token can go without (mangal token perms).`,
	Example: `  mangal user perms kid --role downloader
  mangal user perms friend --role reader --perms tokens
  mangal user perms guest read`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		perms := userPermsArgs.Perms
		if len(args) == 2 {
			perms = append(perms, strings.Split(args[1], ",")...)
		}
		perms, err := core.WithRole(userPermsArgs.Role, perms)
		if err != nil {
			return err
		}
		users, _, err := usersOf(cmd)
		if err != nil {
			return err
		}
		if err := users.SetPerms(ctxOf(cmd), args[0], perms); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.perms_changed", map[string]string{"name": strconv.Quote(args[0])}))
		return nil
	},
}

func init() {
	userCmd.AddCommand(userRenameCmd)
}

var userRenameCmd = &cobra.Command{
	Use:   "rename <name> <new name>",
	Short: "Rename a user, with their history, tokens and auth.user (their logins end)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		users, _, err := usersOf(cmd)
		if err != nil {
			return err
		}
		if err := users.Rename(ctxOf(cmd), args[0], args[1]); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.renamed", map[string]string{"old": strconv.Quote(args[0]), "new": strconv.Quote(args[1])}))
		return nil
	},
}

func init() {
	userCmd.AddCommand(userUseCmd)
}

var userUseCmd = &cobra.Command{
	Use:   "use <name>",
	Short: "Be this user on this machine (the TUI, the CLI: auth.user)",
	Long: `Make the user mangal on this machine (the TUI, the CLI, scripts; auth.user in mangal.toml):
their read history, search history and AniList/Kitsu/MyAnimeList/MangaUpdates accounts from now on. No
password needed, whoever runs mangal here owns its files anyway.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		users, onServer, err := usersOf(cmd)
		if err != nil {
			return err
		}
		if onServer {
			if err := users.UseLocal(ctxOf(cmd), args[0]); err != nil {
				return err
			}
			successf(cmd, "%s", i18n.T("cli.user.server_user", map[string]string{"name": strconv.Quote(args[0])}))
			return nil
		}
		if err := core.NewUsers().UseLocal(ctxOf(cmd), args[0]); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.local_user", map[string]string{"name": strconv.Quote(args[0])}))
		restartNotice(cmd, "auth.user")
		return nil
	},
}

func init() {
	userCmd.AddCommand(userLogoutCmd)
}

var userLogoutCmd = &cobra.Command{
	Use:   "logout <name>",
	Short: "End a user's logins (every browser and app)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		users, _, err := usersOf(cmd)
		if err != nil {
			return err
		}
		if err := users.EndLogins(ctxOf(cmd), args[0]); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.logins_ended", map[string]string{"name": strconv.Quote(args[0])}))
		return nil
	},
}

func init() {
	userCmd.AddCommand(userRmCmd)
}

var userRmCmd = &cobra.Command{
	Use:     "rm <name>",
	Aliases: []string{"remove"},
	Short:   "Remove a user (their logins end)",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		users, _, err := usersOf(cmd)
		if err != nil {
			return err
		}
		// their processing profiles stay, without an owner (only a count: no reason to fail)
		var kept int
		if svc, err := newServices(cmd); err == nil {
			if list, err := svc.Versions.Profiles(cmd.Context()); err == nil {
				for _, p := range list {
					if !p.Global && !p.Ownerless && strings.EqualFold(p.Owner, args[0]) {
						kept++
					}
				}
			}
		}
		if err := users.Remove(ctxOf(cmd), args[0]); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.user.removed", map[string]string{"name": strconv.Quote(args[0])}))
		if kept != 0 {
			cmd.Println(i18n.N("cli.user.profiles_kept", kept, nil))
		}
		return nil
	},
}

func init() {
	userCmd.AddCommand(userLsCmd)
}

var userLsCmd = &cobra.Command{
	Use:     "ls",
	Aliases: []string{"list"},
	Short:   "List the users",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		users, onServer, err := usersOf(cmd)
		if err != nil {
			return err
		}
		list, err := users.List(ctxOf(cmd))
		if err != nil {
			return err
		}
		if len(list) == 0 {
			cmd.Println(i18n.T("cli.user.none", nil))
			return nil
		}
		local := ""
		if !onServer {
			if local, err = core.LocalUser(); err != nil {
				return err
			}
		}
		for _, u := range list {
			last := i18n.T("cli.user.never_logged_in", nil)
			switch {
			case !u.Password:
				last = i18n.T("cli.user.no_password", nil)
			case !u.LastLogin.IsZero():
				last = i18n.T("cli.user.last_login", map[string]string{"date": display.Time(u.LastLogin).Format(time.DateTime)})
			}
			switch {
			case onServer && u.Local:
				last += ", the server's machine's user"
			case !onServer && u.Name == local:
				last += ", this machine's user"
			}
			cmd.Printf("%s  %s: %s  (%s)\n", u.Name, u.Role, strings.Join(u.Perms, ", "), last)
		}
		return nil
	},
}

var userRolesArgs = struct {
	All bool
}{}

func init() {
	userCmd.AddCommand(userRolesCmd)
	userRolesCmd.Flags().BoolVar(&userRolesArgs.All, "all", false, "Also every permission, with what it allows")
}

var userRolesCmd = &cobra.Command{
	Use:   "roles",
	Short: "What each role (and with --all each permission) allows",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		roles, perms := core.Roles, core.Permissions
		rc, err := connectRemote(cmd)
		if err != nil {
			return err
		}
		if rc != nil {
			sayOn(cmd, rc)
			if roles, perms, err = rc.Permissions(ctxOf(cmd)); err != nil {
				return err
			}
		}
		for _, r := range roles {
			cmd.Printf("%-10s  %s\n            (%s)\n", r.Name, r.Line, strings.Join(r.Perms, ", "))
		}
		cmd.Println(i18n.T("cli.user.roles_tokens", nil))
		if !userRolesArgs.All {
			return nil
		}
		cmd.Println()
		for _, p := range perms {
			implies := ""
			if len(p.Implies) != 0 {
				implies = " " + i18n.T("cli.user.implies", map[string]string{"perms": strings.Join(p.Implies, ", ")})
			}
			cmd.Printf("%-10s  %s%s\n", p.Name, p.Line, implies)
		}
		return nil
	},
}

// passwordUsers are usersOf's, refused before the password is asked when it would go to the
// server over plain HTTP (as the login's).
func passwordUsers(cmd *cobra.Command) (core.Users, error) {
	users, onServer, err := usersOf(cmd)
	if err != nil || !onServer {
		return users, err
	}
	url, err := remoteTarget(cmd).Address()
	if err != nil {
		return nil, err
	}
	return users, remote.CheckPasswordAddress(url)
}

// askPassword reads a new password (twice on a terminal).
func askPassword(cmd *cobra.Command) (string, error) {
	in := bufio.NewReader(cmd.InOrStdin())
	password, err := readSecret(cmd, in, i18n.T("cli.user.password", nil)+": ")
	if err != nil {
		return "", err
	}
	if len(password) < core.MinPasswordLen {
		return "", fmt.Errorf("the password needs %d characters or more", core.MinPasswordLen)
	}
	if _, ok := terminal(cmd.InOrStdin()); ok {
		again, err := readSecret(cmd, in, i18n.T("cli.user.password_again", nil)+": ")
		if err != nil {
			return "", err
		}
		if again != password {
			return "", errors.New("the passwords differ")
		}
	}
	return password, nil
}
