package config

import (
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adrg/xdg"
	"github.com/dustin/go-humanize"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/anilist"
	"github.com/luevano/mangal/v5/meta"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/util/cron"
	"github.com/luevano/mangal/v5/util/netguard"
	// before the defaults below read the xdg dirs: tests never touch the user's files
	_ "github.com/luevano/mangal/v5/util/testenv"
	// display.timezone's zones on a machine without them (a slim container)
	_ "time/tzdata"
)

var (
	dir      = xdgConfig()
	filename = meta.AppName + ".toml"
	// Path to the config file, set by Load.
	Path = filepath.Join(dir, filename)
)

// CheckTemplate validates a name template, set by the template package (which needs the
// config, so config can't call it directly).
var CheckTemplate func(text string) error

func xdgConfig() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(xdg.Home, ".config", meta.AppName)
	}
	return filepath.Join(xdg.ConfigHome, meta.AppName)
}

func boolEntry(key string, def bool, description string) *entry[bool, bool] {
	return reg(entry[bool, bool]{Key: key, Default: def, Description: description})
}

func stringEntry(key, def, description string) *entry[string, string] {
	return reg(entry[string, string]{Key: key, Default: def, Description: description})
}

// formatEntry is a fmt format of one value, checked with sample.
func formatEntry(key, def, description string, sample any) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description,
		Validate: func(s string) error {
			if out := fmt.Sprintf(s, sample); strings.Contains(out, "%!") {
				return fmt.Errorf("%q isn't a format of one value (it gives %q)", s, out)
			}
			return nil
		},
	})
}

// sampleVolume is a volume for formatEntry, formatted as its String.
type sampleVolume struct{}

func (sampleVolume) String() string { return "1" }

