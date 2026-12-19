package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"strconv"

	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	myAnimeListViewer "github.com/luevano/mangal/v5/tui/model/myanimelist"
	"github.com/spf13/cobra"
)

var myAnimeListLoginArgs = struct {
	Browser bool
}{}

var myAnimeListClientArgs = struct {
	Clear bool
}{}

func init() {
	rootCmd.AddCommand(myAnimeListCmd)
	myAnimeListCmd.AddCommand(myAnimeListLoginCmd)
	myAnimeListLoginCmd.Flags().BoolVar(&myAnimeListLoginArgs.Browser, "browser", false, "Also open the address in the browser")
	myAnimeListCmd.AddCommand(myAnimeListClientCmd)
	myAnimeListClientCmd.Flags().BoolVar(&myAnimeListClientArgs.Clear, "clear", false, "Remove the saved API client")
}

const myAnimeListSetup = `MyAnimeList needs the client ID of a MyAnimeList API client: register one at
https://myanimelist.net/apiconfig (App Type "other", App Redirect URL
` + oauth.MyAnimeListServerCallbackURL + `, or serve.url's /oauth/mal/callback with
metadata.myanimelist.redirect = "server") and save its ID with "mangal myanimelist client"
(the secret only for other App Types).`

var myAnimeListCmd = &cobra.Command{
	Use:   "myanimelist",
	Short: "Log in to MyAnimeList",
	Long: `Log in to MyAnimeList, to sync the reading progress (read.history.myanimelist).

` + myAnimeListSetup,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return base.RunStandalone(cmd.Context(), myAnimeListViewer.New())
	},
}

var myAnimeListLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to MyAnimeList without the TUI, also with the browser on another machine",
	Long: `Log in to MyAnimeList for headless use.

The authorize address is printed: open it in any browser and allow mangal. A browser on
this machine comes back to mangal by itself; on another machine the page it ends up on
won't load, paste its address (it has the code) here. With metadata.myanimelist.redirect
= "server" the server's page shows the code to paste.

On a server connection the login is the server's: the address is printed, the login ends by
itself when MyAnimeList comes back to the server (redirect mode server), or paste the
address the page ends on; ctrl+c cancels.

` + myAnimeListSetup,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if done, err := remoteTrackerLogin(cmd, "myanimelist", "MyAnimeList", myAnimeListLoginArgs.Browser, false); done {
			return err
		}
		in := bufio.NewReader(cmd.InOrStdin())
		manual := manualLogin(cmd, in, myAnimeListLoginArgs.Browser)
		if server, err := myanimelist.ServerRedirect(); err != nil {
			return err
		} else if server != "" {
			manual.Show = serverShow(cmd.ErrOrStderr(), myAnimeListLoginArgs.Browser)
		}
		user, err := myanimelist.LoginManual(cmd.Context(), manual)
		if err != nil {
			return fmt.Errorf("myanimelist login: %w", err)
		}
		cmd.Println(i18n.T("cli.login.logged_in", map[string]string{"site": "MyAnimeList", "name": strconv.Quote(user.Name())}))
		return nil
	},
}

var myAnimeListClientCmd = &cobra.Command{
	Use:   "client",
	Short: "Save the MyAnimeList API client mangal logs in with",
	Long: `Save the client ID (and secret, only for App Types other than "other") of your
MyAnimeList API client, kept with the logins (auth.keyring keeps them in the OS keyring).
Both are asked, the secret without echo, or read from stdin a line each. On a server it's
the server's client, every user's login goes through (admin).

` + myAnimeListSetup,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return setAPIClient(cmd, "myanimelist", "MyAnimeList", myAnimeListClientArgs.Clear, i18n.T("cli.login.client_secret_optional", nil)+": ")
	},
}

// setAPIClient asks for the tracker's API client and saves it (on the connection's server),
// clear removes it.
func setAPIClient(cmd *cobra.Command, source, name string, clear bool, secretLabel string) error {
	rc, err := connectRemote(cmd)
	if err != nil {
		return err
	}
	accounts := core.NewAccounts()
	if rc != nil {
		sayOn(cmd, rc)
		accounts = rc.Services().Accounts
	}
	ctx := cmd.Context()
	if clear {
		if err := accounts.SetAPIClient(ctx, source, "", nil); err != nil {
			return err
		}
		successf(cmd, "%s", i18n.T("cli.login.client_removed", map[string]string{"name": name}))
		return nil
	}
	if rc != nil {
		// only an admin reads the server's clients: refused before asking for the secret
		if _, err := accounts.APIClients(ctx); err != nil {
			return err
		}
	}
	in := bufio.NewReader(cmd.InOrStdin())
	id, err := prompt(cmd, in, i18n.T("cli.login.client_id", map[string]string{"name": name})+": ")
	if err != nil {
		return err
	}
	if id == "" {
		return errors.New("empty client id, --clear removes the saved one")
	}
	secret, err := readSecret(cmd, in, secretLabel)
	if err != nil {
		return err
	}
	if err := accounts.SetAPIClient(ctx, source, id, &secret); err != nil {
		return err
	}
	successf(cmd, "%s", i18n.T("cli.login.client_saved", map[string]string{"name": name}))
	if clients, err := accounts.APIClients(ctx); err == nil {
		for _, c := range clients {
			if c.Source == source {
				cmd.PrintErrln(i18n.T("cli.login.redirect_url", map[string]string{"url": c.RedirectURL, "register": c.RegisterURL}))
			}
		}
	}
	return nil
}
