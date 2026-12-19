package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(libraryCmd)
}

var libraryCmd = &cobra.Command{
	Use:   "library",
	Short: "Manage the downloaded mangas",
	Args:  cobra.NoArgs,
}

var libraryRenameArgs = struct {
	Apply, Refresh, Chapters, Fallback bool
}{}

func init() {
	libraryCmd.AddCommand(libraryRenameCmd)
	libraryRenameCmd.Flags().BoolVar(&libraryRenameArgs.Apply, "apply", false, "Rename, instead of only listing the renames")
	libraryRenameCmd.Flags().BoolVar(&libraryRenameArgs.Refresh, "refresh", false, "Get the AniList metadata again instead of the cached one")
	libraryRenameCmd.Flags().BoolVar(&libraryRenameArgs.Chapters, "chapters", false, "Also rename the chapter files to the chapter name template")
	libraryRenameCmd.Flags().BoolVar(&libraryRenameArgs.Fallback, "fallback", false, "Also rename the folders whose metadata isn't found to the fallback name (drops their year and id tags)")
}

var libraryRenameCmd = &cobra.Command{
	Use:   "rename",
	Short: "Rename manga and provider directories to the current name templates",
	Long: `Rename the manga directories (those with a .libmangal.json, written on download)
and the provider directories in the download path to the names the current name
templates give them, also the directories of a provider's old names. When the directory
of the current name exists already (not empty), the old one's manga folders move into it
one by one: a manga it has already (same provider manga or metadata id) is left for
"mangal library merge", a folder name taken by another manga too, folders of no known
manga stay, and the old directory goes once empty. Only lists the renames unless --apply
is set.

A manga folder's name comes from its library manga's links (the bindings of its sources,
its own ids: what "mangal library bind" sets), which win over the ids of its
.libmangal.json and its name; where they disagree it's listed. --refresh gets the AniList
metadata again (batched) instead of the cached one, e.g. after a title changed there.
--chapters also renames the chapter files to the chapter name template (in their folder;
a name already taken is skipped, as chapters without a recorded title). Folders without a
.libmangal.json aren't renamed ("mangal library scan --mark" marks them). A folder with
metadata ids whose metadata isn't found isn't renamed either (its fallback name would drop
the year and the id tags) and is listed as a warning; --fallback renames it anyway.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		st := newStatus(cmd)
		defer st.Done()
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		ctx := changeCtx(cmd, st)
		p, err := svc.Changes.Plan(ctx, core.RenameReq{
			Refresh:  libraryRenameArgs.Refresh,
			Chapters: libraryRenameArgs.Chapters,
			Fallback: libraryRenameArgs.Fallback,
		})
		if err != nil {
			return err
		}
		plan := p.Detail.(core.RenamePlan)
		rel, renames := plan.Rel, plan.Renames
		st.Clear()
		if len(plan.Disagree) != 0 {
			cmd.Println(i18n.T("cli.library.rename.disagree", nil))
			for _, line := range plan.Disagree {
				cmd.Println("  " + line)
			}
		}
		if plan.Unmarked != 0 {
			cmd.Println(i18n.N("cli.library.rename.unmarked", plan.Unmarked, map[string]string{"file": libmangal.FilenameMangaDirInfo}))
		}
		if plan.Untitled != 0 {
			cmd.Println(i18n.N("cli.library.rename.untitled", plan.Untitled, nil))
		}
		if noMetadata := plan.NoMetadata(); len(noMetadata) != 0 {
			cmd.Println(i18n.N("cli.library.rename.no_metadata", len(noMetadata), nil))
			for _, r := range noMetadata {
				cmd.Println("  " + i18n.T("cli.library.rename.no_metadata_line", map[string]string{"path": rel(r.From), "reason": r.Skip, "name": filepath.Base(r.To)}))
			}
		}
		if len(renames) == 0 {
			cmd.Println(i18n.T("cli.library.rename.nothing", nil))
			return nil
		}

		if !libraryRenameArgs.Apply {
			printLines(cmd, p.Lines)
			cmd.Println(i18n.T("cli.library.rename.apply_hint", nil))
			return nil
		}
		if p.Nothing {
			printLines(cmd, p.Lines)
			return nil
		}
		opts := applyOpts(st)
		opts.OnLine = func(l core.Line) { st.Print(func() { printResultLines(cmd, []core.Line{l}) }) }
		res, err := svc.Changes.ApplyPlan(ctx, p, opts)
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		return err
	},
}

func init() {
	libraryCmd.AddCommand(libraryDownloadsCmd)
}

var libraryDownloadsCmd = &cobra.Command{
	Use:   "downloads [provider [manga-id]]",
	Short: "List the downloaded chapters",
	Long: `List the downloaded chapters, grouped by manga, or the chapters of one provider or manga
(provider and manga ids as shown in the list).`,
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completionFirstProvider,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		provider, mangaID := providerManga(args)
		downloads, err := c.Library.ProviderDownloads(ctxOf(cmd), provider, mangaID)
		if err != nil {
			return err
		}
		if len(downloads) == 0 {
			cmd.Println(i18n.T("cli.library.downloads.none", nil))
			return nil
		}

		if mangaID != "" {
			for _, dl := range downloads {
				size := ""
				if dl.Size > 0 {
					size = stringutil.HumanSize(dl.Size) + "  "
				}
				if !dl.Gone.IsZero() {
					size += "(" + i18n.T("cli.library.downloads.file_gone", nil) + ")  "
				}
				cmd.Println(i18n.T("cli.library.downloads.chapter", map[string]string{"volume": fmt.Sprint(dl.Volume), "chapter": fmt.Sprint(dl.Chapter)}) +
					fmt.Sprintf("  %s  %s  %s  %s%s", dl.ChapterTitle, dl.Format, i18n.N("cli.common.pages", dl.Pages, nil), size, dl.Path))
			}
			return nil
		}

		type manga struct {
			provider, id, title string
			chapters            int
			size                int64
			last                time.Time
		}
		var mangas []*manga
		for _, dl := range downloads {
			if n := len(mangas); n == 0 || mangas[n-1].provider != dl.Provider || mangas[n-1].id != dl.MangaID {
				mangas = append(mangas, &manga{provider: dl.Provider, id: dl.MangaID, title: dl.MangaTitle})
			}
			m := mangas[len(mangas)-1]
			m.chapters++
			m.size += dl.Size
			if dl.Downloaded.After(m.last) {
				m.last = dl.Downloaded
			}
		}
		for _, m := range mangas {
			size := ""
			if m.size > 0 {
				size = ", " + stringutil.HumanSize(m.size)
			}
			cmd.Printf("%s  %s %s  %s%s, %s\n", m.title, m.provider, m.id, i18n.N("cli.common.chapters", m.chapters, nil), size,
				i18n.T("cli.library.downloads.last", map[string]string{"date": display.Time(m.last).Format(time.DateOnly)}))
		}
		return nil
	},
}

func init() {
	libraryCmd.AddCommand(libraryLsCmd)
	libraryCmd.AddCommand(libraryScanCmd)
	libraryScanCmd.Flags().BoolVar(&libraryScanArgs.Info, "info", false, "Also read the chapter info (pages, image formats and sizes) of the chapters without one (jobs.scan.chapter_info does it always)")
	libraryScanCmd.Flags().BoolVar(&libraryScanArgs.Check, "check", false, "Check the metadata ids of the folders without a .libmangal.json on AniList and Kitsu")
	libraryScanCmd.Flags().BoolVar(&libraryScanArgs.Mark, "mark", false, "List the folders without a .libmangal.json that can get one, from what's known, and those missing metadata ids the library knows")
	libraryScanCmd.Flags().BoolVar(&libraryScanArgs.Apply, "apply", false, "With --mark, write the .libmangal.json files instead of only listing them")
	libraryCmd.AddCommand(libraryMergeCmd)
	libraryMergeCmd.Flags().BoolVar(&libraryMergeArgs.Apply, "apply", false, "Merge, instead of only listing what would happen")
	libraryCmd.AddCommand(libraryMoveCmd)
	libraryMoveCmd.Flags().BoolVar(&libraryMoveArgs.Apply, "apply", false, "Move, instead of only listing what would happen")
	libraryMoveCmd.Flags().BoolVar(&libraryMoveArgs.Full, "full", false, "The default now: the title and folder name follow the new source")
	libraryMoveCmd.Flags().BoolVar(&libraryMoveArgs.SourceOnly, "source-only", false, "Keep the library title and the folder's name: only the source changes")
	libraryMoveCmd.Flags().StringVar(&libraryMoveArgs.ID, "id", "", "The manga's id, instead of a title query")
	libraryMoveCmd.Flags().StringVarP(&libraryMoveArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	libraryCmd.AddCommand(libraryTrashCmd)
	libraryTrashCmd.AddCommand(libraryTrashEmptyCmd)
	libraryTrashEmptyCmd.Flags().BoolVarP(&libraryTrashEmptyArgs.Yes, "yes", "y", false, "Empty it without asking")
}

var libraryLsArgs = struct {
	Refresh bool
}{}

func init() {
	libraryLsCmd.Flags().BoolVar(&libraryLsArgs.Refresh, "refresh", false, "Look the publication statuses up on AniList (batched): the unknown ones and those not looked up lately")
}

var libraryLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List the mangas in the library",
	Long: `List the mangas in the library: id, title, chapters, size, publication status (releasing,
finished, hiatus, cancelled, not yet released; from the AniList metadata already cached, --refresh
asks AniList), hold mark and the need of a new provider ("mangal library hold"), folder
and sources.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		list, err := c.Library.Mangas(changeCtx(cmd, st), core.MangasOptions{Statuses: true, Fetch: libraryLsArgs.Refresh})
		st.Done()
		if err != nil {
			return err
		}
		mangas := list.Mangas
		if list.StatusError != "" {
			if libraryLsArgs.Refresh {
				return errors.New(list.StatusError)
			}
			cmd.PrintErrln(i18n.T("cli.library.ls.status_warning", map[string]string{"error": list.StatusError}))
		}
		if len(mangas) == 0 {
			cmd.Println(i18n.T("cli.library.ls.empty", nil))
		}
		for _, m := range mangas {
			line := fmt.Sprintf("%s  %s  %s  ", m.Ref(), m.Title, i18n.N("cli.common.chapters", m.Chapters, nil))
			if m.Size > 0 {
				line += stringutil.HumanSize(m.Size) + "  "
			}
			if status := library.StatusLabel(m.Status); status != "" {
				line += status + "  "
			}
			if m.Hold != "" {
				line += "(" + library.HoldLabel(m.Hold) + ")  "
			}
			if m.NewProvider != "" {
				line += "(" + i18n.T("cli.library.ls.needs_provider", map[string]string{"reason": firstLine(m.NewProvider, 50)}) + ")  "
			}
			if m.State == storage.StateAdded {
				line += "(" + i18n.T("cli.library.ls.added", nil) + ")  "
			}
			line += m.Path()
			if sources := library.SourcesSummary(m.Sources); sources != "" {
				line += "  [" + sources + "]"
			}
			cmd.Println(line)
		}
		printTrash(cmd, c)
		return nil
	},
}