// languageCode is a language code as the providers take it: "en", "es-la", "pt-br".
var languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[a-z]{2,4})?$`)

// pathEntry expands a leading ~ to the home dir.
func pathEntry(key, def, description string, required bool) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description,
		Unmarshal:   expandPath,
		Marshal:     func(s string) (string, error) { return s, nil },
		Validate: func(s string) error {
			if required && s == "" {
				return fmt.Errorf("the path is empty")
			}
			return nil
		},
	})
}

// scheduleEntry is a cron schedule (util/cron), empty only when allowEmpty.
func scheduleEntry(key, def, description string, allowEmpty bool) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description,
		Validate: func(s string) error {
			if s == "" && allowEmpty {
				return nil
			}
			_, err := cron.Parse(s)
			return err
		},
	})
}

func durationEntry(key, def, description string, allowNegative bool) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description,
		Validate: func(s string) error {
			d, err := time.ParseDuration(s)
			if err != nil {
				return err
			}
			if !allowNegative && d < 0 {
				return fmt.Errorf("duration %q can't be negative", s)
			}
			return nil
		},
	})
}

func intEntry(key string, def, minimum, maximum int, description string) *entry[int64, int] {
	return reg(entry[int64, int]{
		Key:         key,
		Default:     def,
		Description: description,
		Unmarshal: func(i int64) (int, error) {
			if i < int64(minimum) || i > int64(maximum) {
				return 0, fmt.Errorf("%d isn't between %d and %d", i, minimum, maximum)
			}
			return int(i), nil
		},
		Marshal: func(i int) (int64, error) { return int64(i), nil },
	})
}

// download.process.memory_limit's words; any other value is a size.
const (
	MemoryLimitAuto   = "auto"
	MemoryLimitAlways = "always"
	MemoryLimitNever  = "never"
)

// ParseMemoryLimit is download.process.memory_limit's value: one of its words (mode), or
// a size (mode "", size its bytes).
func ParseMemoryLimit(s string) (mode string, size int64, err error) {
	switch s = strings.ToLower(strings.TrimSpace(s)); s {
	case MemoryLimitAuto, MemoryLimitAlways, MemoryLimitNever:
		return s, 0, nil
	}
	if size, err = parseSize(s); err != nil || size <= 0 {
		return "", 0, fmt.Errorf("%q: auto, always, never or a size like 2GB", s)
	}
	return "", size, nil
}

// sizeEntry is a size in bytes written like 10MB or 512KiB, 0 for none.
func sizeEntry(key, def, description string) *entry[string, int64] {
	return reg(entry[string, int64]{
		Key:         key,
		Default:     mustParseSize(def),
		Description: description,
		Unmarshal:   parseSize,
		Marshal:     func(n int64) (string, error) { return formatSize(n), nil },
	})
}

func parseSize(s string) (int64, error) {
	n, err := humanize.ParseBytes(s)
	if err != nil {
		return 0, fmt.Errorf("%q isn't a size like 10MB or 512KiB", s)
	}
	if n > math.MaxInt64 {
		return 0, fmt.Errorf("%q is too big", s)
	}
	return int64(n), nil
}

func mustParseSize(s string) int64 {
	n, err := parseSize(s)
	if err != nil {
		panic(err)
	}
	return n
}

// formatSize writes the size back without losing bytes: 10MB, 512KiB, 1234B.
func formatSize(n int64) string {
	for _, u := range []struct {
		name string
		size int64
	}{{"GiB", 1 << 30}, {"GB", 1e9}, {"MiB", 1 << 20}, {"MB", 1e6}, {"KiB", 1 << 10}, {"KB", 1e3}} {
		if n != 0 && n%u.size == 0 {
			return strconv.FormatInt(n/u.size, 10) + u.name
		}
	}
	return strconv.FormatInt(n, 10)
}

func modeEntry(key string, def fs.FileMode, description string) *entry[int64, fs.FileMode] {
	return reg(entry[int64, fs.FileMode]{
		Key:         key,
		Default:     def,
		Description: description,
		Unmarshal: func(i int64) (fs.FileMode, error) {
			if i < 0 || i > int64(fs.ModePerm) {
				return 0, fmt.Errorf("%d isn't a permission mode (0-%d)", i, fs.ModePerm)
			}
			return fs.FileMode(i), nil
		},
		Marshal: func(mode fs.FileMode) (int64, error) { return int64(mode), nil },
	})
}

func templateEntry(key, def, description string) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description + ` "mangal templates funcs" lists the functions.`,
		Validate: func(s string) error {
			if CheckTemplate == nil {
				return nil
			}
			return CheckTemplate(s)
		},
	})
}

// enumEntry is stored by name, values lists the names.
func enumEntry[T fmt.Stringer](key string, def T, description string, parse func(string) (T, error), values []string) *entry[string, T] {
	return reg(entry[string, T]{
		Key:         key,
		Default:     def,
		Description: fmt.Sprintf("%s One of: %s.", description, strings.Join(values, ", ")),
		Values:      values,
		Unmarshal: func(s string) (T, error) {
			v, err := parse(s)
			if err != nil {
				return v, fmt.Errorf("%q isn't one of %s", s, strings.Join(values, ", "))
			}
			return v, nil
		},
		Marshal: func(v T) (string, error) { return v.String(), nil },
	})
}

// download.volume.layout's words.
const (
	LayoutNone    = "none"
	LayoutFlat    = "flat"
	LayoutFolders = "folders"
	LayoutFiles   = "files"
)

// download.volume.chapters' words.
const (
	ChaptersKeep = "keep"
	ChaptersPack = "pack"
)

// download.volume.covers' words.
const (
	CoversNone = "none"
	CoversMain = "main"
	CoversAll  = "all"
)

// volumeFormats are the formats of library.VolumeFormats.
var volumeFormats = []string{"CBZ", "ZIP", "EPUB", "PDF", "TAR", "TARGZ"}

// wordEntry is one of a few words.
func wordEntry(key, def, description string, words ...string) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: fmt.Sprintf("%s One of: %s.", description, strings.Join(words, ", ")),
		Values:      words,
		Validate: func(s string) error {
			if !slices.Contains(words, s) {
				return fmt.Errorf("%q isn't one of %s", s, strings.Join(words, ", "))
			}
			return nil
		},
	})
}

// ServeScopes are the scopes of the API tokens and the users' permissions.
var ServeScopes = []string{"read", "watch", "progress", "write"}

// listEntry is a comma separated list, its entries trimmed (empty ones dropped).
func listEntry(key, description string) *entry[string, []string] {
	return reg(entry[string, []string]{
		Key:         key,
		Default:     []string{},
		Description: description,
		Unmarshal: func(raw string) ([]string, error) {
			list := []string{}
			for item := range strings.SplitSeq(raw, ",") {
				if item = strings.TrimSpace(item); item != "" {
					list = append(list, item)
				}
			}
			return list, nil
		},
		Marshal:  func(list []string) (string, error) { return strings.Join(list, ", "), nil },
		Validate: func([]string) error { return nil },
		// a JSON array too (the API's PUT)
		Coerce: func(a any) (string, error) {
			items, ok := a.([]any)
			if !ok {
				return coerce[string](a)
			}
			list := make([]string, len(items))
			for i, item := range items {
				s, ok := item.(string)
				if !ok {
					return "", fmt.Errorf("%v (%T) isn't a string", item, item)
				}
				list[i] = s
			}
			return strings.Join(list, ", "), nil
		},
	})
}

func oneOfEntry(key, def, description string, values ...string) *entry[string, string] {
	return reg(entry[string, string]{
		Key:         key,
		Default:     def,
		Description: description,
		Values:      values,
		Validate: func(s string) error {
			if !slices.Contains(values, s) {
				return fmt.Errorf("%q isn't one of %s", s, strings.Join(values, ", "))
			}
			return nil
		},
	})
}

var webhookPath = regexp.MustCompile(`/api/webhooks/\d+/[\w-]+`)

// ValidateServeURL checks serve.url: an absolute http(s) address without a query or a
// fragment, empty is fine (not set).
func ValidateServeURL(s string) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return fmt.Errorf("%q isn't an address: %w", s, err)
	case u.Scheme != "http" && u.Scheme != "https" || u.Host == "":
		return fmt.Errorf("%q isn't an http or https address (https://mangal.example)", s)
	case u.User != nil:
		return fmt.Errorf("%q has a user in it", s)
	case u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(s, "?#"):
		return fmt.Errorf("%q has a query or a fragment", s)
	}
	return nil
}

// CheckServeURL refuses a value of key (as Parse returns it) that leaves a login's server
// redirect without serve.url: a redirect set to server while serve.url is empty, or
// serve.url cleared while a redirect is server.
func CheckServeURL(key string, raw any) error {
	redirects := []*entry[string, string]{Metadata.Anilist.Redirect, Metadata.MyAnimeList.Redirect}
	if key == Serve.URL.Key && raw == "" {
		for _, r := range redirects {
			if r.Get() == "server" {
				return fmt.Errorf("serve.url is used by %s = server: set that to local first", r.Key)
			}
		}
	}
	if raw == "server" && Serve.URL.Get() == "" && slices.ContainsFunc(redirects, func(r *entry[string, string]) bool { return r.Key == key }) {
		return fmt.Errorf("%s = server needs serve.url: set it first to the address the server is reached at", key)
	}
	return nil
}

// ValidateWebhookURL checks a Discord webhook url, empty is fine (none).
func ValidateWebhookURL(s string) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || !webhookPath.MatchString(u.Path) {
		return fmt.Errorf("not a discord webhook url (https://discord.com/api/webhooks/<id>/<token>)")
	}
	return nil
}

var Theme = oneOfEntry("theme", "auto", "Colors for a dark or a light terminal background: auto (detects it), dark or light.", "auto", "dark", "light")

var Icons = enumEntry("icons", icon.TypeASCII, "Icon format to use (nerd needs a Nerd Font).", icon.TypeString, []string{"ascii", "nerd"})

var Cache = configCache{
	Path: pathEntry("cache.path", filepath.Join(xdg.CacheHome, meta.AppName), "Path where cache will be written to.", true),
	TTL: durationEntry("cache.ttl", "24h",
		`Time to live. A duration string is a possibly signed sequence of decimal numbers, each with optional fraction and a unit suffix, such as "300ms", "-1.5h" or "2h45m". Valid time units are "ns", "us" (or "µs"), "ms", "s", "m", "h".`,
		true),
	MirrorTTL: durationEntry("cache.mirror_ttl", "24h",
		"How long a provider keeps using the mirror that worked when its website was down, before trying its preferred one (providers.mirrors) or website again. Same format as cache.ttl.",
		true),
}

var CLI = configCLI{
	ColoredHelp: boolEntry("cli.colored_help", true, "Enable colors in cli help."),
}

var Read = configRead{
	Format:         enumEntry("read.format", libmangal.FormatPDF, "Format to read chapters in.", libmangal.FormatString, libmangal.FormatStrings()),
	DownloadOnRead: boolEntry("read.download_on_read", false, "Download chapter to the configured directory when opening for reading."),
}

var Metadata = configMetadata{
	MatchScore: reg(entry[string, float64]{
		Key:         "metadata.match_score",
		Default:     metadata.GoodMatchScore,
		Description: "Lowest score (0 to 1, how alike the titles are) a metadata search result is trusted with: below it a found match is still bound, marked for review. Applies to searches after the change.",
		Unmarshal: func(s string) (float64, error) {
			f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil || f <= 0 || f > 1 {
				return 0, fmt.Errorf("%q isn't a number above 0 and up to 1", s)
			}
			return f, nil
		},
		Marshal: func(f float64) (string, error) { return strconv.FormatFloat(f, 'f', -1, 64), nil },
	}),
	Anilist: configMetadataAnilist{
		TagRankMin: intEntry("metadata.anilist.tag_rank_min", anilist.DefaultTagRankMin, 1, 100,
			"Lowest AniList tag rank (how relevant the tag is to the manga, 1 to 100) kept in the tags, 1 keeps them all. Applies to metadata fetched after the change."),
		Redirect: oneOfEntry("metadata.anilist.redirect", "local",
			`Where AniList sends the login back, the redirect URL your Anilist API client is registered with: "local" (mangal's callback server, `+"http://localhost:6969/oauth/al/callback"+`), "pin" (AniList's page `+anilist.OAuthPinURL+` shows the code to paste into mangal anilist login: headless, ssh, or the port taken) or "server" (a mangal serve at serve.url, its /oauth/al/callback: the logins started there finish by themselves, the others get the code to paste; needs serve.url).`, "local", "pin", "server"),
	},
	Kitsu: configMetadataKitsu{
		Enabled: boolEntry("metadata.kitsu.enabled", true,
			"Search Kitsu for metadata when Anilist finds none (or fails). Kitsu often lacks the authors, such metadata isn't valid (see download.metadata.strict)."),
	},
	MyAnimeList: configMetadataMyAnimeList{
		Enabled: boolEntry("metadata.myanimelist.enabled", true,
			"Search MyAnimeList for metadata when Anilist and Kitsu find none (or fail). Only with a MyAnimeList API client (mangal myanimelist client)."),
		Redirect: oneOfEntry("metadata.myanimelist.redirect", "local",
			`Where MyAnimeList sends the login back, the App Redirect URL your MyAnimeList API client is registered with: "local" (mangal's callback server, `+"http://localhost:6969/oauth/mal/callback"+`) or "server" (a mangal serve at serve.url, its /oauth/mal/callback: the logins started there finish by themselves, the others get the code to paste; needs serve.url).`, "local", "server"),
	},
	MangaUpdates: configMetadataMangaUpdates{
		Enabled: boolEntry("metadata.mangaupdates.enabled", true,
			"Search MangaUpdates for metadata when the others find none (or fail), in the interactive searches, and allow MangaUpdates links and bindings. A search takes about 6 seconds (one request a second)."),
	},
}

