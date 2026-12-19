package cmd

import (
	"fmt"
	"slices"

	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/skratchdot/open-golang/open"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(readCmd)
}

// openChapter opens a chapter file with the default app. Swapped in tests.
var openChapter = open.Start

var readCmd = &cobra.Command{
	Use:   "read <library manga id> (<chapter> | continue)",
	Short: "Open a library manga's chapter with the default app",
	Long: `Open a downloaded chapter of a library manga (id from "mangal library ls") with the default
app, as the TUI's library manga screen does, and mark it read (the read history and the
trackers the manga is tracked on; not with --incognito). The chapter is a selector picking
one: a number, v2:5 for volume 2's 5, @substr@, ...; "continue" is the chapter after the
last one read (the TUI's continue reading). On a server connection the server's file is
fetched into the read cache (remote.read_cache) first, the read recorded there.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		b, err := newBackend(cmd)
		if err != nil {
			return err
		}
		ctx := ctxOf(cmd)
		chapters, reads, err := core.LibraryChapters(ctx, b.Services, id)
		if err != nil {
			return err
		}
		if len(chapters) == 0 {
			return fmt.Errorf("manga %d has no downloaded chapters", id)
		}
		var d storage.Download
		if args[1] == "continue" {
			i := slices.IndexFunc(chapters, func(c core.ChapterState) bool { return c.Next })
			if i < 0 {
				cmd.Println(i18n.T("cli.read.all_read", nil))
				return nil
			}
			d = chapters[i].Download
		} else {
			downloads := make([]storage.Download, len(chapters))
			for i, c := range chapters {
				downloads[i] = c.Download
			}
			picked, err := core.PickDownloads(args[1], downloads, reads)
			if err != nil {
				return fmt.Errorf("%w (only the downloaded chapters can be read: mangal library downloads %d)", err, id)
			}
			if len(picked) != 1 {
				return fmt.Errorf("%q picks %d chapters, read one (v2:5 is volume 2's chapter 5)", args[1], len(picked))
			}
			d = picked[0]
		}
		if !d.Gone.IsZero() {
			return fmt.Errorf("chapter %g: its file is gone, one of its versions takes its place: mangal library rm %d %g", d.Chapter, id, d.Chapter)
		}
		pos := selector.Position{Volume: d.Volume, Number: d.Chapter}
		file := d.Path
		if b.rc != nil {
			st := newStatus(cmd)
			st.Set(i18n.T("cli.read.fetching", map[string]string{"chapter": pos.String()}))
			file, err = b.rc.ChapterFile(ctx, base.ReadCache(), id, d.Path)
			st.Done()
			if err != nil {
				return err
			}
		}
		if err := openChapter(file); err != nil {
			return fmt.Errorf("open %s: %w", file, err)
		}
		cmd.Println(i18n.T("cli.read.opened", map[string]string{"chapter": pos.String(), "file": file}))
		if config.Incognito {
			return nil
		}
		// opening records nothing: marking it read does, and syncs the trackers (the TUI's continue)
		m, err := b.History.Mark(ctx, core.MarkReadReq{LibraryManga: id, Chapters: pos.String()})
		if err != nil {
			return fmt.Errorf("opened, but the read isn't recorded: %w", err)
		}
		if m.Error != "" {
			cmd.PrintErrln(i18n.T("cli.read.marked_error", map[string]string{"error": m.Error}))
		}
		return nil
	},
}
