package cmd

import (
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/path"
	"github.com/spf13/cobra"
)

var libraryRetitleArgs = struct {
	From     string
	ID       string
	Apply    bool
	Selector string
}{}

func init() {
	libraryCmd.AddCommand(libraryRetitleCmd)
	f := libraryRetitleCmd.Flags()
	f.StringVar(&libraryRetitleArgs.From, "from", "", "Provider to take the titles from (default: the manga's current source's)")
	f.StringVar(&libraryRetitleArgs.ID, "id", "", "The manga's id, instead of a title query")
	f.BoolVar(&libraryRetitleArgs.Apply, "apply", false, "Retitle, instead of only listing what would happen")
	f.StringVarP(&libraryRetitleArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	_ = libraryRetitleCmd.RegisterFlagCompletionFunc("from", completionProviderIDs)
}

var libraryRetitleCmd = &cobra.Command{
	Use:   "retitle <id> [title]",
	Short: "Give a library manga's chapters another provider's titles",
	Long: `Give the downloaded chapters of the library manga (id from "mangal library ls") the titles
a provider's manga has for the same chapter numbers: the manga of the library manga's current
source, or with --from the provider's manga with the --id, else the one the manga selector
picks from a search of the title (the library title without one). Every chapter is listed for
this, unavailable and retired ones too; of several with a number (scanlation groups), the
first whose title says more than the number ("Chapter 1"). A title that's only the number
never replaces one that says more.

Each chapter file gets the name the chapter name template gives it with the new title, and a
CBZ (or ZIP) with a ComicInfo.xml gets a new file with its Title and its Notes' "mangal:"
line (where the title is from) changed, every other entry copied as is; the original goes to
the trash. Its download and library chapter get the title, the download where it's from.

Only lists what would happen unless --apply is set; "mangal library undo" undoes it.`,
	Example: `  mangal library retitle 12
  mangal library retitle 12 --from mango-mangadex --apply
  mangal library retitle 12 --from mango-mangadex "Dark Gathering"
  mangal library retitle 12 --from mango-mangadex --id 7c145eb7-2ee0-4a82-8d5c-bbb7ba0a4d42`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		st := newStatus(cmd)
		defer st.Done()
		ctx := st.Context(cmd.Context())
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		if c.app != nil {
			if _, err := path.ExistingDownloads(); err != nil {
				return err
			}
		}
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		var mangaID, query string
		st.Print(func() {
			mangaID, query, err = mangaQuery(cmd, "id", libraryRetitleArgs.ID, strings.Join(args[1:], " "))
		})
		if err != nil {
			return err
		}
		ctx = st.Context(ctx)
		from := core.RetitleFrom{Provider: libraryRetitleArgs.From, MangaID: mangaID, Query: query, Selector: libraryRetitleArgs.Selector}
		// unresolved: the backend finds the manga and lists its chapters
		req := core.RetitleReq{Manga: id, Provider: libmangal.ProviderInfo{ID: from.Provider}, From: mangadata.MangaInfo{ID: from.MangaID}, Query: from.Query, Selector: from.Selector}
		st.Set(i18n.T("cli.library.retitle.planning", nil))
		plan, err := c.Changes.Plan(ctx, req)
		st.Done()
		if err != nil {
			return err
		}
		d := plan.Detail.(core.RetitleDetail)
		cmd.Println(i18n.T("cli.library.retitle.header", map[string]string{"provider": d.Provider.ID, "title": strconv.Quote(d.From.Title)}))
		printLines(cmd, plan.Lines)
		if plan.Nothing {
			cmd.Println(i18n.T("cli.library.retitle.nothing", nil))
			return nil
		}
		if !libraryRetitleArgs.Apply {
			cmd.Println(i18n.T("cli.library.retitle.apply_hint", nil))
			return nil
		}
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		printResultLines(cmd, res.Lines)
		n, _ := res.Detail.(int)
		cmd.Println(i18n.N("cli.library.retitle.done", n, nil))
		printTrash(cmd, c.Services)
		return nil
	},
}