// MaxAhead is the most chapters downloaded ahead (download.ahead).
const MaxAhead = 50

var Download = configDownload{
	Path:      pathEntry("download.path", xdg.UserDirs.Download, "Path where chapters will be downloaded.", true),
	Format:    enumEntry("download.format", libmangal.FormatPDF, "Format to download chapters in.", libmangal.FormatString, libmangal.FormatStrings()),
	UserAgent: stringEntry("download.user_agent", libmangal.DefaultUserAgent, "User-Agent of the providers' requests, a current Firefox by default (libmangal's, updated with it)."),
	ModeDir:   modeEntry("download.mode_dir_decimal", 0o755, "Permission bits used for all dirs created. Encodes into `int64` (decimal)."),
	ModeFile:  modeEntry("download.mode_file_decimal", 0o644, "Permission bits used for all files created. Encodes into `int64` (decimal)."),
	SkipIfExists: boolEntry("download.skip_if_exists", true,
		"Skip downloading chapter if its already downloaded (exists at path). Metadata will still be created if needed."),
	Ahead: intEntry("download.ahead", 0, 0, MaxAhead,
		"How many of the next chapters `mangal serve` downloads into the library while someone reads a manga of it in the web reader, so they're there when the reader gets to them. They're normal downloads of the manga's provider: processed and put in volumes like the others. Whoever can read the library starts them, without the download or online permission. 0 downloads none. Each manga can have its own."),
	ImageFormat: enumEntry("download.image_format", libmangal.ImageFormatOriginal,
		"Format of the downloaded pages: original keeps them as the source sends them, webp converts them to lossy WebP (smaller files, download.image_quality). A page WebP can't shrink keeps its original. Ignored for PDF.",
		libmangal.ImageFormatString, libmangal.ImageFormatStrings()),
	ImageQuality: intEntry("download.image_quality", libmangal.DefaultImageQuality, 1, 100,
		"Quality of the converted pages (download.image_format), 1 to 100."),
	KeepOriginal: boolEntry("download.keep_original", false,
		"Keep the unprocessed original of a chapter in its manga's .versions/ folder when a repack becomes the active version (else it goes to the trash). Uses extra disk space: about the chapter's size again for each one. Each manga can have its own."),
	// the server's default processing of new chapter downloads (MANGA-102, MANGA-52): off
	Process: configDownloadProcess{
		Split: boolEntry("download.process.split", false,
			"Split the double pages (pages wider than tall: webtoon strips never are) of every new chapter download in two, in its reading direction (ComicInfo.xml, right to left when it doesn't say): a repack after the download. Each manga can have its own processing."),
		SplitMode: oneOfEntry("download.process.split_mode", "middle",
			"Where download.process.split cuts a double page: middle (its exact middle) or fold (the gutter found near the middle, the middle when there's none).",
			"middle", "fold"),
		Upscale: oneOfEntry("download.process.upscale", "none",
			"Upscale the pages of every new chapter download: none, waifu2x or realesrgan (the program in tools.waifu2x.path / tools.realesrgan.path, empty: the command on PATH; slow without a GPU). Each manga can have its own processing. While the upscaler is unavailable, the processing fails (the chapter stays as downloaded) and the watches that need it are paused until it's back.",
			"none", "waifu2x", "realesrgan"),
		UpscaleScale: intEntry("download.process.upscale_scale", 2, 1, 32,
			"Upscale factor of download.process.upscale: waifu2x 1, 2, 4, 8, 16 or 32; realesrgan 2, 3 or 4 (4 for its x4plus models)."),
		UpscaleNoise: intEntry("download.process.upscale_noise", 0, -1, 3,
			"waifu2x's denoise level for download.process.upscale: -1 (none) to 3."),
		UpscaleModel: oneOfEntry("download.process.upscale_model", "realesr-animevideov3",
			"realesrgan's model for download.process.upscale.",
			"realesr-animevideov3", "realesrgan-x4plus-anime", "realesrgan-x4plus"),
		WebP: boolEntry("download.process.webp", false,
			"Re-encode the pages of every new chapter download as WebP (download.image_quality) in a repack after the download, when it's smaller; download.image_format = webp does it during the download instead. Each manga can have its own processing."),
		Format: oneOfEntry("download.process.format", "CBZ",
			"Format of the processed chapters (download.process.*): CBZ, ZIP, TAR, TARGZ, EPUB or PDF. Other than CBZ, it alone converts every new chapter download. Only CBZ and ZIP keep the ComicInfo.xml (EPUB has its metadata); a PDF can only be read, never repacked again or compared. Each manga can have its own processing.",
			"CBZ", "ZIP", "TAR", "TARGZ", "EPUB", "PDF"),
		Profile: intEntry("download.process.profile", 0, 0, math.MaxInt32,
			"A global processing profile (its id: mangal library processing profile ls) as the server's default processing of new chapter downloads, 0 for none: then the other download.process.* keys are the default. Each manga can have its own processing."),
		MemoryLimit: reg(entry[string, string]{Key: "download.process.memory_limit", Default: MemoryLimitAuto, Validate: func(s string) error {
			_, _, err := ParseMemoryLimit(s)
			return err
		}, Description: "When a repack or processing writes a chapter page by page instead of holding its pages in memory until written: auto (when its estimate is over half the available memory), a size like 2GB (above it), always, or never (in memory; a chapter estimated over the available memory is refused). In memory, a manual repack can be previewed before it's kept. A PDF is always written whole."}),
	},
	Provider: configDownloadProvider{
		CreateDir: boolEntry("download.provider.create_dir", false, "Create provider directory."),
		NameTemplate: templateEntry("download.provider.name_template", "{{ .Name | sanitize }}",
			"Name of the provider directories (with download.provider.create_dir), a Go template of the provider info (.Name, .ID, .Version, ...)."),
	},
	Manga: configDownloadManga{
		CreateDir: boolEntry("download.manga.create_dir", true, "Create manga directory."),
		ReuseDir: boolEntry("download.manga.reuse_dir", true,
			"Download into the directory that already has the manga (found by its .libmangal.json) even if the name template now gives another name."),
		Cover: boolEntry("download.manga.cover", false, "Download manga cover."),
		CoverPrecedence: reg(entry[string, string]{Key: "download.manga.cover_precedence", Default: CoverPinned, Validate: func(s string) error {
			_, err := ParseCoverPrecedence(s)
			return err
		}, Description: "Which cover becomes a manga's cover.jpg when a download, Refresh data or Rewrite metadata finds a new one (every cover is kept in the manga's .covers/ folder): pinned keeps the one it has, newest takes a new one, or a source order (e.g. \"provider, anilist\": a provider's newest first, else AniList's; provider ids, metadata sites and custom). Each manga can have its own."}),
		Banner: boolEntry("download.manga.banner", false, "Download manga banner."),
		NameTemplate: templateEntry("download.manga.name_template", `{{ .Name | sanitize }}`,
			"Name of the manga directories when there's valid metadata, a Go template of .Name (\"Title (Year) [alid-N]\"), .Provider, .Manga (the provider's info) and .Metadata (e.g. .Metadata.Title)."),
		NameTemplateFallback: templateEntry("download.manga.name_template_fallback", `{{ .Manga.Title | sanitize }}`,
			"Name of the manga directories when there's no valid metadata, a Go template of .Provider, .Manga and .Metadata."),
	},
	Volume: configDownloadVolume{
		CreateDir: boolEntry("download.volume.create_dir", false, "Create volume directory"),
		NameTemplate: templateEntry("download.volume.name_template", `{{ printf "Vol. %.1f" .Volume.Number | sanitize }}`,
			"Name of the volume directories (with download.volume.create_dir or the folders layout), a Go template of .Provider, .Manga and .Volume (e.g. .Volume.Number)."),
		Layout: wordEntry("download.volume.layout", LayoutNone,
			"How a manga's volumes are laid out: none leaves the files where they're downloaded, flat puts every chapter in the manga's directory, folders a directory per volume, files a file per volume. Each manga can have its own.", LayoutNone, LayoutFlat, LayoutFolders, LayoutFiles),
		Format: enumEntry("download.volume.format", libmangal.FormatCBZ, "Format of the volume files.", libmangal.FormatString, volumeFormats),
		Chapters: wordEntry("download.volume.chapters", ChaptersKeep,
			"What happens to the chapter files put in a volume file: keep moves them to the manga's hidden .chapters directory (about twice the space), pack leaves them only inside the volume file (CBZ and ZIP).", ChaptersKeep, ChaptersPack),
		Covers: wordEntry("download.volume.covers", CoversMain,
			"The volume's covers put in front inside a volume file: none, main or all.", CoversNone, CoversMain, CoversAll),
		ProcessProfile: intEntry("download.volume.process_profile", 0, 0, math.MaxInt32,
			"A global processing profile (its id: mangal library processing profile ls) done to the chapters' pages of the volume files made automatically, on top of download.process: 0 for none. Each manga can have its own, and a volume made by hand picks its own."),
		ProcessCovers: boolEntry("download.volume.process_covers", false, "Process the covers put in front of a volume file too (download.volume.process_profile)."),
		CoverFile:     boolEntry("download.volume.cover_file", true, "Write the volume's main cover next to its file, or in its directory."),
		Auto:          boolEntry("download.volume.auto", true, "Lay the volumes out after each download and volume lookup (with a layout set): a volume file once its volume is complete."),
		FileTemplate: templateEntry("download.volume.file_template", `{{ .Manga.Title | sanitize }} Vol. {{ .Volume.Number }}`,
			"Name of the volume files (without the extension), a Go template of .Manga and .Volume. Keep \"Vol. N\" in it: readers take the volume from the name."),
	},
	Chapter: configDownloadChapter{
		NameTemplate: templateEntry("download.chapter.name_template", `{{ printf "[%06.1f] %s" .Chapter.Number .Chapter.Title | sanitize }}`,
			"Name of the chapter files (without the extension), a Go template of .Provider, .Manga, .Volume and .Chapter (e.g. .Chapter.Number, .Chapter.Title)."),
	},
	Metadata: configDownloadMetadata{
		Strict: boolEntry("download.metadata.strict", true,
			"If metadata is invalid (nil/missing necessary fields) or if during metadata/banner/cover creation an error occurs the chapter won't be downloaded. Some metadata is potentially written to disk."),
		Search: boolEntry("download.metadata.search", true,
			"Search metadata with the available metadata providers, replaces the incoming (from providers usually) metadata even if not found. Priority is always to search by ID if available then by title."),
		SeriesJSON: boolEntry("download.metadata.series_json", true, "Generate `series.json` file."),
		SkipSeriesJSONIfOngoing: boolEntry("download.metadata.skip_series_json_if_ongoing", true,
			"Avoid writing the `series.json` file if the manga is ongoing (publishing)."),
		ComicInfoXML: boolEntry("download.metadata.comicinfo_xml", true, "Generate `ComicInfo.xml` file."),
		ComicInfoXMLVolume: boolEntry("download.metadata.comicinfo_xml_volume", false,
			"Write the volume number in `ComicInfo.xml`. Off by default, most scrapers put every chapter in volume 1."),
	},
}