// printTrash tells about files waiting in the trash.
func printTrash(cmd *cobra.Command, c core.Services) {
	batches, err := c.Library.Trash(ctxOf(cmd))
	if err != nil || len(batches) == 0 {
		return
	}
	var files int
	var size int64
	for _, b := range batches {
		files += b.Files
		size += b.Size
	}
	cmd.Println("\n" + i18n.N("cli.library.trash.waiting", files, map[string]string{"size": stringutil.HumanSize(size)}))
}

var libraryScanArgs = struct {
	Info  bool
	Check bool
	Mark  bool
	Apply bool
}{}

var libraryScanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Check the library against the files",
	Long: `Check the library against the downloaded files: moved manga folders and chapter files
are found again, deleted ones forgotten, files nobody recorded (e.g. copied by hand) added,
and manga folders that aren't in the library yet are added: with a .libmangal.json, or
else guessed from their series.json, chapters and name (with the metadata id of an
"[alid-N]" tag). It ends with the library mangas that share a metadata id (AniList,
Kitsu, MyAnimeList): the same manga in two folders, with the one to keep suggested
(watched or linked to a provider first, then more chapters) and the merge command.

--check looks the guessed ids up on AniList and Kitsu and lists those not found or
whose manga doesn't look like the folder's, and suggests an AniList id for the folders
without any. It only reports, a download from a provider links the folder for good.

--mark lists the manga folders without a .libmangal.json that --mark --apply writes one
(as downloads do) into,
from what's known: the library's source of it (provider and manga id, also found from
its watch or recorded downloads), else the provider of the provider directory it's in
(no manga id), else only its title and metadata ids, so downloads, scans and renames
recognize the folder by it. Folders with nothing to go by are left as they are. An
existing .libmangal.json that disagrees with the library (another provider manga) is
rewritten from the library source, one that agrees only gets the metadata ids (AniList,
Kitsu, MyAnimeList, MangaUpdates) the library knows and it lacks or has others of.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if libraryScanArgs.Apply && !libraryScanArgs.Mark {
			return errors.New("--apply goes with --mark")
		}
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		ctx := changeCtx(cmd, st)
		rep, err := c.Library.Scan(ctx, core.ScanOptions{Check: c.Remote != "" && libraryScanArgs.Check, Info: libraryScanArgs.Info})
		st.Clear()
		if err != nil {
			return err
		}
		// the server's job says what it did, in a line
		if c.Remote != "" {
			cmd.Println(rep.Summary)
			for _, line := range rep.CheckLines {
				cmd.Println("  " + line)
			}
			if libraryScanArgs.Mark {
				return markFolders(cmd, st, c, libraryScanArgs.Apply)
			}
			return nil
		}

		// mangas in another (existing) download directory
		if dir := rep.OtherRoot; dir != "" &&
			confirm(cmd, i18n.N("cli.library.scan.other_root", len(rep.Result.Missing), map[string]string{"dir": dir, "root": rep.Root})) {
			if err := config.WriteKey(config.Download.Path.Key, dir); err != nil {
				return err
			}
			rep, err = c.Library.Scan(ctx, core.ScanOptions{})
			st.Clear()
			if err != nil {
				return err
			}
		}
		res := rep.Result

		cmd.Println(i18n.T("cli.library.scan.result", map[string]string{"added": strconv.Itoa(res.Added), "moved": strconv.Itoa(res.Moved),
			"removed": strconv.Itoa(res.Removed), "relocated": strconv.Itoa(res.Relocated), "new": strconv.Itoa(res.New)}))
		if rep.Infos != 0 {
			cmd.Println(i18n.N("cli.library.scan.infos", rep.Infos, nil))
		}
		if res.Gone != 0 {
			cmd.Println(i18n.N("cli.library.scan.gone", res.Gone, nil))
		}
		cmd.Println(i18n.N("cli.library.scan.hashed", res.Hashed, map[string]string{"changed": strconv.Itoa(len(res.Changed))}))
		if n := res.Sources.FromWatches + res.Sources.FromDownloads; n > 0 {
			cmd.Println(i18n.N("cli.library.scan.sources", n, map[string]string{"watches": strconv.Itoa(res.Sources.FromWatches), "downloads": strconv.Itoa(res.Sources.FromDownloads)}))
		}
		if len(res.Unrecognized) != 0 {
			cmd.Println(i18n.N("cli.library.scan.unrecognized", len(res.Unrecognized), nil))
			for _, f := range res.Unrecognized {
				cmd.Println("  " + f)
			}
		}
		if len(res.Missing) != 0 {
			cmd.Println(i18n.N("cli.library.scan.missing", len(res.Missing), nil))
			for _, m := range res.Missing {
				cmd.Printf("  %s  %s  %s\n", m.Ref(), m.Title, m.Path())
			}
			if confirm(cmd, i18n.T("cli.library.scan.forget_missing", nil)) {
				if err := forgetMissing(cmd, st, res.Missing); err != nil {
					return err
				}
				cmd.Println(i18n.T("cli.library.scan.forgotten", nil))
				if rep.Duplicates, err = c.Library.Duplicates(ctx); err != nil {
					return err
				}
			}
		}
		printLines(cmd, display.DuplicateLines(rep.Duplicates, rep.Root))
		if libraryScanArgs.Mark {
			if err := markFolders(cmd, st, c, libraryScanArgs.Apply); err != nil {
				return err
			}
		}
		if libraryScanArgs.Check {
			if err := checkIDs(cmd, st, c); err != nil {
				return err
			}
		}
		st.Done()
		printTrash(cmd, c)
		return nil
	},
}

// forgetMissing forgets the library mangas whose folders are gone, as one operation.
func forgetMissing(cmd *cobra.Command, st *status, missing []storage.Manga) error {
	c, err := newCore()
	if err != nil {
		return err
	}
	ids := make([]int64, len(missing))
	for i, m := range missing {
		ids[i] = m.ID
	}
	res, err := c.Changes.Apply(changeCtx(cmd, st), core.ForgetReq{Mangas: ids}, applyOpts(st))
	undoHint(cmd, res.Snapshot, err)
	return err
}

// markFolders writes (apply) or lists the missing .libmangal.json of the folders, from
// what's known.
func markFolders(cmd *cobra.Command, st *status, c core.Services, apply bool) error {
	ctx := changeCtx(cmd, st)
	plan, err := c.Changes.Plan(ctx, core.MarkReq{})
	if err != nil {
		return err
	}
	res := plan.Detail.(core.MarkDetail).Result
	if !apply {
		st.Print(func() { printLines(cmd, plan.Lines) })
	}
	snapshot := ""
	if apply && !plan.Nothing {
		opts := applyOpts(st)
		opts.OnLine = func(l core.Line) { st.Print(func() { cmd.Println(l.Text) }) }
		var done core.OpResult
		done, err = c.Changes.ApplyPlan(ctx, plan, opts)
		snapshot = done.Snapshot
		if r, ok := done.Detail.(library.MarkResult); ok {
			res = r
		}
	}
	st.Clear()
	undoHint(cmd, snapshot, err)
	if err != nil {
		return err
	}
	counts := map[library.MarkEvidence]int{}
	for _, m := range res.Marked {
		counts[m.Evidence]++
	}
	args := map[string]string{"provider": strconv.Itoa(counts[library.MarkedFromSource]), "dir": strconv.Itoa(counts[library.MarkedFromDir]),
		"ids": strconv.Itoa(counts[library.MarkedFromIDs]), "existing": strconv.Itoa(counts[library.MarkedIDs]), "unknown": strconv.Itoa(len(res.Unknown))}
	if apply {
		cmd.Println(i18n.N("cli.library.mark.written", len(res.Marked), args))
	} else {
		cmd.Println(i18n.N("cli.library.mark.to_write", len(res.Marked), args))
	}
	if len(res.Broken) != 0 {
		cmd.Println(i18n.N("cli.library.mark.broken", len(res.Broken), map[string]string{"file": libmangal.FilenameMangaDirInfo}))
		for _, m := range res.Broken {
			cmd.Printf("  %s  %s\n", m.Ref(), m.Path())
		}
	}
	if !apply && len(res.Marked) != 0 {
		cmd.Println(i18n.T("cli.library.mark.scan_apply_hint", nil))
	}
	return nil
}

var libraryMarkArgs = struct {
	Apply bool
}{}

func init() {
	libraryCmd.AddCommand(libraryMarkCmd)
	libraryMarkCmd.Flags().BoolVar(&libraryMarkArgs.Apply, "apply", false, "Write the markers, instead of only listing them")
}

var libraryMarkCmd = &cobra.Command{
	Use:   "mark <id>...",
	Short: "Write the .libmangal.json of library mangas",
	Long: `Write the .libmangal.json of these library mangas (ids from "mangal library ls") from
