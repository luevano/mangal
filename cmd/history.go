package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/sanitize"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(historyCmd)
	historyCmd.AddCommand(historyClearCmd)
	historyClearCmd.Flags().BoolVarP(&historyClearArgs.Yes, "yes", "y", false, "Clear without asking")
	historyCmd.AddCommand(historyMarkCmd)
	f := historyMarkCmd.Flags()
	f.StringVarP(&historyMarkArgs.Chapters, "chapters", "c", "", `The chapters, as mangal inline's: numbers (v2:5: volume 2's 5), ranges ("-12" is every chapter up to 12, "-v2:5" up to volume 2's 5), @substr@, lists, new, unread`)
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
			cmd.Println(i18n.T("cli.history.none", nil))
			return nil
		}

		const when = "2006-01-02 15:04"
		if mangaID != "" {
			for _, r := range reads {
				cmd.Println(i18n.N("cli.history.chapter", r.Count, map[string]string{"volume": fmt.Sprint(r.Volume), "chapter": fmt.Sprint(r.Chapter), "title": sanitize.Text(r.ChapterTitle), "last": display.Time(r.Last).Format(when)}))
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
			cmd.Println(i18n.N("cli.history.manga", m.chapters, map[string]string{"title": sanitize.Text(m.title), "provider": m.provider, "manga_id": sanitize.Text(m.id), "chapter": fmt.Sprint(m.last), "last": display.Time(m.lastRead).Format(when)}))
		}
		return nil
	},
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
			cmd.Println(i18n.T("cli.history.none", nil))
			return nil
		}
		reads := plan.Detail.([]storage.Read)
		if !historyClearArgs.Yes && !confirm(cmd, i18n.N("cli.history.clear_ask", len(reads), nil)) {
			cmd.Println(i18n.T("cli.history.clear_no", nil))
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
			id, err := parseMangaID(cmd, args[0])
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
	args := map[string]string{"selected": strconv.Itoa(m.Chapters)}
	if unread {
		cmd.Println(i18n.N("cli.history.marked_unread", m.Changed, args))
	} else {
		cmd.Println(i18n.N("cli.history.marked_read", m.Changed, args))
	}
	if len(m.Synced) != 0 {
		cmd.Println(i18n.T("cli.history.sent", map[string]string{"trackers": strings.Join(m.Synced, ", ")}))
	}
	if m.Error != "" {
		cmd.PrintErrln(i18n.T("cli.warning", map[string]string{"text": m.Error}))
	}
}
