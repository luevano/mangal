package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	lmanilist "github.com/luevano/libmangal/metadata/anilist"
	"github.com/luevano/mangal/v5/auth/oauth"
	"github.com/luevano/mangal/v5/client/anilist"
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
			label := "Anilist API client ID: "
			if savedID != "" {
				label = fmt.Sprintf("Anilist API client ID (enter for %s): ", savedID)
			}
			if id, err = prompt(cmd, in, label); err != nil {
				return err
			}
			if id == "" {
				id = savedID
			}
			if secret == "" {
				label := "Client secret (empty for an implicit grant): "
				if id == savedID && savedSecret != "" {
					label = `Client secret (enter for the saved one, "-" for an implicit grant): `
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
				fmt.Fprintln(out, "AniList then shows a code: paste it here and press enter:")
			}
		case server != "":
			manual.Show = serverShow(out, anilistLoginArgs.Browser)
		default:
			manual.NoServer = func(err error) {
				fmt.Fprintf(out, "The callback server can't start (%s): paste the address the browser ends up on,\nor log in with --pin (a client with the redirect URL %s).\n", err, lmanilist.OAuthPinURL)
			}
		}
		user, err := anilist.LoginManual(cmd.Context(), id, secret, pin, manual)
		if err != nil {
			return fmt.Errorf("anilist login: %w", err)
		}
		cmd.Printf("logged in to Anilist as %q\n", user.Name())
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
		return setAPIClient(cmd, "anilist", "Anilist", anilistClientArgs.Clear, "Client secret (empty for an implicit grant): ")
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
	sayOn(cmd, rc.URL)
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
	fmt.Fprintln(out, "Waiting for the login to finish in the browser. Or paste the code (or the address")
	fmt.Fprintln(out, "the page ends on) and press enter:")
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
	cmd.Printf("logged in to %s as %q\n", name, r.account)
	return true, nil
}

// serverShow is Manual.Show of a login coming back to a mangal serve (redirect mode
// server) that isn't this process: its page shows the code to paste.
func serverShow(out io.Writer, browser bool) func(string) {
	return func(authURL string) {
		showAuthURL(out, authURL, browser)
		fmt.Fprintln(out, "The server's page then shows a code: paste it here and press enter:")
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
			fmt.Fprintln(out, "Waiting for the browser. If it runs on another machine, paste the address of the page")
			fmt.Fprintln(out, "it ends up on (it won't load) and press enter:")
		},
		BadPaste: func(err error) {
			fmt.Fprintf(out, "Can't use that (%s), paste the address again:\n", err)
		},
	}
}

// showAuthURL prints the authorize address, also opened with browser.
func showAuthURL(out io.Writer, authURL string, browser bool) {
	fmt.Fprintf(out, "Open this address in a browser and allow mangal:\n\n  %s\n\n", authURL)
	if browser {
		if err := open.Start(authURL); err != nil {
			fmt.Fprintf(out, "warning: couldn't open the browser: %s\n", err)
		}
	}
}
