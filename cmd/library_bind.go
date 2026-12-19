package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/cobra"
)

var libraryBindArgs = struct {
	Anilist, Kitsu, MyAnimeList string
	MangaUpdates                string
	Remove                      []string
	Rename, Watches             bool
	Backups, Yes, Apply         bool
	Dismiss                     bool
}{}

func init() {
	libraryCmd.AddCommand(libraryBindCmd)
	f := libraryBindCmd.Flags()
	f.StringVar(&libraryBindArgs.Anilist, "anilist", "", "Link the AniList manga with this id")
	f.StringVar(&libraryBindArgs.Kitsu, "kitsu", "", "Link the Kitsu manga with this id")
	f.StringVar(&libraryBindArgs.MyAnimeList, "mal", "", "Link the MyAnimeList manga with this id")
	f.StringVar(&libraryBindArgs.MangaUpdates, "mangaupdates", "", "Link the MangaUpdates manga with this id (or the one in its url)")
	f.StringSliceVar(&libraryBindArgs.Remove, "remove", nil, "Remove the links of these sources (anilist|kitsu|mal|mangaupdates)")
	f.BoolVar(&libraryBindArgs.Rename, "rename", false, "Also rename the folder to the name the template gives with the links")
	f.BoolVar(&libraryBindArgs.Watches, "watches", false, "Also bind the manga's watches (of other provider mangas) to the links")
	f.BoolVar(&libraryBindArgs.Backups, "backups", false, "Fill the missing Kitsu, MyAnimeList and MangaUpdates links from AniList and MangaDex (all mangas without an id)")
	f.BoolVarP(&libraryBindArgs.Yes, "yes", "y", false, "With --backups --apply, set them without asking (ids that differ are still only replaced when asked)")
	f.BoolVar(&libraryBindArgs.Apply, "apply", false, "Link (rename, bind, fill), instead of only listing what would happen")
	f.BoolVar(&libraryBindArgs.Dismiss, "dismiss", false, "Link neither of the Kitsu ids to pick from (not asked again until others are found)")
}

