package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	lmanilist "github.com/luevano/libmangal/metadata/anilist"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	anilistViewer "github.com/luevano/mangal/v5/tui/model/anilist"
	"github.com/luevano/mangal/v5/web/apiv1"
	"github.com/samber/lo"
	"github.com/skratchdot/open-golang/open"
	"github.com/spf13/cobra"
)

var anilistLoginArgs = struct {
	ID      string
	Secret  string
	Browser bool
	Pin     bool
}{}

var anilistClientArgs = struct {
	Clear bool
}{}

func init() {
	rootCmd.AddCommand(anilistCmd)
	anilistCmd.AddCommand(anilistLoginCmd)
	anilistLoginCmd.Flags().StringVar(&anilistLoginArgs.ID, "id", "", "ID of the Anilist API client (asked when missing, the last one is kept)")
	anilistLoginCmd.Flags().StringVar(&anilistLoginArgs.Secret, "secret", "", "Secret of the Anilist API client, without it the login is an implicit grant")
	_ = anilistLoginCmd.Flags().MarkDeprecated("secret", "it ends up in the shell history and the process list; leave it out to be asked for it")
	anilistLoginCmd.Flags().BoolVar(&anilistLoginArgs.Browser, "browser", false, "Also open the address in the browser")
	anilistCmd.AddCommand(anilistClientCmd)
	anilistClientCmd.Flags().BoolVar(&anilistClientArgs.Clear, "clear", false, "Remove the saved API client")
	anilistLoginCmd.Flags().BoolVar(&anilistLoginArgs.Pin, "pin", false, "Log in with AniList's pin page, the client's redirect URL must be "+lmanilist.OAuthPinURL+" (default from metadata.anilist.redirect)")
}

var anilistCmd = &cobra.Command{
	Use:   "anilist",
	Short: "Log in to Anilist",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return base.RunStandalone(cmd.Context(), anilistViewer.New())
	},
}

var anilistLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to Anilist without the TUI, also with the browser on another machine",
	Long: `Log in to Anilist with an Anilist API client (https://anilist.co/settings/developer,
redirect URL ` + oauth.AnilistServerCallbackURL + `), for headless use.

The authorize address is printed: open it in any browser and allow mangal. A browser on
this machine comes back to mangal by itself; on another machine the page it ends up on
won't load, paste its address (it has the token after #access_token=, or the code) here.

With --pin (or metadata.anilist.redirect = "pin") there's no callback server: the API
client's redirect URL must be ` + lmanilist.OAuthPinURL + ` instead, AniList
shows the code (the token without a secret) on that page, paste it here. For when the
browser is on another machine, or mangal's port is taken. With metadata.anilist.redirect
= "server" the redirect URL is serve.url's /oauth/al/callback: a login started on that
server ends there by itself, this one gets the code to paste on its page. AniList allows
one redirect URL per client: use one client per mode.

On a server connection the login is the server's (its API client, no --id, --secret or
--pin): the address is printed, the login ends by itself when AniList comes back to the
server (redirect mode server), or paste what the page shows; ctrl+c cancels.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if done, err := remoteTrackerLogin(cmd, "anilist", "Anilist", anilistLoginArgs.Browser,
			anilistLoginArgs.ID != "" || anilistLoginArgs.Secret != "" || anilistLoginArgs.Pin); done {
			return err
		}
		in := bufio.NewReader(cmd.InOrStdin())
		id, secret := anilistLoginArgs.ID, anilistLoginArgs.Secret
		if id == "" {
			savedID, savedSecret, err := anilist.Client()
			if err != nil {
				return err
			}
			label := i18n.T("cli.login.client_id", map[string]string{"name": "Anilist API"}) + ": "
			if savedID != "" {
				label = i18n.T("cli.login.client_id_saved", map[string]string{"name": "Anilist API", "id": savedID}) + ": "
			}
			if id, err = prompt(cmd, in, label); err != nil {
				return err
			}
			if id == "" {
				id = savedID
			}
			if secret == "" {
				label := i18n.T("cli.login.client_secret", nil) + ": "
				if id == savedID && savedSecret != "" {
					label = i18n.T("cli.login.client_secret_saved", nil) + ": "
				}
				if secret, err = readSecret(cmd, in, label); err != nil {
					return err
				}
				switch {
				case secret == "-":
					secret = ""
				case secret == "" && id == savedID:
					secret = savedSecret
				}
			}
		}
		pin := anilistLoginArgs.Pin || anilist.Pin()
		manual := manualLogin(cmd, in, anilistLoginArgs.Browser)
		out := cmd.ErrOrStderr()
		server, err := anilist.ServerRedirect()
		if err != nil && !pin {
			return err
		}
		switch {
		case pin:
			manual.Show = func(authURL string) {
				showAuthURL(out, authURL, anilistLoginArgs.Browser)
				fmt.Fprintln(out, i18n.T("cli.login.anilist_pin", nil))
			}
		case server != "":
			manual.Show = serverShow(out, anilistLoginArgs.Browser)
		default:
			manual.NoServer = func(err error) {
				fmt.Fprintln(out, i18n.T("cli.login.no_callback_server", map[string]string{"error": err.Error(), "url": lmanilist.OAuthPinURL}))
			}
		}
		user, err := anilist.LoginManual(cmd.Context(), id, secret, pin, manual)
		if err != nil {
			return fmt.Errorf("anilist login: %w", err)
		}
		cmd.Println(i18n.T("cli.login.logged_in", map[string]string{"site": "Anilist", "name": strconv.Quote(user.Name())}))
		return nil
	},
}

var anilistClientCmd = &cobra.Command{
	Use:   "client",
	Short: "Save the Anilist API client new logins use",
	Long: `Save the client ID and secret of your Anilist API client (https://anilist.co/settings/developer),
kept with the logins; without a secret the login is an implicit grant. Both are asked, the
secret without echo, or read from stdin a line each. On a server it's the server's client,
every user's login goes through (admin). Its redirect URL must be
` + oauth.AnilistServerCallbackURL + `, or ` + lmanilist.OAuthPinURL + `
with metadata.anilist.redirect = "pin", or serve.url's /oauth/al/callback with "server" (a
server behind a proxy: the browser isn't on its machine); the one to register is printed.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return setAPIClient(cmd, "anilist", "Anilist", anilistClientArgs.Clear, i18n.T("cli.login.client_secret", nil)+": ")
	},
}