var TUI = configTUI{
	SkipHome: boolEntry("tui.skip_home", true, "Skip home view when starting mangal and go straight to the providers view."),
	ShowBreadcrumbs: boolEntry("tui.show_breadcrumbs", true,
		`Show the view history breadcrumb at the top left of the screen. For example "Providers > MangaDex > 'Manga name'".`),
	ExpandAllVolumes:   boolEntry("tui.expand_all_volumes", false, "Skip selecting volumes. Supersedes `tui.expand_single_volume`."),
	ExpandSingleVolume: boolEntry("tui.expand_single_volume", true, "Skip selecting volume if there's only one."),
	Chapter: configTUIChapter{
		VolumeNumberFormat: formatEntry("tui.chapter.volume_number_format", "[V.%s]",
			"Format that the chapter's volume number (string) should take, for example '[V.%s]'.", sampleVolume{}),
		ShowVolumeNumber: boolEntry("tui.chapter.show_volume_number", true,
			"If the chapter's volume number should be shown prepended to the chapter title."),
		NumberFormat: formatEntry("tui.chapter.number_format", "[%06.1f]",
			"Format that the chapter number (float 32) should take, for example '[%06.1f]'.", float32(1)),
		ShowNumber: boolEntry("tui.chapter.show_number", true, "If the chapter number should be shown prepended to the chapter title."),
		ShowDate:   boolEntry("tui.chapter.show_date", true, "If the chapter date should be shown in the description."),
		ShowGroup:  boolEntry("tui.chapter.show_group", true, "If the chapter scanlation group should be shown in the description."),
	},
}

