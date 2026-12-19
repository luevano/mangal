package cmd

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var libraryURLsArgs = struct {
	All bool
}{}

func init() {
	libraryCmd.AddCommand(libraryURLsCmd)
	libraryURLsCmd.Flags().BoolVar(&libraryURLsArgs.All, "all", false, "Look every source up again (refresh the stored urls, ask for the gone ones), not only those without one")
}

var libraryURLsCmd = &cobra.Command{
	Use:   "urls",
	Short: "Look the web pages of the library's sources up",
	Long: `Look the web page (url) of each library source (a provider's manga) without one up on its
provider, by its manga id, and record it; a source the provider doesn't have any more is
marked gone (its old url kept) and isn't asked again. --all looks every source up again:
stale urls are refreshed, gone sources asked again. Downloads, moves and scans record the url
when they know it, this is for the sources recorded before.

A provider is asked one manga at a time with a pause of jobs.delay_min to jobs.delay_max
between them, watch.parallel_providers providers at once; the sources of providers not
installed or off in jobs.urls.providers (MangaPlus by default) are skipped. Prints each
source looked up and what was found.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		rep, err := c.Library.LookupSourceURLs(changeCtx(cmd, st), core.SourceURLsOptions{All: libraryURLsArgs.All})
		st.Clear()
		// the server's job says what it did, in a line
		if c.Remote != "" {
			if rep.Summary != "" {
				cmd.Println(rep.Summary)
			}
			return err
		}
		for _, s := range rep.Skipped {
			cmd.Println(i18n.T("cli.urls.skipped", map[string]string{"what": s}))
		}
		var filled, gone, failed int
		for _, r := range rep.Results {
			line := fmt.Sprintf("%d  %s  %s %s  ", r.Manga, r.Title, r.Provider, r.MangaID)
			switch {
			case r.Err == nil:
				filled++
				line += r.URL
			case errors.Is(r.Err, core.ErrNotFound):
				gone++
				line += i18n.T("cli.urls.gone", map[string]string{"error": r.Err.Error()})
			default:
				failed++
				line += i18n.T("cli.urls.error", map[string]string{"error": r.Err.Error()})
			}
			cmd.Println(line)
		}
		if len(rep.Results) == 0 && err == nil {
			cmd.Println(i18n.T("cli.urls.nothing", nil))
			return nil
		}
		cmd.Println(i18n.T("cli.urls.done", map[string]string{"found": strconv.Itoa(filled), "gone": strconv.Itoa(gone), "failed": strconv.Itoa(failed)}))
		return err
	},
}
