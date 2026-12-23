// Package health audits the library and the watches: each check looks at one snapshot of
// the data and reports findings with the command that fixes them.
package health

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// Severity is how bad a finding is.
type Severity string

const (
	// Info is worth knowing, nothing is wrong.
	Info Severity = "info"
	// Warning is something to fix, nothing stopped working.
	Warning Severity = "warning"
	// Error is something that stopped working (a watch that isn't checked any more).
	Error Severity = "error"
)

func (s Severity) rank() int {
	switch s {
	case Error:
		return 0
	case Warning:
		return 1
	}
	return 2
}

// Category groups the checks.
type Category string

const (
	Watches  Category = "watches"
	Gaps     Category = "gaps"
	Metadata Category = "metadata"
	Library  Category = "library"
	Global   Category = "global"
)

// Categories are the categories in the order they're shown.
var Categories = []Category{Watches, Gaps, Metadata, Library, Global}

// Subject is what a finding is about.
type Subject struct {
	// Kind is watch, manga (a library manga), provider, account, library (all of it),
	// folder (a manga folder not in the library), directory (a provider directory), disk
	// (named after what's on it), database (data, cache) or jobs (the job queue).
	Kind string `json:"kind"`
	// ID is the watch's or library manga's id, 0 for the others.
	ID   int64  `json:"id,omitempty"`
	Name string `json:"name"`
}

func (s Subject) String() string {
	switch {
	case s.Kind == "account" || s.Kind == "library":
		return s.Name
	case s.ID != 0:
		return fmt.Sprintf("%s %d %s", s.Kind, s.ID, s.Name)
	}
	return s.Kind + " " + s.Name
}

// Fix is how to fix a finding.
type Fix struct {
	// Steps fix it: alternatives or steps, Note says which. Each frontend shows a step its
	// own way (the CLI as a command, the TUI as its screen, the web UI as a link).
	Steps []Action `json:"steps,omitempty"`
	// Note is NoteCode's text in English, for clients that don't render the code.
	Note string `json:"note,omitempty"`
	// NoteCode is the note's message id in the wording dictionary (i18n/en.json), NoteArgs
	// its placeholders.
	NoteCode string            `json:"note_code,omitempty"`
	NoteArgs map[string]string `json:"note_args,omitempty"`
	// Action is the fix applied as a change (core.HealthFixReq), nil when there's none.
	Action *Action `json:"action,omitempty"`
}

// NoteText is the note, rendered from its code when it has one.
func (f Fix) NoteText() string {
	if f.NoteCode == "" {
		return f.Note
	}
	return i18n.Text(f.NoteCode, f.NoteArgs)
}

// MessageText is the message, rendered from its code when it has one.
func (f Finding) MessageText() string {
	if f.MessageCode == "" {
		return f.Message
	}
	return i18n.Text(f.MessageCode, f.MessageArgs)
}

// fillNotes sets the findings' (and their items') Message and Note from their codes.
func fillNotes(fs []Finding) {
	for i := range fs {
		fs[i].Message = fs[i].MessageText()
		fs[i].Fix.Note = fs[i].Fix.NoteText()
		if len(fs[i].DetailCodes) != len(fs[i].Details) {
			// codes out of step with the lines (a line added without its code): English only
			fs[i].DetailCodes = nil
		}
		fillNotes(fs[i].Items)
	}
}

// detail adds a detail line from its code.
func (f *Finding) detail(code string, args map[string]string) {
	f.detailMsg(i18n.Msg{Code: code, Args: args})
}

func (f *Finding) detailMsg(m i18n.Msg) {
	f.Details, f.DetailCodes = append(f.Details, m.String()), append(f.DetailCodes, m)
}

// detailPlain adds detail lines that have only the English (names, another layer's lines).
func (f *Finding) detailPlain(lines ...string) {
	for _, l := range lines {
		f.Details, f.DetailCodes = append(f.Details, l), append(f.DetailCodes, i18n.Msg{})
	}
}

// say sets the message's code and args, and its English (a kept finding changed after
// its checks isn't filled again).
func (f *Finding) say(code string, args map[string]string) {
	f.MessageCode, f.MessageArgs = code, args
	f.Message = f.MessageText()
}