var Providers = configProviders{
	Path: pathEntry("providers.path", filepath.Join(dir, "providers"), "Path where providers will be placed/looked for.", true),
	Parallelism: reg(entry[int64, uint8]{
		Key:         "providers.parallelism",
		Default:     4,
		Description: "How many requests mangoprovider's HTML scrapers make at once (1-255, capped at 4).",
		Unmarshal: func(i int64) (uint8, error) {
			if i < 1 || i > 255 {
				return 0, fmt.Errorf("%d isn't between 1 and 255", i)
			}
			return uint8(i), nil
		},
		Marshal: func(i uint8) (int64, error) { return int64(i), nil },
	}),
	RefreshCooldown: durationEntry("providers.refresh_cooldown", "30m",
		"How long after a refresh of a provider's manga (asking the site again, past the cache) it can be refreshed again, 0 for no wait. Same format as cache.ttl.",
		false),
	Headless: configProvidersHeadless{
		UseFlaresolverr: boolEntry("providers.headless.use_flaresolverr", false,
			"If Flaresolverr should be used for headless providers, requires a flaresolverr service to connect to. providers.headless.flaresolverr_url needs to be set."),
		FlaresolverrURL: stringEntry("providers.headless.flaresolverr_url", "http://localhost:8191/v1", "Flaresolverr URL to use for headless providers."),
	},
	Mirrors: reg(entry[map[string]any, map[string]string]{
		Key:         "providers.mirrors",
		Default:     map[string]string{},
		Description: "Preferred website by provider id, its website or one of its mirrors (see mangal providers), e.g. mango-manganato = 'https://www.nelomanga.net/'. When it's down the others are tried.",
		Unmarshal: func(raw map[string]any) (map[string]string, error) {
			mirrors := make(map[string]string, len(raw))
			for id, v := range raw {
				s, ok := v.(string)
				if !ok {
					return nil, fmt.Errorf("mirror of %q: expected a string, got %T", id, v)
				}
				mirrors[id] = s
			}
			return mirrors, nil
		},
		Marshal: func(mirrors map[string]string) (map[string]any, error) {
			raw := make(map[string]any, len(mirrors))
			for id, s := range mirrors {
				raw[id] = s
			}
			return raw, nil
		},
		Validate: func(mirrors map[string]string) error {
			for id, mirror := range mirrors {
				u, err := url.Parse(mirror)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					return fmt.Errorf("mirror of %q: %q isn't an http(s) url", id, mirror)
				}
			}
			return nil
		},
	}),
	Disabled: listEntry("providers.disabled",
		"Provider ids mangal doesn't use, comma separated: they aren't offered for searching or browsing, watch checks and jobs skip them; what they own stays (see mangal providers disable)."),
	Private: configProvidersPrivate{
		Allow: boolEntry("providers.allow_private_addresses", false,
			"Let the providers (and the web UI's image proxy) reach loopback, LAN and other non-public addresses. Off, a site's urls and redirects can't make mangal reach the host or the network it's on (the router, FlareSolverr); providers.mirrors, the environment's proxies and FlareSolverr itself are always reached. Headless browsers (rod) aren't covered."),
		Allowlist: func() *entry[string, []string] {
			e := listEntry("providers.private_allowlist",
				`Host names, IPs or CIDRs the providers may reach even when they're private (see providers.allow_private_addresses), comma separated, e.g. "komga.lan, 192.168.1.0/24". A host name is reached whatever it resolves to.`)
			e.Validate = func(list []string) error {
				for _, item := range list {
					if _, err := netguard.ParseAllow(item); err != nil {
						return err
					}
				}
				return nil
			}
			return e
		}(),
	},
	Filter: configProvidersFilter{
		NSFW: boolEntry("providers.filter.nsfw", true, "If NSFW content should be included, usually used for MangaDex."),
		Language: reg(entry[string, string]{
			Key:         "providers.filter.language",
			Default:     "en",
			Description: `The language the manga should be on, a code like "en", "es-la" or "pt-br" (MangaDex's).`,
			Validate: func(s string) error {
				if !languageCode.MatchString(s) {
					return fmt.Errorf("%q isn't a language code like \"en\" or \"pt-br\"", s)
				}
				return nil
			},
		}),
		AvoidDuplicateChapters: boolEntry("providers.filter.avoid_duplicate_chapters", true,
			"Only select one chapter when multiple of the same number are present."),
		ShowUnavailableChapters: boolEntry("providers.filter.show_unavailable_chapters", false,
			"When there are non-downloadable chapters, show them anyways. Should only be used to search around."),
		ShowRetiredChapters: boolEntry("providers.filter.show_retired_chapters", false,
			"Also list chapters the source took down (MangaDex), shown as unavailable \"retired\" and never downloaded."),
	},
}