what the library knows, as "mangal library scan --mark" does for every folder without one.
Unlike it, a .libmangal.json that's broken (invalid JSON) or says another provider manga
than the library's sources (or has no manga id) is replaced, keeping its metadata ids of
other sources; one that agrees only gets the metadata ids the library knows. Only lists
what it would write unless --apply.`,
	Example: `  mangal library mark 12
  mangal library mark 12 15 --apply`,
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
		plan, err := svc.Changes.Plan(ctx, core.MarkReq{Mangas: ids})
		st.Clear()
		if err != nil {
			return err
		}
		for _, line := range plan.Lines {
			if libraryMarkArgs.Apply && strings.HasPrefix(line, "would mark ") {
				continue
			}
			cmd.Println(line)
		}
		if plan.Nothing {
			return nil
		}
		if !libraryMarkArgs.Apply {
			cmd.Println(i18n.T("cli.library.mark.apply_hint", nil))
			return nil
		}
		opts := applyOpts(st)
		opts.OnLine = func(l core.Line) { st.Print(func() { cmd.Println(l.Text) }) }
		res, err := svc.Changes.ApplyPlan(ctx, plan, opts)
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		return err
	},
}

// checkIDs reports the metadata ids of the adopted folders that look wrong.
func checkIDs(cmd *cobra.Command, st *status, c core.Services) error {
	checks, err := c.Library.CheckIDs(changeCtx(cmd, st))
	st.Clear()
	if err != nil {
		return err
	}
	if len(checks) == 0 {
		cmd.Println(i18n.T("cli.library.check_ids.fine", nil))
		return nil
	}
	cmd.Println(i18n.N("cli.library.check_ids.check", len(checks), nil))
	for _, c := range checks {
		cmd.Println("  " + c.String())
	}
	return nil
}

var libraryMergeArgs = struct {
	Apply bool
}{}

var libraryMergeCmd = &cobra.Command{
	Use:   "merge <keep> <other>",
	Short: "Merge two library mangas (e.g. the same manga from two providers)",
	Long: `Merge the library manga other into keep (ids from "mangal library ls"): other's chapters
