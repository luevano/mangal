package cmd

import (
	"fmt"
	"strconv"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

func init() {
	libraryCmd.AddCommand(libraryAheadCmd)
}

var libraryAheadCmd = &cobra.Command{
	Use:   "ahead <id> [chapters|default]",
	Short: "Show or set how many next chapters are downloaded while someone reads a manga",
	Long: `While someone reads the manga in the web reader, "mangal serve" downloads its next chapters into
the library from its current provider, processed and put in volumes like any other download.
0 downloads none, default follows download.ahead (0 unless set).`,
	Example: `  mangal library ahead 12
  mangal library ahead 12 3
  mangal library ahead 12 default`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		var own *int
		if len(args) == 2 && args[1] != "default" {
			n, err := strconv.Atoi(args[1])
			if err != nil {
				return fmt.Errorf("%q isn't a number of chapters, or default", args[1])
			}
			own = &n
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		var ahead core.Ahead
		if len(args) == 1 {
			ahead, err = svc.Library.Ahead(cmd.Context(), id)
		} else {
			ahead, err = svc.Library.SetAhead(cmd.Context(), id, own)
		}
		if err != nil {
			return err
		}
		key := "cli.ahead.default"
		if ahead.Own != nil {
			key = "cli.ahead.own"
		}
		cmd.Println(i18n.T(key, map[string]string{"n": strconv.Itoa(ahead.Chapters())}))
		return nil
	},
}
