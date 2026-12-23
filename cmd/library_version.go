package cmd

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/spf13/cobra"
)

var libraryVersionUseArgs = struct {
	Apply bool
}{}

func init() {
	libraryCmd.AddCommand(libraryVersionCmd)
	libraryVersionCmd.AddCommand(libraryVersionLsCmd, libraryVersionUseCmd, libraryVersionRmCmd, libraryVersionKeepCmd, libraryVersionInfoCmd)
	libraryVersionUseCmd.Flags().BoolVar(&libraryVersionUseArgs.Apply, "apply", false, "Make it the active one, instead of only listing what would change")
	libraryVersionRmCmd.Flags().BoolVar(&libraryVersionUseArgs.Apply, "apply", false, "Delete it, instead of only listing what would change")
}

var libraryVersionCmd = &cobra.Command{
	Use:   "version",
	Short: "Versions of a library manga's chapters: list, use one, keep the original",
	Long: `A chapter can have versions: a repack, the same chapter from another provider. The active
one is the chapter at its path (what readers see), the others are kept in the manga folder's
` + library.VersionsDir + `/ folder. Making another one active swaps the files; nothing is deleted.`,
}

var libraryVersionLsCmd = &cobra.Command{
	Use:     "ls <id>",
	Short:   "List the versions of a library manga's chapters, the active ones marked *",
	Example: "  mangal library version ls 12",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		list, err := svc.Versions.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		printKeepOriginal(cmd, list)
		printUpscalers(cmd, list)
		last := ""
		for _, v := range list.Versions {
			if v.Download != last {
				cmd.Println(filepath.Base(v.Download))
				last = v.Download
			}
			mark, file := " ", v.File
			if v.Active {
				mark, file = "*", "("+i18n.T("cli.version.the_chapter", nil)+")"
			}
			cmd.Printf("  %s %4d  %-6s  %s  %8s  %s  %s\n", mark, v.ID, v.Format, display.FormatTime(v.Created), humanize.Bytes(uint64(v.Size)), core.VersionLabel(v), file)
		}
		if len(list.Versions) == 0 {
			cmd.Println(i18n.T("cli.version.none", nil))
		}
		return nil
	},
}

func printKeepOriginal(cmd *cobra.Command, list core.VersionList) {
	if list.KeepOriginal != "" {
		cmd.Println(i18n.T("cli.version.keep_original_own", map[string]string{"value": list.KeepOriginal}))
		return
	}
	on := i18n.T("cli.common.off", nil)
	if list.KeepOriginalDefault {
		on = i18n.T("cli.common.on", nil)
	}
	cmd.Println(i18n.T("cli.version.keep_original_default", map[string]string{"value": on}))
}

func printUpscalers(cmd *cobra.Command, list core.VersionList) {
	var out []string
	for _, u := range list.Upscalers {
		switch {
		case u.Ready && u.FromPath:
			out = append(out, i18n.T("cli.version.upscaler.on_path", map[string]string{"tool": u.Tool, "path": u.Path}))
		case u.Ready:
			out = append(out, i18n.T("cli.version.upscaler.ready", map[string]string{"tool": u.Tool, "key": u.Key, "path": u.Path}))
		case u.Error != "":
			out = append(out, u.Tool+": "+u.Error)
		default:
			out = append(out, i18n.T("cli.version.upscaler.not_set_up", map[string]string{"tool": u.Tool, "key": u.Key}))
		}
	}
	if len(out) != 0 {
		cmd.Println(i18n.T("cli.version.upscalers", map[string]string{"upscalers": strings.Join(out, ", ")}))
	}
}

var libraryVersionUseCmd = &cobra.Command{
	Use:   "use <id> <version>",
	Short: "Make one of a chapter's versions the active one",
	Long: `Make the version (its number from "mangal library version ls") the chapter: it takes the
chapter's place, the one there goes to ` + library.VersionsDir + `/.

Only lists what would change unless --apply is set; "mangal library undo" undoes it.`,
	Example: "  mangal library version use 12 7 --apply",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		version, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || version < 1 {
			return fmt.Errorf("version %q: not a version number", args[1])
		}
		return planApply(cmd, core.UseVersionReq{Manga: id, Version: version}, libraryVersionUseArgs.Apply, i18n.T("cli.version.use_apply_hint", nil))
	},
}