// Kinds of Action. The ones core.HealthFixReq applies come first, the others are steps only.
const (
	// ActionLink links the library Manga to Source's id, one of IDs (the first suggested);
	// a step without Source opens its links, without IDs asks for the id.
	ActionLink = "link"
	// ActionPick picks one of the ids of the library Manga's link pick of Source.
	ActionPick = "pick"
	// ActionResume resumes the Watch.
	ActionResume = "resume"
	// ActionWatch watches the Provider's MangaID (the library Manga's source); a step
	// without MangaID searches Title (on Provider, any when ""), Gaps gets what's missing.
	ActionWatch = "watch"
	// ActionMerge merges the library Mangas into one (the suggested keep first).
	ActionMerge = "merge"
	// ActionMark writes the .libmangal.json of the library Manga, or of each of Mangas
	// (library.Files.MarkManga); a step without either marks every unmarked folder.
	ActionMark = "mark"
	// ActionForget forgets the library Manga (its folder is gone, or it has no chapters),
	// a library scan is the other choice.
	ActionForget = "forget"
	// ActionScan scans the library.
	ActionScan = "scan"
	// ActionRename does library rename's renames of the Paths (manga folders, provider
	// directories); a step with Manga renames its folder to its links, with neither
	// renames them all.
	ActionRename = "rename"
	// ActionEmptyTrash empties the trash.
	ActionEmptyTrash = "empty-trash"
	// ActionUseVersion makes one of the IDs (versions, the default first) the chapter at
	// Paths[0] whose file is gone; the choice "all" deletes them, forgetting the chapter.
	ActionUseVersion = "use-version"
	// ActionVersionFiles brings the files Paths of the library Manga's .versions/ back as
	// versions of their chapters; the choice "delete" trashes them.
	ActionVersionFiles = "version-files"
	// ActionBackups gives the library Manga the backup Links (those it still has no id
	// of); a summary's (Mangas) gives each of its items theirs, a step with neither all.
	ActionBackups = "backups"
	// ActionSources links the library Manga, or each of Mangas, to the MangaDex manga with
	// its AniList id (core.SourcesReq); a pick's (IDs) the one chosen.
	ActionSources = "sources"
	// ActionHold marks the Watch (its library manga) with Mark (watch.HoldOptions: hiatus,
	// ended, provider with Reason, "" clears); a step with Manga only marks the library
	// manga, without checking it.
	ActionHold = "hold"

	// ActionMove moves the library Manga to Provider (asked when ""): its MangaID, or a
	// search of its title.
	ActionMove = "move"
	// ActionRelink re-links the Watch to Provider (asked when ""): its MangaID, or a search
	// of the watch's title.
	ActionRelink = "relink"
	// ActionCheck checks the Watch now, or every watch of Provider; Gaps gets what's
	// missing too.
	ActionCheck = "check"
	// ActionLog shows the checks of the Watch, or of Provider's watches.
	ActionLog = "log"
	// ActionEdit sets the Watch's setting Key (EditAnilistID, ...) to Value (asked when ""
	// for anilist-id, the default for schedule).
	ActionEdit = "edit"
	// ActionPause pauses the Watch.
	ActionPause = "pause"
	// ActionFindings lists the findings of Checks (with Network, the network checks').
	ActionFindings = "findings"
	// ActionMigrate migrates the old provider ids.
	ActionMigrate = "migrate"
	// ActionCheckIDs checks the library's AniList and Kitsu ids against the sites.
	ActionCheckIDs = "check-ids"
	// ActionUnlink removes the library Manga's Source link.
	ActionUnlink = "unlink"
	// ActionDismissPick dismisses the library Manga's link pick of Source.
	ActionDismissPick = "dismiss-pick"
	// ActionUpgrade fills in the library's chapter ids and metadata.
	ActionUpgrade = "upgrade"
	// ActionOrigin sets the site manga of the library Manga's chapters of Provider.
	ActionOrigin = "origin"
	// ActionLookUpIDs asks Provider the manga of the library Manga's chapters.
	ActionLookUpIDs = "look-up-ids"
	// ActionTrash lists the trash.
	ActionTrash = "trash"
	// ActionDelete deletes the files of Paths.
	ActionDelete = "delete"
	// ActionConfigClean drops the config's stale keys.
	ActionConfigClean = "config-clean"
	// ActionConfigSet sets the config Key to Value (asked when "").
	ActionConfigSet = "config-set"
	// ActionLogin logs in to Source again.
	ActionLogin = "login"
	// ActionWebhook sets the Discord webhook.
	ActionWebhook = "webhook"
	// ActionUpdateProviders updates the Lua providers.
	ActionUpdateProviders = "update-providers"
)

// The watch settings an ActionEdit sets.
const (
	EditAnilistID = "anilist-id"
	EditSchedule  = "schedule"
	EditSkip      = "skip"
)

