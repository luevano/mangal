package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/sanitize"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(historyCmd)
	historyCmd.AddCommand(historyClearCmd)
	historyClearCmd.Flags().BoolVarP(&historyClearArgs.Yes, "yes", "y", false, "Clear without asking")
	historyCmd.AddCommand(historyMarkCmd)
	f := historyMarkCmd.Flags()
	f.StringVarP(&historyMarkArgs.Chapters, "chapters", "c", "", `The chapters, as mangal inline's: numbers, ranges ("-12" is every chapter up to 12), @substr@, lists, new, unread`)
	f.BoolVar(&historyMarkArgs.Unread, "unread", false, "Mark them unread: their reads are forgotten (the trackers keep theirs)")
	f.StringVar(&historyMarkArgs.Provider, "provider", "", "Mark this provider's manga (--manga-id) instead of a library manga")
	f.StringVar(&historyMarkArgs.MangaID, "manga-id", "", "The --provider's manga")
	_ = historyMarkCmd.RegisterFlagCompletionFunc("provider", completionProviderIDs)
	_ = historyMarkCmd.MarkFlagRequired("chapters")
	historyMarkCmd.MarkFlagsRequiredTogether("provider", "manga-id")
}

// providerManga are the optional [provider [manga-id]] args, empty for any.
func providerManga(args []string) (provider, mangaID string) {
	if len(args) > 0 {
		provider = args[0]
	}
	if len(args) > 1 {
		mangaID = args[1]
	}
	return provider, mangaID
}

var historyCmd = &cobra.Command{
	Use:   "history [provider [manga-id]]",
	Short: "List the chapters read",
	Long: `List the mangas read, last read first, or the chapters read of one provider or manga
(provider and manga ids as shown in the list). Reads are recorded when read.history.local
is set (the default).`,
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completionFirstProvider,
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		provider, mangaID := providerManga(args)
		reads, err := svc.History.List(ctxOf(cmd), provider, mangaID)
		if err != nil {
			return err
		}
		if len(reads) == 0 {
			cmd.Println("no history")
			return nil
		}

		const when = "2006-01-02 15:04"
		if mangaID != "" {
			for _, r := range reads {
				cmd.Printf("vol %g ch %g  %s  read %s, last %s\n", r.Volume, r.Chapter, sanitize.Text(r.ChapterTitle), times(r.Count), r.Last.Format(when))
			}
			return nil
		}

		type manga struct {
			provider, id, title string
			chapters            int
			// last is the last chapter read (reads are last read first)
			last     float32
			lastRead time.Time
		}
		var mangas []*manga
		byKey := map[[2]string]*manga{}
		for _, r := range reads {
			key := [2]string{r.Provider, r.MangaID}
			m := byKey[key]
			if m == nil {
				m = &manga{provider: r.Provider, id: r.MangaID, title: r.MangaTitle, last: r.Chapter, lastRead: r.Last}
				byKey[key] = m
				mangas = append(mangas, m)
			}
			m.chapters++
		}
		for _, m := range mangas {
			cmd.Printf("%s  %s %s  %s, last ch %g on %s\n", sanitize.Text(m.title), m.provider, sanitize.Text(m.id), stringutil.Quantify(m.chapters, "chapter", "chapters"), m.last, m.lastRead.Format(when))
		}
		return nil
	},
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

var historyClearArgs = struct {
	Yes bool
}{}

var historyClearCmd = &cobra.Command{
	Use:               "clear [provider [manga-id]]",
	Short:             "Forget the chapters read",
	Long:              `Forget every chapter read, or those of one provider or manga. "mangal library undo" brings them back.`,
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completionFirstProvider,
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		provider, mangaID := providerManga(args)
		plan, err := svc.Changes.Plan(ctxOf(cmd), core.HistoryClearReq{Provider: provider, MangaID: mangaID})
		if err != nil {
			return err
		}
		if plan.Nothing {
			cmd.Println("no history")
			return nil
		}
		reads := plan.Detail.([]storage.Read)
		if !historyClearArgs.Yes && !confirm(cmd, fmt.Sprintf("Forget %s?", stringutil.Quantify(len(reads), "read chapter", "read chapters"))) {
			cmd.Println("nothing cleared (--yes clears without asking)")
			return nil
		}
		st := newStatus(cmd)
		defer st.Done()
		res, err := svc.Changes.ApplyPlan(ctxOf(cmd), plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		printResultLines(cmd, res.Lines)
		return nil
	},
}

var historyMarkArgs = struct {
	Chapters string
	Unread   bool
	Provider string
	MangaID  string
}{}

var historyMarkCmd = &cobra.Command{
	Use:   "mark (<library-id> | --provider <provider> --manga-id <id>) -c <chapters>",
	Short: "Mark chapters read or unread",
	Long: `Mark chapters of a library manga (id from "mangal library ls": its downloaded chapters) or of a
provider's manga (its chapters on the provider) read without opening them: a chapter read
already is left as is, and the highest one marked counts as read on the trackers the manga
is tracked on. --unread forgets their reads; the trackers keep theirs.`,
	Example: `  mangal history mark 12 -c -40
  mangal history mark 12 -c 41,43 --unread
  mangal history mark --provider mango-mangadex --manga-id d64b0768-bebe-433c-b923-99870503c0a3 -c 1-10`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := historyMarkArgs
		req := core.MarkReadReq{Provider: a.Provider, MangaID: a.MangaID, Chapters: a.Chapters, Unread: a.Unread}
		switch {
		case a.Provider != "" && len(args) > 0:
			return fmt.Errorf("a library manga or --provider, not both")
		case len(args) > 0:
			id, err := parseMangaID(args[0])
			if err != nil {
				return err
			}
			req.LibraryManga = id
		case a.Provider == "":
			return fmt.Errorf("which manga: its id, or --provider and --manga-id")
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		m, err := svc.History.Mark(ctxOf(cmd), req)
		if err != nil {
			return err
		}
		printMarked(cmd, m, a.Unread)
		return nil
	},
}

// printMarked says what a mark did.
func printMarked(cmd *cobra.Command, m core.MarkedRead, unread bool) {
	verb := "read"
	if unread {
		verb = "unread"
	}
	cmd.Printf("marked %s %s (of %d selected)\n", stringutil.Quantify(m.Changed, "chapter", "chapters"), verb, m.Chapters)
	if m.Skipped != 0 {
		cmd.PrintErrf("note: %d without a provider's manga (a scanned folder's) aren't in the history\n", m.Skipped)
	}
	if len(m.Synced) != 0 {
		cmd.Printf("sent to %s\n", strings.Join(m.Synced, ", "))
	}
	if m.Error != "" {
		cmd.PrintErrf("warning: %s\n", m.Error)
	}
}
