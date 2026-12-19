package base

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/util"
)

// Every key of the screens (not the globals, the list's, the viewers' or a dialog's): a
// screen copies the binding instead of writing its own, so an action has one key and a key
// one meaning on every screen. keyConcepts has the keys with more than one help.
var (
	// keys from before v5.14 ("old"), they never move

	KeyInfo          = util.Bind(i18n.T("tui.key.info", nil), "i")
	KeyMetadata      = util.Bind(i18n.T("tui.key.metadata", nil), "m")
	KeyFullMetadata  = util.Bind(i18n.T("tui.key.toggle_full_meta", nil), "M")
	KeyBindings      = util.Bind(i18n.T("tui.key.bindings", nil), "A")
	KeySearch        = util.Bind(i18n.T("tui.key.search", nil), "s")
	KeyLogIn         = util.Bind(i18n.T("tui.key.log_in", nil), "i")
	KeyLogOut        = util.Bind(i18n.T("tui.key.log_out", nil), "o")
	KeyNewLogin      = util.Bind(i18n.T("tui.key.new_login", nil), "n")
	KeyForget        = util.Bind(i18n.T("tui.key.forget", nil), "ctrl+d")
	KeyCloseAll      = util.Bind(i18n.T("tui.key.close_all", nil), "backspace")
	KeyToggle        = util.Bind(i18n.T("tui.key.toggle", nil), "space")
	KeyRead          = util.Bind(i18n.T("tui.key.read", nil), "r")
	KeyDownload      = util.Bind(i18n.T("tui.key.download", nil), "d")
	KeyFormat        = util.Bind(i18n.T("tui.key.change_format", nil), "f")
	KeyOpenURL       = util.Bind(i18n.T("tui.key.open_url", nil), "o")
	KeySelectAll     = util.Bind(i18n.T("tui.key.select_all", nil), "a")
	KeyUnselectAll   = util.Bind(i18n.T("tui.key.unselect_all", nil), "backspace")
	KeyVolumeNumber  = util.Bind(i18n.T("tui.key.toggle_vol_num", nil), "v")
	KeyChapterNumber = util.Bind(i18n.T("tui.key.toggle_number", nil), "c")
	KeyGroup         = util.Bind(i18n.T("tui.key.toggle_group", nil), "ctrl+g")
	KeyDate          = util.Bind(i18n.T("tui.key.toggle_date", nil), "ctrl+d")
	KeyOpenDir       = util.Bind(i18n.T("tui.key.open_directory", nil), "o")
	KeyRetry         = util.Bind(i18n.T("tui.key.retry", nil), "r")
	KeyCopy          = util.Bind(i18n.T("tui.key.copy", nil), "c")
	KeyUp            = util.BindNamedKey("↑/k", i18n.T("tui.key.up", nil), "up", "k")
	KeyDown          = util.BindNamedKey("↓/j", i18n.T("tui.key.down", nil), "down", "j")

	// newer keys: none of them is a global or list key, so each works on every screen

	KeyLibrary         = util.Bind(i18n.T("tui.key.library", nil), "L")
	KeyWatches         = util.Bind(i18n.T("tui.key.watches", nil), "W")
	KeyAccounts        = util.Bind(i18n.T("tui.key.accounts", nil), "K")
	KeyMigrate         = util.Bind(i18n.T("tui.key.migrate", nil), "X")
	KeyHealth          = util.Bind(i18n.T("tui.key.health", nil), "!")
	KeyWatch           = util.Bind(i18n.T("tui.key.watch", nil), "w")
	KeyItsWatch        = util.Bind(i18n.T("tui.key.its_watch", nil), "W")
	KeyLibraryManga    = util.Bind(i18n.T("tui.key.library_manga", nil), "L")
	KeyMirrors         = util.Bind(i18n.T("tui.key.mirrors", nil), "alt+m")
	KeyCopyURL         = util.Bind(i18n.T("tui.key.copy_url", nil), "c")
	KeyAccountLogIn    = util.Bind(i18n.T("tui.key.log_in_set_secret", nil), "i")
	KeyAPIClient       = util.Bind(i18n.T("tui.key.api_client", nil), "e")
	KeyRefresh         = util.Bind(i18n.T("tui.key.refresh", nil), "ctrl+r")
	KeyEdit            = util.Bind(i18n.T("tui.key.edit", nil), "e")
	KeyAdd             = util.Bind(i18n.T("tui.key.add", nil), "n")
	KeyDelete          = util.Bind(i18n.T("tui.key.delete", nil), "d")
	KeyRemove          = util.Bind(i18n.T("tui.key.remove", nil), "d")
	KeyCancel          = util.Bind(i18n.T("tui.key.cancel", nil), "d")
	KeyCancelAll       = util.Bind(i18n.T("tui.key.cancel_all", nil), "alt+d")
	KeyClearQueue      = util.Bind(i18n.T("tui.key.clear_its_queue", nil), "backspace")
	KeyClearQueues     = util.Bind(i18n.T("tui.key.clear_every_queue", nil), "alt+backspace")
	KeyOrigin          = util.Bind(i18n.T("tui.key.its_screen", nil), "o")
	KeyReset           = util.Bind(i18n.T("tui.key.reset_to_default", nil), "backspace")
	KeyExpandAll       = util.Bind(i18n.T("tui.key.expand_collapse_all", nil), "E")
	KeyChange          = util.BindNamedKey("enter/space", i18n.T("tui.key.change", nil), "enter", "space")
	KeyOnOff           = util.Bind(i18n.T("tui.key.on_off", nil), "space")
	KeyScan            = util.Bind(i18n.T("tui.key.scan", nil), "u")
	KeyScanIDs         = util.Bind(i18n.T("tui.key.scan_and_check_ids", nil), "S")
	KeyMerge           = util.Bind(i18n.T("tui.key.merge", nil), "J")
	KeyMove            = util.Bind(i18n.T("tui.key.move_to_a_provider", nil), "X")
	KeyTrash           = util.Bind(i18n.T("tui.key.trash", nil), "t")
	KeyEmptyTrash      = util.Bind(i18n.T("tui.key.empty", nil), "d")
	KeyUndo            = util.Bind(i18n.T("tui.key.undo", nil), "U")
	KeyDuplicates      = util.Bind(i18n.T("tui.key.duplicates_only", nil), "D")
	KeyBackups         = util.Bind(i18n.T("tui.key.fill_backups", nil), "B")
	KeyCheck           = util.Bind(i18n.T("tui.key.check_now", nil), "u")
	KeyCheckDue        = util.Bind(i18n.T("tui.key.check_due", nil), "C")
	KeyCheckProvider   = util.Bind(i18n.T("tui.key.check_provider", nil), "alt+c")
	KeyFillGaps        = util.Bind(i18n.T("tui.key.fill_gaps", nil), "F")
	KeyPause           = util.Bind(i18n.T("tui.key.pause_resume", nil), "p")
	KeyHold            = util.Bind(i18n.T("tui.key.hold_new_provider", nil), "alt+p")
	KeyPauseProvider   = util.Bind(i18n.T("tui.key.pause_resume_its_provider", nil), "P")
	KeyStopWatching    = util.Bind(i18n.T("tui.key.stop_watching", nil), "d")
	KeyDeleteRun       = util.Bind(i18n.T("tui.key.delete_check", nil), "d")
	KeyRelink          = util.Bind(i18n.T("tui.key.re_link_manga", nil), "b")
	KeyLiveLog         = util.Bind(i18n.T("tui.key.live_log", nil), "O")
	KeyLiveChecks      = util.Bind(i18n.T("tui.key.every_live_check", nil), "T")
	KeyRuns            = util.Bind(i18n.T("tui.key.every_check_run", nil), "V")
	KeyProviderHistory = util.Bind(i18n.T("tui.key.provider_history", nil), "alt+h")
	KeyReadHistory     = util.Bind(i18n.T("tui.key.read_history", nil), "alt+h")
	KeySettingsHistory = util.Bind(i18n.T("tui.key.settings_history", nil), "alt+h")
	KeyClearAll        = util.Bind(i18n.T("tui.key.clear_all", nil), "backspace")
	KeyNextProvider    = util.Bind(i18n.T("tui.key.next_provider", nil), "tab")
	KeyPickProvider    = util.Bind(i18n.T("tui.key.provider", nil), "tab")
	KeyNext            = util.Bind(i18n.T("tui.key.next", nil), "tab")
	KeyGroupByProvider = util.Bind(i18n.T("tui.key.group_by_provider", nil), "alt+o")
	KeyNeedsRelink     = util.Bind(i18n.T("tui.key.needs_re_link_only", nil), "N")
	KeyNotInLibrary    = util.Bind(i18n.T("tui.key.not_in_library_only", nil), "I")
	// the log viewer's: n and N are taken (new login, needs re-link)
	KeyNextMatch = util.Bind(i18n.T("tui.key.next_match", nil), "ctrl+n")
	KeyPrevMatch = util.Bind(i18n.T("tui.key.previous_match", nil), "ctrl+p")
	KeyLevel     = util.Bind(i18n.T("tui.key.level", nil), "tab")
	// only the matching lines, as less's &; free everywhere
	KeyNarrow = util.Bind(i18n.T("tui.key.narrow", nil), "&")
	// Logs (the current log): the files are its past ones, like V's check runs; [ and ]
	// step through the periods (h/l page)
	KeyLogFiles   = util.Bind(i18n.T("tui.key.every_log_file", nil), "V")
	KeyPrevPeriod = util.Bind(i18n.T("tui.key.previous_period", nil), "[")
	KeyNextPeriod = util.Bind(i18n.T("tui.key.next_period", nil), "]")

	// the health screen's: a and A are select all and bindings (old)
	KeyApplyFix = util.Bind(i18n.T("tui.key.apply_fix", nil), "x")
	KeyNetwork  = util.Bind(i18n.T("tui.key.network_checks", nil), "alt+n")
	// dismiss (a finding that's fine), z and Z were free everywhere
	KeyDismiss       = util.Bind(i18n.T("tui.key.dismiss", nil), "z")
	KeyShowDismissed = util.Bind(i18n.T("tui.key.show_dismissed", nil), "Z")

	// library rename (library, health's rename fixes) and its options (mangal library
	// rename --chapters, --fallback); r and R are read and reverse
	KeyRename       = util.Bind(i18n.T("tui.key.rename", nil), "alt+r")
	KeyBeUser       = util.Bind(i18n.T("tui.key.be_this_user_here", nil), "alt+u")
	KeyChapterFiles = util.Bind(i18n.T("tui.key.chapter_files", nil), "alt+f")
	KeyFallback     = util.Bind(i18n.T("tui.key.fallback_names", nil), "alt+b")

	// library retitle (library manga): t is the trash
	KeyRetitle = util.Bind(i18n.T("tui.key.retitle_chapters", nil), "alt+t")

	// library upgrade (library, its screens, health's L12): what newer mangals record of a
	// chapter; alt+s was free everywhere
	KeyUpgrade = util.Bind(i18n.T("tui.key.upgrade_chapters", nil), "alt+s")
	// library ids (its screens): the sites' manga of the chapters without a source id;
	// alt+e was free everywhere
	KeyLookUpIDs = util.Bind(i18n.T("tui.key.look_up_manga_ids", nil), "alt+e")
	// library origin (library manga, health's L12): the site manga of chosen chapters;
	// alt+x was free everywhere
	KeySetOrigin = util.Bind(i18n.T("tui.key.set_provider_manga", nil), "alt+x")

	// a provider manga's unavailable chapters from another provider (chapters)
	KeyFill = util.Bind(i18n.T("tui.key.get_unavailable_elsewhere", nil), "alt+g")

	// the Jobs screen (the maintenance jobs by kind, from the Downloads and the home
	// screens): run every item, or the missing ones (as u and C check a watch now, the
	// due ones); alt+j was free everywhere
	KeyJobs       = util.Bind(i18n.T("tui.key.jobs", nil), "alt+j")
	KeyRunAll     = util.Bind(i18n.T("tui.key.run_all", nil), "u")
	KeyRunMissing = util.Bind(i18n.T("tui.key.run_missing", nil), "C")

	// a manga's tracking (library manga, chapters): K is the accounts, the trackers' logins;
	// alt+k was free everywhere
	KeyTracking = util.Bind(i18n.T("tui.key.tracking", nil), "alt+k")

	// the read history without opening a chapter (chapters): y and Y were free everywhere;
	// continue reads the next chapter, > was free everywhere
	KeyMarkRead     = util.Bind(i18n.T("tui.key.mark_read", nil), "y")
	KeyMarkUnread   = util.Bind(i18n.T("tui.key.mark_unread", nil), "Y")
	KeyMarkReadUpTo = util.Bind(i18n.T("tui.key.mark_read_up_to_here", nil), "alt+y")
	KeyContinue     = util.Bind(i18n.T("tui.key.continue_reading", nil), ">")

	// a manga by its id instead of a title (mangas, re-link/move search: a toggle;
	// providers: open the search by id); alt: it works while typing, i is info (old)
	KeyByID = util.Bind(i18n.T("tui.key.search_by_id", nil), "alt+i")

	// the installed providers' new code (providers), as mangal providers up
	KeyUpdateProviders = util.Bind(i18n.T("tui.key.update_providers", nil), "u")
)

