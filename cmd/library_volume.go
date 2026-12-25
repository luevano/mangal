package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var (
	libraryVolumeTagArgs struct {
		Plan bool
	}
	libraryVolumeLookupArgs struct {
		From core.VolumeFrom
	}
	libraryVolumeCoverArgs struct {
		Locale, Kind string
	}
	libraryVolumeSetArgs struct {
		Title string
		Cover int64
	}
	libraryVolumeMakeArgs struct {
		Covers                         []int64
		Remove                         []string
		Format                         string
		Profile                        int64
		Pack, CoverFile, ProcessCovers bool
		Apply                          bool
	}
	libraryVolumeLayoutArgs struct {
		Layout, Format, Covers, Volumes               string
		Pack, CoverFile, Auto                         bool
		Save, Default, Incomplete, Apply, SettingOnly bool
	}
)

func init() {
	libraryCmd.AddCommand(libraryVolumeCmd)
	libraryVolumeCmd.AddCommand(libraryVolumeLsCmd, libraryVolumeTagCmd, libraryVolumeLookupCmd, libraryVolumeSourcesCmd, libraryVolumeSetCmd, libraryVolumeCoverCmd, libraryVolumeCoversCmd, libraryVolumeLayoutCmd, libraryVolumeMakeCmd)

	libraryVolumeTagCmd.Flags().BoolVar(&libraryVolumeTagArgs.Plan, "plan", false, "Only list what would change")

	f := libraryVolumeLookupCmd.Flags()
	f.StringVar(&libraryVolumeLookupArgs.From.Provider, "from", "", "Look them up on this provider's manga (--manga-id) instead of the library manga's own, and remember it")
	f.StringVar(&libraryVolumeLookupArgs.From.ID, "manga-id", "", "The manga's id on the --from provider")
	f.StringVar(&libraryVolumeLookupArgs.From.Locale, "locale", "", "With --from: get the volume covers in this language (ja, pt-br), and remember it")
	libraryVolumeLookupCmd.MarkFlagsRequiredTogether("from", "manga-id")

	f = libraryVolumeCoverCmd.Flags()
	f.StringVar(&libraryVolumeCoverArgs.Locale, "locale", "", `The cover's language (ja, pt-br), "" for none`)
	f.StringVar(&libraryVolumeCoverArgs.Kind, "kind", "", `The cover's type, free text (special, deluxe), "" for none`)

	f = libraryVolumeSetCmd.Flags()
	f.StringVar(&libraryVolumeSetArgs.Title, "title", "", "The volume's title")
	f.Int64Var(&libraryVolumeSetArgs.Cover, "cover", 0, `Its main cover (a number from "mangal library cover ls"), 0 for its first`)
	libraryVolumeSetCmd.MarkFlagsOneRequired("title", "cover")

	f = libraryVolumeMakeCmd.Flags()
	mk := &libraryVolumeMakeArgs
	f.Int64SliceVar(&mk.Covers, "covers", nil, "Covers in front, in order (numbers from \"mangal library cover ls\"), instead of the ones it has now or the layout's")
	f.StringArrayVar(&mk.Remove, "remove", nil, "Pages of a chapter to leave out, as chapter:pages (3:1,2); once per chapter")
	f.StringVar(&mk.Format, "format", "CBZ", "The file's format, "+strings.Join(volumeFormats(), ", "))
	f.BoolVar(&mk.Pack, "pack", false, "Leave the chapters only inside the file (CBZ, ZIP), instead of moving them to "+library.ChaptersDir+"/")
	f.BoolVar(&mk.CoverFile, "cover-file", true, "Write the volume's main cover next to it")
	f.Int64Var(&mk.Profile, "profile", 0, "Processing profile done to the pages (its id: mangal library processing profile ls)")
	f.BoolVar(&mk.ProcessCovers, "process-covers", false, "With --profile: process the covers in front too")
	f.BoolVar(&mk.Apply, "apply", false, "Do it")
	_ = libraryVolumeMakeCmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(volumeFormats(), cobra.ShellCompDirectiveNoFileComp))

	f = libraryVolumeLayoutCmd.Flags()
	a := &libraryVolumeLayoutArgs
	f.StringVar(&a.Layout, "layout", "", "flat, folders, files or none, instead of each manga's own")
	f.StringVar(&a.Format, "format", "CBZ", "With --layout files: the volume files' format, "+strings.Join(volumeFormats(), ", "))
	f.BoolVar(&a.Pack, "pack", false, "With --layout files: leave the chapters only inside the volume file (CBZ, ZIP), instead of moving them to "+library.ChaptersDir+"/")
	f.StringVar(&a.Covers, "covers", config.CoversMain, "The volume's covers put in front inside its file: none, main or all")
	f.BoolVar(&a.CoverFile, "cover-file", true, "Write the volume's main cover next to its file, or in its folder")
	f.BoolVar(&a.Auto, "auto", true, "With --save: lay new chapters out after each download")
	f.BoolVar(&a.Save, "save", false, "Keep the layout as each manga's own")
	f.BoolVar(&a.Default, "default", false, "Follow the default again (download.volume.*), forgetting the manga's own layout")
	f.StringVar(&a.Volumes, "volumes", "", "Only these volumes (1-3,5)")
	f.BoolVar(&a.Incomplete, "incomplete", false, "Volumes that aren't complete too")
	f.BoolVar(&a.SettingOnly, "setting-only", false, "With --save or --default: only keep the setting, nothing moves now")
	f.BoolVar(&a.Apply, "apply", false, "Move and write the files, instead of only listing what would happen")
	for _, other := range []string{"layout", "save"} {
		libraryVolumeLayoutCmd.MarkFlagsMutuallyExclusive("default", other)
	}
	_ = libraryVolumeLayoutCmd.RegisterFlagCompletionFunc("layout", cobra.FixedCompletions([]string{config.LayoutNone, config.LayoutFlat, config.LayoutFolders, config.LayoutFiles}, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVolumeLayoutCmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(volumeFormats(), cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVolumeLayoutCmd.RegisterFlagCompletionFunc("covers", cobra.FixedCompletions([]string{config.CoversNone, config.CoversMain, config.CoversAll}, cobra.ShellCompDirectiveNoFileComp))
}

func volumeFormats() []string {
	out := make([]string, len(library.VolumeFormats))
	for i, f := range library.VolumeFormats {
		out[i] = f.String()
	}
	return out
}

var libraryVolumeCmd = &cobra.Command{
	Use:   "volume",
	Short: "A library manga's volumes: which chapters, covers, and folders or files per volume",
	Long: `Which volume each chapter is in comes from its download, from a lookup on a site or from you;
what you set always wins. It's kept by chapter number, apart from the files, so no rename,
repack or new download loses it. The layout is how the files follow it: flat, a folder per
volume, or a file per volume (download.volume.*, or the manga's own).`,
}

var libraryVolumeLsCmd = &cobra.Command{
	Use:     "ls <id>",
	Short:   "List a library manga's volumes",
	Example: "  mangal library volume ls 12",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		list, err := svc.Volumes.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		printVolumes(cmd, list)
		return nil
	},
}

func volumeArgs(cmd *cobra.Command, manga string) (int64, core.Services, error) {
	id, err := parseMangaID(cmd, manga)
	if err != nil {
		return 0, core.Services{}, err
	}
	svc, err := newServices(cmd)
	return id, svc, err
}

func printVolumes(cmd *cobra.Command, list core.VolumeList) {
	if list.Layout != nil {
		cmd.Println(i18n.T("cli.volume.layout_own", map[string]string{"layout": list.Layout.Kind}))
	} else {
		cmd.Println(i18n.T("cli.volume.layout_default", map[string]string{"layout": list.Default.Kind}))
	}
	for _, v := range list.Volumes {
		state := i18n.T("cli.volume.incomplete", nil)
		switch {
		case len(v.Missing) != 0:
			missing := make([]float32, len(v.Missing))
			for i, m := range v.Missing {
				missing[i] = m.Number
			}
			state = i18n.T("cli.volume.missing", map[string]string{"chapters": library.Ranges(missing)})
		case v.Complete:
			state = i18n.T("cli.volume.complete", nil)
		}
		file := ""
		if v.File != nil {
			file = v.File.File
			if v.Stale {
				file += " " + i18n.T("cli.volume.stale", nil)
			}
		}
		cmd.Printf("vol. %-5s %-24s %8s  %s  %s  %s\n", stringutil.FormatFloat32(v.Number), volumeNumbers(v.Chapters), humanize.Bytes(uint64(v.Size)), state, file, v.Title)
		for _, x := range v.Misplaced {
			cmd.Println(i18n.T("cli.volume.misplaced", map[string]string{"site": x.Site, "chapter": stringutil.FormatFloat32(x.Number), "volume": stringutil.FormatFloat32(x.Volume), "key": x.Key}))
		}
	}
	if len(list.Loose) != 0 {
		cmd.Println(i18n.T("cli.volume.loose", map[string]string{"chapters": volumeNumbers(list.Loose)}))
	}
}

var libraryVolumeSourcesCmd = &cobra.Command{
	Use:     "sources <id> <chapters>...",
	Short:   "Which providers have chapters the library lacks",
	Long:    `Which of the manga's providers, and the site its volumes are looked up on, have the chapters (numbers and ranges, volume:chapter where numbers restart). Get them with "mangal library fill --missing".`,
	Example: "  mangal library volume sources 12 7.5 8",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		list, err := svc.Volumes.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		refs, err := chapterRefs(list, args[1:])
		if err != nil {
			return err
		}
		res, err := svc.Volumes.ChapterSources(cmd.Context(), id, refs, true)
		if err != nil {
			return err
		}
		for _, s := range res.Sources {
			line := i18n.T("cli.volume.source", map[string]string{"provider": s.Provider, "have": strconv.Itoa(len(s.Have)), "of": strconv.Itoa(s.Asked), "manga": s.MangaID})
			if s.Default {
				line += " " + i18n.T("cli.volume.source_default", nil)
			}
			if s.Error != "" {
				line += " " + s.Error
			} else if s.Reason == core.SourceDisabled {
				line += " " + i18n.T("cli.volume.source_disabled", nil)
			}
			cmd.Println(line)
		}
		return nil
	},
}