var libraryBindCmd = &cobra.Command{
	Use:   "bind [library-id]",
	Short: "Link a library manga to its AniList, Kitsu, MyAnimeList or MangaUpdates manga",
	Long: `Link a library manga (id from "mangal library ls") to metadata sources, also one without
a provider source (a folder adopted by a scan). A link replaces the source's old id
everywhere: the manga's own ids, the bindings of its provider sources and the metadata ids
of its .libmangal.json, so the old id stops matching downloads. Without flags it prints the
manga's links, where each comes from and what disagrees, and the id its folder suggests
(the "[alid-N]" tag, the .libmangal.json).

What a link implies is never done silently: the folder name the template gives with the
new AniList id (--rename does it), a watch of the manga on another provider bound to
another id (--watches binds it), another library manga with the id (merge them).

Only lists what would happen (the ids are checked) unless --apply is set.

--backups fills the Kitsu, MyAnimeList and MangaUpdates links of the mangas linked to AniList
(the given one, else all): MyAnimeList from AniList (batched), MangaUpdates from the links of
a MangaDex source, Kitsu from the links of a MangaDex
source, else from Kitsu's own AniList mappings (batched; when both exist and disagree,
neither is set and the two are saved: "mangal library bind <id>" lists them, linking any
Kitsu id settles it, --dismiss keeps neither). A link that
differs is only replaced when you say so (with --apply). Every change can be undone
("mangal library undo").`,
	Example: `  mangal library bind 12
  mangal library bind 12 --anilist 74347
  mangal library bind 12 --anilist 74347 --apply
  mangal library bind 12 --anilist 74347 --rename --watches --apply
  mangal library bind 12 --remove kitsu --apply
  mangal library bind 12 --dismiss
  mangal library bind --backups --apply`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		st := newStatus(cmd)
		defer st.Done()
		ctx := changeCtx(cmd, st)
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		links, err := libraryBindLinks(cmd)
		if err != nil {
			return err
		}
		if libraryBindArgs.Yes && !libraryBindArgs.Backups {
			return errors.New("--yes goes with --backups")
		}
		if len(args) == 0 {
			if !libraryBindArgs.Backups || len(links) != 0 || libraryBindArgs.Rename || libraryBindArgs.Watches {
				return errors.New("give the library id (mangal library ls), only --backups goes without one")
			}
			return libraryBackups(cmd, st, c, nil)
		}
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		manga, err := c.Library.Manga(ctx, id)
		if err != nil {
			return err
		}

		if libraryBindArgs.Dismiss {
			if len(links) != 0 || libraryBindArgs.Rename || libraryBindArgs.Watches || libraryBindArgs.Backups {
				return errors.New("--dismiss goes alone")
			}
			plan, err := c.Changes.Plan(ctx, core.DismissPickReq{Manga: manga.ID, Source: metadata.IDCodeKitsu})
			if err != nil {
				return err
			}
			if plan.Nothing {
				return errors.New(plan.Lines[0])
			}
			if _, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st)); err != nil {
				return err
			}
			cmd.Println(i18n.T("cli.library.bind.dismissed", nil))
			return nil
		}
		if len(links) == 0 && !libraryBindArgs.Rename && !libraryBindArgs.Watches {
			if !libraryBindArgs.Backups {
				if libraryBindArgs.Apply {
					return errors.New("nothing to apply: give links (--anilist, --kitsu, --mal, --remove), --rename, --watches or --backups")
				}
				return printLinks(ctx, cmd, c, manga)
			}
			return libraryBackups(cmd, st, c, []int64{manga.ID})
		}
		plan, err := c.Changes.Plan(ctx, core.LinkReq{Manga: manga.ID, Links: links, Rename: libraryBindArgs.Rename, Watches: libraryBindArgs.Watches})
		st.Clear()
		if err != nil {
			return err
		}
		detail := plan.Detail.(core.LinkDetail)
		for _, checked := range detail.Checked {
			src, _ := client.MetadataSourceOf(checked.Code)
			if checked.Found == "" {
				cmd.Println(i18n.T("cli.library.bind.not_checked", map[string]string{"site": src.Name, "id": checked.ID}))
			} else {
				cmd.Printf("%s %s: %s\n", src.Name, checked.ID, checked.Found)
			}
		}
		lp := detail.Plan
		printLines(cmd, lp.Lines())
		renames, watches := detail.Renames, detail.BindsWatches
		todo := !plan.Nothing
		if todo && !libraryBindArgs.Apply {
			if len(lp.Changes) != 0 {
				cmd.Println(i18n.T("cli.library.bind.would_bind", nil))
			}
			if renames {
				cmd.Println(i18n.T("cli.library.bind.would_rename", map[string]string{"name": filepath.Base(lp.Rename.To)}))
			}
			if watches {
				cmd.Println(i18n.N("cli.library.bind.would_bind_watches", len(lp.Watches), nil))
			}
		}
		if todo && libraryBindArgs.Apply {
			res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
			st.Done()
			undoHint(cmd, res.Snapshot, err)
			if err != nil {
				return err
			}
			if len(lp.Changes) != 0 {
				cmd.Println(i18n.T("cli.library.bind.bound", nil))
			}
			if renames {
				cmd.Println(i18n.T("cli.library.bind.renamed", map[string]string{"name": filepath.Base(lp.Rename.To)}))
			}
			if watches {
				cmd.Println(i18n.N("cli.library.bind.bound_watches", len(lp.Watches), nil))
			}
		}
		// what's left to do
		left := lp
		if renames {
			left.Rename = nil
		}
		if watches {
			left.Watches = nil
		}
		for _, line := range left.ImpliedLines(library.ImpliedHow{
			Rename: "--rename", Watches: "--watches", Mark: "mangal library scan --mark",
			Merge: func(keep, other int64) string { return fmt.Sprintf("mangal library merge %d %d", keep, other) },
		}) {
			cmd.Println(line)
		}
		if todo && !libraryBindArgs.Apply {
			cmd.Println(i18n.T("cli.library.bind.apply_hint", nil))
		}
		if libraryBindArgs.Backups {
			return libraryBackups(cmd, st, c, []int64{manga.ID})
		}
		return nil
	},
}

// libraryBindLinks are the links of the flags, "" for those to remove.
func libraryBindLinks(cmd *cobra.Command) (library.Links, error) {
	links := library.Links{}
	for _, s := range []struct {
		code metadata.IDCode
		flag string
		id   string
	}{
		{metadata.IDCodeAnilist, "anilist", libraryBindArgs.Anilist},
		{metadata.IDCodeKitsu, "kitsu", libraryBindArgs.Kitsu},
		{metadata.IDCodeMyAnimeList, "mal", libraryBindArgs.MyAnimeList},
		{metadata.IDCodeMangaUpdates, "mangaupdates", libraryBindArgs.MangaUpdates},
	} {
		if !cmd.Flags().Changed(s.flag) {
			continue
		}
		src, _ := client.MetadataSourceOf(s.code)
		id, err := src.ParseID(s.id)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", s.flag, err)
		}
		links[s.code] = id
	}
	for _, r := range libraryBindArgs.Remove {
		src, err := client.ParseMetadataSource(r)
		if err != nil {
			return nil, err
		}
		if _, ok := links[src.Code]; ok {
			return nil, fmt.Errorf("%s is both linked and removed", src.Name)
		}
		links[src.Code] = ""
	}
	return links, nil
}