var libraryVersionRmCmd = &cobra.Command{
	Use:   "rm <id> <version>",
	Short: "Delete one of a chapter's versions (not the active one)",
	Long: `Delete the version (its number from "mangal library version ls"): its file goes to the
trash. The active one can't be: use another version first.

Only lists what would change unless --apply is set; "mangal library undo" undoes it.`,
	Example: "  mangal library version rm 12 7 --apply",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		version, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || version < 1 {
			return fmt.Errorf("version %q: not a version number", args[1])
		}
		return planApply(cmd, core.DeleteVersionReq{Manga: id, Version: version}, libraryVersionUseArgs.Apply, i18n.T("cli.version.delete_apply_hint", nil))
	},
}

var libraryVersionKeepCmd = &cobra.Command{
	Use:   "keep-original <id> [on|off|default]",
	Short: "Show or set whether a repack made active keeps the unprocessed original",
	Long: `When a repack becomes a chapter's active version, the version it replaces goes to the trash,
or with this on stays in ` + library.VersionsDir + `/ (extra disk space: about the chapter's size again).
default follows download.keep_original (off unless set).`,
	Example: `  mangal library version keep-original 12
  mangal library version keep-original 12 on`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		var list core.VersionList
		switch {
		case len(args) == 1:
			list, err = svc.Versions.List(cmd.Context(), id)
		case args[1] == "default":
			list, err = svc.Versions.SetKeepOriginal(cmd.Context(), id, "")
		default:
			list, err = svc.Versions.SetKeepOriginal(cmd.Context(), id, args[1])
		}
		if err != nil {
			return err
		}
		printKeepOriginal(cmd, list)
		return nil
	},
}

var libraryVersionProcessingArgs = struct {
	Default, None, Split, WebP                   bool
	Direction, SplitMode, Format, Upscale, Model string
	Scale, Noise, Quality                        int
	Profile                                      int64
}{}

var libraryVersionProcessingCmd = &cobra.Command{
	Use:   "processing <id>",
	Short: "Show or set what happens to each new chapter download of a manga",
	Long: `Each new chapter downloaded for the manga (downloads, watches) is repacked with these steps
into a new version made the chapter's (as "mangal library version repack" does): --upscale
(waifu2x or realesrgan, set up in tools.*), --split, --webp, --format. Without flags it
shows them.
--profile uses a processing profile's steps ("mangal library processing profile ls"; changing
the profile changes them). --default follows the server's (download.process.*, nothing unless
set), --none does nothing for this manga. The unprocessed original is kept per keep-original. The chapters
already there stay as they are: repack them with the same flags.`,
	Example: `  mangal library version processing 12
  mangal library version processing 12 --upscale waifu2x --noise 1 --webp
  mangal library version processing 12 --profile 3
  mangal library version processing 12 --default`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		a := libraryVersionProcessingArgs
		f := cmd.Flags()
		set := f.NFlag() != 0
		var list core.VersionList
		switch {
		case !set:
			list, err = svc.Versions.List(cmd.Context(), id)
		case a.Default:
			list, err = svc.Versions.SetProcessing(cmd.Context(), id, nil)
		case a.Profile != 0:
			list, err = svc.Versions.SetProcessing(cmd.Context(), id, &core.Processing{Profile: a.Profile})
		default:
			if a.SplitMode != "" && !a.Split {
				return fmt.Errorf("--split-mode goes with --split")
			}
			p := core.Processing{Split: a.Split, SplitMode: a.SplitMode, Direction: a.Direction, WebP: a.WebP, Quality: a.Quality, Format: a.Format}
			if a.Upscale != "" {
				p.Upscale = &core.Upscale{Tool: a.Upscale, Scale: a.Scale, Noise: a.Noise, Model: a.Model}
			}
			list, err = svc.Versions.SetProcessing(cmd.Context(), id, &p)
		}
		if err != nil {
			return err
		}
		if list.Processing == nil {
			info, err := svc.Versions.ProcessingInfo(cmd.Context())
			if err != nil {
				return err
			}
			cmd.Println(i18n.T("cli.version.processing_default", map[string]string{"processing": profileText(info.Default, info.DefaultProfile)}))
		} else {
			cmd.Println(i18n.T("cli.version.processing_own", map[string]string{"processing": profileText(list.Effective, list.Profile)}))
		}
		printKeepOriginal(cmd, list)
		if set {
			cmd.Println(i18n.T("cli.version.processing_set_hint", map[string]string{"manga": strconv.FormatInt(id, 10)}))
		}
		return nil
	},
}

