package config

import (
	"io/fs"

	"github.com/luevano/libmangal"
)

type configAuth struct {
	Keyring *entry[bool, bool]
	User    *entry[string, string]
}

type configCLI struct {
	ColoredHelp *entry[bool, bool]
}

type configRead struct {
	Format         *entry[string, libmangal.Format]
	DownloadOnRead *entry[bool, bool]
}

type configMetadata struct {
	MatchScore   *entry[string, float64]
	Anilist      configMetadataAnilist
	Kitsu        configMetadataKitsu
	MyAnimeList  configMetadataMyAnimeList
	MangaUpdates configMetadataMangaUpdates
}

type configMetadataMangaUpdates struct {
	Enabled *entry[bool, bool]
}

type configMetadataAnilist struct {
	TagRankMin *entry[int64, int]
	Redirect   *entry[string, string]
}

type configMetadataMyAnimeList struct {
	Enabled  *entry[bool, bool]
	Redirect *entry[string, string]
}

type configMetadataKitsu struct {
	Enabled *entry[bool, bool]
}

type configDownload struct {
	Format       *entry[string, libmangal.Format]
	Path         *entry[string, string]
	UserAgent    *entry[string, string]
	ModeDir      *entry[int64, fs.FileMode]
	ModeFile     *entry[int64, fs.FileMode]
	SkipIfExists *entry[bool, bool]
	// Ahead is how many of a library manga's next chapters are downloaded while someone reads it.
	Ahead        *entry[int64, int]
	ImageFormat  *entry[string, libmangal.ImageFormat]
	ImageQuality *entry[int64, int]
	KeepOriginal *entry[bool, bool]
	Process      configDownloadProcess
	Provider     configDownloadProvider
	Manga        configDownloadManga
	Volume       configDownloadVolume
	Chapter      configDownloadChapter
	Metadata     configDownloadMetadata
}

type configDownloadProvider struct {
	CreateDir    *entry[bool, bool]
	NameTemplate *entry[string, string]
}

type configDownloadManga struct {
	CreateDir            *entry[bool, bool]
	ReuseDir             *entry[bool, bool]
	Cover                *entry[bool, bool]
	CoverPrecedence      *entry[string, string]
	Banner               *entry[bool, bool]
	NameTemplate         *entry[string, string]
	NameTemplateFallback *entry[string, string]
}

type configDownloadVolume struct {
	CreateDir      *entry[bool, bool]
	NameTemplate   *entry[string, string]
	Layout         *entry[string, string]
	Format         *entry[string, libmangal.Format]
	Chapters       *entry[string, string]
	Covers         *entry[string, string]
	ProcessProfile *entry[int64, int]
	ProcessCovers  *entry[bool, bool]
	CoverFile      *entry[bool, bool]
	Auto           *entry[bool, bool]
	FileTemplate   *entry[string, string]
}

type configDownloadChapter struct {
	NameTemplate *entry[string, string]
}

type configDownloadMetadata struct {
	Strict                  *entry[bool, bool]
	Search                  *entry[bool, bool]
	ComicInfoXML            *entry[bool, bool]
	ComicInfoXMLVolume      *entry[bool, bool]
	SeriesJSON              *entry[bool, bool]
	SkipSeriesJSONIfOngoing *entry[bool, bool]
}

type configTUI struct {
	SkipHome           *entry[bool, bool]
	ShowBreadcrumbs    *entry[bool, bool]
	ExpandAllVolumes   *entry[bool, bool]
	ExpandSingleVolume *entry[bool, bool]
	Chapter            configTUIChapter
}

type configTUIChapter struct {
	VolumeNumberFormat *entry[string, string]
	ShowVolumeNumber   *entry[bool, bool]
	NumberFormat       *entry[string, string]
	ShowNumber         *entry[bool, bool]
	ShowDate           *entry[bool, bool]
	ShowGroup          *entry[bool, bool]
}

type configProviders struct {
	Path        *entry[string, string]
	Parallelism *entry[int64, uint8]
	// RefreshCooldown: the wait between two refreshes of a provider's manga (serve)
	RefreshCooldown *entry[string, string]
	Headless        configProvidersHeadless
	Mirrors         *entry[map[string]any, map[string]string]
	Disabled        *entry[string, []string]
	Private         configProvidersPrivate
	Filter          configProvidersFilter
}

type configCache struct {
	Path      *entry[string, string]
	TTL       *entry[string, string]
	MirrorTTL *entry[string, string]
}

type configProvidersHeadless struct {
	UseFlaresolverr *entry[bool, bool]
	FlaresolverrURL *entry[string, string]
}

type configProvidersPrivate struct {
	Allow     *entry[bool, bool]
	Allowlist *entry[string, []string]
}

type configProvidersFilter struct {
	NSFW                    *entry[bool, bool]
	Language                *entry[string, string]
	AvoidDuplicateChapters  *entry[bool, bool]
	ShowUnavailableChapters *entry[bool, bool]
	ShowRetiredChapters     *entry[bool, bool]
}