that keep doesn't have are moved into keep's folder, the ones both have stay keep's and
other's copy goes to the trash, as does what's left of other's folder.

Only lists what would happen unless --apply is set.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		var ids [2]int64
		for i, arg := range args {
			id, err := parseMangaID(cmd, arg)
			if err != nil {
				return err
			}
			ids[i] = id
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		ctx := changeCtx(cmd, st)
		plan, err := svc.Changes.Plan(ctx, core.MergeReq{Keep: ids[0], Other: ids[1]})
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		if !libraryMergeArgs.Apply {
			cmd.Println(i18n.T("cli.library.merge.apply_hint", nil))
			return nil
		}
		res, err := svc.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.merge.done", nil))
		printTrash(cmd, svc)
		return nil
	},
}

var libraryMoveArgs = struct {
	ID          string
	Apply, Full bool
	SourceOnly  bool
	Selector    string
}{}

var libraryMoveCmd = &cobra.Command{
	Use:   "move <id> <provider> [title]",
	Short: "Change a library manga's source to another provider's manga",
	Long: `Move the library manga (id from "mangal library ls") to a manga of another provider: the
one with the --id, or the one the manga selector picks from a search of the title
(without a title or --id, the library manga's title, an exact match).

That manga becomes the library manga's current source (its other sources stay) and the
rest follows from the settings, as a download of it would: the folder goes to that
provider's directory (with download.provider.create_dir, else it stays where it is) under
the name download.manga.name_template gives (from the metadata; without any,
download.manga.name_template_fallback, the provider's title by default), the library
title becomes the new manga's, the .libmangal.json is rewritten, its watch is re-linked
and it gets the metadata bindings it hasn't got. The plan says why for each. With
--source-only the title and the folder's name stay (--full is the default, kept for
scripts). A manga that's another library manga's already is an error: merge them instead.

A library manga without a source gets one by its AniList id with "mangal library source".

Only lists what would happen unless --apply is set.`,
	Example: `  mangal library move 12 mango-mangapill
  mangal library move 12 mango-weebcentral "Dungeon Odyssey" --apply
  mangal library move 12 mango-weebcentral --source-only
  mangal library move 12 mango-mangadex --id 7c145eb7-2ee0-4a82-8d5c-bbb7ba0a4d42`,
	Args:              cobra.MinimumNArgs(2),
	ValidArgsFunction: completionMoveArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		st := newStatus(cmd)
		defer st.Done()
		ctx := st.Context(cmd.Context())
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		if c.app != nil {
			if _, err := path.ExistingDownloads(); err != nil {
				return err
			}
		}
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		manga, err := c.Library.Manga(ctx, id)
		if err != nil {
			return err
		}
		st.Set(i18n.T("cli.common.loading_provider", map[string]string{"provider": args[1]}))
		// not in st.Print: ctx reports to the status line, which that holds
		cl, err := c.acquire(ctx, cmd, args[1])
		if err != nil {
			return err
		}
		var mangaID, query string
		st.Print(func() { mangaID, query, err = mangaQuery(cmd, "id", libraryMoveArgs.ID, strings.Join(args[2:], " ")) })
		if err != nil {
			return err
		}
		if mangaID == "" && query == "" {
			query = manga.Title
		}
		if query != "" {
			st.Set(i18n.T("cli.common.searching", map[string]string{"query": strconv.Quote(query), "provider": cl.Info().Name}))
		}
		to, err := selector.Find(ctx, client.Searcher(cl), mangaID, query, libraryMoveArgs.Selector)
		if err != nil {
			return err
		}
		st.Set(i18n.T("cli.library.move.planning", nil))
		ctx = st.Context(ctx)
		plan, err := c.Changes.Plan(ctx, core.MoveReq{Manga: id, Provider: cl.Info(), To: to, Full: libraryMoveArgs.Full, SourceOnly: libraryMoveArgs.SourceOnly})
		st.Done()
		if err != nil {
			return err
		}
		printLines(cmd, plan.Lines)
		if !libraryMoveArgs.Apply {
			cmd.Println(i18n.T("cli.library.move.apply_hint", nil))
			return nil
		}
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.move.done", nil))
		return nil
	},
}