// profileText is processingText with the profile's name when it's one.
func profileText(p core.Processing, profile string) string {
	if p.Profile != 0 {
		return i18n.T("cli.version.profile", map[string]string{"profile": strconv.FormatInt(p.Profile, 10), "name": strconv.Quote(profile), "processing": processingText(p)})
	}
	return processingText(p)
}

// fetchProcessing is a version fetch's processing from its flags: the manga's or the
// default's steps (resolved here: the manga's profile may be another user's), a profile,
// the steps given, or none.
func fetchProcessing(cmd *cobra.Command, svc core.Services, manga int64, which string, profile int64, steps *processingFlags) (*core.Processing, error) {
	var p core.Processing
	switch {
	case which == "manga":
		list, err := svc.Versions.List(cmd.Context(), manga)
		if err != nil {
			return nil, err
		}
		p = list.Effective
	case which == "default":
		info, err := svc.Versions.ProcessingInfo(cmd.Context())
		if err != nil {
			return nil, err
		}
		p = info.Default
	case which != "":
		return nil, fmt.Errorf("--processing %q: manga or default", which)
	case profile != 0:
		return &core.Processing{Profile: profile}, nil
	case steps.set(cmd.Flags()):
		var err error
		if p, err = steps.processing(); err != nil {
			return nil, err
		}
	default:
		return nil, nil
	}
	p.Profile = 0
	return &p, nil
}

func processingText(p core.Processing) string {
	if steps := p.Steps(); len(steps) != 0 {
		return strings.Join(steps, ", ")
	}
	return i18n.T("cli.version.no_processing", nil)
}

// planApply plans the change and prints it; with apply it applies it and prints what
// it did (hint says how to apply it otherwise).
func planApply(cmd *cobra.Command, ch core.Change, apply bool, hint string) error {
	svc, err := newServices(cmd)
	if err != nil {
		return err
	}
	st := newStatus(cmd)
	defer st.Done()
	ctx := changeCtx(cmd, st)
	plan, err := svc.Changes.Plan(ctx, ch)
	st.Clear()
	if err != nil {
		return err
	}
	printLines(cmd, plan.Lines)
	// how the run goes: from the memory available now, not in the plan's lines
	if d, ok := plan.Detail.(core.RepackDetail); ok && d.Memory != nil && len(plan.Blocked) == 0 {
		cmd.Println(i18n.T("cli.version.memory", map[string]string{"mode": d.Memory.Mode()}))
	}
	for _, w := range plan.Warnings {
		cmd.PrintErrln(i18n.T("cli.version.note", map[string]string{"text": w}))
	}
	for _, b := range plan.Blocked {
		cmd.PrintErrln(i18n.T("cli.version.refused", map[string]string{"text": b}))
	}
	if plan.Nothing || len(plan.Blocked) != 0 {
		return nil
	}
	if !apply {
		cmd.Println(hint)
		return nil
	}
	res, err := svc.Changes.ApplyPlan(ctx, plan, applyOpts(st))
	st.Done()
	undoHint(cmd, res.Snapshot, err)
	if err != nil {
		return err
	}
	for _, l := range res.Lines {
		cmd.Println(l.Text)
	}
	// a server's job: "queued: ..."
	if len(res.Lines) == 0 && res.Summary != "" {
		cmd.Println(res.Summary)
	}
	return nil
}