var Auth = configAuth{
	Keyring: boolEntry("auth.keyring", false,
		"Keep the logins and secrets (Anilist/Kitsu/MyAnimeList/MangaUpdates tokens and API clients, MangaPlus secrets, Discord webhook, serve API tokens, connection logins) in the OS keyring (Secret Service on Linux, Keychain on macOS, Credential Manager on Windows) instead of mangal's database. They move on the next run after changing it."),
	User: stringEntry("auth.user", "",
		"The mangal user this machine's mangal is when nobody logs in (the TUI, the CLI, scripts, serve.auth none): its read history, search history and AniList/Kitsu/MyAnimeList/MangaUpdates accounts. Empty: the first admin (the user \"mangal\" made at the first start, unless there were users)."),
}

var Notification = configNotification{
	TUI: boolEntry("notification.tui", false,
		"Also send the notification after a download in the TUI's download screen (by default only `mangal inline download` sends it)."),
	IncludeExisting: boolEntry("notification.include_existing", false,
		"If existing downloaded chapters should be included in the notification. If false and all chapters already existed, no notification is sent."),
	IncludeDirectory: boolEntry("notification.include_directory", true,
		"If the full chapter download directory should be included, only unique directories are shown."),
	Discord: configNotificationDiscord{
		Username: stringEntry("notification.discord.username", "Mangal",
			"Username of the message sender. If empty it will use the configured name in the server."),
		WebhookURL: reg(entry[string, string]{
			Key:         "notification.discord.webhook_url",
			Description: "Webhook URL, if present discord notifications are sent after `mangal inline download`, watch checks, and TUI downloads with notification.tui (not from scripts or the web UI). Only used when none is saved with `mangal notify webhook` (or the TUI accounts).",
			Secret:      true,
			Validate:    ValidateWebhookURL,
		}),
	},
}

// gpuIDs is tools.gpu: -1 (the CPU) or GPU ids.
var gpuIDs = regexp.MustCompile(`^-?\d+(,\d+)*$`)

// Tools are the external programs mangal runs (MANGA-102): installed by the user, never
// downloaded by mangal, set only in mangal.toml (MachineOnly).
var Tools = configTools{
	Waifu2x: configTool{
		Path: pathEntry("tools.waifu2x.path", "",
			"The waifu2x-ncnn-vulkan program (a path, or a name in PATH) a repack upscales with; empty: the command on PATH (waifu2x-ncnn-vulkan). When set, only it is used (no fallback to PATH). mangal never downloads it: install it yourself (Arch: extra/waifu2x-ncnn-vulkan).", false),
		Models: pathEntry("tools.waifu2x.models", "",
			"waifu2x-ncnn-vulkan's models folder (its -m, e.g. /usr/share/waifu2x-ncnn-vulkan/models-cunet); empty for the program's default.", false),
	},
	RealESRGAN: configTool{
		Path: pathEntry("tools.realesrgan.path", "",
			"The realesrgan-ncnn-vulkan program (a path, or a name in PATH) a repack upscales with; empty: the command on PATH (realesrgan-ncnn-vulkan). When set, only it is used (no fallback to PATH). mangal never downloads it: install it yourself (Arch: AUR realesrgan-ncnn-vulkan).", false),
		Models: pathEntry("tools.realesrgan.models", "",
			"realesrgan-ncnn-vulkan's models folder (its -m, e.g. /usr/share/realesrgan-ncnn-vulkan/models); empty for the program's default.", false),
	},
	GPU: reg(entry[string, string]{
		Key:         "tools.gpu",
		Description: "The GPU the upscalers run on (their -g): empty for the program's choice, -1 for the CPU, or GPU ids (0, or 0,1 for two).",
		Validate: func(s string) error {
			if s != "" && !gpuIDs.MatchString(s) {
				return fmt.Errorf("%q: -1 for the CPU, or GPU ids (0, or 0,1)", s)
			}
			return nil
		},
	}),
}