var libraryTrashCmd = &cobra.Command{
	Use:   "trash",
	Short: "List what's in the trash",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		batches, err := c.Library.Trash(ctxOf(cmd))
		if err != nil {
			return err
		}
		if len(batches) == 0 {
			cmd.Println(i18n.T("cli.library.trash.empty", nil))
			return nil
		}
		for _, b := range batches {
			cmd.Printf("%s  %s  %s  %s\n", b.Name, i18n.N("cli.common.files", b.Files, nil), stringutil.HumanSize(b.Size), b.Path)
		}
		return nil
	},
}

var libraryTrashEmptyArgs = struct {
	Yes bool
}{}

var libraryTrashEmptyCmd = &cobra.Command{
	Use:   "empty",
	Short: "Delete what's in the trash",
	Long: `Delete what's in the trash, for good. The operations that put files there can't be
undone after it ("mangal library undo"): they're listed before asking (--yes doesn't ask;
without a terminal it's needed).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		st := newStatus(cmd)
		defer st.Done()
		plan, err := svc.Changes.Plan(ctxOf(cmd), core.EmptyTrashReq{})
		if err != nil {
			return err
		}
		if plan.Nothing {
			cmd.Println(i18n.T("cli.library.trash.empty", nil))
			return nil
		}
		trash := plan.Detail.(core.EmptyTrashPlan)
		printLines(cmd, trash.BlockedLines())
		if !libraryTrashEmptyArgs.Yes && !confirm(cmd, i18n.N("cli.library.trash.confirm_empty", trash.Files, nil)) {
			return nil
		}
		res, err := svc.Changes.ApplyPlan(ctxOf(cmd), plan, applyOpts(st))
		st.Done()
		if res.Snapshot != "" {
			cmd.PrintErrln(i18n.T("cli.common.snapshot", map[string]string{"path": res.Snapshot}))
		}
		if err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.trash.emptied", nil))
		return nil
	},
}

// undoHint tells where the database snapshot of an operation went and how to undo it.
func undoHint(cmd *cobra.Command, snapshot string, err error) {
	switch {
	case snapshot == "":
	case err != nil:
		cmd.PrintErrln(i18n.T("cli.common.snapshot_failed", map[string]string{"path": snapshot}))
	default:
		cmd.PrintErrln(i18n.T("cli.common.snapshot_undo", map[string]string{"path": snapshot}))
	}
}