var libraryVersionInfoCmd = &cobra.Command{
	Use:   "info <id> <chapter>",
	Short: "Show what a library chapter is: format, pages, image formats and sizes, origin, versions",
	Long: `The chapter is its number, file name or path in the manga's folder. Its file's info (pages,
image formats, page sizes) is read from the pages' headers when it wasn't yet, or the file
changed since, and kept.`,
	Example: `  mangal library version info 12 3`,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		d, err := svc.Versions.Info(cmd.Context(), id, args[1])
		if err != nil {
			return err
		}
		for _, line := range core.ChapterDetailLines(d) {
			cmd.Println(line)
		}
		return nil
	},
}

var libraryVersionFetchArgs = struct {
	From       string
	ID         string
	Query      string
	Selector   string
	Format     string
	Processing string
	Profile    int64
	Steps      processingFlags
	Apply      bool
}{}

var libraryVersionFetchCmd = &cobra.Command{
	Use:   "fetch <id> [chapter...] --from <provider>",
	Short: "Get a library manga's chapters from another provider as versions",
	Long: `Get the chapters (numbers, file names or paths; every one without) from another provider's
manga: the --id, else the one the manga selector picks from a search of --query (the
manga's title without one). Chapters match by number. They go into the manga's .versions/
with the manga's titles and series metadata, next to the ones it has, which stay in use
("mangal library version use" switches). --format downloads them as another format than
download.format. Processing repacks each one once downloaded: --processing manga (the
manga's own, else the default) or default (the server's), --profile (a processing profile),
or the steps (--upscale, --split, --webp, --processed-format, ...); the unprocessed one is
kept too when the manga keeps originals. Only lists what would happen unless --apply is set.`,
	Example: `  mangal library version fetch 12 --from mango-mangapill
  mangal library version fetch 12 3 4 --from mango-mangapill --apply
  mangal library version fetch 12 --from mango-mangapill --format zip --processing manga
  mangal library version fetch 12 --from mango-mangapill --profile 3 --apply`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		ctx := st.Context(cmd.Context())
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		a := &libraryVersionFetchArgs
		req := core.VersionFetchReq{Manga: id, Chapters: args[1:], From: core.RetitleFrom{Provider: a.From, MangaID: a.ID, Query: a.Query, Selector: a.Selector}, Format: a.Format}
		if req.Processing, err = fetchProcessing(cmd, c.Services, id, a.Processing, a.Profile, &a.Steps); err != nil {
			return err
		}
		var plan core.VersionFetchPlan
		if c.rc != nil {
			plan, err = c.rc.PlanVersionFetch(ctx, req)
		} else {
			plan, err = c.app.PlanVersionFetch(ctx, req)
		}
		st.Done()
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.version.fetch_header", map[string]string{"title": strconv.Quote(plan.Manga.Title), "from": plan.From.ID, "from_title": strconv.Quote(plan.FromManga.Title)}))
		printLines(cmd, plan.Lines())
		if plan.Memory != nil && plan.Memory.Blocked == "" {
			cmd.Println(i18n.T("cli.version.memory", map[string]string{"mode": plan.Memory.Mode()}))
		}
		for _, b := range plan.Blocked {
			cmd.PrintErrln(i18n.T("cli.version.refused", map[string]string{"text": b}))
		}
		switch {
		case plan.Nothing():
			cmd.Println(i18n.T("cli.library.fill.nothing", nil))
			return nil
		case len(plan.Blocked) != 0:
			return nil
		case !a.Apply:
			cmd.Println(i18n.T("cli.library.fill.apply_hint", nil))
			return nil
		case c.rc != nil:
			if err := c.rc.ApplyVersionFetch(ctx, req, "cli"); err != nil {
				return err
			}
			cmd.Println(i18n.T("cli.library.fill.started", map[string]string{"server": c.rc.Name()}))
			return nil
		}
		job := runJobHere(ctx, st, plan.Job("cli"))
		printJobChapters(cmd, job, false)
		if job.Message != "" {
			cmd.Println(job.Message)
		}
		if job.Status == jobs.Cancelled {
			return ctx.Err()
		}
		return job.Err
	},
}

