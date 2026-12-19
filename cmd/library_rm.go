package cmd

import (
	"errors"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var libraryRmArgs = struct {
	Apply       bool
	Version     int64
	AllVersions bool
}{}

func init() {
	libraryCmd.AddCommand(libraryRmCmd)
	libraryRmCmd.Flags().BoolVar(&libraryRmArgs.Apply, "apply", false, "Delete, instead of only listing what would happen")
	libraryRmCmd.Flags().Int64Var(&libraryRmArgs.Version, "version", 0, "The chapter's version that takes its place (\"mangal library version ls\"), instead of the most recently made one")
	libraryRmCmd.Flags().BoolVar(&libraryRmArgs.AllVersions, "all-versions", false, "Delete the chapter's other versions too, none takes its place")
	libraryRmCmd.MarkFlagsMutuallyExclusive("version", "all-versions")
}

var libraryRmCmd = &cobra.Command{
	Use:   "rm <id> [chapter]",
	Short: "Delete a library manga, or one of its chapters",
	Long: `Delete the library manga (id from "mangal library ls"): its folder goes to the trash (only
its chapters when it shares the folder) and it leaves the library. With a chapter (its
number, file name or path, as "mangal library downloads" lists them) only that chapter
file goes; when the chapter has other versions, the most recently made one takes its place
(--version picks another, --all-versions deletes them too). A manga whose folder is gone is only forgotten. "mangal library undo" undoes it,
until the trash is emptied.

Only lists what would happen unless --apply is set.`,
	Example: `  mangal library rm 12
  mangal library rm 12 --apply
  mangal library rm 12 3 --apply
  mangal library rm 12 3 --version 40 --apply
  mangal library rm 12 "[0003.0] Chapter 3.cbz" --apply`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		req := core.DeleteReq{Manga: id, Version: libraryRmArgs.Version, AllVersions: libraryRmArgs.AllVersions}
		if len(args) == 2 {
			req.Chapter = args[1]
		} else if req.Version != 0 || req.AllVersions {
			return errors.New("--version and --all-versions are for a chapter")
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		ctx := changeCtx(cmd, st)
		plan, err := svc.Changes.Plan(ctx, req)
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		if !libraryRmArgs.Apply {
			cmd.Println(i18n.T("cli.library.rm.apply_hint", nil))
			return nil
		}
		res, err := svc.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		if plan.Detail.(core.DeletePlan).Missing {
			cmd.Println(i18n.T("cli.library.rm.forgotten", nil))
		} else {
			cmd.Println(i18n.T("cli.library.rm.deleted", nil))
		}
		return nil
	},
}