// printLinks prints the manga's links, where they come from, and what its folder suggests.
func printLinks(ctx context.Context, cmd *cobra.Command, c core.Services, manga storage.Manga) error {
	info, err := c.Library.Links(ctx, manga.ID)
	if err != nil {
		return err
	}
	cmd.Println(i18n.T("cli.library.bind.manga", map[string]string{"manga": manga.Ref().String(), "title": strconv.Quote(manga.Title), "path": manga.Path()}))
	for _, s := range info.Sources {
		src, _ := client.MetadataSourceOf(s.Code)
		switch {
		case s.Linked():
			if sug := s.Suggested(); sug != "" {
				cmd.Println("  " + i18n.T("cli.library.bind.bound_folder_says", map[string]string{"site": src.Name, "id": s.Current(), "where": s.Where(), "suggested": sug, "flag": src.Key}))
			} else {
				cmd.Println("  " + i18n.T("cli.library.bind.bound_line", map[string]string{"site": src.Name, "id": s.Current(), "where": s.Where()}))
			}
		case s.Suggested() != "":
			cmd.Println("  " + i18n.T("cli.library.bind.unbound_suggested", map[string]string{"site": src.Name, "suggested": s.Suggested(), "where": s.Where(), "flag": src.Key}))
		default:
			cmd.Println("  " + i18n.T("cli.library.bind.unbound", map[string]string{"site": src.Name}))
		}
		if pick, ok, err := c.Library.LinkPick(ctx, manga.ID, s.Code); err != nil {
			return err
		} else if ok && !pick.Dismissed {
			cmd.Printf("    %s\n", pickLine(pick, src.Key))
		}
	}
	if info.Marker == nil && manga.Dir != "" {
		cmd.Println("  " + i18n.T("cli.library.bind.no_marker", map[string]string{"file": libmangal.FilenameMangaDirInfo}))
	}
	return nil
}

// pickLine is "pick one (found 2026-10-12, AniList 3): 30 (mango-mangadex): --kitsu 30, 31
// (Kitsu mapping): --kitsu 31; or --dismiss".
func pickLine(pick storage.LinkPick, flag string) string {
	parts := make([]string, len(pick.Candidates))
	for i, c := range pick.Candidates {
		parts[i] = fmt.Sprintf("%s (%s): --%s %s", c.ID, c.FromName(), flag, c.ID)
	}
	return i18n.T("cli.library.bind.pick", map[string]string{"date": display.Time(pick.Found).Format("2006-01-02"), "anilist": pick.AniList, "candidates": strings.Join(parts, ", ")})
}

// libraryBackups fills the Kitsu and MyAnimeList links of the mangas (nil: all) from
// AniList, asking first (unless --yes) and for each id that differs.
func libraryBackups(cmd *cobra.Command, st *status, c core.Services, mangas []int64) error {
	ctx := changeCtx(cmd, st)
	req := core.BackupsReq{Mangas: mangas}
	plan, err := c.Changes.Plan(ctx, req)
	st.Clear()
	if err != nil {
		return err
	}
	found := plan.Detail.(core.BackupsDetail)
	for _, b := range found.Backups {
		for _, line := range b.Lines() {
			cmd.Println("  " + line)
		}
	}
	if found.Conflicts != 0 && libraryBindArgs.Apply {
		for _, b := range found.Backups {
			for _, conflict := range b.Conflicts {
				src, _ := client.MetadataSourceOf(conflict.Code)
				if confirm(cmd, i18n.T("cli.library.bind.confirm_replace", map[string]string{"site": src.Name, "title": strconv.Quote(b.Manga.Title), "old": conflict.Old[0], "new": conflict.New})) && !slices.Contains(req.Replace, b.Manga.ID) {
					req.Replace = append(req.Replace, b.Manga.ID)
				}
			}
		}
		if len(req.Replace) != 0 {
			// the links shown, those confirmed replaced
			if plan, err = c.Changes.Variant(ctx, plan, req); err != nil {
				return err
			}
			found = plan.Detail.(core.BackupsDetail)
		}
	}
	todo := found.ToSet
	switch {
	case todo == 0:
	case !libraryBindArgs.Apply:
		cmd.Println(i18n.N("cli.library.bind.would_set", todo, nil))
	case libraryBindArgs.Yes || confirm(cmd, i18n.N("cli.library.bind.confirm_set", todo, nil)):
		res, err := c.Changes.ApplyPlan(ctx, plan, applyOpts(st))
		st.Done()
		undoHint(cmd, res.Snapshot, err)
		if err != nil {
			return err
		}
		cmd.Println(i18n.N("cli.library.bind.set", todo, nil))
	default:
		cmd.Println(i18n.T("cli.library.bind.nothing_set", nil))
	}
	cmd.Println(found.Summary)
	if todo != 0 && !libraryBindArgs.Apply {
		cmd.Println(i18n.T("cli.library.bind.set_apply_hint", nil))
	}
	return nil
}
