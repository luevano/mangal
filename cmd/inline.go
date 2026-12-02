package cmd

import (
	"fmt"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/inline"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var inlineArgs = inline.Args{}

// addLoaderFlags adds the provider options flags, they set the config keys when given.
func addLoaderFlags(f *pflag.FlagSet) {
	f.Uint8("parallelism", 0, "Provider parallelism to use (when supported)")
	configKeyFlag(f, "parallelism", config.Providers.Parallelism.Key)
	f.Bool("nsfw", false, "Include NSFW content (when supported)")
	configKeyFlag(f, "nsfw", config.Providers.Filter.NSFW.Key)
	f.String("language", "", "Manga/Chapter language")
	configKeyFlag(f, "language", config.Providers.Filter.Language.Key)
	f.Bool("avoid-duplicate-chapters", false, "No duplicate chapters")
	configKeyFlag(f, "avoid-duplicate-chapters", config.Providers.Filter.AvoidDuplicateChapters.Key)
	f.Bool("show-unavailable-chapters", false, "Show undownloadable chapters")
	configKeyFlag(f, "show-unavailable-chapters", config.Providers.Filter.ShowUnavailableChapters.Key)
	f.Bool("show-retired-chapters", false, "Show chapters the source took down")
	configKeyFlag(f, "show-retired-chapters", config.Providers.Filter.ShowRetiredChapters.Key)
	f.Bool("headless-use-flaresolverr", false, "Use Flaresolverr for headless providers")
	configKeyFlag(f, "headless-use-flaresolverr", config.Providers.Headless.UseFlaresolverr.Key)
	f.String("headless-flaresolverr-url", "", "Flaresolverr service URL")
	configKeyFlag(f, "headless-flaresolverr-url", config.Providers.Headless.FlaresolverrURL.Key)
}

func init() {
	rootCmd.AddCommand(inlineCmd)
	// To shorten the statements a bit
	f := inlineCmd.PersistentFlags()

	f.StringVarP(&inlineArgs.Query, "query", "q", "", "Title to search")
	f.StringVar(&inlineArgs.ID, "id", "", "The manga's id, instead of a --query")
	f.StringVarP(&inlineArgs.Provider, "provider", "p", "", "Provider id to use")
	f.StringVarP(&inlineArgs.MangaSelector, "manga-selector", "m", "all", "Manga selector (all|first|last|id|exact|closest|<index>)")
	f.StringVarP(&inlineArgs.ChapterSelector, "chapter-selector", "c", "all", "Chapter selector (all|first|last|new|unread|<num>|v<vol>:<num>|[from]-[to]|@substr@, or a comma separated list of them)")
	f.IntVarP(&inlineArgs.AnilistID, "anilist-id", "a", 0, "Anilist ID to search for metadata")
	f.BoolVar(&inlineArgs.PreferProviderMetadata, "prefer-provider-metadata", false, "Prefer provider metadata if valid (skips --search-metadata)")

	f.Bool("search-metadata", false, "Search metadata and replace the provider metadata")
	configKeyFlag(f, "search-metadata", config.Download.Metadata.Search.Key)

	// also used by the script command
	addLoaderFlags(f)

	inlineCmd.MarkPersistentFlagRequired("provider")
	inlineCmd.MarkFlagsOneRequired("query", "id")
	inlineCmd.MarkFlagsMutuallyExclusive("query", "id")
	inlineCmd.RegisterFlagCompletionFunc("provider", completionProviderIDs)

	// when anilist-id is provided, then use that exclusively
	inlineCmd.MarkFlagsMutuallyExclusive("anilist-id", "search-metadata")
	inlineCmd.MarkFlagsMutuallyExclusive("anilist-id", "prefer-provider-metadata")
}

var inlineCmd = &cobra.Command{
	Use:   "inline",
	Short: "Useful for automation",
	Long: `inline, useful for automation. On a server (the connection) the provider, the metadata and the
download are the server's: "download" is its job (the paths are there), its results printed when
it's over; ctrl+c cancels it. --json prints each chapter's result as the API has it.`,
	GroupID: groupMode,
	Args:    cobra.NoArgs,
}

func init() {
	inlineCmd.AddCommand(inlineJSONCmd)

	f := inlineJSONCmd.Flags()
	f.BoolVar(&inlineArgs.ChapterPopulate, "chapter-populate", false, "Populate chapter metadata")
	f.BoolVar(&inlineArgs.AnilistDisable, "no-metadata", false, "No metadata search (AniList, Kitsu, MyAnimeList), only the preferred provider metadata")
	// its old name
	f.BoolVar(&inlineArgs.AnilistDisable, "anilist-disable", false, "")
	_ = f.MarkHidden("anilist-disable")

	inlineJSONCmd.MarkFlagsMutuallyExclusive("anilist-id", "no-metadata")
	inlineJSONCmd.MarkFlagsMutuallyExclusive("anilist-id", "anilist-disable")
}

var inlineJSONCmd = &cobra.Command{
	Use:   "json",
	Short: "Output search results",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		st := newStatus(cmd)
		defer st.Done()
		args, err := inlineRunArgs(cmd)
		if err != nil {
			return err
		}
		args.Status = st
		return inline.RunJSON(st.Context(cmd.Context()), args)
	},
}