// remoteTrackerLogin logs the connection's user into the tracker on its server (the
// server's API client: no client flags), done is false without a connection. It waits for
// the login to end in the browser (the server's callback) and takes a paste meanwhile.
func remoteTrackerLogin(cmd *cobra.Command, source, name string, browser, clientFlags bool) (done bool, err error) {
	rc, err := connectRemote(cmd)
	if err != nil || rc == nil {
		return err != nil, err
	}
	sayOn(cmd, rc)
	if clientFlags {
		return true, errors.New("on a server its API client is used (mangal " + source + " client), --id, --secret and --pin are this machine's")
	}
	ctx := ctxOf(cmd)
	started, err := rc.TrackerLogin(ctx, source, apiv1.TrackerLogin{})
	if err != nil {
		return true, fmt.Errorf("%s login: %w", source, err)
	}
	out := cmd.ErrOrStderr()
	showAuthURL(out, lo.FromPtr(started.Url), browser)
	fmt.Fprintln(out, i18n.T("cli.login.waiting_server", nil))
	type result struct {
		account string
		err     error
	}
	results := make(chan result, 2)
	go func() {
		account, err := rc.TrackerWait(ctx, source)
		results <- result{account, err}
	}()
	go func() {
		// one paste: a bad one ends the server's login
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		if line = strings.TrimSpace(line); line == "" {
			return
		}
		r, err := rc.TrackerLogin(ctx, source, apiv1.TrackerLogin{Paste: &line})
		results <- result{lo.FromPtr(r.Account), err}
	}()
	r := <-results
	if r.err != nil {
		return true, fmt.Errorf("%s login: %w", source, r.err)
	}
	cmd.Println(i18n.T("cli.login.logged_in", map[string]string{"site": name, "name": strconv.Quote(r.account)}))
	return true, nil
}

// serverShow is Manual.Show of a login coming back to a mangal serve (redirect mode
// server) that isn't this process: its page shows the code to paste.
func serverShow(out io.Writer, browser bool) func(string) {
	return func(authURL string) {
		showAuthURL(out, authURL, browser)
		fmt.Fprintln(out, i18n.T("cli.login.server_code", nil))
	}
}

// manualLogin prints the authorize address (and opens it with browser) and takes the
// pasted addresses from in, a line each.
func manualLogin(cmd *cobra.Command, in *bufio.Reader, browser bool) oauth.Manual {
	out := cmd.ErrOrStderr()
	pasted := make(chan string)
	go func() {
		defer close(pasted)
		for {
			line, err := in.ReadString('\n')
			if line = strings.TrimSpace(line); line != "" {
				pasted <- line
			}
			if err != nil {
				return
			}
		}
	}()
	return oauth.Manual{
		Pasted: pasted,
		Show: func(authURL string) {
			showAuthURL(out, authURL, browser)
			fmt.Fprintln(out, i18n.T("cli.login.waiting_browser", nil))
		},
		BadPaste: func(err error) {
			fmt.Fprintln(out, i18n.T("cli.login.bad_paste", map[string]string{"error": err.Error()}))
		},
	}
}

// showAuthURL prints the authorize address, also opened with browser.
func showAuthURL(out io.Writer, authURL string, browser bool) {
	fmt.Fprintf(out, "%s\n\n  %s\n\n", i18n.T("cli.login.open_address", nil), authURL)
	if browser {
		if err := open.Start(authURL); err != nil {
			fmt.Fprintln(out, i18n.T("cli.warning", map[string]string{"text": i18n.T("cli.login.no_browser", map[string]string{"error": err.Error()})}))
		}
	}
}
