package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var libraryCoverUseArgs = struct {
	Apply bool
}{}

func init() {
	libraryCmd.AddCommand(libraryCoverCmd)
	libraryCoverCmd.AddCommand(libraryCoverLsCmd, libraryCoverFetchCmd, libraryCoverAddCmd, libraryCoverUseCmd, libraryCoverPrecedenceCmd, libraryCoverRmCmd, libraryCoverSetCmd)
	libraryCoverRmCmd.Flags().BoolVar(&libraryCoverRmArgs.Apply, "apply", false, "Delete them, instead of only listing what would change")
	libraryCoverSetCmd.Flags().StringVar(&libraryCoverSetArgs.Volume, "volume", "", "The volume they are covers of, 0 for the whole manga's")
	libraryCoverSetCmd.Flags().StringVar(&libraryCoverSetArgs.Locale, "locale", "", `Their language (ja, pt-br), "" for none`)
	libraryCoverSetCmd.Flags().StringVar(&libraryCoverSetArgs.Kind, "kind", "", `Their type, free text (special, deluxe), "" for none`)
	libraryCoverSetCmd.MarkFlagsOneRequired("volume", "locale", "kind")
	libraryCoverAddCmd.Flags().StringVar(&libraryCoverAddArgs.From, "from", "", "Take the cover of this metadata site's or provider's manga, by its id")
	libraryCoverAddCmd.Flags().StringSliceVar(&libraryCoverAddArgs.Volumes, "volume", nil, "The volume the image is the cover of; with --from, the volumes whose covers to get (1,2), from a provider that lists them")
	libraryCoverAddCmd.Flags().BoolVar(&libraryCoverAddArgs.Page, "page", false, "An image to add to chapters as a page (mangal library version repack --insert), never made the cover on its own")
	libraryCoverAddCmd.MarkFlagsMutuallyExclusive("page", "from")
	libraryCoverAddCmd.Flags().StringVar(&libraryCoverAddArgs.Locale, "locale", "", "The image's language (ja, en); with --from and --volume, only the covers of that language's edition")
	libraryCoverAddCmd.Flags().StringVar(&libraryCoverAddArgs.Kind, "kind", "", "The cover's type, free text (special, deluxe)")
	libraryCoverLsCmd.Flags().StringVar(&libraryCoverLsArgs.Locale, "locale", "", "Only the covers in this language (ja, pt-br)")
	libraryCoverLsCmd.Flags().StringVar(&libraryCoverLsArgs.Kind, "kind", "", "Only the covers of this type")
	libraryCoverUseCmd.Flags().BoolVar(&libraryCoverUseArgs.Apply, "apply", false, "Make it the cover file, instead of only listing what would change")
}

var libraryCoverCmd = &cobra.Command{
	Use:   "cover",
	Short: "A library manga's covers: list, fetch, add, use one, precedence",
	Long: `The active cover of a library manga is its folder's cover file (cover.jpg, cover.png, ...);
every other cover it had is kept in its ` + library.CoversDir + `/ folder. Covers move between
them, never copied. A download, Refresh data and Rewrite metadata (with
download.manga.cover on) get the cover of each of the manga's sources (its providers, its
metadata sites) and keep the new ones; the same art re-encoded or resized isn't new. Which new
one becomes the cover file is the precedence (download.manga.cover_precedence, or the manga's own).
Nothing is deleted on its own: "rm" moves covers to the trash.`,
}

var libraryCoverLsArgs struct {
	Locale, Kind string
}

var libraryCoverLsCmd = &cobra.Command{
	Use:     "ls <id>",
	Short:   "List a library manga's covers, the active one marked *",
	Example: "  mangal library cover ls 12",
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
		list, err := svc.Covers.List(cmd.Context(), id)
		if err != nil {
			return err
		}
		printCoverPrecedence(cmd, list)
		list.Covers = slices.DeleteFunc(list.Covers, func(c storage.Cover) bool {
			return cmd.Flags().Changed("locale") && !strings.EqualFold(c.Locale, libraryCoverLsArgs.Locale) ||
				cmd.Flags().Changed("kind") && !strings.EqualFold(c.Kind, libraryCoverLsArgs.Kind)
		})
		for _, c := range list.Covers {
			mark := " "
			if c.Active {
				mark = "*"
			}
			dims := ""
			if c.Width > 0 {
				dims = fmt.Sprintf("%dx%d", c.Width, c.Height)
			}
			volume := ""
			if c.Volume != 0 {
				volume = stringutil.FormatFloat32(c.Volume)
			}
			cmd.Printf("%s %4d  %-16s  %s  %8s  %-9s  %-4s  %-5s  %-10s  %s\n", mark, c.ID, c.Source, display.FormatTime(c.Added), humanize.Bytes(uint64(c.Size)), dims, volume, c.Locale, c.Kind, c.File)
		}
		if len(list.Covers) == 0 {
			cmd.Println(i18n.T("cli.library.cover.none", nil))
		}
		return nil
	},
}