func init() {
	inlineCmd.AddCommand(inlineDownloadCmd)

	f := inlineDownloadCmd.Flags()
	f.BoolVarP(&inlineArgs.JSONOutput, "json", "j", false, "JSON format for individual chapter download output")
	// its old name
	f.BoolVar(&inlineArgs.JSONOutput, "json-output", false, "")
	_ = f.MarkHidden("json-output")
	f.BoolVar(&inlineArgs.Open, "open", false, "Open the downloaded chapters with the default app (as the TUI's read, recorded in the read history)")
	f.StringP("format", "f", "", fmt.Sprintf("Download format (%s)", strings.Join(libmangal.FormatStrings(), "|")))
	configKeyFlag(f, "format", config.Download.Format.Key)
	f.StringP("directory", "d", "", "Download directory")
	configKeyFlag(f, "directory", config.Download.Path.Key)

	inlineDownloadCmd.MarkFlagDirname("directory")
}

var inlineDownloadCmd = &cobra.Command{
	Use:   "download",
	Short: "Download manga",
	Long: `Download the chapters (--chapter-selector) of a manga. The manga selector must select a
single manga: the default "all" only works when the search finds one, use e.g. -m first.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		st := newStatus(cmd)
		defer st.Done()
		args, err := inlineRunArgs(cmd)
		if err != nil {
			return err
		}
		args.Status = st
		return inline.RunDownload(st.Context(cmd.Context()), args)
	},
}

// inlineRunArgs are the flags' args, a deprecated "mid:<id>" query as the id.
func inlineRunArgs(cmd *cobra.Command) (inline.Args, error) {
	args := inlineArgs
	var err error
	if args.ID, args.Query, err = mangaQuery(cmd, "id", args.ID, args.Query); err != nil {
		return args, err
	}
	if args.Server, err = connectRemote(cmd); err == nil && args.Server != nil {
		sayOn(cmd, args.Server)
		args.Filter, args.SearchMetadata = requestFilter(cmd)
	}
	return args, err
}

// requestFilter are the provider filter and metadata search flags given, for a server's
// download (requestFlags).
func requestFilter(cmd *cobra.Command) (*core.ProviderFilter, *bool) {
	fs := cmd.Flags()
	given := func(name string) *bool {
		if !fs.Changed(name) {
			return nil
		}
		v, _ := fs.GetBool(name)
		return &v
	}
	f := core.ProviderFilter{NSFW: given("nsfw"), AvoidDuplicateChapters: given("avoid-duplicate-chapters"),
		ShowUnavailableChapters: given("show-unavailable-chapters"), ShowRetiredChapters: given("show-retired-chapters")}
	if fs.Changed("language") {
		v, _ := fs.GetString("language")
		f.Language = &v
	}
	var filter *core.ProviderFilter
	if f != (core.ProviderFilter{}) {
		filter = &f
	}
	return filter, given("search-metadata")
}