// volumeNumbers are the chapters' numbers, runs shortened ("1-9, 10.5").
func volumeNumbers(list []core.VolumeChapter) string {
	numbers := make([]float32, len(list))
	for i, c := range list {
		numbers[i] = c.Number
	}
	return library.Ranges(numbers)
}

var libraryVolumeTagCmd = &cobra.Command{
	Use:   "tag <id> <volume | none | auto> <chapters>...",
	Short: "Set which volume chapters are in",
	Long: `Set the volume of the chapters by hand: numbers and ranges (1-9, 12.5). none says they're in no
volume; auto forgets what was set, so a lookup's or their download's counts again. In a manga whose
numbers restart each volume, volume:chapter names one (2:1). Files stay where they are until
"mangal library volume layout" is applied.`,
	Example: "  mangal library volume tag 12 3 17-24 24.5\n  mangal library volume tag 12 none 100.5\n  mangal library volume tag 12 auto 1-200",
	Args:    cobra.MinimumNArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		var volume *float32
		switch args[1] {
		case "auto":
		case "none":
			volume = new(float32)
		default:
			v, err := strconv.ParseFloat(args[1], 32)
			if err != nil {
				return fmt.Errorf("volume %q: a number, none or auto", args[1])
			}
			n := float32(v)
			volume = &n
		}
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		list, err := svc.Volumes.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		refs, err := chapterRefs(list, args[2:])
		if err != nil {
			return err
		}
		plan, err := svc.Volumes.PlanTag(cmd.Context(), id, refs, volume)
		if err != nil {
			return err
		}
		printTagPlan(cmd, plan)
		if libraryVolumeTagArgs.Plan {
			return nil
		}
		if list, err = svc.Volumes.Tag(cmd.Context(), id, refs, volume); err != nil {
			return err
		}
		printVolumes(cmd, list)
		return nil
	},
}

