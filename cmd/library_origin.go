package cmd

import (
	"strings"

	"github.com/luevano/mangal/v5/core"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var libraryOriginArgs = struct {
	ID       string
	Chapters string
	Paths    []string
	Selector string
	Apply    bool
}{}

func init() {
	libraryCmd.AddCommand(libraryOriginCmd)
	f := libraryOriginCmd.Flags()
	f.StringVar(&libraryOriginArgs.ID, "id", "", "The site manga's id, instead of a search")
	f.StringVarP(&libraryOriginArgs.Chapters, "chapters", "c", "", "Chapter selector of the provider's chapters (numbers, v<vol>:<num>, [from]-[to], @substr@, lists; default: those without a manga id)")
	f.StringSliceVar(&libraryOriginArgs.Paths, "path", nil, "Chapter files, instead of --chapters")
	f.StringVarP(&libraryOriginArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	f.BoolVar(&libraryOriginArgs.Apply, "apply", false, "Set it, instead of only listing what would happen")
	libraryOriginCmd.MarkFlagsMutuallyExclusive("chapters", "path")
}

var libraryOriginCmd = &cobra.Command{
	Use:   "origin <library id> <provider> [title]",
	Short: "Give chosen chapters the site manga they came from",
	Long: `Set the site manga of chapters of the library manga (id from "mangal library ls") downloaded
from the provider: those without a manga id by default ("no source id" in library upgrade,
health L12), --chapters or --path for others (a chapter that came from a manga the site
split or merged). The manga is --id (asked of the site once, so a typo isn't recorded; a
provider that can't get a manga by id says it isn't checked), else the one the manga
selector picks from a search of the title (the library manga's by default), one request.

Only the chapters' records change: no source is added to the library manga, no file or
folder moves, no watch changes; library undo reverts it. Where the site can tell a chapter's
manga from its URL, "mangal library ids <library id> --provider <provider>" finds it for
each chapter instead.

Only lists what would happen unless --apply is set.`,
	Example: `  mangal library origin 12 mango-mangadex
  mangal library origin 12 mango-mangadex "Berserk Official Colored" --apply
  mangal library origin 12 mango-mangadex --id 801513ba-a712-498c-8f57-cae55b38cc92 -c v2:5,10-12`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		manga, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		id, query, err := mangaQuery(cmd, "id", libraryOriginArgs.ID, strings.Join(args[2:], " "))
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		ctx := changeCtx(cmd, st)
		a := libraryOriginArgs
		plan, err := c.Changes.Plan(ctx, core.OriginReq{Manga: manga, Provider: args[1], MangaID: id, Query: query, Selector: a.Selector, Chapters: a.Chapters, Paths: a.Paths})
		st.Clear()
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		switch {
		case plan.Nothing:
			cmd.Println("nothing to set")
			return nil
		case !a.Apply:
			cmd.Println("run with --apply to set it")
			return nil
		}
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		n, _ := res.Detail.(int)
		cmd.Printf("set the site manga of %s\n", stringutil.Quantify(n, "chapter", "chapters"))
		return nil
	},
}