// Action is a fix: one of Fix.Steps, or the change Fix.Action applies.
type Action struct {
	Kind     string          `json:"kind"`
	Manga    int64           `json:"manga,omitempty"`
	Watch    int64           `json:"watch,omitempty"`
	Source   metadata.IDCode `json:"source,omitempty"`
	IDs      []string        `json:"ids,omitempty"`
	Provider string          `json:"provider,omitempty"`
	MangaID  string          `json:"manga_id,omitempty"`
	Mangas   []int64         `json:"mangas,omitempty"`
	Paths    []string        `json:"paths,omitempty"`
	Links    library.Links   `json:"links,omitempty"`
	Mark     string          `json:"mark,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	Title    string          `json:"title,omitempty"`
	Checks   []string        `json:"checks,omitempty"`
	Key      string          `json:"key,omitempty"`
	Value    string          `json:"value,omitempty"`
	Gaps     bool            `json:"gaps,omitempty"`
	Network  bool            `json:"network,omitempty"`
}

// Finding is a problem a check found.
type Finding struct {
	// Check is the check's id (W1, G1, ...).
	Check    string   `json:"check"`
	Category Category `json:"category"`
	Severity Severity `json:"severity"`
	Subject  Subject  `json:"subject"`
	// Message is MessageCode's text in English, for clients that don't render the code.
	Message string `json:"message"`
	// MessageCode is the message's id in the wording dictionary (i18n/en.json), MessageArgs
	// its placeholders ("n" is the plural count).
	MessageCode string            `json:"message_code,omitempty"`
	MessageArgs map[string]string `json:"message_args,omitempty"`
	// DismissedItems are its items dismissed, said after the message ("(2 dismissed)").
	DismissedItems int      `json:"dismissed_items,omitempty"`
	Details        []string `json:"details,omitempty"`
	// DetailCodes are Details as codes, in their order (an empty code where there's only
	// the English: a name, another layer's line).
	DetailCodes []i18n.Msg `json:"detail_codes,omitempty"`
	Fix         Fix        `json:"fix"`
	// Items are the subjects of a summary finding (W10's mangas), each with its fix.
	Items []Finding `json:"items,omitempty"`
	// Part tells apart the findings of a check on one subject (M3's link sources), in Key.
	Part string `json:"part,omitempty"`
	// Key is what dismisses it: check/subject (Subject.Key) and the part.
	Key string `json:"key"`
	// Dismissed is true when it was dismissed (only in a report with Options.All).
	Dismissed bool `json:"dismissed,omitempty"`
	// Network is true when it comes from what the network checks found.
	Network bool `json:"network,omitempty"`
	// Refs are the library mangas it names (its subject, its fix's), for frontends to show
	// as references (storage.MangaRef) rather than ids.
	Refs []storage.MangaRef `json:"refs,omitempty"`
}

// Key is what tells the subject apart in a finding's key: kind/id, kind/name, or just the
// kind when the name is the kind (the whole library).
func (s Subject) Key() string {
	switch {
	case s.ID != 0:
		return fmt.Sprintf("%s/%d", s.Kind, s.ID)
	case s.Name == s.Kind || s.Name == "":
		return s.Kind
	}
	return s.Kind + "/" + s.Name
}

// subjectKey is the finding's subject key with its part.
func (f Finding) subjectKey() string {
	if f.Part == "" {
		return f.Subject.Key()
	}
	return f.Subject.Key() + "/" + f.Part
}

// SplitKey is a finding key's check and subject key.
func SplitKey(key string) (string, string, error) {
	id, subject, ok := strings.Cut(strings.TrimSpace(key), "/")
	if !ok || id == "" || subject == "" {
		return "", "", fmt.Errorf("invalid finding key %q: it's <check>/<subject>, e.g. M3/manga/5/al (the health report shows them)", key)
	}
	if !slices.ContainsFunc(checks, func(c check) bool { return strings.EqualFold(c.id, id) }) {
		return "", "", fmt.Errorf("invalid finding key %q: no check %s", key, id)
	}
	return strings.ToUpper(id), subject, nil
}

// Counts are how many findings there are by severity and by category.
type Counts struct {
	Info       int              `json:"info"`
	Warning    int              `json:"warning"`
	Error      int              `json:"error"`
	ByCategory map[Category]int `json:"by_category"`
}

// Total is how many findings there are.
func (c Counts) Total() int { return c.Info + c.Warning + c.Error }

// Report is what a run found.
type Report struct {
	// Findings are by category (Categories), severity, check and subject.
	Findings []Finding `json:"findings"`
	Counts   Counts    `json:"counts"`
	// Network is true when the network checks ran.
	Network bool `json:"network"`
	// Errors are the checks that couldn't run (their data didn't load, they failed).
	Errors []string `json:"errors,omitempty"`
	// Dismissed is how many findings (and summary items) were dismissed: hidden and not
	// counted, shown (Finding.Dismissed) with Options.All.
	Dismissed int `json:"dismissed,omitempty"`
	// NetworkChecked is when the network checks last ran, for a report with the findings
	// saved from them (Options.Saved).
	NetworkChecked time.Time `json:"network_checked,omitzero"`
	// links are the library mangas' linked ids when the library loaded: KeepNetwork
	// keeps M2 and M5 while they still hold; sources their current sources
	// (provider/manga id, L11's Part)
	links   map[int64]library.Links
	sources map[int64]string
	// network are the findings that come from the network checks, before the dismissed ones
	// are left out (Saved)
	network []Finding
}

// Options of a run.
type Options struct {
	// Network also runs the checks that make requests (W12, G2, A2, M2, M5, L11, L14, M1's
	// AniList lookups) and fetches the publication statuses.
	Network bool
	// Only runs these categories or checks (ids), all when empty.
	Only []string
	// All also has the dismissed findings.
	All bool
	// Kept are findings of an earlier network run added to an offline one while they still
	// hold (KeepNetwork).
	Kept []Finding
	// Saved makes core give an offline run what the last network checks found (Kept).
	Saved bool
	// Sources picks the current sources (provider id, manga id) L11 looks up, every one
	// when nil; Looked is told each one looked up (found, gone or failed), may be nil.
	Sources func(provider, mangaID string) bool `json:"-"`
	Looked  func(provider, mangaID string)      `json:"-"`
}

// Login is a saved login that needs attention.
type Login struct {
	// Service is AniList, Kitsu, MyAnimeList or MangaUpdates.
	Service string
	Message string
	// Source is the site to log in to again.
	Source metadata.IDCode
	// Needed is true when something uses it (AniList, a read history sync).
	Needed bool
}

// Accounts is what the global check looks at.
type Accounts struct {
	// Notices are the storage's notices (e.g. converted files).
	Notices []string
	Logins  []Login
	// Skipped are the Lua providers that couldn't be loaded.
	Skipped []error
	// Webhook is true when a Discord webhook is set, Notify is watch.notify.
	Webhook bool
	Notify  string
}

// ConfigKey is a stale key of the config file: unknown (Suggestion is the closest known
// key) or retired (Reason says why).
type ConfigKey struct {
	Key        string
	Retired    bool
	Reason     string
	Suggestion string
}

// DefaultStaleAfter is how long a watch can go without a new chapter before it's stale.
const DefaultStaleAfter = 90 * 24 * time.Hour

// Checker runs the checks.
type Checker struct {
	Library storage.Library
	// Watches lists the watches (the local service or a running mangal serve), nil skips
	// the checks that need them.
	Watches watch.Manager
	// Loaders are the installed providers.
	Loaders []libmangal.ProviderLoader
	// OldIDs are the data under old provider ids (storage.FindOldIDs), nil skips L3.
	OldIDs func() ([]storage.OldID, error)
	// Accounts are the logins and notices, nil skips A1.
	Accounts func() (Accounts, error)
	// Config are the stale keys of the config file, nil skips A3.
	Config func() ([]ConfigKey, error)
	// Status is how the server is doing (its flags set), nil skips A4-A8 and W17.
	Status func(ctx context.Context) (Status, error)
	// Root is download.path, ProviderDirs download.provider.create_dir.
	Root         string
	ProviderDirs bool
	// StaleAfter is DefaultStaleAfter when 0.
	StaleAfter time.Duration
	// Backoff is watch.backoff.
	Backoff int
	// CoverageMin and CoverageExempt are watch.coverage_min (0-1) and watch.coverage_exempt,
	// for W15's unwatched mangas.
	CoverageMin    float64
	CoverageExempt []string
	// EndedTolerance is health.ended_tolerance, for W14.
	EndedTolerance int
	// Statuses fills in the publication status of the mangas (in place) from the cached
	// metadata, fetching from AniList with fetch (the network checks); nil leaves them as
	// stored.
	Statuses func(ctx context.Context, mangas []storage.Manga, bindings []storage.Binding, fetch bool) error
	// Chapters lists the chapters of each of the provider's mangas (ChaptersOf), holding
	// the provider's lock (wait is told when it waits for it); done is told each one. Nil
	// skips W12 and G2.
	Chapters func(ctx context.Context, provider string, mangas []ProviderManga, wait func(string), done func(i int, chapters ProviderChapters, err error)) error
	// Probe asks the provider for the manga (A2), within ProbeTimeout; nil skips A2.
	Probe func(ctx context.Context, provider string, manga ProviderManga) Probe
	// Lookup looks each of the provider's manga ids up by id (L11), done is told each
	// one (found false: the provider doesn't have it); an error matching
	// libmangal.ErrMangaByIDUnsupported is a provider that can't. Nil skips L11.
	Lookup func(ctx context.Context, provider string, ids []string, done func(i int, found bool, err error)) error
	// SearchAnilist is AniList's closest match to each query (FindClosestManyContext),
	// M1's suggestions with the network checks; nil skips them.
	SearchAnilist func(ctx context.Context, queries []metadata.Query) ([]metadata.Match, []bool, error)
	// AnilistFromMAL maps MyAnimeList ids to AniList ones (AniList's idMal), M1's
	// suggestions for mangas linked to MyAnimeList; nil skips them.
	AnilistFromMAL func(ctx context.Context, ids []int) (map[int]int, error)
	// IDCheck checks the metadata ids of the adopted folders (library.IDChecker), M5; nil
	// skips it.
	IDCheck func(ctx context.Context, mangas []storage.Manga) ([]library.IDCheck, error)
	// Backups are the Kitsu and MyAnimeList ids mangas linked to AniList can get
	// (library.BackupFinder), M2 and M5's suggestions; nil skips M2.
	Backups func(ctx context.Context, mangas []storage.Manga) ([]library.Backup, error)
	// FindSources searches MangaDex for the library mangas without a source by their
	// AniList id (library.SourceFinder: saves the picks M3 shows), L14; nil skips it.
	FindSources func(ctx context.Context, mangas []storage.Manga) ([]library.SourceFind, error)
	// MyAnimeList is true when M2 suggests MyAnimeList ids (metadata.myanimelist.enabled).
	MyAnimeList bool
	// Parallel is how many providers the network checks ask at once, 1 when 0.
	Parallel int
	// FS is the download directory's filesystem (Root), nil skips the fs checks.
	FS afero.Fs
	// Mark is how scan --mark tells a folder's provider (L2), its Loaders are Loaders.
	Mark library.MarkOptions
	// ProviderName and MangaName are the name templates, Metadata the AniList metadata of
	// mangas by their ids, cached only unless fetch (batched): L4 and L5 plan library
	// rename with them, nil skips them.
	ProviderName func(libmangal.ProviderInfo) string
	MangaName    func(libmangal.NameInput) string
	Metadata     func(ctx context.Context, ids [][]metadata.ID, fetch bool) ([]metadata.Metadata, error)
	// ChapterTotal is AniList's chapter count of a manga, 0 when unknown (kept by
	// Statuses); nil when none.
	ChapterTotal func(anilistID int) int
	// Now is time.Now when nil.
	Now func() time.Time
	// Ignores are the dismissed findings, nil when none.
	Ignores func() ([]storage.HealthIgnore, error)

	// sources and looked are the run's Options.Sources and Options.Looked
	sources func(provider, mangaID string) bool
	looked  func(provider, mangaID string)
}

// part is a piece of the snapshot some checks need.
type part int

const (
	partLibrary part = iota
	partWatches
	partOldIDs
	partAccounts
	partConfig
	// partStatus is how the server is doing (Checker.Status)
	partStatus
	// partFS is the folders and markers, partRenames what library rename would do
	partFS
	partRenames
	// partProbes is what the providers answered, partChapters their chapters, partIDChecks
	// the adopted ids checked, partSearch AniList's matches, partBackups the backup ids
	// (network checks only: partProbes, partIDChecks, partSearch and partBackups aren't
	// loaded without them)
	partProbes
	partChapters
	partIDChecks
	partSearch
	partBackups
	// partSources is what the providers said of the library's current sources (network),
	// partSourceFinds what MangaDex has of the mangas without one (network)
	partSources
	partSourceFinds
)

var partNames = map[part]string{partLibrary: "the library", partWatches: "the watches", partOldIDs: "the old provider ids",
	partAccounts: "the accounts", partConfig: "the config file", partStatus: "the server's status", partFS: "the folders", partRenames: "the rename plan", partProbes: "the providers' answers",
	partChapters: "the providers' chapters", partIDChecks: "the id checks", partSearch: "the AniList search", partBackups: "the backup ids",
	partSources: "the library sources' lookups", partSourceFinds: "the MangaDex search by AniList id"}

// check is one check over the snapshot.
type check struct {
	id       string
	category Category
	needs    []part
	// wants are loaded too, the check runs without them
	wants []part
	run   func(s *snapshot) []Finding
	// network checks make requests, they run only with Options.Network
	network bool
}

// selected are the checks opts.Only picks (the network ones only with network), an error
// for a name that's neither a category nor a check, or a network check named without
// network.
func selected(only []string, network bool) ([]check, error) {
	if len(only) == 0 {
		return slices.DeleteFunc(slices.Clone(checks), func(c check) bool { return c.network && !network }), nil
	}
	pick := map[string]bool{}
	for _, name := range only {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		known := slices.Contains(Categories, Category(name)) || slices.ContainsFunc(checks, func(c check) bool { return strings.EqualFold(c.id, name) })
		if !known {
			return nil, fmt.Errorf("unknown check or category %q (categories: %s)", name, categoryList())
		}
		pick[name] = true
	}
	var out []check
	for _, c := range checks {
		named := pick[strings.ToLower(c.id)]
		if c.network && !network {
			if named {
				return nil, fmt.Errorf("%s makes requests: add --network", c.id)
			}
			continue
		}
		if named || pick[string(c.category)] {
			out = append(out, c)
		}
	}
	return out, nil
}

// Validate checks the options' names (Run's error for them).
func Validate(opts Options) error {
	_, err := selected(opts.Only, opts.Network)
	return err
}

// IsNetwork is true for a check that makes requests (only runs with Options.Network).
func IsNetwork(id string) bool {
	return slices.ContainsFunc(checks, func(c check) bool { return c.network && strings.EqualFold(c.id, id) })
}

func categoryList() string {
	names := make([]string, len(Categories))
	for i, c := range Categories {
		names[i] = string(c)
	}
	return strings.Join(names, ", ")
}

// Run loads the snapshot the checks need and runs them. A check that fails, or whose
// data didn't load, is in Report.Errors; the others still run. Only a cancelled ctx or
// an unknown name in opts.Only is an error.
func (c Checker) Run(ctx context.Context, opts Options) (Report, error) {
	report := Report{Network: opts.Network, Counts: Counts{ByCategory: map[Category]int{}}}
	run, err := selected(opts.Only, opts.Network)
	if err != nil {
		return report, err
	}
	needed := map[part]bool{}
	running := map[string]bool{}
	for _, ch := range run {
		running[ch.id] = true
		for _, p := range slices.Concat(ch.needs, ch.wants) {
			needed[p] = true
		}
	}
	c.sources, c.looked = opts.Sources, opts.Looked
	s, failed := c.load(ctx, needed, opts.Network, running)
	if err := ctx.Err(); err != nil {
		return report, err
	}
	report.Errors = append(report.Errors, s.errors...)
	loadErrors := len(s.errors)
	if needed[partLibrary] && failed[partLibrary] == nil {
		report.links, report.sources = s.linked(), s.currentSources()
	}
	for p := partLibrary; p <= partSourceFinds; p++ {
		if err := failed[p]; err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("load %s: %s", partNames[p], err))
		}
	}
	for _, ch := range run {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		var missing []string
		for _, p := range ch.needs {
			if failed[p] != nil {
				missing = append(missing, partNames[p])
			}
		}
		if len(missing) != 0 {
			report.Errors = append(report.Errors, fmt.Sprintf("%s skipped: %s didn't load", ch.id, strings.Join(missing, ", ")))
			continue
		}
		c.progress(ctx, "checking "+ch.id)
		findings, err := runCheck(ch, s)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("%s: %s", ch.id, err))
		}
		for _, f := range findings {
			f.Check, f.Category = ch.id, ch.category
			report.Findings = append(report.Findings, f)
		}
	}
	report.Errors = append(report.Errors, s.errors[loadErrors:]...)
	if opts.Network {
		for _, f := range report.Findings {
			if f.Network || IsNetwork(f.Check) {
				report.network = append(report.network, f)
			}
		}
	} else if len(opts.Kept) != 0 {
		asked, err := selected(opts.Only, true)
		if err != nil {
			return report, err
		}
		kept := slices.DeleteFunc(slices.Clone(opts.Kept), func(f Finding) bool {
			return !slices.ContainsFunc(asked, func(ch check) bool { return ch.id == f.Check })
		})
		for i := range kept {
			kept[i].Dismissed = false
		}
		report.keepNetwork(kept)
	}
	if err := c.dismiss(&report, opts.All); err != nil {
		report.Errors = append(report.Errors, "dismissed findings: "+err.Error())
	}
	if failed[partLibrary] == nil {
		addRefs(report.Findings, s)
	}
	sortFindings(report.Findings)
	report.recount()
	return report, nil
}

// addRefs gives the findings the references of the library mangas they name.
func addRefs(findings []Finding, s *snapshot) {
	byID := make(map[int64]storage.Manga, len(s.mangas))
	for _, m := range s.mangas {
		byID[m.ID] = m
	}
	watched := make(map[int64]int64, len(s.watches))
	for _, w := range s.watches {
		watched[w.ID] = s.watchedManga(w)
	}
	addRefsOf(findings, byID, watched)
}

func addRefsOf(findings []Finding, byID map[int64]storage.Manga, watched map[int64]int64) {
	for i := range findings {
		f := &findings[i]
		var ids []int64
		switch f.Subject.Kind {
		case "manga":
			ids = append(ids, f.Subject.ID)
		case "watch":
			ids = append(ids, watched[f.Subject.ID])
		}
		actions := f.Fix.Steps
		if f.Fix.Action != nil {
			actions = append(slices.Clone(actions), *f.Fix.Action)
		}
		for _, a := range actions {
			ids = append(append(ids, a.Manga), a.Mangas...)
		}
		// the library mangas its message and details name by id
		for _, args := range append([]map[string]string{f.MessageArgs}, detailArgs(f.DetailCodes)...) {
			for _, k := range refArgs {
				if id, err := strconv.ParseInt(args[k], 10, 64); err == nil {
					ids = append(ids, id)
				}
			}
		}
		f.Refs = nil
		for _, id := range ids {
			if m, ok := byID[id]; ok && !slices.ContainsFunc(f.Refs, func(r storage.MangaRef) bool { return r.ID == id }) {
				f.Refs = append(f.Refs, m.Ref())
			}
		}
		addRefsOf(f.Items, byID, watched)
	}
}

// refArgs are the args of a text that name a library manga by its id (core's refArgs).
var refArgs = []string{"manga", "keep", "other"}

// ByManga is how many errors and warnings name each library manga (Finding.Refs, its
// items' too).
func (r Report) ByManga() map[int64]Counts {
	out := map[int64]Counts{}
	for _, f := range r.Findings {
		if f.Dismissed || f.Severity == Info {
			continue
		}
		ids := map[int64]bool{}
		for _, x := range append([]Finding{f}, f.Items...) {
			for _, ref := range x.Refs {
				ids[ref.ID] = true
			}
		}
		for id := range ids {
			c := out[id]
			if f.Severity == Error {
				c.Error++
			} else {
				c.Warning++
			}
			out[id] = c
		}
	}
	return out
}

func detailArgs(ms []i18n.Msg) []map[string]string {
	out := make([]map[string]string, len(ms))
	for i, m := range ms {
		out[i] = m.Args
	}
	return out
}

// recount works the counts out from the findings.
func (r *Report) recount() {
	r.Counts = Counts{ByCategory: map[Category]int{}}
	for _, f := range r.Findings {
		if f.Dismissed {
			continue
		}
		switch f.Severity {
		case Error:
			r.Counts.Error++
		case Warning:
			r.Counts.Warning++
		default:
			r.Counts.Info++
		}
		r.Counts.ByCategory[f.Category]++
	}
}

// KeepNetwork is the offline report next with the findings of the network run last (the
// caller knows it was one) that still hold: W12 while its manga is still unwatched (a W10 item), G2 while its manga
// still has the gaps G1 found, W15 while its manga is still unwatched, A2, M1's AniList matches while the manga still has
// no AniList link, M2's backup ids the mangas still have no id of, M5 while the
// manga still has the id, L11 while the manga's current source is the one looked up, and
// L14's mangas that still have no source.
func KeepNetwork(last, next Report) Report {
	if next.Network {
		return next
	}
	next.keepNetwork(last.Findings)
	next.Network = true
	sortFindings(next.Findings)
	next.recount()
	return next
}

// keepNetwork adds the findings of an earlier network run that still hold (KeepNetwork).
func (next *Report) keepNetwork(last []Finding) {
	network := map[string]bool{}
	for _, c := range checks {
		network[c.id] = c.network
	}
	has := func(check string, subject Subject, items bool) (int, bool) {
		for i, f := range next.Findings {
			if f.Check == check && f.Subject == subject {
				return i, true
			}
			if items && slices.ContainsFunc(f.Items, func(item Finding) bool { return item.Subject == subject }) {
				return i, true
			}
		}
		return 0, false
	}
	for _, f := range last {
		if !f.Network && !network[f.Check] {
			continue
		}
		switch f.Check {
		case "W12", "W15":
			if _, ok := has("W10", f.Subject, true); !ok {
				continue
			}
		case "G2":
			// not G1's chapters from before the watch: G2 doesn't ask about those
			if !slices.ContainsFunc(next.Findings, func(n Finding) bool { return n.Check == "G1" && n.Subject == f.Subject && n.Part == "" }) {
				continue
			}
		case "M1":
			i, ok := has("M1", f.Subject, false)
			if ok && next.Findings[i].Fix.Action == nil {
				next.Findings[i] = f
			}
			continue
		case "A2":
		case "M2":
			kept, still := keepBackups(f, next.links)
			if !still {
				continue
			}
			f = kept
		case "L11":
			// a provider that can't look one up by id is about no manga
			if f.Subject.Kind == "manga" && next.sources[f.Subject.ID] != f.Part {
				continue
			}
		case "L14":
			kept, still := keepSourceFinds(f, next.sources)
			if !still {
				continue
			}
			f = kept
		case "M5":
			code, id, _ := strings.Cut(f.Part, "/")
			if next.links == nil || next.links[f.Subject.ID][metadata.IDCode(code)] != id {
				continue
			}
		default:
			continue
		}
		if !slices.ContainsFunc(next.Findings, func(n Finding) bool {
			return n.Check == f.Check && n.Subject == f.Subject && n.Part == f.Part
		}) {
			next.Findings = append(next.Findings, f)
		}
	}
}

// dismiss sets the findings' keys and leaves out the dismissed ones (marks them with all);
// a summary whose items are all dismissed is too.
func (c Checker) dismiss(report *Report, all bool) error {
	ignored := map[string]bool{}
	var err error
	if c.Ignores != nil {
		var list []storage.HealthIgnore
		if list, err = c.Ignores(); err == nil {
			for _, i := range list {
				ignored[i.Check+"/"+i.Subject] = true
			}
		}
	}
	keep := func(f *Finding) bool {
		f.Key = f.Check + "/" + f.subjectKey()
		if !ignored[f.Key] {
			return true
		}
		report.Dismissed++
		f.Dismissed = true
		return all
	}
	var out []Finding
	for _, f := range report.Findings {
		if len(f.Items) != 0 {
			var items []Finding
			hidden := 0
			for _, item := range f.Items {
				if item.Check == "" {
					item.Check = f.Check
				}
				if keep(&item) {
					items = append(items, item)
				}
				if item.Dismissed {
					hidden++
				}
			}
			if hidden != 0 && hidden == len(f.Items) && !all {
				continue
			}
			if hidden != 0 {
				f.DismissedItems = hidden
				f.Message += " " + i18n.T("health.dismissed_items", map[string]string{"n": strconv.Itoa(hidden)})
			}
			f.Items = items
		}
		if keep(&f) {
			out = append(out, f)
		}
	}
	report.Findings = out
	return err
}

// runCheck runs the check, a panic is its error: one broken check doesn't stop the rest.
func runCheck(ch check, s *snapshot) (findings []Finding, err error) {
	defer func() {
		if r := recover(); r != nil {
			findings, err = nil, fmt.Errorf("panic: %v", r)
		}
	}()
	findings = ch.run(s)
	fillNotes(findings)
	return findings, nil
}

func sortFindings(findings []Finding) {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Or(
			cmp.Compare(slices.Index(Categories, a.Category), slices.Index(Categories, b.Category)),
			cmp.Compare(a.Severity.rank(), b.Severity.rank()),
			compareCheck(a.Check, b.Check),
			cmp.Compare(a.Subject.Kind, b.Subject.Kind),
			cmp.Compare(a.Subject.ID, b.Subject.ID),
			strings.Compare(a.Subject.Name, b.Subject.Name),
		)
	})
}

// compareCheck orders check ids by letter, then number (W2 before W10).
func compareCheck(a, b string) int {
	if len(a) == 0 || len(b) == 0 || a[0] != b[0] {
		return strings.Compare(a, b)
	}
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

func (c Checker) progress(ctx context.Context, msg string) {
	progress.Report(ctx, progress.Status{Message: msg})
}

func (c Checker) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

// load reads the parts of the snapshot, the ones that failed with their errors.
func (c Checker) load(ctx context.Context, needed map[part]bool, network bool, running map[string]bool) (*snapshot, map[part]error) {
	staleAfter := c.StaleAfter
	if staleAfter <= 0 {
		staleAfter = DefaultStaleAfter
	}
	mark := c.Mark
	mark.Loaders = c.Loaders
	s := &snapshot{now: c.now(), root: c.Root, providerDirs: c.ProviderDirs, staleAfter: staleAfter, backoff: c.Backoff,
		coverageMin: c.CoverageMin, coverageExempt: c.CoverageExempt, endedTolerance: c.EndedTolerance,
		loaders: c.Loaders, fsys: c.FS, mark: mark, chapterTotal: c.ChapterTotal, providerName: c.ProviderName, bindings: map[[2]string][]storage.Binding{}, network: network, running: running,
		probes: map[string]Probe{}, probed: map[string]ProviderManga{}, chapters: map[int64]chapterResult{}, anilist: map[int64]metadata.Match{},
		fromMAL: map[int64]string{}, backups: map[int64]library.Backup{}, mal: c.MyAnimeList,
		sources: map[int64]sourceResult{}, noByID: map[string]int{}}
	failed := map[part]error{}
	if needed[partLibrary] {
		c.progress(ctx, "loading the library")
		if err := s.loadLibrary(c.Library); err != nil {
			failed[partLibrary] = err
		} else if c.Statuses != nil {
			if err := c.Statuses(ctx, s.mangas, s.allBindings, network); err != nil {
				s.errors = append(s.errors, "publication statuses: "+err.Error())
			}
		}
	}
	if needed[partWatches] {
		c.progress(ctx, "loading the watches")
		var err error
		if c.Watches == nil {
			err = errors.New("no watch manager")
		} else {
			s.watches, err = c.Watches.List(ctx)
		}
		if err != nil {
			failed[partWatches] = err
		} else {
			s.watchesLoaded = true
		}
	}
	if needed[partOldIDs] {
		var err error
		if c.OldIDs == nil {
			err = errors.New("not available")
		} else {
			s.oldIDs, err = c.OldIDs()
		}
		if err != nil {
			failed[partOldIDs] = err
		}
	}
	if needed[partAccounts] {
		var err error
		if c.Accounts == nil {
			err = errors.New("not available")
		} else {
			s.accounts, err = c.Accounts()
		}
		if err != nil {
			failed[partAccounts] = err
		}
	}
	if needed[partConfig] {
		var err error
		if c.Config == nil {
			err = errors.New("not available")
		} else {
			s.config, err = c.Config()
		}
		if err != nil {
			failed[partConfig] = err
		}
	}
	if needed[partStatus] && c.Status != nil {
		c.progress(ctx, "reading the server's status")
		var err error
		if s.status, err = c.Status(ctx); err != nil {
			failed[partStatus] = err
		}
	}
	if needed[partFS] {
		if failed[partLibrary] != nil {
			failed[partFS] = errors.New("needs the library")
		} else if err := c.loadFS(ctx, s); err != nil {
			failed[partFS] = err
		}
	}
	if needed[partRenames] {
		c.progress(ctx, "planning the renames")
		if failed[partLibrary] != nil {
			failed[partRenames] = errors.New("needs the library")
		} else if err := c.loadRenames(ctx, s, network); err != nil {
			failed[partRenames] = err
		}
	}
	if needed[partProbes] && network {
		if failed[partLibrary] != nil {
			failed[partProbes] = errors.New("needs the library")
		} else if err := c.loadProbes(ctx, s); err != nil {
			failed[partProbes] = err
		}
	}
	if needed[partChapters] && network {
		switch {
		case failed[partLibrary] != nil || failed[partWatches] != nil:
			failed[partChapters] = errors.New("needs the library and the watches")
		default:
			if err := c.loadChapters(ctx, s); err != nil {
				failed[partChapters] = err
			}
		}
	}
	if needed[partIDChecks] && network && failed[partLibrary] == nil {
		c.progress(ctx, "checking the adopted ids")
		if err := c.loadIDChecks(ctx, s); err != nil {
			failed[partIDChecks] = err
		}
	}
	if needed[partSearch] && network && failed[partLibrary] == nil {
		if err := c.loadSearch(ctx, s); err != nil {
			s.errors = append(s.errors, "M1/M5: AniList search: "+err.Error())
		}
	}
	if needed[partBackups] && network && failed[partLibrary] == nil {
		if err := c.loadBackups(ctx, s); err != nil {
			failed[partBackups] = err
		}
	}
	if needed[partSourceFinds] && network {
		if failed[partLibrary] != nil {
			failed[partSourceFinds] = errors.New("needs the library")
		} else if err := c.loadSourceFinds(ctx, s); err != nil {
			failed[partSourceFinds] = err
		}
	}
	if needed[partSources] && network {
		if failed[partLibrary] != nil {
			failed[partSources] = errors.New("needs the library")
		} else if err := c.loadSources(ctx, s); err != nil {
			failed[partSources] = err
		}
	}
	return s, failed
}