func printTagPlan(cmd *cobra.Command, plan core.VolumeTagPlan) {
	name := func(v float32) string {
		if v == 0 {
			return i18n.T("cli.volume.none", nil)
		}
		return stringutil.FormatFloat32(v)
	}
	for _, c := range plan.Changes {
		cmd.Println(i18n.T("cli.volume.change", map[string]string{"chapter": stringutil.FormatFloat32(c.Number), "from": name(c.From), "to": name(c.To)}))
	}
	note := func(key string, refs []core.VolumeChapterRef) {
		if len(refs) == 0 {
			return
		}
		numbers := make([]float32, len(refs))
		for i, r := range refs {
			numbers[i] = r.Number
		}
		cmd.PrintErrln(i18n.T(key, map[string]string{"chapters": library.Ranges(numbers)}))
	}
	note("cli.volume.unknown", plan.Unknown)
	note("cli.volume.together", plan.Together)
	note("cli.volume.not_downloaded", plan.Missing)
}

// chapterRefs are the manga's chapters the numbers and ranges name.
func chapterRefs(list core.VolumeList, args []string) ([]core.VolumeChapterRef, error) {
	var known []core.VolumeChapterRef
	for _, v := range list.Volumes {
		for _, c := range v.Chapters {
			known = append(known, c.VolumeChapterRef)
		}
		known = append(known, v.Missing...)
	}
	for _, c := range list.Loose {
		known = append(known, c.VolumeChapterRef)
	}
	var out []core.VolumeChapterRef
	for arg := range strings.SplitSeq(strings.Join(args, ","), ",") {
		if arg = strings.TrimSpace(arg); arg == "" {
			continue
		}
		apart, numbers := float32(0), arg
		if v, rest, ok := strings.Cut(arg, ":"); ok {
			n, err := strconv.ParseFloat(v, 32)
			if err != nil {
				return nil, fmt.Errorf("chapter %q: volume:chapter", arg)
			}
			apart, numbers = float32(n), rest
		}
		from, to, err := numberRange(numbers)
		if err != nil {
			return nil, err
		}
		found := 0
		for _, k := range known {
			if k.Number < from || k.Number > to || apart != 0 && k.Apart != apart || slices.Contains(out, k) {
				continue
			}
			if apart == 0 && k.Apart != 0 {
				return nil, fmt.Errorf("chapter %s is in several volumes: name it with its own, as %s:%s", stringutil.FormatFloat32(k.Number), stringutil.FormatFloat32(k.Apart), stringutil.FormatFloat32(k.Number))
			}
			out = append(out, k)
			found++
		}
		if found == 0 {
			return nil, fmt.Errorf("no chapter %s in the library", arg)
		}
	}
	return out, nil
}