func printCoverPrecedence(cmd *cobra.Command, list core.CoverList) {
	if list.Precedence != "" {
		cmd.Println(i18n.T("cli.library.cover.precedence_own", map[string]string{"precedence": list.Precedence}))
	} else {
		cmd.Println(i18n.T("cli.library.cover.precedence_default", map[string]string{"precedence": list.Default}))
	}
}

var libraryCoverFetchCmd = &cobra.Command{
	Use:     "fetch <id>",
	Short:   "Get the cover of each of a library manga's sources and keep the new ones",
	Example: "  mangal library cover fetch 12",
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
		res, err := svc.Covers.Fetch(cmd.Context(), id)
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
		if res.Active != 0 {
			cmd.Println(i18n.T("cli.library.cover.active", map[string]string{"cover": strconv.FormatInt(res.Active, 10)}))
		}
		return nil
	},
}

var libraryCoverAddArgs struct {
	From    string
	Volumes []string
	Locale  string
	Kind    string
	Page    bool
}

var libraryCoverAddCmd = &cobra.Command{
	Use:   "add <id> <file | manga id>",
	Short: "Keep an image as a custom cover of a library manga (not made active)",
	Long: `Keep the image (JPEG, PNG, GIF or WebP, at most 20 MB; - reads it from stdin) in the manga's
` + library.CoversDir + `/ as a custom cover. "mangal library cover use" makes it the cover file.

With --from it's the cover of another manga: a metadata site or a provider, and its id of that
manga. The library manga isn't linked to it. --volume keeps those volumes' covers instead, from a
provider that lists them (MangaDex).`,
	Example: "  mangal library cover add 12 ~/covers/vol1.jpg\n  mangal library cover add 12 --from anilist 30002\n  mangal library cover add 12 --from mango-mangadex 801513ba-a712-498c-8f57-cae55b38cc92 --volume 1,2 --locale ja",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		if libraryCoverAddArgs.From != "" {
			svc, err := newServices(cmd)
			if err != nil {
				return err
			}
			from := core.CoverFrom{Source: libraryCoverAddArgs.From, ID: args[1]}
			if len(libraryCoverAddArgs.Volumes) != 0 {
				if from.Covers, err = volumeCovers(cmd.Context(), svc, from); err != nil {
					return err
				}
			}
			res, err := svc.Covers.AddFrom(cmd.Context(), id, from)
			if err != nil {
				return err
			}
			for _, w := range res.Warnings {
				cmd.PrintErrln(w)
			}
			// a language filtered the volumes' covers, which keep their own
			locale := ""
			if len(from.Covers) == 0 {
				locale = libraryCoverAddArgs.Locale
			}
			for _, c := range res.Added {
				if err := tagCover(cmd.Context(), svc, id, c.ID, locale, libraryCoverAddArgs.Kind); err != nil {
					return err
				}
				cmd.Println(i18n.T("cli.library.cover.added", map[string]string{"cover": strconv.FormatInt(c.ID, 10), "file": c.File}))
			}
			return nil
		}
		as := core.CoverUpload{Page: libraryCoverAddArgs.Page}
		switch len(libraryCoverAddArgs.Volumes) {
		case 0:
		case 1:
			if as.Volume, _, err = numberRange(libraryCoverAddArgs.Volumes[0]); err != nil {
				return err
			}
		default:
			return errors.New("an image is the cover of one --volume")
		}
		var r io.Reader = cmd.InOrStdin()
		if args[1] != "-" {
			f, err := os.Open(args[1])
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		data, err := io.ReadAll(io.LimitReader(r, core.MaxCoverUpload+1))
		if err != nil {
			return err
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		c, err := svc.Covers.Add(cmd.Context(), id, data, as)
		if err != nil {
			return err
		}
		if err := tagCover(cmd.Context(), svc, id, c.ID, libraryCoverAddArgs.Locale, libraryCoverAddArgs.Kind); err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.library.cover.added", map[string]string{"cover": strconv.FormatInt(c.ID, 10), "file": c.File}))
		return nil
	},
}

// tagCover sets the language and type given of a cover just added.
func tagCover(ctx context.Context, svc core.Services, manga, cover int64, locale, kind string) error {
	var tags core.CoverTags
	if locale != "" {
		tags.Locale = &locale
	}
	if kind != "" {
		tags.Kind = &kind
	}
	if tags == (core.CoverTags{}) {
		return nil
	}
	_, err := svc.Volumes.SetCover(ctx, manga, cover, tags)
	return err
}

// volumeCovers are the urls of the provider's covers of --volume (in --locale).
func volumeCovers(ctx context.Context, svc core.Services, from core.CoverFrom) ([]string, error) {
	cl, release, err := svc.Providers.Hold(ctx, from.Source)
	if err != nil {
		return nil, err
	}
	defer release()
	covers, err := cl.MangaCoversContext(ctx, from.ID)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, c := range covers {
		if slices.Contains(libraryCoverAddArgs.Volumes, c.Volume) && (libraryCoverAddArgs.Locale == "" || libraryCoverAddArgs.Locale == c.Locale) {
			urls = append(urls, c.URL)
		}
	}
	if len(urls) == 0 {
		return nil, fmt.Errorf("%s has no cover of those volumes", from.Source)
	}
	return urls, nil
}

var libraryCoverUseCmd = &cobra.Command{
	Use:   "use <id> <cover>",
	Short: "Make one of a library manga's covers its cover file",
	Long: `Make the cover (its number from "mangal library cover ls") the manga's cover file: it moves
out of ` + library.CoversDir + `/ as cover and its extension (cover.png), the cover file it had
moves into ` + library.CoversDir + `/.

Only lists what would change unless --apply is set; "mangal library undo" undoes it.`,
	Example: "  mangal library cover use 12 3 --apply",
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		cover, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil || cover < 1 {
			return fmt.Errorf("cover %q: not a cover number", args[1])
		}
		return coverChange(cmd, core.UseCoverReq{Manga: id, Cover: cover}, libraryCoverUseArgs.Apply)
	},
}

