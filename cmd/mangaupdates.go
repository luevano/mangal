package cmd

import (
	"github.com/luevano/mangal/v5/tui/base"
	muViewer "github.com/luevano/mangal/v5/tui/model/mangaupdates"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(mangaUpdatesCmd)
}

var mangaUpdatesCmd = &cobra.Command{
	Use:   "mangaupdates",
	Short: "Log in to MangaUpdates",
	Long: `Log in to MangaUpdates with your user name and password, to sync the reading
progress (read.history.mangaupdates). Only the session token is saved, never the password.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return base.RunStandalone(cmd.Context(), muViewer.New())
	},
}
