package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// processingFlags are a processing's steps as flags (as "library version repack" has
// them).
type processingFlags struct {
	// formatFlag names the format's flag
	formatFlag                                   string
	Split, WebP                                  bool
	Direction, SplitMode, Format, Upscale, Model string
	Scale, Noise, Quality                        int
}

func (a *processingFlags) register(cmd *cobra.Command, formatFlag string) {
	a.formatFlag = formatFlag
	f := cmd.Flags()
	f.StringVar(&a.Upscale, "upscale", "", "Upscale with waifu2x or realesrgan (set up in tools.*)")
	f.IntVar(&a.Scale, "scale", 0, "Upscale factor (2 by default)")
	f.IntVar(&a.Noise, "noise", 0, "waifu2x denoise level, -1 (none) to 3")
	f.StringVar(&a.Model, "model", "", "realesrgan model ("+strings.Join(library.RealESRGANModels, ", ")+")")
	f.BoolVar(&a.Split, "split", false, "Split the spreads (pages wider than tall) in two")
	f.StringVar(&a.SplitMode, "split-mode", "", "Where a spread is cut: middle (default) or fold (the gutter found near the middle)")
	f.StringVar(&a.Direction, "direction", "", "Reading direction of the split halves and an EPUB's pages: rtl or ltr (the chapter's by default)")
	f.BoolVar(&a.WebP, "webp", false, "Re-encode the pages as WebP")
	f.IntVar(&a.Quality, "quality", 0, "WebP quality (1-100, 90 by default)")
	f.StringVar(&a.Format, formatFlag, "", "Format of the processed chapters: "+strings.Join(core.RepackFormats(), ", ")+" (CBZ by default; a PDF can only be read, never repacked again)")
	_ = cmd.RegisterFlagCompletionFunc("upscale", cobra.FixedCompletions(library.Upscalers, cobra.ShellCompDirectiveNoFileComp))
	_ = cmd.RegisterFlagCompletionFunc("model", cobra.FixedCompletions(library.RealESRGANModels, cobra.ShellCompDirectiveNoFileComp))
	_ = cmd.RegisterFlagCompletionFunc("split-mode", cobra.FixedCompletions([]string{core.SplitMiddle, core.SplitFold}, cobra.ShellCompDirectiveNoFileComp))
	_ = cmd.RegisterFlagCompletionFunc(formatFlag, cobra.FixedCompletions(core.RepackFormats(), cobra.ShellCompDirectiveNoFileComp))
	_ = cmd.RegisterFlagCompletionFunc("direction", cobra.FixedCompletions([]string{"rtl", "ltr"}, cobra.ShellCompDirectiveNoFileComp))
}

// set is whether any of the step flags is given.
func (a *processingFlags) set(f *pflag.FlagSet) bool {
	for _, name := range []string{"upscale", "scale", "noise", "model", "split", "split-mode", "direction", "webp", "quality", a.formatFlag} {
		if f.Changed(name) {
			return true
		}
	}
	return false
}

func (a *processingFlags) processing() (core.Processing, error) {
	if a.SplitMode != "" && !a.Split {
		return core.Processing{}, fmt.Errorf("--split-mode goes with --split")
	}
	p := core.Processing{Split: a.Split, SplitMode: a.SplitMode, Direction: a.Direction, WebP: a.WebP, Quality: a.Quality, Format: a.Format}
	if a.Upscale != "" {
		p.Upscale = &core.Upscale{Tool: a.Upscale, Scale: a.Scale, Noise: a.Noise, Model: a.Model}
	} else if a.Scale != 0 || a.Noise != 0 || a.Model != "" {
		return p, fmt.Errorf("--scale, --noise and --model go with --upscale")
	}
	return p, nil
}

func init() {
	libraryCmd.AddCommand(libraryProcessingCmd)
	libraryProcessingCmd.AddCommand(libraryProfileCmd)
	libraryProfileCmd.AddCommand(libraryProfileLsCmd, libraryProfileAddCmd, libraryProfileSetCmd, libraryProfileRmCmd)
	libraryProfileAddArgs.register(libraryProfileAddCmd, "format")
	libraryProfileAddCmd.Flags().BoolVar(&libraryProfileAddGlobal, "global", false, "Everyone's (an admin's to change), instead of your own")
	libraryProfileSetArgs.register(libraryProfileSetCmd, "format")
	libraryProfileSetCmd.Flags().StringVar(&libraryProfileSetName, "name", "", "Rename it")
	libraryProfileSetCmd.Flags().StringVar(&libraryProfileSetOwner, "owner", "", "Give it to this user (a manager's)")
	libraryProfileSetCmd.Flags().BoolVar(&libraryProfileSetGlobal, "global", false, "Make it global (an admin's)")
	libraryProfileSetCmd.MarkFlagsMutuallyExclusive("owner", "global")
}

var libraryProcessingCmd = &cobra.Command{
	Use:   "processing",
	Short: "Processing of chapters: the profiles to pick",
	Long: `Processing repacks chapters (upscale, split spreads, WebP, another format): a manga's new
downloads ("mangal library version processing"), a repack, versions from another provider.
A profile is a named set of steps picked instead of giving each one.`,
}

