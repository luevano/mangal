package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var libraryAddArgs = struct {
	Bind     []string
	Watch    string
	From     float32
	Schedule string
	SourceOf int64
	Apply    bool
}{}

func init() {
	libraryCmd.AddCommand(libraryAddCmd)
	f := libraryAddCmd.Flags()
	f.StringSliceVar(&libraryAddArgs.Bind, "bind", nil, "Bind it to <source>:<id> (anilist, kitsu, mal, mangaupdates), instead of what a download would bind; repeatable")
	f.StringVar(&libraryAddArgs.Watch, "watch", "", "Add a watch: paused or started")
	f.Float32Var(&libraryAddArgs.From, "watch-from", 0, "The watch treats the chapters up to it as done")
	f.StringVar(&libraryAddArgs.Schedule, "watch-schedule", "", "The watch's cron schedule (default: watch.schedule)")
	f.Int64Var(&libraryAddArgs.SourceOf, "as-source-of", 0, "Add it as another source of this library manga (its id): downloads go to its folder")
	f.BoolVar(&libraryAddArgs.Apply, "apply", false, "Add it, instead of only listing what would happen")
}

var libraryAddCmd = &cobra.Command{
	Use:   "add <provider> <manga id>",
	Short: "Add a provider's manga to the library before downloading",
	Long: `Add the provider's manga to the library before any download, *arr-style: a library
manga whose folder is planned (named by download.manga.name_template from its bindings,
made by its first download), its bindings and, with --watch, a watch.

Without --bind it gets what a download would bind: the id the provider gives, else the
metadata search's best match with its score (approve or change it on the web UI's manga
page, or with "mangal bind"). While it has no chapters, a binding change names its
planned folder again. Download it as usual afterwards: the chapters go to that folder.

The same manga from another provider in the library is fine: it gets its own folder,
unless the name template gives it that manga's folder. With --as-source-of it's added
to that manga instead (the plan names it), its downloads going to that folder.

Only lists what would happen unless --apply is set; library undo reverts it.`,
	Example: `  mangal library add mango-mangadex 801513ba-a712-498c-8f57-cae55b38cc92
  mangal library add mango-mangadex 801513ba-a712-498c-8f57-cae55b38cc92 --bind anilist:30002 --watch started --apply`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := libraryAddArgs
		req := core.AddReq{Provider: args[0], MangaID: args[1], Watch: a.Watch, WatchSchedule: a.Schedule, AsSourceOf: a.SourceOf}
		if cmd.Flags().Changed("watch-from") {
			req.WatchFrom = &a.From
		}
		for _, b := range a.Bind {
			source, id, ok := strings.Cut(b, ":")
			src, err := client.ParseMetadataSource(source)
			if !ok || id == "" {
				err = fmt.Errorf("--bind %q: want <source>:<id>", b)
			}
			if err != nil {
				return err
			}
			req.Bindings = append(req.Bindings, core.Binding{Source: src.Code, ID: id})
		}
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		ctx := changeCtx(cmd, st)
		plan, err := c.Changes.Plan(ctx, req)
		st.Clear()
		if err != nil {
			return err
		}
		cmd.Println(plan.Summary)
		printLines(cmd, plan.Lines)
		for _, w := range plan.Warnings {
			cmd.PrintErrln(i18n.T("cli.plan.warning", map[string]string{"text": w}))
		}
		for _, b := range plan.Blocked {
			cmd.PrintErrln(i18n.T("cli.plan.blocked", map[string]string{"text": b}))
		}
		if d, ok := plan.Detail.(core.AddDetail); ok && d.Other != nil && a.SourceOf == 0 {
			cmd.Println(i18n.T("cli.library.add.as_source_of", map[string]string{"title": d.Other.Title, "id": strconv.FormatInt(d.Other.ID, 10)}))
		}
		if len(plan.Blocked) != 0 || !a.Apply {
			if len(plan.Blocked) == 0 {
				cmd.Println(i18n.T("cli.library.add.apply_hint", nil))
			}
			return nil
		}
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		r, _ := res.Detail.(core.AddResult)
		cmd.Println(i18n.T("cli.library.add.done", map[string]string{"manga": strconv.FormatInt(r.Manga, 10)}))
		if r.Watch != 0 {
			cmd.Println(i18n.T("cli.library.add.watch", map[string]string{"watch": strconv.FormatInt(r.Watch, 10)}))
		}
		return nil
	},
}
