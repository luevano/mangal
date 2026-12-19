package cmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(bindCmd)
	f := bindCmd.Flags()
	f.StringVar(&bindArgs.ID, "id", "", `The manga's id (as "mangal inline json" shows it), instead of a title query`)
	f.StringVarP(&bindArgs.Selector, "manga-selector", "m", "exact", "Manga selector of the search (first|last|exact|closest|<index>)")
	f.StringVar(&bindArgs.Anilist, "anilist", "", "Bind the AniList manga with this id")
	f.StringVar(&bindArgs.Kitsu, "kitsu", "", "Bind the Kitsu manga with this id")
	f.StringVar(&bindArgs.MyAnimeList, "mal", "", "Bind the MyAnimeList manga with this id")
	f.StringVar(&bindArgs.MangaUpdates, "mangaupdates", "", "Bind the MangaUpdates manga with this id (or the one in its url)")
	f.StringVar(&bindArgs.Primary, "primary", "", "Make this bound source the primary one, the default over the order (anilist|kitsu|mal|mangaupdates)")
	// the old name of --primary
	f.StringVar(&bindArgs.Primary, "default", "", "")
	_ = f.MarkHidden("default")
	f.StringSliceVar(&bindArgs.Remove, "remove", nil, "Remove the binding of these sources (anilist|kitsu|mal|mangaupdates)")
	f.BoolVarP(&bindArgs.JSON, "json", "j", false, "Print JSON")

	bindCmd.AddCommand(bindLsCmd)
	bindLsCmd.Flags().BoolVarP(&bindArgs.JSON, "json", "j", false, "Print JSON")
}

var bindArgs = struct {
	ID                          string
	Selector                    string
	Anilist, Kitsu, MyAnimeList string
	MangaUpdates                string
	Primary                     string
	Remove                      []string
	JSON                        bool
}{}

var bindCmd = &cobra.Command{
	Use:   "bind <provider> [title]",
	Short: "Bind a manga to its AniList, Kitsu, MyAnimeList or MangaUpdates manga",
	Long: `Bind a provider's manga (the one the selector picks from a search of the title, or the
manga with the --id) to metadata sources: the default binding's metadata is what
its downloads use (ComicInfo.xml, folder names), a tracker's bound id is where the reading
progress syncs once it's tracked there (mangal library track). The default is the primary
source picked (--primary), else the first bound source in the order AniList, Kitsu,
MyAnimeList, MangaUpdates (no progress there, metadata.mangaupdates.enabled);
the others are its backups, used in that order when the default's metadata can't be fetched.
Without flags it prints the manga's bindings. Watches, the library and the TUI (A on a
manga) share the bindings.`,
	Example: `  mangal bind mango-mangapill "One Piece" --anilist 30013 --kitsu 38
  mangal bind mango-mangaplus --id 100171 --remove kitsu
  mangal bind mango-mangaplus --id 100171 --primary kitsu
  mangal bind ls mango-mangapill`,
	Args:              cobra.MinimumNArgs(1),
	ValidArgsFunction: completionFirstProvider,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		mangaID, query, err := mangaQuery(cmd, "id", bindArgs.ID, strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		if mangaID == "" && query == "" {
			return errors.New("a title or --id")
		}
		type set struct {
			src client.MetadataSource
			id  string
		}
		var sets []set
		for _, s := range []struct {
			key, id string
		}{{"anilist", bindArgs.Anilist}, {"kitsu", bindArgs.Kitsu}, {"mal", bindArgs.MyAnimeList}, {"mangaupdates", bindArgs.MangaUpdates}} {
			if s.id == "" {
				continue
			}
			src, _ := client.ParseMetadataSource(s.key)
			id, err := src.ParseID(s.id)
			if err != nil {
				return err
			}
			sets = append(sets, set{src: src, id: id})
		}
		var primary metadata.IDCode
		if bindArgs.Primary != "" {
			src, err := client.ParseMetadataSource(bindArgs.Primary)
			if err != nil {
				return err
			}
			primary = src.Code
		}
		var remove []metadata.IDCode
		for _, r := range bindArgs.Remove {
			src, err := client.ParseMetadataSource(r)
			if err != nil {
				return err
			}
			remove = append(remove, src.Code)
		}

		app, err := newBackend(cmd)
		if err != nil {
			return err
		}
		c, err := app.acquire(ctx, cmd, args[0])
		if err != nil {
			return err
		}
		provider := c.Info().ID
		title := ""
		// the id is all a binding needs, no request
		if mangaID == "" {
			mangas, err := c.SearchMangasContext(ctx, query)
			if err != nil {
				return fmt.Errorf("search %q: %w", query, err)
			}
			indexes, err := selector.Mangas(bindArgs.Selector, query, mangas)
			if err != nil {
				return err
			}
			if len(indexes) != 1 {
				return fmt.Errorf("manga selector %q selects %d mangas, it needs to select 1", bindArgs.Selector, len(indexes))
			}
			mangaID, title = mangas[indexes[0]].Info().ID, mangas[indexes[0]].Info().Title
		}

		for _, s := range sets {
			res, err := app.Changes.Apply(ctx, core.BindReq{Provider: provider, MangaID: mangaID, Code: s.src.Code, ID: s.id, Primary: s.src.Code == primary}, core.ApplyOpts{})
			if err != nil {
				return err
			}
			// a server's doesn't send what it found
			if res.Detail == nil {
				successf(cmd, "%s", i18n.T("cli.bind.bound", map[string]string{"site": s.src.Name, "id": s.id}))
				continue
			}
			successf(cmd, "%s", i18n.T("cli.bind.bound_found", map[string]string{"site": s.src.Name, "id": s.id, "found": fmt.Sprint(res.Detail)}))
		}
		for _, code := range remove {
			_, err := app.Changes.Apply(ctx, core.UnbindReq{Provider: provider, MangaID: mangaID, Code: code}, core.ApplyOpts{})
			switch {
			case errors.Is(err, core.ErrNothingToDo):
			case err != nil:
				return err
			default:
				successf(cmd, "%s", i18n.T("cli.bind.unbound", map[string]string{"site": client.SourceName(code)}))
			}
		}

		list, err := app.Bindings.List(ctx, provider, mangaID)
		if err != nil {
			return err
		}
		if primary != "" && !slices.ContainsFunc(sets, func(s set) bool { return s.src.Code == primary }) {
			i := slices.IndexFunc(list, func(b storage.Binding) bool { return b.Source == primary })
			if i < 0 {
				return fmt.Errorf("not bound to %s, bind it with the primary: --%s <id> --primary %s", client.SourceName(primary), bindArgs.Primary, bindArgs.Primary)
			}
			if _, err := app.Changes.Apply(ctx, core.BindReq{Provider: provider, MangaID: mangaID, Code: primary, ID: list[i].ID, Primary: true}, core.ApplyOpts{}); err != nil {
				return err
			}
			successf(cmd, "%s", i18n.T("cli.bind.primary", map[string]string{"site": client.SourceName(primary)}))
			if list, err = app.Bindings.List(ctx, provider, mangaID); err != nil {
				return err
			}
		}
		if bindArgs.JSON {
			if list == nil {
				list = []storage.Binding{}
			}
			return printJSON(cmd.OutOrStdout(), list)
		}
		name := mangaID
		if title != "" {
			name = fmt.Sprintf("%q (%s)", title, mangaID)
		}
		if len(list) == 0 {
			cmd.Printf("%s %s: %s\n", provider, name, i18n.T("cli.bind.none", nil))
			return nil
		}
		cmd.Printf("%s %s: %s\n", provider, name, formatBindings(list))
		return nil
	},
}

