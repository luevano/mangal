package cmd

import (
	"bufio"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/spf13/cobra"
)

var (
	readerConnectArgs struct{ NoTrackers bool }
	readerSyncArgs    core.ReaderSyncOptions
)

func init() {
	rootCmd.AddCommand(readerCmd)
	readerCmd.AddCommand(readerLsCmd, readerConnectCmd, readerDisconnectCmd, readerSyncCmd)
	readerConnectCmd.Flags().BoolVar(&readerConnectArgs.NoTrackers, "no-trackers", false, "What's read there doesn't count on your trackers")
	f := readerSyncCmd.Flags()
	f.BoolVar(&readerSyncArgs.All, "all", false, "Everything ever read there, not only since the last sync")
	f.BoolVar(&readerSyncArgs.Plan, "plan", false, "Only list what would be marked read")
}

var readerCmd = &cobra.Command{
	Use:   "reader",
	Short: "Mark read what you read on Komga or Kavita",
	Long: `Connect the servers you read your library on: what's read there is marked read in mangal, and on
your trackers. "mangal serve" does it on its own every jobs.readers.interval.

A file is matched by its folder and name, so the library may be mounted elsewhere there. A
volume's file marks the chapters whose pages you read. Nothing is ever marked unread, and
nothing is written to the reader.`,
}

func readersOf(cmd *cobra.Command) (core.Readers, error) {
	svc, err := newServices(cmd)
	if err != nil {
		return nil, err
	}
	return svc.Readers, nil
}

func printReader(cmd *cobra.Command, c core.ReaderConn) {
	args := map[string]string{"name": c.Name, "reader": c.Reader, "url": c.URL, "account": c.Account}
	if c.URL == "" {
		cmd.Println(i18n.T("cli.reader.none", args))
		return
	}
	cmd.Println(i18n.T("cli.reader.connected", args))
	if c.NamesOnly {
		cmd.Println(i18n.T("cli.reader.names_only", nil))
	}
	if l := c.Last; l != nil {
		args := map[string]string{"at": display.Time(l.At).Format(time.DateTime), "marked": strconv.Itoa(l.Marked), "unmatched": strconv.Itoa(l.Unmatched), "error": l.Error}
		if l.Error != "" {
			cmd.Println(i18n.T("cli.reader.failed", args))
		} else {
			cmd.Println(i18n.T("cli.reader.last", args))
		}
	}
}

var readerLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "The readers and your connections to them",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		svc, err := readersOf(cmd)
		if err != nil {
			return err
		}
		list, err := svc.List(ctxOf(cmd))
		if err != nil {
			return err
		}
		for _, c := range list {
			printReader(cmd, c)
		}
		return nil
	},
}

var readerConnectCmd = &cobra.Command{
	Use:   "connect <reader> <address>",
	Short: "Connect your account of a reader (its API key is asked for)",
	Long: `The API key is made in the reader's user settings, and kept with mangal's other logins. On Komga, use an
admin's key: anyone else only gets the files' names, not their folders, so chapters in volume folders
aren't marked read.`,
	Example: "  mangal reader connect komga http://192.168.1.10:25600\n  mangal reader connect kavita https://kavita.example.com",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := readersOf(cmd)
		if err != nil {
			return err
		}
		key, err := readSecret(cmd, bufio.NewReader(cmd.InOrStdin()), i18n.T("cli.reader.key", nil)+": ")
		if err != nil {
			return err
		}
		conn, err := svc.Connect(ctxOf(cmd), core.ReaderConnect{Reader: args[0], URL: args[1], Key: key, NoTrackers: readerConnectArgs.NoTrackers})
		if err != nil {
			return err
		}
		printReader(cmd, conn)
		return nil
	},
}

var readerDisconnectCmd = &cobra.Command{
	Use:   "disconnect <reader>",
	Short: "Forget your connection to a reader; what it marked read stays",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := readersOf(cmd)
		if err != nil {
			return err
		}
		if err := svc.Disconnect(ctxOf(cmd), args[0]); err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.reader.removed", map[string]string{"name": args[0]}))
		return nil
	},
}

var readerSyncCmd = &cobra.Command{
	Use:   "sync <reader>",
	Short: "Mark read what you read there since the last sync",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := readersOf(cmd)
		if err != nil {
			return err
		}
		res, err := svc.Sync(ctxOf(cmd), args[0], readerSyncArgs)
		if err != nil {
			return err
		}
		for _, m := range res.Mangas {
			cmd.Println(i18n.T("cli.reader.would", map[string]string{"title": m.Title, "chapters": library.Ranges(m.Chapters)}))
		}
		if res.UnmatchedCount > 0 {
			cmd.Println(i18n.N("cli.reader.unmatched", res.UnmatchedCount, nil))
			for _, p := range res.Unmatched {
				cmd.Println("  " + p)
			}
			if more := res.UnmatchedCount - len(res.Unmatched); more > 0 {
				cmd.Println("  +" + strconv.Itoa(more))
			}
		}
		if len(res.Synced) > 0 {
			cmd.Println(i18n.T("cli.reader.synced", map[string]string{"trackers": strings.Join(res.Synced, ", ")}))
		}
		if res.TrackerError != "" {
			cmd.PrintErrln(i18n.T("cli.reader.trackers_failed", map[string]string{"error": res.TrackerError}))
		}
		if readerSyncArgs.Plan {
			cmd.Println(i18n.N("cli.reader.plan", res.Marked, nil))
		} else {
			cmd.Println(i18n.N("cli.reader.marked", res.Marked, nil))
		}
		return nil
	},
}