var libraryCoverRmArgs struct {
	Apply bool
}

var libraryCoverRmCmd = &cobra.Command{
	Use:   "rm <id> <cover...>",
	Short: "Delete some of a library manga's covers",
	Long: `Move the covers (their numbers from "mangal library cover ls") out of ` + library.CoversDir + `/ into the
trash. The cover in use stays. A later fetch may bring a site's cover back.

Only lists what would change unless --apply is set; "mangal library undo" undoes it.`,
	Example: "  mangal library cover rm 12 3 4 --apply",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		covers, err := coverNumbers(args[1:])
		if err != nil {
			return err
		}
		return coverChange(cmd, core.DeleteCoversReq{Manga: id, Covers: covers}, libraryCoverRmArgs.Apply)
	},
}

var libraryCoverSetArgs struct {
	Volume, Locale, Kind string
}

var libraryCoverSetCmd = &cobra.Command{
	Use:     "set <id> <cover...>",
	Short:   "Set the volume, language or type of several covers at once, what has no flag stays",
	Example: "  mangal library cover set 12 3 4 5 --locale ja\n  mangal library cover set 12 3 4 --volume 2 --kind \"\"",
	Args:    cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(cmd, args[0])
		if err != nil {
			return err
		}
		covers, err := coverNumbers(args[1:])
		if err != nil {
			return err
		}
		var tags core.CoverTags
		if cmd.Flags().Changed("volume") {
			volume, _, err := numberRange(libraryCoverSetArgs.Volume)
			if err != nil {
				return err
			}
			tags.Volume = &volume
		}
		if cmd.Flags().Changed("locale") {
			tags.Locale = &libraryCoverSetArgs.Locale
		}
		if cmd.Flags().Changed("kind") {
			tags.Kind = &libraryCoverSetArgs.Kind
		}
		svc, err := newServices(cmd)
		if err != nil {
			return err
		}
		list, err := svc.Volumes.SetCovers(cmd.Context(), id, covers, tags)
		if err != nil {
			return err
		}
		printVolumes(cmd, list)
		return nil
	},
}

func coverNumbers(args []string) ([]int64, error) {
	covers := make([]int64, len(args))
	for i, a := range args {
		n, err := strconv.ParseInt(a, 10, 64)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("cover %q: not a cover number", a)
		}
		covers[i] = n
	}
	return covers, nil
}

// coverChange plans a change to a manga's covers, and applies it with apply.
func coverChange(cmd *cobra.Command, change core.Change, apply bool) error {
	svc, err := newServices(cmd)
	if err != nil {
		return err
	}
	st := newStatus(cmd)
	defer st.Done()
	ctx := changeCtx(cmd, st)
	plan, err := svc.Changes.Plan(ctx, change)
	st.Clear()
	if err != nil {
		return err
	}
	printLines(cmd, plan.Lines)
	for _, w := range plan.Warnings {
		cmd.PrintErrln(w)
	}
	if len(plan.Blocked) != 0 {
		return errors.New(strings.Join(plan.Blocked, "; "))
	}
	if plan.Nothing {
		return nil
	}
	if !apply {
		cmd.Println(i18n.T("cli.library.cover.apply_hint", nil))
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
	return nil
}

var libraryCoverPrecedenceCmd = &cobra.Command{
	Use:   "precedence <id> [pinned|newest|<source order>|default]",
	Short: "Show or set which new cover becomes a library manga's cover file",
	Long: `Without a value, shows the manga's precedence. pinned keeps the cover it has, newest makes a
new one the cover file, a source order (comma separated: provider ids, metadata sites like
anilist, "provider" for any of its providers, custom) takes the newest cover of the first
source that has one when new ones come. default follows download.manga.cover_precedence.`,
	Example: `  mangal library cover precedence 12
  mangal library cover precedence 12 newest
  mangal library cover precedence 12 "provider, anilist"`,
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
		var list core.CoverList
		switch {
		case len(args) == 1:
			list, err = svc.Covers.List(cmd.Context(), id)
		case args[1] == "default":
			list, err = svc.Covers.SetPrecedence(cmd.Context(), id, "")
		default:
			list, err = svc.Covers.SetPrecedence(cmd.Context(), id, args[1])
		}
		if err != nil {
			return err
		}
		printCoverPrecedence(cmd, list)
		return nil
	},
}