var Data = configData{
	Path: pathEntry("data.path", "",
		"Directory of mangal's data database (library, logins, watches), empty for the XDG data directory (~/.local/share/mangal). Another mangal instance (e.g. a second `mangal serve`) uses another config pointing to another directory.",
		false),
	Backups: intEntry("data.backups", 10, 1, 1000,
		"How many snapshots of the data database are kept in its backups folder (the newest). One is taken before each library operation that changes files (rename, merge, move, mark, migrate, delete, emptying the trash) and before an undo; `mangal library undo` restores it."),
}

var Watch = configWatch{
	Schedule: scheduleEntry("watch.schedule", "0 */4 * * *",
		"When the watched mangas are checked for new chapters (by `mangal serve`): a cron schedule in the local time zone (minute hour day-of-month month day-of-week, e.g. \"0 */4 * * *\" every 4 hours on the hour), @hourly, @daily, @weekly, @monthly or @every <duration>. A watch is due once a tick passed since its last check. A watch can have its own (`mangal watch set --schedule`).", false),
	Jitter: durationEntry("watch.jitter", "15m",
		"Up to how long after a tick a provider's watches are checked: each provider starts somewhere between 0 and this (fixed per provider and tick, the same in every mangal process). Out of politeness: the sites don't get every client's requests on the exact hour, and checks at varying times look less like a bot. 0 starts them right on the tick.", false),
	GapSchedule: scheduleEntry("watch.gap_schedule", "",
		"When the watches with gap filling also download the chapters below the last downloaded one the library misses, a cron schedule like watch.schedule (e.g. \"0 3 * * 0\" on sundays at 3:00). Empty turns it off (`mangal watch check --gaps` still does it).", true),
	Gaps: boolEntry("watch.gaps", false, "Gap filling for new watches (`mangal watch add --gaps` sets it per watch)."),
	ParallelProviders: intEntry("watch.parallel_providers", 2, 1, 32,
		"How many providers are checked at the same time, the mangas of one provider are always checked one at a time."),
	Backoff: intEntry("watch.backoff", 3, 0, 1000,
		"After this many failed checks in a row a watch skips ticks of its schedule (waits 2, 4, then 8 ticks). 0 never skips."),
	Notify: oneOfEntry("watch.notify", "both",
		"What watch checks notify (Discord): new chapters, errors, both or none.", "new", "errors", "both", "none"),
	CoverageMin: intEntry("watch.coverage_min", 50, 0, 100,
		"A check suggests another provider (health W15) when the provider lacks the library's latest chapter and has under this percent of the chapters the library has (it lost them), or none at or below the library's last (only newer ones, or none at all). A provider that still lists the library's latest chapter is enough however few it keeps. Such a watch only downloads the new chapters that continue the library's without a gap. 0 only checks the second case."),
	CoverageExempt: listEntry("watch.coverage_exempt",
		"Providers whose watches are never suggested another provider for their chapters (see watch.coverage_min), comma separated. The providers that say they only ever list some chapters (MangaPlus: the first and latest few) are always exempt."),
}

var Serve = configServe{
	URL: reg(entry[string, string]{
		Key:         "serve.url",
		Description: "The address people reach `mangal serve` at, e.g. https://mangal.example (the reverse proxy's): AniList and MyAnimeList logins with metadata.anilist.redirect / metadata.myanimelist.redirect = server come back to it. Empty when not set.",
		Unmarshal:   func(raw string) (string, error) { return strings.TrimRight(strings.TrimSpace(raw), "/"), nil },
		Marshal:     func(s string) (string, error) { return s, nil },
		Validate:    ValidateServeURL,
	}),
	Host: stringEntry("serve.host", "127.0.0.1", "Address `mangal serve` listens on: 127.0.0.1 only accepts local connections (a reverse proxy on the same machine), 0.0.0.0 every interface."),
	Port: intEntry("serve.port", 6977, 1, 65535, "Port `mangal serve` (and `mangal web`) listens on, one per instance."),
	Web:  boolEntry("serve.web", true, "Serve the web UI on the `mangal serve` port (`mangal serve --web=false` for only the API); it asks to log in."),
	Auth: reg(entry[string, string]{
		Key:         "serve.auth",
		Default:     "login",
		Description: "How `mangal serve` authenticates: login (a user of `mangal user`: the web UI's login page, or basic auth for OPDS readers; programs send an API token of `mangal token`) or none (every request may do everything: only behind something that authenticates, a reverse proxy then needs serve.trusted_proxies). token, of older configs, is login.",
		Values:      []string{"login", "none"},
		Unmarshal: func(raw string) (string, error) {
			if strings.EqualFold(raw, "token") {
				return "login", nil
			}
			return strings.ToLower(raw), nil
		},
		Validate: func(s string) error {
			if s != "login" && s != "none" {
				return fmt.Errorf("%q isn't login or none", s)
			}
			return nil
		},
	}),
	SessionLifetime: durationEntry("serve.session_lifetime", "720h",
		"How long a login with \"remember me\" lasts (720h: 30 days); without it the login ends when the browser closes. Changing a user's password or permissions ends their logins.", false),
	TrustedProxies: listEntry("serve.trusted_proxies",
		"Addresses or CIDRs (127.0.0.1, 10.0.0.0/8) of reverse proxies whose X-Forwarded-For and X-Forwarded-Host `mangal serve` believes: the client's address in the logs and the login rate limit (else every login through the proxy shares its address). Logins work without it."),
	TLSCert: stringEntry("serve.tls_cert", "",
		"Certificate file (PEM, with its chain) for `mangal serve` and `mangal web` to serve HTTPS, with serve.tls_key; read again when it changes (a renewal). Empty serves plain HTTP (a reverse proxy can do TLS instead)."),
	TLSKey: stringEntry("serve.tls_key", "", "Private key file (PEM) of serve.tls_cert."),
	HideUnavailable: boolEntry("serve.hide_unavailable", true,
		"The web UI hides the actions the logged-in user or API token has no permission for (and the pages that are only such actions). false shows every action and the server refuses the ones not allowed."),
	ZipPerUser: intEntry("serve.zip.per_user", 1, 1, 100,
		"How many zips of a whole manga (the web UI's Zip button) one user, or an API token without an owner, can download at the same time; one more is refused (429) until one ends."),
	ZipTotal: intEntry("serve.zip.total", 3, 1, 100,
		"How many zips of a whole manga the server streams at the same time, everyone's together; one more is refused (429) until one ends."),
	ZipRate: sizeEntry("serve.zip.rate", "0",
		"The most each zip of a whole manga is sent at, per second (e.g. 5MB: 5MB a second), so a few zips don't take the server's whole upload. 0 sends them as fast as they go."),
	OnlineChapters: intEntry("serve.online.chapters_per_hour", 30, 0, 10000,
		"How many chapters one user (their API tokens included) can read online, without downloading them, in an hour; one more is refused (429) until the hour of one passes. Going back to one of them is free. 0 is no limit. Who can read online at all is the online permission's."),
	OnlinePerUser: intEntry("serve.online.per_user", 3, 1, 100,
		"How many pages the server gets from the sites at the same time for one user who reads online; the others wait their turn."),
	OnlineTotal: intEntry("serve.online.total", 10, 1, 1000,
		"How many pages the server gets from the sites at the same time for everyone who reads online; the others wait their turn. Each provider's own rate limit is on top."),
	ReaderAhead: oneOfEntry("serve.reader_ahead", "library",
		"When the web reader loads the next chapter's first 3 pages near the end of one, so it opens at once (nothing is saved): off never, library for downloaded chapters (no site is asked), all for the ones read online too (they count in serve.online.chapters_per_hour).", "off", "library", "all"),
}

