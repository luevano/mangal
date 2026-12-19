package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var healthFixArgs = struct {
	Choice  string
	Apply   bool
	Network bool
}{}

func init() {
	healthCmd.AddCommand(healthFixCmd)
	f := healthFixCmd.Flags()
	f.StringVar(&healthFixArgs.Choice, "choice", "", "The id to link when the fix offers several, the library manga to keep of a merge")
	f.BoolVar(&healthFixArgs.Apply, "apply", false, "Fix it, instead of only listing what would happen")
	f.BoolVar(&healthFixArgs.Network, "network", false, "Run the finding's check with the network checks (W12, G2, A2, M2, M5, M1's AniList lookups)")
}

var healthFixCmd = &cobra.Command{
	Use:   "fix <key>",
	Short: "Fix a finding as the TUI's health screen does",
	Long: `Fix the finding with the key (from "mangal health") with the change its fix makes, as the
TUI's health screen does: link an id (--choice when it offers several), merge duplicates
(--choice the library manga to keep, the suggested one by default), mark folders, forget
a manga whose folder is gone, rename folders (with the cached metadata), set backup ids
(M2: one manga's, or all of them with the summary's key), empty the trash (can't be
undone), resume a watch or watch a manga. A scan has no plan: "mangal library
scan" does it.

Its check runs again first (with --network for the network checks), so the fix is of the
finding as it is now. Library changes can be undone ("mangal library undo"). Only lists
what would happen unless --apply is set.`,
	Example: `  mangal health fix L2/manga/12
  mangal health fix M1/manga/5 --network --choice 74347 --apply
  mangal health fix M6/manga/3 --choice 4 --apply`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		ctx := changeCtx(cmd, st)
		// a server looks the finding up itself (an offline check, else its last network one)
		f := health.Finding{Key: args[0]}
		if svc.Remote == "" {
			st.Set(i18n.T("cli.health.checking", nil))
			if f, err = svc.Health.Finding(ctx, args[0], healthFixArgs.Network); err != nil {
				return err
			}
		} else if healthFixArgs.Network {
			return errors.New("--network: a server uses its last network check (\"mangal health --network\" there)")
		}
		plan, err := svc.Changes.Plan(ctx, core.HealthFixReq{Finding: f, Choice: healthFixArgs.Choice})
		st.Clear()
		var notFixable *health.NotFixableError
		if errors.As(err, &notFixable) {
			if commands := stepCommands(notFixable.Steps); len(commands) != 0 {
				return fmt.Errorf("%w: run %s", err, strings.Join(commands, " or "))
			}
		}
		if err != nil {
			return err
		}
		fix := plan.Detail.(health.FixResult)
		if f.Message != "" {
			cmd.Printf("%s: %s\n", findingTitle(f), f.MessageText())
		}
		if plan.Nothing {
			cmd.Println(fix.Message)
			return nil
		}
		printLines(cmd, plan.Lines)
		for _, w := range plan.Warnings {
			cmd.Println(i18n.T("cli.plan.warning", map[string]string{"text": w}))
		}
		if plan.Irreversible {
			cmd.Println(i18n.T("cli.health.irreversible", nil))
		}
		if !healthFixArgs.Apply {
			cmd.Println(i18n.T("cli.health.apply_hint", nil))
			return nil
		}
		res, err := svc.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		if done, ok := res.Detail.(health.FixResult); ok {
			cmd.Println(done.Message)
		}
		return nil
	},
}
