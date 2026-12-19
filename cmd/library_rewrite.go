package cmd

import (
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var libraryRewriteArgs = struct {
	Apply bool
	Keep  []string
}{}

func init() {
	libraryCmd.AddCommand(libraryRewriteCmd)
	libraryRewriteCmd.Flags().BoolVar(&libraryRewriteArgs.Apply, "apply", false, "Rewrite the files, instead of only listing what would change")
	libraryRewriteCmd.Flags().StringSliceVar(&libraryRewriteArgs.Keep, "keep", nil, "ComicInfo.xml fields the new metadata lacks to keep as the files have them (e.g. Publisher,Tags), instead of removing them")
}

var libraryRewriteCmd = &cobra.Command{
	Use:   "rewrite-metadata <id>...",
	Short: "Rewrite the metadata in library mangas' files from their primary metadata link",
	Long: `Rewrite what the files of these library mangas (ids from "mangal library ls") say of their
metadata from their primary metadata link's (e.g. after binding another AniList id or picking
another primary), as a download would write it now: the series fields of each chapter's
ComicInfo.xml (Series, Summary, Genre, Tags, Writer, Penciller, Publisher, AgeRating, ...; the
chapter's own, like its Title, Number and Notes, stay), the series.json, a missing cover.jpg
(an existing one stays, as in a download) and the .libmangal.json's metadata ids. A field the
new metadata lacks is removed unless --keep names it. A changed file gets a new file, every other zip entry
copied as is; the original goes to the trash. Files that already say it are left alone;
chapters without a ComicInfo.xml (PDF, TAR, images, a CBZ without one) are only listed.

Only lists what would change unless --apply is set; "mangal library undo" undoes it.`,
	Example: `  mangal library rewrite-metadata 12
  mangal library rewrite-metadata 12 15 --apply
  mangal library rewrite-metadata 12 --keep Publisher,Tags --apply`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var ids []int64
		for _, arg := range args {
			id, err := parseMangaID(cmd, arg)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		ctx := changeCtx(cmd, st)
		plan, err := svc.Changes.Plan(ctx, core.RewriteMetadataReq{Mangas: ids, Keep: libraryRewriteArgs.Keep})
		st.Clear()
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		if plan.Nothing {
			return nil
		}
		if !libraryRewriteArgs.Apply {
			cmd.Println(i18n.T("cli.library.rewrite.apply_hint", nil))
			return nil
		}
		opts := applyOpts(st)
		opts.OnLine = func(l core.Line) {
			st.Print(func() {
				if l.Warn {
					cmd.PrintErrln(l.Text)
				} else {
					cmd.Println(l.Text)
				}
			})
		}
		res, err := svc.Changes.ApplyPlan(ctx, plan, opts)
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		n, _ := res.Detail.(int)
		cmd.Println(i18n.N("cli.library.rewrite.done", n, nil))
		printTrash(cmd, svc)
		return nil
	},
}