var Display = configDisplay{
	Timezone: reg(entry[string, string]{
		Key:         "display.timezone",
		Description: "Time zone every time is shown in (the web UI, the TUI and CLI): an IANA name like America/Mexico_City or UTC. Empty shows each viewer's own device zone. A user can pick their own with display.user_timezone.",
		Unmarshal:   func(raw string) (string, error) { return strings.TrimSpace(raw), nil },
		Marshal:     func(s string) (string, error) { return s, nil },
		Validate:    ValidateTimezone,
	}),
}

// ValidateTimezone checks an IANA zone name, empty is fine (the viewer's own zone). Local
// isn't one: it's the server machine's zone, unknown to a browser.
func ValidateTimezone(s string) error {
	if s == "" {
		return nil
	}
	if s == "Local" {
		return fmt.Errorf("%q isn't an IANA time zone (empty for the device's own)", s)
	}
	if _, err := time.LoadLocation(s); err != nil {
		return fmt.Errorf("%q isn't an IANA time zone like America/Mexico_City or UTC", s)
	}
	return nil
}

var Health = configHealth{
	SourceCheckInterval: durationEntry("health.source_check_interval", "168h",
		"How often `mangal serve` checks on its own that each library manga's current source is still on its provider (health L11: one lookup by id per manga, through the provider's throttle, a pause of jobs.delay_min to jobs.delay_max between them; the result is logged and kept like a network health check's). 168h is a week, counted from each source's last check (across restarts), never at startup; a provider's own interval in jobs.sources.providers; 0 turns it off (as jobs.sources.enabled = false).", false),
	DiskFreePercent: intEntry("health.disk_free_percent", 10, 0, 100,
		"Health warns (A4) when a disk the library, the databases or the logs are on has less than this percent free, or less than health.disk_free_min. 0 turns this one off."),
	DiskFreeMin: sizeEntry("health.disk_free_min", "20GB",
		"Health warns (A4) when a disk the library, the databases or the logs are on has less than this free (a size like 20GB, 500MiB), or less than health.disk_free_percent. 0 turns this one off."),
	WALMax: sizeEntry("health.wal_max", "64MB",
		"Health warns (A5) when this much of a database's write-ahead log can't be written back into it (a process keeps a read open). 0 never warns."),
	EndedTolerance: intEntry("health.ended_tolerance", 5, 0, 10000,
		"Health suggests marking a finished manga's watch ended (W14) only when the library's last chapter is at most this many short of AniList's chapter count, which counts extras too. 0 needs the full count; raise it for mangas with many extras."),
	ProviderErrorRate: intEntry("health.provider_error_rate", 50, 0, 100,
		"Health warns (A6) when more than this percent of a provider's watch checks of the last 24 hours failed (3 checks at least). 0 never warns."),
	JobStuck: durationEntry("health.job_stuck", "1h",
		"Health warns (A7) when a job of mangal serve waits in the queue for longer than this. 0 never warns.", false),
}

var Log = configLog{
	Level: oneOfEntry("log.level", "info",
		"Lowest level logged (debug, info, warn, error), to the log files, the TUI's logs and `mangal serve`'s output (the journal), which all show the same lines. debug adds the providers' per-page lines and serve's requests for the web UI's files and images; --debug sets it for one run.",
		"debug", "info", "warn", "error"),
	Rotate: oneOfEntry("log.rotate", "daily",
		"How often a new log file starts (in $XDG_STATE_HOME/mangal/logs, named after its period: 2026-10-13T15.log, 2026-10-13.log, 2026-W42.log, 2026-10.log); a long `mangal serve` moves to the next one by itself. Every mangal process (serve, CLI, TUI) appends to the same files.",
		"hourly", "daily", "weekly", "monthly"),
	MaxSize: sizeEntry("log.max_size", "10MB",
		"A log file this big starts the next file of its period (2026-10-13.1.log, .2...), roughly (a line or two over). A size like 10MB, 512KiB; 0 for no limit."),
	KeepDays: intEntry("log.keep_days", 14, 0, 100000,
		"How many days of log files are kept (today's included): the files of older periods are deleted when a process opens a new file. 0 keeps them all (as far as log.max_files and log.max_total_size allow)."),
	MaxFiles: intEntry("log.max_files", 0, 0, 1000000,
		"Most log files kept, the oldest are deleted beyond it (only the ones no process writes to anymore). 0 for no limit."),
	MaxTotalSize: sizeEntry("log.max_total_size", "500MB",
		"Most space the log files take, the oldest are deleted beyond it (only the ones no process writes to anymore). 0 for no limit."),
	Compress: boolEntry("log.compress", false,
		"Gzip the log files no process writes to anymore (.log.gz; `mangal logs` and the TUI's logs read them)."),
}