// The global keys of the screens base opens from anywhere (GlobalKeys, not Key* keys: no
// screen may use them). Q and ctrl+w were free on every screen.
var (
	KeyDownloads = util.Bind(i18n.T("tui.key.downloads", nil), "Q")
	KeyWindows   = util.Bind(i18n.T("tui.key.windows", nil), "ctrl+w")
	// what the TUI is connected to; ctrl+o was free on every screen
	KeyConnections = util.Bind(i18n.T("tui.key.connections", nil), "ctrl+o")
)

// keyConcepts are the keys with more than one help, each one concept: the helps they may
// have. The rest have one.
var keyConcepts = map[string][]string{
	// old: info, and log in on the login screens (no info there)
	"i": {"info", "log in", "log in / set secret"},
	// old: chapter number on the chapters, copy
	"c": {"toggle number", "copy", "copy url"},
	// old: open, and log out on the logins
	"o": {"open url", "open directory", "log out", "its screen"},
	// old: read on the chapters, retry on the downloads
	"r": {"read", "retry"},
	// old: forget on the logins, the date on the chapters
	"ctrl+d": {"forget", "toggle date"},
	// delete; download is the chapters' old key (no delete there)
	"d": {"delete", "remove", "stop watching", "empty", "delete check", "download", "cancel"},
	// clear
	"backspace": {"close all", "unselect all", "reset to default", "clear its queue", "clear all"},
	// the past: a provider's checks, the chapters read
	"alt+h": {"provider history", "read history", "settings history"},
	"space": {"toggle", "change", "on/off"},
	"tab":   {"next provider", "provider", "next", "level"},
	"n":     {"new login", "add"},
	"e":     {"edit", "API client"},
	// look for what's new: chapters on the provider (a watch), in the folders (the library),
	// the providers' code
	"u": {"check now", "scan", "run all", "update providers"},
	// the due ones: watches, a job's missing items
	"C": {"check due", "run missing"},
	"L": {"library manga", "library"},
	"W": {"its watch", "watches"},
	"X": {"move to a provider", "migrate"},
	// the past ones, a list: a watch's check runs, the log files
	"V": {"every check run", "every log file"},
}