var libraryProfileCmd = &cobra.Command{
	Use:   "profile",
	Short: "Processing profiles: named steps, global or your own",
	Long: `A processing profile is a named set of steps. Global ones are everyone's (an admin changes
them), the others are their user's own; a removed user's have no owner and keep working, and
a manager gives them to someone ("set <id> --owner <user>", or "--global"). A manga's
processing (--profile), the server's default (download.process.profile, a global one), a
repack and a version fetch (--profile) refer to one by its id: changing it changes theirs.
One in use can't be removed.`,
}

var libraryProfileLsCmd = &cobra.Command{
	Use:     "ls",
	Short:   "List the processing profiles: the global ones, then yours (a manager: everyone's)",
	Example: "  mangal library processing profile ls",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		list, err := svc.Versions.Profiles(cmd.Context())
		if err != nil {
			return err
		}
		if len(list) == 0 {
			cmd.Println(i18n.T("cli.library.profile.none", nil))
			return nil
		}
		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		for _, p := range list {
			whose := i18n.T("cli.library.profile.yours", nil)
			switch {
			case p.Global:
				whose = i18n.T("cli.library.profile.global", nil)
			case p.Ownerless:
				whose = i18n.T("cli.library.profile.no_owner", nil)
			case !p.Mine:
				whose = i18n.T("cli.library.profile.owners", map[string]string{"owner": p.Owner})
			}
			var uses []string
			if p.Default {
				uses = append(uses, i18n.T("cli.library.profile.the_default", nil))
			}
			if n := len(p.UsedBy); n != 0 {
				uses = append(uses, i18n.N("cli.library.profile.mangas", n, nil))
			}
			used := ""
			if len(uses) != 0 {
				used = i18n.T("cli.library.profile.used_by", map[string]string{"uses": strings.Join(uses, ", ")})
			}
			_, _ = fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", p.ID, p.Name, whose, processingText(p.Processing), used)
		}
		return tw.Flush()
	},
}

var (
	libraryProfileAddArgs   processingFlags
	libraryProfileAddGlobal bool
	libraryProfileSetArgs   processingFlags
	libraryProfileSetName   string
	libraryProfileSetOwner  string
	libraryProfileSetGlobal bool
)

var libraryProfileAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a processing profile",
	Example: `  mangal library processing profile add "Upscaled WebP" --upscale waifu2x --noise 1 --webp
  mangal library processing profile add Split --split --split-mode fold --global`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := libraryProfileAddArgs.processing()
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		prof, err := svc.Versions.AddProfile(cmd.Context(), core.ProcessingProfile{Name: args[0], Global: libraryProfileAddGlobal, Processing: p})
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.profile.added", map[string]string{"profile": strconv.FormatInt(prof.ID, 10), "name": strconv.Quote(prof.Name), "processing": processingText(prof.Processing)}))
		return nil
	},
}

// profileByID is the processing profile with the id (an argument).
func profileByID(cmd *cobra.Command, svc core.Services, arg string) (core.ProcessingProfile, error) {
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil || id < 1 {
		return core.ProcessingProfile{}, fmt.Errorf("profile %q: not a profile id (mangal library processing profile ls)", arg)
	}
	list, err := svc.Versions.Profiles(cmd.Context())
	if err != nil {
		return core.ProcessingProfile{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return core.ProcessingProfile{}, fmt.Errorf("no processing profile %d", id)
}

var libraryProfileSetCmd = &cobra.Command{
	Use:   "set <id>",
	Short: "Rename a processing profile or set its steps (the steps given replace all of them)",
	Example: `  mangal library processing profile set 3 --name "Upscaled"
  mangal library processing profile set 3 --upscale realesrgan --webp --quality 80
  mangal library processing profile set 3 --owner alice`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		prof, err := profileByID(cmd, svc, args[0])
		if err != nil {
			return err
		}
		name, p := prof.Name, prof.Processing
		if libraryProfileSetName != "" {
			name = libraryProfileSetName
		}
		if libraryProfileSetArgs.set(cmd.Flags()) {
			if p, err = libraryProfileSetArgs.processing(); err != nil {
				return err
			}
		}
		var owner *string
		switch {
		case libraryProfileSetGlobal:
			owner = new("")
		case libraryProfileSetOwner != "":
			owner = &libraryProfileSetOwner
		}
		prof, err = svc.Versions.SetProfile(cmd.Context(), prof.ID, name, p, owner)
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.profile.set", map[string]string{"profile": strconv.FormatInt(prof.ID, 10), "name": strconv.Quote(prof.Name), "processing": processingText(prof.Processing)}))
		if owner != nil {
			whose := i18n.T("cli.library.profile.global", nil)
			if !prof.Global {
				whose = i18n.T("cli.library.profile.owners", map[string]string{"owner": prof.Owner})
			}
			cmd.Println(i18n.T("cli.library.profile.now", map[string]string{"whose": whose}))
		}
		return nil
	},
}

var libraryProfileRmCmd = &cobra.Command{
	Use:     "rm <id>",
	Short:   "Remove a processing profile no manga (nor the default) uses",
	Example: "  mangal library processing profile rm 3",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		prof, err := profileByID(cmd, svc, args[0])
		if err != nil {
			return err
		}
		if err := svc.Versions.RemoveProfile(cmd.Context(), prof.ID); err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.profile.removed", map[string]string{"profile": strconv.FormatInt(prof.ID, 10), "name": strconv.Quote(prof.Name)}))
		return nil
	},
}