// numberRange is "3" or "3-9".
func numberRange(s string) (from, to float32, err error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		b = a
	}
	x, err := strconv.ParseFloat(strings.TrimSpace(a), 32)
	if err != nil {
		return 0, 0, fmt.Errorf("%q isn't a number or a range (3-9)", s)
	}
	y, err := strconv.ParseFloat(strings.TrimSpace(b), 32)
	if err != nil || y < x {
		return 0, 0, fmt.Errorf("%q isn't a number or a range (3-9)", s)
	}
	return float32(x), float32(y), nil
}

var libraryVolumeLookupCmd = &cobra.Command{
	Use:   "lookup <id>",
	Short: "Ask a site which volume each chapter is in",
	Long: `One list from the site, by default from the manga's own providers: MangaDex has one of volumes, the
others say it chapter by chapter, if at all. What you set by hand stays. When the manga's files follow
its volumes on their own (after each download), they're updated right after it.`,
	Example: "  mangal library volume lookup 12\n  mangal library volume lookup 12 --from mango-mangadex --manga-id 801513ba-a712-498c-8f57-cae55b38cc92",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		res, err := svc.Volumes.Lookup(cmd.Context(), id, libraryVolumeLookupArgs.From)
		if err != nil {
			return err
		}
		if res.Found == 0 {
			cmd.Println(i18n.T("cli.volume.lookup_none", nil))
		} else {
			cmd.Println(i18n.T("cli.volume.lookup_found", map[string]string{"n": strconv.Itoa(res.Found), "from": res.Used.Provider}))
		}
		printVolumes(cmd, res.VolumeList)
		switch {
		case res.Job != 0:
			cmd.Println(i18n.T("cli.volume.files_job", map[string]string{"job": strconv.FormatInt(res.Job, 10)}))
		case res.FilesDue:
			cmd.Println(i18n.T("cli.volume.files_auto", nil))
			done, err := svc.Changes.Apply(cmd.Context(), core.LayoutReq{Mangas: []int64{id}}, core.ApplyOpts{})
			if err != nil {
				return err
			}
			cmd.Println(done.Summary)
		}
		return nil
	},
}