type configNotification struct {
	TUI              *entry[bool, bool]
	IncludeExisting  *entry[bool, bool]
	IncludeDirectory *entry[bool, bool]
	Discord          configNotificationDiscord
}

type configNotificationDiscord struct {
	Username   *entry[string, string]
	WebhookURL *entry[string, string]
}

type configDownloadProcess struct {
	Split        *entry[bool, bool]
	SplitMode    *entry[string, string]
	Upscale      *entry[string, string]
	UpscaleScale *entry[int64, int]
	UpscaleNoise *entry[int64, int]
	UpscaleModel *entry[string, string]
	WebP         *entry[bool, bool]
	Format       *entry[string, string]
	Profile      *entry[int64, int]
	MemoryLimit  *entry[string, string]
}

type configTools struct {
	Waifu2x    configTool
	RealESRGAN configTool
	GPU        *entry[string, string]
}

type configTool struct {
	Path   *entry[string, string]
	Models *entry[string, string]
}

type configData struct {
	Path    *entry[string, string]
	Backups *entry[int64, int]
}

type configWatch struct {
	Schedule          *entry[string, string]
	Jitter            *entry[string, string]
	GapSchedule       *entry[string, string]
	Gaps              *entry[bool, bool]
	ParallelProviders *entry[int64, int]
	Backoff           *entry[int64, int]
	Notify            *entry[string, string]
	CoverageMin       *entry[int64, int]
	CoverageExempt    *entry[string, []string]
}

type configLog struct {
	Level        *entry[string, string]
	Rotate       *entry[string, string]
	MaxSize      *entry[string, int64]
	KeepDays     *entry[int64, int]
	MaxFiles     *entry[int64, int]
	MaxTotalSize *entry[string, int64]
	Compress     *entry[bool, bool]
}

type configHealth struct {
	// SourceCheckInterval is how often mangal serve runs L11, 0 for never.
	SourceCheckInterval *entry[string, string]
	// DiskFreePercent and DiskFreeMin are the free space under which a disk warns (A4),
	// WALMax the write-ahead log backlog (A5), ProviderErrorRate the share of a day's
	// failed watch checks (A6), JobStuck how long a job may stay queued (A7).
	DiskFreePercent *entry[int64, int]
	DiskFreeMin     *entry[string, int64]
	WALMax          *entry[string, int64]
	// EndedTolerance is how many chapters short of AniList's count a manga may be for W14 to
	// suggest marking it ended.
	EndedTolerance    *entry[int64, int]
	ProviderErrorRate *entry[int64, int]
	JobStuck          *entry[string, string]
}

type configJobs struct {
	Check    configJobsCheck
	Sources  configJobsSources
	URLs     configJobsURLs
	Scan     configJobsScan
	Health   configJobsHealth
	Readers  configJobsReaders
	Trackers configJobsReaders
	DelayMin *entry[string, string]
	DelayMax *entry[string, string]
}

type configJobsScan struct {
	ChapterInfo *entry[bool, bool]
}

type configJobsCheck struct {
	Enabled   *entry[bool, bool]
	Providers *entry[map[string]any, ProviderSettings]
}

type configJobsSources struct {
	Enabled   *entry[bool, bool]
	Providers *entry[map[string]any, ProviderSettings]
}

type configJobsURLs struct {
	Enabled   *entry[bool, bool]
	Interval  *entry[string, string]
	Providers *entry[map[string]any, ProviderSettings]
}

type configJobsReaders struct {
	Enabled  *entry[bool, bool]
	Interval *entry[string, string]
}

type configJobsHealth struct {
	Providers *entry[map[string]any, ProviderSettings]
}

type configServe struct {
	// URL is the address people reach the server at, "" when not set.
	URL  *entry[string, string]
	Host *entry[string, string]
	Port *entry[int64, int]
	Web  *entry[bool, bool]
	// Auth is login or none.
	Auth            *entry[string, string]
	SessionLifetime *entry[string, string]
	// TrustedProxies are the reverse proxies whose forwarding headers are believed.
	TrustedProxies *entry[string, []string]
	// TLSCert and TLSKey serve HTTPS when set.
	TLSCert *entry[string, string]
	TLSKey  *entry[string, string]
	// HideUnavailable hides the web UI's actions the user may not do.
	HideUnavailable *entry[bool, bool]
	// ZipPerUser and ZipTotal are how many whole-manga zips stream at once, per identity and
	// for the server; ZipRate caps each one's bytes per second (0: no cap).
	ZipPerUser *entry[int64, int]
	ZipTotal   *entry[int64, int]
	ZipRate    *entry[string, int64]
	// OnlineChapters is how many chapters a user reads online per hour (0: no limit),
	// OnlinePerUser and OnlineTotal how many requests to the sites run at once for it.
	OnlineChapters *entry[int64, int]
	OnlinePerUser  *entry[int64, int]
	OnlineTotal    *entry[int64, int]
	// ReaderAhead is whose next chapter the web reader loads ahead: off, library or all.
	ReaderAhead *entry[string, string]
}

type configDisplay struct {
	// Timezone is the IANA zone times are shown in, empty for each viewer's device zone.
	Timezone *entry[string, string]
}
