package cmd

import (
	"os"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui"
	"github.com/luevano/mangal/v5/tui/base"
	accountsViewer "github.com/luevano/mangal/v5/tui/model/accounts"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var accountsArgs = struct {
	Refresh bool
	Plain   bool
}{}

func init() {
	rootCmd.AddCommand(accountsCmd)
	accountsCmd.Flags().BoolVarP(&accountsArgs.Refresh, "refresh", "r", false, "Fetch the accounts instead of using the cached ones")
	accountsCmd.Flags().BoolVar(&accountsArgs.Plain, "plain", false, "Print plain lines (the default when not in a terminal)")
}

var accountsCmd = &cobra.Command{
	Use:   "accounts",
	Short: "Show the accounts mangal can use",
	Long: `Show every account mangal can use, logged in or not: the Anilist, Kitsu, MyAnimeList
and MangaUpdates
logins and the providers' accounts (e.g. the MangaPlus subscription), cached for 12 hours.
In a terminal they can be refreshed, Anilist, Kitsu, MyAnimeList or MangaUpdates logged into, or the
MangaPlus secret set.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		rc, err := connectRemote(cmd)
		if err != nil {
			return err
		}
		accounts := core.NewAccounts()
		if rc != nil {
			sayOn(cmd, rc)
			accounts = rc.Services().Accounts
		}
		if accountsArgs.Plain || !term.IsTerminal(int(os.Stdout.Fd())) {
			entries, err := accounts.List(cmd.Context(), core.AccountsOptions{Refresh: accountsArgs.Refresh})
			if err != nil {
				return err
			}
			for _, e := range entries {
				fields := []string{e.Service, e.Status}
				if e.User != "" {
					fields = append(fields, i18n.T("cli.accounts.user", map[string]string{"name": e.User}))
				}
				if !e.Expires.IsZero() {
					fields = append(fields, i18n.T("cli.accounts.expires", map[string]string{"date": display.Time(e.Expires).Format(time.DateOnly)}))
				}
				fields = append(fields, e.Details...)
				if e.Error != "" {
					fields = append(fields, i18n.T("cli.accounts.error", map[string]string{"error": e.Error}))
				}
				cmd.Println(strings.Join(fields, "  "))
			}
			return nil
		}

		if rc != nil {
			if err := tui.UseServer(cmd.Context(), rc); err != nil {
				return err
			}
		}
		return base.RunStandalone(cmd.Context(), accountsViewer.New(accountsArgs.Refresh))
	},
}
