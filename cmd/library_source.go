package cmd

import (
	"errors"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

func init() {
	libraryCmd.AddCommand(librarySourceCmd)
	f := librarySourceCmd.Flags()
	f.BoolVar(&librarySourceArgs.AniList, "anilist", false, "By their AniList id: the MangaDex manga whose own AniList link is theirs")
	f.BoolVar(&librarySourceArgs.Apply, "apply", false, "Link them, instead of only listing what would happen")
	f.BoolVar(&librarySourceArgs.Dismiss, "dismiss", false, "With one id: link none of the MangaDex mangas to pick from (asked again when others are found)")
	_ = librarySourceCmd.MarkFlagRequired("anilist")
}

var librarySourceArgs = struct {
	AniList, Apply, Dismiss bool
}{}

var librarySourceCmd = &cobra.Command{
	Use:   "source --anilist [id]...",
	Short: "Give library mangas without a source their provider manga, by AniList id",
	Long: `Give the library mangas without a source that have an AniList id (all, or those of the ids)
the MangaDex manga whose own AniList link is theirs, searched by their titles (one search
each, MangaDex's throttle). Exactly one is linked as their source, when the manga's folder
is in MangaDex's directory already. A folder under another provider's directory moves only
when its id is given (the plan says where and why), else it's listed. Several (colored and normal
versions, duplicates) are never chosen: they're listed as a pick (also in "mangal health",
M3) with a command each, --dismiss keeps neither. None is listed too.

Only lists what would happen unless --apply is set.`,
	Example: `  mangal library source --anilist
  mangal library source --anilist 40 41 --apply
  mangal library source --anilist 40 --dismiss`,
	RunE: func(cmd *cobra.Command, args []string) error { return sourceByAniList(cmd, args) },
}

// sourceByAniList is library source --anilist: a SourcesReq.
func sourceByAniList(cmd *cobra.Command, args []string) error {
	ids, err := parseIDs(args)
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
	if librarySourceArgs.Dismiss {
		if len(ids) != 1 || librarySourceArgs.Apply {
			return errors.New("--dismiss is for one id, without --apply")
		}
		plan, err := c.Changes.Plan(ctx, core.DismissPickReq{Manga: ids[0], Source: storage.PickSource})
		if err != nil {
			return err
		}
		if plan.Nothing {
			return errors.New(plan.Lines[0])
		}
		if _, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st)); err != nil {
			return err
		}
		cmd.Println("dismissed, no MangaDex manga linked")
		return nil
	}
	plan, err := c.Changes.Plan(ctx, core.SourcesReq{Mangas: ids})
	st.Done()
	if err != nil {
		return err
	}
	printLines(cmd, plan.Lines)
	switch {
	case plan.Nothing:
		return nil
	case !librarySourceArgs.Apply:
		cmd.Println("run with --apply to link them")
		return nil
	}
	res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
	st.Done()
	undoHint(cmd, res.Snapshot, err)
	if err != nil {
		return err
	}
	n, _ := res.Detail.(int)
	cmd.Printf("linked %s\n", stringutil.Quantify(n, "manga", "mangas"))
	return nil
}