// Keys are every Key* binding, the old ones (from before v5.14) first.
func Keys() (old, newer []key.Binding) {
	return []key.Binding{
		KeyInfo, KeyMetadata, KeyFullMetadata, KeyBindings, KeySearch, KeyLogIn, KeyLogOut, KeyNewLogin,
		KeyForget, KeyCloseAll, KeyToggle, KeyRead, KeyDownload, KeyFormat, KeyOpenURL,
		KeySelectAll, KeyUnselectAll, KeyVolumeNumber, KeyChapterNumber, KeyGroup, KeyDate, KeyOpenDir,
		KeyRetry, KeyCopy, KeyUp, KeyDown,
	}, []key.Binding{
		KeyLibrary, KeyWatches, KeyAccounts, KeyMigrate, KeyHealth, KeyWatch, KeyItsWatch, KeyLibraryManga,
		KeyMirrors, KeyCopyURL, KeyAccountLogIn, KeyAPIClient, KeyRefresh, KeyEdit, KeyAdd, KeyDelete,
		KeyRemove, KeyCancel, KeyCancelAll, KeyClearQueue, KeyClearQueues, KeyOrigin, KeyReset, KeyExpandAll, KeyChange, KeyOnOff, KeyScan, KeyScanIDs, KeyMerge, KeyMove, KeyTrash, KeyEmptyTrash,
		KeyUndo, KeyDuplicates, KeyBackups, KeyCheck, KeyCheckDue, KeyCheckProvider, KeyFillGaps, KeyPause, KeyHold,
		KeyPauseProvider, KeyStopWatching, KeyDeleteRun, KeyRelink, KeyLiveLog, KeyLiveChecks, KeyRuns,
		KeyProviderHistory, KeyNextProvider, KeyPickProvider, KeyNext, KeyGroupByProvider, KeyNeedsRelink,
		KeyNotInLibrary, KeyNextMatch, KeyPrevMatch, KeyLevel, KeyNarrow,
		KeyLogFiles, KeyPrevPeriod, KeyNextPeriod, KeyApplyFix, KeyNetwork, KeyDismiss, KeyShowDismissed,
		KeyRename, KeyChapterFiles, KeyFallback, KeyReadHistory, KeySettingsHistory, KeyClearAll, KeyByID, KeyRetitle, KeyUpgrade, KeyLookUpIDs, KeySetOrigin, KeyFill,
		KeyJobs, KeyRunAll, KeyRunMissing, KeyBeUser, KeyTracking, KeyMarkRead, KeyMarkUnread, KeyMarkReadUpTo, KeyContinue,
		KeyUpdateProviders,
	}
}

