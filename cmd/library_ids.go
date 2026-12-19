package cmd

import (
	"github.com/luevano/mangal/v5/core"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var libraryIDsArgs = struct {
	Providers []string
	Apply     bool
}{}

func init() {
	libraryCmd.AddCommand(libraryIDsCmd)
	f := libraryIDsCmd.Flags()
	f.StringSliceVarP(&libraryIDsArgs.Providers, "provider", "p", nil, "Only the chapters of these providers (ids, e.g. mango-mangaplus)")
	f.BoolVar(&libraryIDsArgs.Apply, "apply", false, "Look them up and record the ids (else only plan)")
}

var libraryIDsCmd = &cobra.Command{
	Use:   "ids [library manga id]",
	Short: "Look up the provider manga of chapters that have no source id",
	Long: `Plan, by provider, the chapters without a provider manga id whose manga has no source on
the provider they came from (library upgrade's "no source id"), and with --apply ask each
chapter's site which manga it belongs to now and record that id. Sites that can (MangaDex)
are asked for every chapter at once, 100 per request. Elsewhere, per library manga, the site
is asked for its mangas with that title (MangaPlus) or for one chapter's manga, then for that
manga's whole chapter list, which gives every chapter in it at once; only sites that can't
list a manga's chapters are asked chapter by chapter. The result says how many requests each
site took.

Only the database changes (no source is added, no file or folder moves); library undo
reverts it. Sites that can't tell a chapter's manga are skipped; a site's error (a rate
limit) stops its lookups, keeping what was found.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var manga int64
		if len(args) == 1 {
			id, err := parseMangaID(cmd, args[0])
			if err != nil {
				return err
			}
			manga = id
		}
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		ctx := changeCtx(cmd, st)
		plan, err := c.Changes.Plan(ctx, core.IDLookupReq{Manga: manga, Providers: libraryIDsArgs.Providers})
		st.Clear()
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		switch {
		case plan.Nothing:
			return nil
		case !libraryIDsArgs.Apply:
			cmd.Println("run with --apply to look them up (--provider for only some sites)")
			return nil
		}
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		printResultLines(cmd, res.Lines)
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		n, _ := res.Detail.(int)
		cmd.Printf("recorded the manga id of %s\n", stringutil.Quantify(n, "chapter", "chapters"))
		return nil
	},
}