// formatBindings is "AniList 30013 (default), Kitsu 11 (backup)".
func formatBindings(bindings []storage.Binding) string {
	parts := make([]string, len(bindings))
	for i, b := range bindings {
		parts[i] = client.SourceName(b.Source) + " " + b.ID
		switch {
		case b.Primary:
			parts[i] += " (" + i18n.T("cli.bind.primary_tag", nil) + ")"
		case b.Default:
			parts[i] += " (" + i18n.T("cli.bind.default_tag", nil) + ")"
		default:
			parts[i] += " (" + i18n.T("cli.bind.backup_tag", nil) + ")"
		}
		if b.Origin == storage.OriginAutomatic {
			score := map[string]string{"score": fmt.Sprintf("%.0f", b.Score*100)}
			if b.Approved {
				parts[i] += " [" + i18n.T("cli.bind.match_approved", score) + "]"
			} else {
				parts[i] += " [" + i18n.T("cli.bind.match", score) + "]"
			}
		}
	}
	return strings.Join(parts, ", ")
}

var bindLsCmd = &cobra.Command{
	Use:               "ls [provider [manga-id]]",
	Aliases:           []string{"list"},
	Short:             "List the metadata bindings",
	Args:              cobra.MaximumNArgs(2),
	ValidArgsFunction: completionFirstProvider,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		provider, mangaID := providerManga(args)
		list, err := c.Bindings.List(ctxOf(cmd), provider, mangaID)
		if err != nil {
			return err
		}
		if bindArgs.JSON {
			if list == nil {
				list = []storage.Binding{}
			}
			return printJSON(cmd.OutOrStdout(), list)
		}
		if len(list) == 0 {
			cmd.Println(i18n.T("cli.bind.none", nil))
			return nil
		}
		titles := knownTitles(ctxOf(cmd), c)
		for start := 0; start < len(list); {
			end := start + 1
			for end < len(list) && list[end].Provider == list[start].Provider && list[end].MangaID == list[start].MangaID {
				end++
			}
			b := list[start]
			name := b.MangaID
			if t := titles[[2]string{b.Provider, b.MangaID}]; t != "" {
				name = fmt.Sprintf("%s %q", b.MangaID, t)
			}
			cmd.Printf("%s %s: %s\n", b.Provider, name, formatBindings(list[start:end]))
			start = end
		}
		return nil
	},
}

// knownTitles are the titles of the watched and downloaded mangas by provider and id,
// best effort.
func knownTitles(ctx context.Context, c core.Services) map[[2]string]string {
	titles := map[[2]string]string{}
	if list, err := c.Library.Mangas(ctx, core.MangasOptions{}); err == nil {
		for _, m := range list.Mangas {
			for _, s := range m.Sources {
				titles[[2]string{s.Provider, s.MangaID}] = s.Title
			}
		}
	}
	if watches, err := c.Watches(ctx); err == nil {
		if list, err := watches.List(ctx); err == nil {
			for _, w := range list {
				titles[[2]string{w.Provider, w.MangaID}] = w.Title
			}
		}
	}
	return titles
}