func init() {
	libraryVersionCmd.AddCommand(libraryVersionFetchCmd)
	f := libraryVersionFetchCmd.Flags()
	f.StringVar(&libraryVersionFetchArgs.From, "from", "", "Provider to get the chapters from")
	f.StringVar(&libraryVersionFetchArgs.ID, "id", "", "Its manga's id, instead of a search")
	f.StringVarP(&libraryVersionFetchArgs.Query, "query", "q", "", "Search this instead of the manga's title")
	f.StringVarP(&libraryVersionFetchArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	f.StringVar(&libraryVersionFetchArgs.Format, "format", "", "Download them as "+strings.Join(core.RepackFormats(), ", ")+" (download.format by default)")
	f.StringVar(&libraryVersionFetchArgs.Processing, "processing", "", "Repack each one with the manga's processing (manga) or the server's default (default)")
	f.Int64Var(&libraryVersionFetchArgs.Profile, "profile", 0, "Repack each one with the processing profile (its id: mangal library processing profile ls)")
	libraryVersionFetchArgs.Steps.register(libraryVersionFetchCmd, "processed-format")
	for _, step := range []string{"upscale", "split", "webp", "processed-format"} {
		libraryVersionFetchCmd.MarkFlagsMutuallyExclusive("processing", "profile", step)
	}
	_ = libraryVersionFetchCmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(core.RepackFormats(), cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionFetchCmd.RegisterFlagCompletionFunc("processing", cobra.FixedCompletions([]string{"manga", "default"}, cobra.ShellCompDirectiveNoFileComp))
	f.BoolVar(&libraryVersionFetchArgs.Apply, "apply", false, "Download them, instead of only listing what would happen")
	_ = libraryVersionFetchCmd.MarkFlagRequired("from")
	_ = libraryVersionFetchCmd.RegisterFlagCompletionFunc("from", completionProviderIDs)
}

var libraryVersionRepackArgs = struct {
	Remove    []int
	Insert    []string
	Split     bool
	SplitMode string
	Direction string
	WebP      bool
	Format    string
	Quality   int
	Upscale   string
	Scale     int
	Noise     int
	Model     string
	Profile   int64
	Inactive  bool
	From      int64
	Apply     bool
}{}

var libraryVersionRepackCmd = &cobra.Command{
	Use:   "repack <id> <chapter>...",
	Short: "Repack chapters into new versions: remove pages, upscale, split spreads, WebP",
	Long: `Repack chapters (numbers, file names or paths): --remove leaves pages out (from 1, one
chapter only), --upscale runs an upscaler over the pages (waifu2x or realesrgan: the program
installed: its command on PATH, or tools.waifu2x.path / tools.realesrgan.path, mangal never downloads it;
--scale, --noise for waifu2x, --model for realesrgan, tools.gpu picks the GPU; slow without
a GPU), --split cuts the spreads (pages wider than tall; webtoon strips never are) in two,
in the middle or at the fold (--split-mode fold: the gutter found near the middle), in the
reading direction (--direction, else the chapter's ComicInfo.xml, right to left when it
doesn't say), --webp encodes the pages as WebP (a page keeps its bytes when it's WebP
already or the WebP isn't smaller), --format writes another format than CBZ (ZIP, TAR,
TARGZ; only CBZ and ZIP keep the ComicInfo.xml). --profile takes a processing profile's steps
instead ("mangal library processing profile ls").

Each result is a new version, made the chapter's (--inactive keeps it in .versions/
instead); the one it replaces goes to .versions/, or to the trash when the manga doesn't
keep originals ("mangal library version keep-original", else download.keep_original, off
by default). Only lists what would happen unless --apply is set. Undoable.`,
	Example: `  mangal library version repack 12 3 --split
  mangal library version repack 12 3 --split --split-mode fold --format zip --apply
  mangal library version repack 12 3 --remove 1,2 --apply
  mangal library version repack 12 3 --insert 0:41 --apply
  mangal library version repack 12 1 2 3 --webp --quality 80 --inactive --apply
  mangal library version repack 12 3 --upscale waifu2x --scale 2 --noise 1 --webp --apply`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		a := libraryVersionRepackArgs
		if len(a.Remove) != 0 && len(args) != 2 {
			return fmt.Errorf("--remove goes with one chapter")
		}
		if a.From != 0 && len(args) != 2 {
			return fmt.Errorf("--from-version goes with one chapter")
		}
		var insert []core.RepackInsert
		for _, s := range a.Insert {
			after, cover, ok := strings.Cut(s, ":")
			n, err := strconv.Atoi(after)
			id, cerr := strconv.ParseInt(cover, 10, 64)
			if !ok || err != nil || cerr != nil {
				return fmt.Errorf("--insert %q: page:cover, the page it goes after (0 for in front) and the cover's number", s)
			}
			insert = append(insert, core.RepackInsert{After: n, Cover: id})
		}
		if a.SplitMode != "" && !a.Split {
			return fmt.Errorf("--split-mode goes with --split")
		}
		req := core.RepackReq{Manga: id, Inactive: a.Inactive, Processing: core.Processing{Profile: a.Profile, Split: a.Split, SplitMode: a.SplitMode, Direction: a.Direction, WebP: a.WebP, Quality: a.Quality, Format: a.Format}}
		if a.Upscale != "" {
			req.Upscale = &core.Upscale{Tool: a.Upscale, Scale: a.Scale, Noise: a.Noise, Model: a.Model}
		} else if a.Scale != 0 || a.Noise != 0 || a.Model != "" {
			return fmt.Errorf("--scale, --noise and --model go with --upscale")
		}
		for _, ch := range args[1:] {
			req.Chapters = append(req.Chapters, core.RepackChapter{Path: ch, Remove: a.Remove, Version: a.From, Insert: insert})
		}
		return planApply(cmd, req, a.Apply, i18n.T("cli.version.repack_apply_hint", nil))
	},
}

func init() {
	libraryVersionCmd.AddCommand(libraryVersionProcessingCmd)
	f := libraryVersionProcessingCmd.Flags()
	a := &libraryVersionProcessingArgs
	f.BoolVar(&a.Default, "default", false, "Follow the server's default (download.process.*)")
	f.BoolVar(&a.None, "none", false, "No processing for this manga")
	f.StringVar(&a.Upscale, "upscale", "", "Upscale with waifu2x or realesrgan (set up in tools.*)")
	f.IntVar(&a.Scale, "scale", 0, "Upscale factor (2 by default)")
	f.IntVar(&a.Noise, "noise", 0, "waifu2x denoise level, -1 (none) to 3")
	f.StringVar(&a.Model, "model", "", "realesrgan model")
	f.BoolVar(&a.Split, "split", false, "Split the spreads (pages wider than tall) in two")
	f.StringVar(&a.SplitMode, "split-mode", "", "Where a spread is cut: middle (default) or fold (the gutter found near the middle)")
	f.StringVar(&a.Direction, "direction", "", "Reading direction of the split halves and an EPUB's pages: rtl or ltr (the chapter's by default)")
	f.BoolVar(&a.WebP, "webp", false, "Re-encode the pages as WebP")
	f.IntVar(&a.Quality, "quality", 0, "WebP quality (1-100, 90 by default)")
	f.StringVar(&a.Format, "format", "", "Format of the processed chapters: "+strings.Join(core.RepackFormats(), ", ")+" (CBZ by default; a PDF can only be read, never repacked again)")
	f.Int64Var(&a.Profile, "profile", 0, "Use the processing profile (its id: mangal library processing profile ls)")
	for _, step := range []string{"none", "default", "profile"} {
		for _, other := range []string{"upscale", "split", "split-mode", "webp", "format"} {
			libraryVersionProcessingCmd.MarkFlagsMutuallyExclusive(step, other)
		}
	}
	libraryVersionProcessingCmd.MarkFlagsMutuallyExclusive("default", "none", "profile")
	_ = libraryVersionProcessingCmd.RegisterFlagCompletionFunc("upscale", cobra.FixedCompletions(library.Upscalers, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionProcessingCmd.RegisterFlagCompletionFunc("model", cobra.FixedCompletions(library.RealESRGANModels, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionProcessingCmd.RegisterFlagCompletionFunc("split-mode", cobra.FixedCompletions([]string{core.SplitMiddle, core.SplitFold}, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionProcessingCmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(core.RepackFormats(), cobra.ShellCompDirectiveNoFileComp))
}

func init() {
	libraryVersionCmd.AddCommand(libraryVersionRepackCmd)
	f := libraryVersionRepackCmd.Flags()
	f.IntSliceVar(&libraryVersionRepackArgs.Remove, "remove", nil, "Pages (from 1) to leave out")
	f.StringSliceVar(&libraryVersionRepackArgs.Insert, "insert", nil, `Covers to put in as pages, as page:cover: after which page (0 for in front) and the number from "mangal library cover ls" (add an image with "mangal library cover add --page")`)
	f.BoolVar(&libraryVersionRepackArgs.Split, "split", false, "Split the spreads (pages wider than tall) in two")
	f.StringVar(&libraryVersionRepackArgs.SplitMode, "split-mode", "", "Where a spread is cut: middle (default) or fold (the gutter found near the middle)")
	f.StringVar(&libraryVersionRepackArgs.Format, "format", "", "Format of the new versions: "+strings.Join(core.RepackFormats(), ", ")+" (CBZ by default; a PDF can only be read, never repacked again)")
	f.StringVar(&libraryVersionRepackArgs.Direction, "direction", "", "Reading direction of the split halves and an EPUB's pages: rtl or ltr (the chapter's by default, rtl when unknown)")
	f.BoolVar(&libraryVersionRepackArgs.WebP, "webp", false, "Encode the pages as WebP")
	f.IntVar(&libraryVersionRepackArgs.Quality, "quality", 0, "WebP quality (1-100, 90 by default)")
	f.StringVar(&libraryVersionRepackArgs.Upscale, "upscale", "", "Upscale the pages with waifu2x or realesrgan (set up in tools.*)")
	f.IntVar(&libraryVersionRepackArgs.Scale, "scale", 0, "Upscale factor (2 by default; waifu2x 1, 2, 4, 8, 16, 32; realesrgan 2, 3, 4)")
	f.IntVar(&libraryVersionRepackArgs.Noise, "noise", 0, "waifu2x denoise level, -1 (none) to 3")
	f.StringVar(&libraryVersionRepackArgs.Model, "model", "", "realesrgan model ("+strings.Join(library.RealESRGANModels, ", ")+")")
	f.Int64Var(&libraryVersionRepackArgs.Profile, "profile", 0, "Use the processing profile's steps (its id: mangal library processing profile ls)")
	for _, other := range []string{"upscale", "split", "split-mode", "webp", "format", "direction", "quality"} {
		libraryVersionRepackCmd.MarkFlagsMutuallyExclusive("profile", other)
	}
	f.BoolVar(&libraryVersionRepackArgs.Inactive, "inactive", false, "Keep the new versions in .versions/: the chapters keep the ones they have")
	f.Int64Var(&libraryVersionRepackArgs.From, "from-version", 0, `Repack this version of the chapter (its number from "mangal library version ls"), not the active one`)
	f.BoolVar(&libraryVersionRepackArgs.Apply, "apply", false, "Repack, instead of only listing what would happen")
	_ = libraryVersionRepackCmd.RegisterFlagCompletionFunc("upscale", cobra.FixedCompletions(library.Upscalers, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionRepackCmd.RegisterFlagCompletionFunc("model", cobra.FixedCompletions(library.RealESRGANModels, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionRepackCmd.RegisterFlagCompletionFunc("split-mode", cobra.FixedCompletions([]string{core.SplitMiddle, core.SplitFold}, cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionRepackCmd.RegisterFlagCompletionFunc("format", cobra.FixedCompletions(core.RepackFormats(), cobra.ShellCompDirectiveNoFileComp))
	_ = libraryVersionRepackCmd.RegisterFlagCompletionFunc("direction", cobra.FixedCompletions([]string{"rtl", "ltr"}, cobra.ShellCompDirectiveNoFileComp))
}