var libraryVolumeSetCmd = &cobra.Command{
	Use:     "set <id> <volume>",
	Short:   "Set a volume's title or main cover",
	Example: "  mangal library volume set 12 3 --title \"The Fall\"\n  mangal library volume set 12 3 --cover 41",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		number, _, err := numberRange(args[1])
		if err != nil {
			return err
		}
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		list, err := svc.Volumes.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		info := storage.VolumeInfo{Number: number}
		if i := slices.IndexFunc(list.Volumes, func(v core.VolumeEntry) bool { return v.Number == number }); i >= 0 {
			info.Title, info.Cover = list.Volumes[i].Title, list.Volumes[i].Cover
		}
		if cmd.Flags().Changed("title") {
			info.Title = libraryVolumeSetArgs.Title
		}
		if cmd.Flags().Changed("cover") {
			info.Cover = libraryVolumeSetArgs.Cover
		}
		if list, err = svc.Volumes.Set(cmd.Context(), id, info); err != nil {
			return err
		}
		printVolumes(cmd, list)
		return nil
	},
}

var libraryVolumeCoverCmd = &cobra.Command{
	Use:     "cover <id> <cover> <volume>",
	Short:   `Set the volume, language and type of a cover (a number from "mangal library cover ls"), volume 0 for the whole manga's`,
	Example: "  mangal library volume cover 12 41 3\n  mangal library volume cover 12 41 3 --locale ja --kind deluxe",
	Args:    cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		cover, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return fmt.Errorf("cover %q isn't a number", args[1])
		}
		volume, _, err := numberRange(args[2])
		if err != nil {
			return err
		}
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		tags := core.CoverTags{Volume: &volume}
		if cmd.Flags().Changed("locale") {
			tags.Locale = &libraryVolumeCoverArgs.Locale
		}
		if cmd.Flags().Changed("kind") {
			tags.Kind = &libraryVolumeCoverArgs.Kind
		}
		list, err := svc.Volumes.SetCover(cmd.Context(), id, cover, tags)
		if err != nil {
			return err
		}
		printVolumes(cmd, list)
		return nil
	},
}

var libraryVolumeCoversCmd = &cobra.Command{
	Use:     "covers <id>",
	Short:   "Get the covers of the volumes that have none, from the manga's providers that list them (MangaDex)",
	Example: "  mangal library volume covers 12",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		res, err := svc.Volumes.FetchCovers(cmd.Context(), id, nil)
		if err != nil {
			return err
		}
		for _, w := range res.Warnings {
			cmd.PrintErrln(w)
		}
		for _, c := range res.Added {
			cmd.Println(i18n.T("cli.library.cover.kept", map[string]string{"file": c.File, "source": c.Source}))
		}
		if len(res.Added) == 0 {
			cmd.Println(i18n.T("cli.library.cover.no_new", nil))
		}
		return nil
	},
}

var libraryVolumeLayoutCmd = &cobra.Command{
	Use:   "layout <id>...",
	Short: "Lay the mangas' files out by volume: folders, or a file per volume",
	Long: `Move and write the files so they follow the layout: each manga's own (else download.volume.layout),
or the one given. From any layout to any other:

  flat     every chapter in the manga's folder
  folders  a folder per volume (Komga takes each folder for a series of its own)
  files    a file per volume, its chapters inside in order; they're also kept in ` + library.ChaptersDir + `/,
           which readers skip, or with --pack only inside it
  none     the files stay where they were downloaded

A volume gets its file once it's complete: none of its chapters missing, and a later volume exists.
Chapters in no volume stay in the manga's folder. Only lists what would happen, with what it means
for Kavita and Komga, unless --apply is set. Undoable.`,
	Example: `  mangal library volume layout 12
  mangal library volume layout 12 --layout folders --apply
  mangal library volume layout 12 15 19 --layout files --save --apply
  mangal library volume layout 12 --layout files --pack --volumes 1-3 --apply
  mangal library volume layout 12 --layout flat --apply`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := libraryVolumeLayoutArgs
		req := core.LayoutReq{Incomplete: a.Incomplete, Save: a.Save}
		if a.Layout == "" {
			for _, f := range []string{"format", "pack", "covers", "cover-file", "auto", "save"} {
				if cmd.Flags().Changed(f) {
					return fmt.Errorf("--%s goes with --layout", f)
				}
			}
		} else {
			req.Layout = &core.Layout{Kind: a.Layout, Format: a.Format, Pack: a.Pack, Covers: a.Covers, CoverFile: a.CoverFile, Auto: a.Auto}
			if err := req.Layout.Validate(); err != nil {
				return err
			}
		}
		if a.SettingOnly && !a.Save && !a.Default {
			return fmt.Errorf("--setting-only goes with --save or --default")
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		for _, arg := range args {
			id, err := parseMangaID(cmd, arg)
			if err != nil {
				return err
			}
			req.Mangas = append(req.Mangas, id)
		}
		if a.Volumes != "" {
			if len(req.Mangas) != 1 {
				return fmt.Errorf("--volumes goes with one manga")
			}
			list, err := svc.Volumes.List(cmd.Context(), req.Mangas[0])
			if err != nil {
				return err
			}
			for r := range strings.SplitSeq(a.Volumes, ",") {
				from, to, err := numberRange(r)
				if err != nil {
					return err
				}
				for _, v := range list.Volumes {
					if v.Number >= from && v.Number <= to {
						req.Volumes = append(req.Volumes, v.Number)
					}
				}
			}
			if len(req.Volumes) == 0 {
				return fmt.Errorf("no volume %s", a.Volumes)
			}
		}
		if a.SettingOnly || a.Default && a.Apply {
			for _, id := range req.Mangas {
				if _, err := svc.Volumes.SetLayout(cmd.Context(), id, req.Layout); err != nil {
					return err
				}
			}
			if a.SettingOnly {
				cmd.Println(i18n.T("cli.volume.saved", nil))
				return nil
			}
		} else if a.Default {
			// planned with the default, forgotten when applied
			list, err := svc.Volumes.List(cmd.Context(), req.Mangas[0])
			if err != nil {
				return err
			}
			req.Layout = &list.Default
		}
		return planApply(cmd, req, a.Apply, i18n.T("cli.volume.apply_hint", nil))
	},
}