// plainKeys go with a screen key without making it a second key (enter is the screen's
// main action, the rest move): they aren't compared.
var plainKeys = []string{"enter", "esc", "up", "down", "left", "right", "home", "end", "pgup", "pgdown", "shift+tab"}

// screenKeys are the binding's keys but the plain ones.
func screenKeys(b key.Binding) []string {
	return slices.DeleteFunc(slices.Clone(b.Keys()), func(k string) bool { return slices.Contains(plainKeys, k) })
}

// KeyInconsistencies are the screen's bindings that aren't a Key* binding: another key for
// a Key* action ("library manga: l, not L"), another meaning for a Key* key ("m: merge, is
// metadata"), or a key no Key* binding has. For tests.
func KeyInconsistencies(screen help.KeyMap) []string {
	old, newer := Keys()
	all := append(old, newer...)
	var bad []string
	for _, b := range util.Bindings(screen) {
		keys := screenKeys(b)
		if len(keys) == 0 {
			continue
		}
		desc := b.Help().Desc
		if slices.ContainsFunc(all, func(k key.Binding) bool {
			return k.Help().Desc == desc && slices.Equal(screenKeys(k), keys)
		}) {
			continue
		}
		var problem string
		if i := slices.IndexFunc(all, func(k key.Binding) bool { return k.Help().Desc == desc }); i >= 0 {
			problem = desc + ": " + strings.Join(keys, "/") + ", not " + strings.Join(screenKeys(all[i]), "/")
		}
		for _, k := range keys {
			if problem != "" {
				break
			}
			if i := slices.IndexFunc(all, func(b key.Binding) bool { return slices.Contains(screenKeys(b), k) }); i >= 0 {
				problem = k + ": " + desc + ", is " + all[i].Help().Desc
			}
		}
		if problem == "" {
			problem = desc + ": " + strings.Join(keys, "/") + " isn't a base key"
		}
		bad = append(bad, problem)
	}
	return bad
}
