package cmd

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var libraryUpgradeArgs = struct {
	Chapters, JSON, Apply bool
	Out                   string
	Top                   int
}{}

func init() {
	libraryCmd.AddCommand(libraryUpgradeCmd)
	f := libraryUpgradeCmd.Flags()
	f.BoolVar(&libraryUpgradeArgs.Chapters, "chapters", false, "List every chapter with what it gains")
	f.BoolVarP(&libraryUpgradeArgs.JSON, "json", "j", false, "Print everything (every manga, chapter and field, before and after) as JSON")
	f.StringVar(&libraryUpgradeArgs.Out, "out", "", "Write the JSON to this file instead")
	f.IntVar(&libraryUpgradeArgs.Top, "top", 20, "How many mangas the library-wide plan lists")
	f.BoolVar(&libraryUpgradeArgs.Apply, "apply", false, "Upgrade them (else only plan)")
}

var libraryUpgradeCmd = &cobra.Command{
	Use:   "upgrade [library manga id]",
	Short: "Give the chapters what newer mangals record of them",
	Long: `Plan what the library's chapters (or one library manga's) lack of what mangal records of a
chapter now (the chapter metadata schema), and with --apply fill it in. Only a real gain
counts: a chapter recorded by an older mangal that lacks nothing is up to date, and a file is
rewritten only when it gains a field (no kind rewrites files yet: every gain is in the
database).

Library-wide it's a summary by kind of change and the mangas affected; with a manga, its
chapters as ranges per kind; --chapters lists every chapter, --json (or --out) everything.
Chapters of a manga without a source can't get a provider manga: link one (library move,
watch add).`,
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
		export := libraryUpgradeArgs.JSON || libraryUpgradeArgs.Out != ""
		plan, err := c.Library.Upgrade(ctx, manga, export || libraryUpgradeArgs.Chapters)
		st.Clear()
		if err != nil {
			return err
		}
		if export {
			data, err := json.MarshalIndent(plan, "", "  ")
			if err != nil {
				return err
			}
			if libraryUpgradeArgs.Out != "" {
				err = os.WriteFile(libraryUpgradeArgs.Out, append(data, '\n'), 0o644)
			} else {
				cmd.Println(string(data))
			}
			if err != nil || !libraryUpgradeArgs.Apply {
				return err
			}
		} else {
			printUpgrade(cmd, plan, manga)
		}
		if !libraryUpgradeArgs.Apply || len(plan.Kinds) == 0 {
			return nil
		}
		res, err := c.Changes.Apply(ctx, core.UpgradeReq{Manga: manga}, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		if !export {
			printResultLines(cmd, res.Lines)
		}
		return nil
	},
}

func printUpgrade(cmd *cobra.Command, plan library.UpgradePlan, manga int64) {
	for _, k := range plan.Kinds {
		cmd.Printf("%s: %s in %s\n", k.What, stringutil.Quantify(k.Chapters, "chapter", "chapters"), stringutil.Quantify(k.Mangas, "manga", "mangas"))
	}
	if plan.Unfillable != 0 {
		cmd.Printf("no source id (their manga has no source on the site they came from): %s\n", noSourceID(plan))
	}
	cmd.Printf("nothing to do: %s\n", stringutil.Quantify(plan.UpToDate, "manga", "mangas"))
	switch {
	case libraryUpgradeArgs.Chapters:
		for _, m := range plan.Mangas {
			cmd.Printf("\n%d  %s\n", m.ID, m.Title)
			for _, ch := range m.Chapters {
				var gains []string
				for _, c := range ch.Changes {
					g := c.Field
					if c.After != "" {
						g += " " + strings.TrimSpace(c.Before) + " -> " + c.After
					}
					gains = append(gains, g)
				}
				cmd.Printf("  %s  %s  (%s)\n", stringutil.FormatFloat32(ch.Chapter), strings.Join(gains, ", "), ch.Path)
			}
			for _, p := range m.NoSourceID {
				cmd.Printf("  no source id on %s: %s\n", noSourceSite(p), library.ChaptersLabel(p.Ranges))
			}
		}
	case manga != 0:
		for _, m := range plan.Mangas {
			for _, k := range m.Kinds {
				cmd.Printf("%s: %s\n", library.ChaptersLabel(k.Ranges), k.What)
			}
			for _, p := range m.NoSourceID {
				cmd.Printf("%s: no source id on %s\n", library.ChaptersLabel(p.Ranges), noSourceSite(p))
			}
		}
	default:
		for i, m := range plan.Mangas {
			if i == libraryUpgradeArgs.Top {
				cmd.Printf("+ %d more\n", len(plan.Mangas)-i)
				break
			}
			var parts []string
			for _, k := range m.Kinds {
				parts = append(parts, fmt.Sprintf("%s %d", k.Kind, k.Chapters))
			}
			for _, p := range m.NoSourceID {
				parts = append(parts, fmt.Sprintf("no source id %s %d", noSourceSite(p), p.Chapters))
			}
			cmd.Printf("%d  %s  %s\n", m.ID, m.Title, strings.Join(parts, ", "))
		}
	}
	if !libraryUpgradeArgs.Apply && len(plan.Kinds) != 0 {
		cmd.Println("\n--apply upgrades them")
	}
}

// noSourceID is the plan's chapters without a source id, in all and per provider (most first).
func noSourceID(plan library.UpgradePlan) string {
	counts := map[string]int{}
	for _, m := range plan.Mangas {
		for _, p := range m.NoSourceID {
			counts[noSourceSite(p)] += p.Chapters
		}
	}
	providers := slices.Collect(maps.Keys(counts))
	slices.SortFunc(providers, func(a, b string) int { return cmp.Or(counts[b]-counts[a], strings.Compare(a, b)) })
	parts := make([]string, len(providers))
	for i, p := range providers {
		parts[i] = fmt.Sprintf("%s %s", p, humanize.Comma(int64(counts[p])))
	}
	return stringutil.Quantify(plan.Unfillable, "chapter", "chapters") + " (" + strings.Join(parts, ", ") + ")"
}

// siteName is the provider a chapter came from, "unknown site" for none recorded.
func siteName(provider string) string { return cmp.Or(provider, "unknown site") }

// noSourceSite is the site of chapters without a source id, marked when it isn't installed:
// they never get one.
func noSourceSite(p library.ProviderRange) string {
	if p.NotInstalled && p.Provider != "" {
		return p.Provider + " (provider not installed)"
	}
	return siteName(p.Provider)
}