var libraryVolumeMakeCmd = &cobra.Command{
	Use:   "make <id> <volume>",
	Short: "Make a volume's file by hand: its covers, pages and processing",
	Long: `Join a volume's chapters into one file as you say, not by the layout: which covers go in front,
which pages are left out, and what's done to them. The chapters' own files keep their pages. The
choices are kept with the file, and layouts leave it alone. To take it apart again:
mangal library volume layout <id> --layout flat --volumes <volume> --apply

Only lists what would happen unless --apply is set. Undoable.`,
	Example: `  mangal library volume make 12 3
  mangal library volume make 12 3 --covers 41,45 --remove 21:1,2 --remove 22:18 --apply
  mangal library volume make 12 3 --profile 2 --pack --apply`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := libraryVolumeMakeArgs
		number, _, err := numberRange(args[1])
		if err != nil {
			return err
		}
		id, svc, err := volumeArgs(cmd, args[0])
		if err != nil {
			return err
		}
		list, err := svc.Volumes.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list.Volumes, func(v core.VolumeEntry) bool { return v.Number == number && v.Book != nil })
		if i < 0 {
			return fmt.Errorf("no volume %s with downloaded chapters", args[1])
		}
		v := list.Volumes[i]
		mk := core.VolumeMake{Format: a.Format, Pack: a.Pack, CoverFile: a.CoverFile, Covers: a.Covers, ProcessCovers: a.ProcessCovers}
		if !cmd.Flags().Changed("covers") {
			mk.Covers = v.Book.Covers
			if v.Make != nil {
				mk.Covers = v.Make.Covers
			}
		}
		if a.Profile != 0 {
			mk.Process = &core.Processing{Profile: a.Profile}
		}
		for _, r := range a.Remove {
			chapter, pages, ok := strings.Cut(r, ":")
			n, _, err := numberRange(chapter)
			if err != nil || !ok {
				return fmt.Errorf("--remove %q: give chapter:pages (3:1,2)", r)
			}
			c := slices.IndexFunc(v.Book.Chapters, func(c core.VolumeChapter) bool { return c.Number == n })
			if c < 0 {
				return fmt.Errorf("--remove %q: chapter %s isn't in volume %s", r, chapter, args[1])
			}
			rc := core.RepackChapter{Path: v.Book.Chapters[c].Path}
			for p := range strings.SplitSeq(pages, ",") {
				page, err := strconv.Atoi(strings.TrimSpace(p))
				if err != nil {
					return fmt.Errorf("--remove %q: page %q isn't a number", r, p)
				}
				rc.Remove = append(rc.Remove, page)
			}
			mk.Chapters = append(mk.Chapters, rc)
		}
		return planApply(cmd, core.LayoutReq{Mangas: []int64{id}, Volumes: []float32{number}, Make: &mk}, a.Apply, i18n.T("cli.volume.apply_hint", nil))
	},
}
