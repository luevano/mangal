package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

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
	f.BoolVarP(&libraryUpgradeArgs.Chapters, "chapters", "v", false, "List every chapter with what it gains")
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
		var req core.UpgradeReq
		if len(args) == 1 {
			id, err := parseMangaID(args[0])
			if err != nil {
				return err
			}
			req.Manga = id
		}
		req.Apply = libraryUpgradeArgs.Apply
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		plan, err := c.Library.Upgrade(changeCtx(cmd, st), req)
		st.Clear()
		if err != nil {
			return err
		}
		if libraryUpgradeArgs.JSON || libraryUpgradeArgs.Out != "" {
			data, err := json.MarshalIndent(plan, "", "  ")
			if err != nil {
				return err
			}
			if libraryUpgradeArgs.Out != "" {
				return os.WriteFile(libraryUpgradeArgs.Out, append(data, '\n'), 0o644)
			}
			cmd.Println(string(data))
			return nil
		}
		printUpgrade(cmd, plan, req)
		return nil
	},
}

func printUpgrade(cmd *cobra.Command, plan library.UpgradePlan, req core.UpgradeReq) {
	verb := "would"
	if req.Apply {
		verb = "did"
	}
	for _, k := range plan.Kinds {
		cmd.Printf("%s: %s in %s (%s)\n", k.What, stringutil.Quantify(k.Chapters, "chapter", "chapters"), stringutil.Quantify(k.Mangas, "manga", "mangas"), verb)
	}
	if plan.Unfillable != 0 {
		cmd.Printf("no provider manga to give (no source): %s\n", stringutil.Quantify(plan.Unfillable, "chapter", "chapters"))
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
			if len(m.Unfillable) != 0 {
				cmd.Printf("  no source: chapters %s\n", ranges(m.Unfillable))
			}
		}
	case req.Manga != 0:
		for _, m := range plan.Mangas {
			byKind := map[string][]float32{}
			for _, ch := range m.Chapters {
				for _, c := range ch.Changes {
					byKind[c.Kind] = append(byKind[c.Kind], ch.Chapter)
				}
			}
			for _, k := range plan.Kinds {
				cmd.Printf("chapters %s: %s\n", ranges(byKind[k.Kind]), k.What)
			}
			if len(m.Unfillable) != 0 {
				cmd.Printf("chapters %s: no source to give them a provider manga\n", ranges(m.Unfillable))
			}
		}
	default:
		for i, m := range plan.Mangas {
			if i == libraryUpgradeArgs.Top {
				cmd.Printf("+ %d more\n", len(plan.Mangas)-i)
				break
			}
			kinds := m.Kinds()
			var parts []string
			for _, k := range plan.Kinds {
				if n := kinds[k.Kind]; n != 0 {
					parts = append(parts, fmt.Sprintf("%s %d", k.Kind, n))
				}
			}
			if len(m.Unfillable) != 0 {
				parts = append(parts, fmt.Sprintf("no source %d", len(m.Unfillable)))
			}
			cmd.Printf("%d  %s  %s\n", m.ID, m.Title, strings.Join(parts, ", "))
		}
	}
	if !req.Apply && len(plan.Kinds) != 0 {
		cmd.Println("\n--apply upgrades them")
	}
}

// ranges are the chapter numbers as ranges of consecutive whole numbers: 1-198, 200.5.
func ranges(numbers []float32) string {
	numbers = slices.Clone(numbers)
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	var parts []string
	for i := 0; i < len(numbers); {
		j := i
		for j+1 < len(numbers) && numbers[j+1] == numbers[j]+1 {
			j++
		}
		part := stringutil.FormatFloat32(numbers[i])
		if j > i {
			part += "-" + stringutil.FormatFloat32(numbers[j])
		}
		parts = append(parts, part)
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
