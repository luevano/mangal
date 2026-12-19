package core

import (
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/storage"
)

// The API's watches (MANGA-122 F9): core owns their JSON (client/watch's types).

// Watch is a watch on the API (watch.Watch).
type Watch struct {
	ID           int64     `json:"id"`
	Provider     string    `json:"provider"`
	MangaID      string    `json:"manga_id"`
	Title        string    `json:"title"`
	LibraryManga int64     `json:"library_manga,omitempty"`
	Enabled      bool      `json:"enabled"`
	Schedule     string    `json:"schedule,omitempty"`
	Gaps         bool      `json:"gaps"`
	From         *float32  `json:"from,omitempty"`
	Added        time.Time `json:"added"`
	LastChecked  time.Time `json:"last_checked,omitzero"`
	LastGapCheck time.Time `json:"last_gap_check,omitzero"`
	LastNew      *float32  `json:"last_new,omitempty"`
	LastNewAt    time.Time `json:"last_new_at,omitzero"`
	LastError    string    `json:"last_error,omitempty"`
	Resumed      time.Time `json:"resumed,omitzero"`
	Failures     int       `json:"failures,omitempty"`
	NeedsRelink  bool      `json:"needs_relink,omitempty"`
	RelinkReason string    `json:"relink_reason,omitempty"`
	// RelinkReasonCode and RelinkReasonArgs are RelinkReason as a code of the wording
	// dictionary, none for a reason without one.
	RelinkReasonCode string            `json:"relink_reason_code,omitempty"`
	RelinkReasonArgs map[string]string `json:"relink_reason_args,omitempty"`
	RelinkKind       string            `json:"relink_kind,omitempty"`
	// OwnHold is the watch's own hold, Hold the one in effect (its library manga's too).
	OwnHold          string            `json:"own_hold,omitempty"`
	Coverage         string            `json:"coverage,omitempty"`
	Retry            []float32         `json:"retry,omitempty"`
	Skip             []float32         `json:"skip,omitempty"`
	LastDownloaded   *float32          `json:"last_downloaded,omitempty"`
	NextCheck        time.Time         `json:"next_check"`
	NextScheduled    time.Time         `json:"next_scheduled"`
	NextGapCheck     time.Time         `json:"next_gap_check,omitzero"`
	ProviderMissing  bool              `json:"provider_missing,omitempty"`
	Bindings         []Binding         `json:"bindings,omitempty"`
	LibraryIssue     string            `json:"library_issue,omitempty"`
	LibraryIssueCode string            `json:"library_issue_code,omitempty"`
	LibraryIssueArgs map[string]string `json:"library_issue_args,omitempty"`
	LibraryElsewhere bool              `json:"library_elsewhere,omitempty"`
	LibraryNote      string            `json:"library_note,omitempty"`
	LibraryNoteCode  string            `json:"library_note_code,omitempty"`
	LibraryNoteArgs  map[string]string `json:"library_note_args,omitempty"`
	Status           string            `json:"status,omitempty"`
	Hold             string            `json:"hold,omitempty"`
	WaitingFor       string            `json:"waiting_for,omitempty"`
}

// WatchOf is the watch on the API.
func WatchOf(w watch.Watch) Watch {
	relink := watch.RelinkReasonMsg(w.RelinkReason)
	return Watch{RelinkReasonCode: relink.Code, RelinkReasonArgs: relink.Args,
		LibraryIssueCode: w.LibraryIssueCode, LibraryIssueArgs: w.LibraryIssueArgs, LibraryNoteCode: w.LibraryNoteCode, LibraryNoteArgs: w.LibraryNoteArgs, ID: w.ID, Provider: w.Provider, MangaID: w.MangaID, Title: w.Title, LibraryManga: w.LibraryManga, Enabled: w.Enabled,
		Schedule: w.Schedule, Gaps: w.Gaps, From: w.From, Added: w.Added, LastChecked: w.LastChecked, LastGapCheck: w.LastGapCheck,
		LastNew: w.LastNew, LastNewAt: w.LastNewAt, LastError: w.LastError, Resumed: w.Resumed, Failures: w.Failures,
		NeedsRelink: w.NeedsRelink, RelinkReason: w.RelinkReason, RelinkKind: w.RelinkKind, OwnHold: w.Watch.Hold, Coverage: w.Coverage,
		Retry: w.Retry, Skip: w.Skip, LastDownloaded: w.LastDownloaded, NextCheck: w.NextCheck, NextScheduled: w.NextScheduled,
		NextGapCheck: w.NextGapCheck, ProviderMissing: w.ProviderMissing,
		Bindings:     convertSlice(w.Bindings, bindingOf),
		LibraryIssue: w.LibraryIssue, LibraryElsewhere: w.LibraryElsewhere, LibraryNote: w.LibraryNote, Status: w.Status, Hold: w.Hold, WaitingFor: w.WaitingFor}
}

// WatchesOf are the watches on the API, never nil.
func WatchesOf(ws []watch.Watch) []Watch { return append([]Watch{}, convertSlice(ws, WatchOf)...) }

// Watch is the watch as client/watch has it.
func (w Watch) Watch() watch.Watch {
	out := watch.Watch{
		Watch: storage.Watch{ID: w.ID, Provider: w.Provider, MangaID: w.MangaID, Title: w.Title, LibraryManga: w.LibraryManga, Enabled: w.Enabled,
			Schedule: w.Schedule, Gaps: w.Gaps, From: w.From, Added: w.Added, LastChecked: w.LastChecked, LastGapCheck: w.LastGapCheck,
			LastNew: w.LastNew, LastNewAt: w.LastNewAt, LastError: w.LastError, Resumed: w.Resumed, Failures: w.Failures,
			NeedsRelink: w.NeedsRelink, RelinkReason: w.RelinkReason, RelinkKind: w.RelinkKind, Hold: w.OwnHold, Coverage: w.Coverage,
			Retry: w.Retry, Skip: w.Skip},
		LastDownloaded: w.LastDownloaded, NextCheck: w.NextCheck, NextScheduled: w.NextScheduled, NextGapCheck: w.NextGapCheck,
		ProviderMissing:  w.ProviderMissing,
		LibraryIssueCode: w.LibraryIssueCode, LibraryIssueArgs: w.LibraryIssueArgs, LibraryNoteCode: w.LibraryNoteCode, LibraryNoteArgs: w.LibraryNoteArgs,
		LibraryIssue: w.LibraryIssue, LibraryElsewhere: w.LibraryElsewhere, LibraryNote: w.LibraryNote, Status: w.Status, Hold: w.Hold, WaitingFor: w.WaitingFor}
	// the AniList id isn't on the API, its binding is
	out.SetBindings(StorageBindings(w.Bindings))
	return out
}

// Watches are the API's watches as client/watch has them (nil for nil).
func Watches(ws []Watch) []watch.Watch { return convertSlice(ws, Watch.Watch) }

// CheckReport is a watch check's report on the API (watch.Report): its run, and its
// results instead of the run's.
type CheckReport struct {
	ID          int64         `json:"id"`
	Kind        string        `json:"kind"`
	Started     time.Time     `json:"started"`
	Finished    time.Time     `json:"finished,omitzero"`
	Watches     int           `json:"watches"`
	NewChapters int           `json:"new_chapters"`
	Errors      int           `json:"errors"`
	DryRun      bool          `json:"dry_run,omitempty"`
	Results     []CheckResult `json:"results"`
	Busy        []string      `json:"busy,omitempty"`
}

// CheckResult is a watch's check in a CheckReport (watch.Result).
type CheckResult struct {
	WatchRun
	Gaps        bool      `json:"gaps,omitempty"`
	Unavailable int       `json:"unavailable,omitempty"`
	Failed      int       `json:"failed,omitempty"`
	Retry       []float32 `json:"retry,omitempty"`
	Relink      string    `json:"relink,omitempty"`
	Coverage    string    `json:"coverage,omitempty"`
	HeldBack    []float32 `json:"held_back,omitempty"`
}

// CheckReportOf is the report on the API.
func CheckReportOf(r watch.Report) CheckReport {
	return CheckReport{ID: r.ID, Kind: r.Kind, Started: r.Started, Finished: r.Finished, Watches: r.Watches, NewChapters: r.NewChapters,
		Errors: r.Errors, DryRun: r.DryRun, Busy: r.Busy,
		Results: convertSlice(r.Results, func(x watch.Result) CheckResult {
			return CheckResult{WatchRun: watchRunOf(x.WatchRun), Gaps: x.Gaps, Unavailable: x.Unavailable, Failed: x.Failed, Retry: x.Retry,
				Relink: x.Relink, Coverage: x.Coverage, HeldBack: x.HeldBack}
		})}
}

// Watch is the report as client/watch has it.
func (r CheckReport) Watch() watch.Report {
	return watch.Report{
		CheckRun: storage.CheckRun{ID: r.ID, Kind: r.Kind, Started: r.Started, Finished: r.Finished, Watches: r.Watches, NewChapters: r.NewChapters, Errors: r.Errors},
		DryRun:   r.DryRun, Busy: r.Busy,
		Results: convertSlice(r.Results, func(x CheckResult) watch.Result {
			return watch.Result{WatchRun: x.WatchRun.storage(), Gaps: x.Gaps, Unavailable: x.Unavailable, Failed: x.Failed, Retry: x.Retry,
				Relink: x.Relink, Coverage: x.Coverage, HeldBack: x.HeldBack}
		})}
}

// HoldResult is what a hold changed on the API (watch.HoldResult).
type HoldResult struct {
	Manga      int64        `json:"manga,omitempty"`
	Watches    []Watch      `json:"watches"`
	Check      *CheckReport `json:"check,omitempty"`
	CheckError string       `json:"check_error,omitempty"`
}

// HoldResultOf is the result on the API.
func HoldResultOf(r watch.HoldResult) HoldResult {
	out := HoldResult{Manga: r.Manga, Watches: convertSlice(r.Watches, WatchOf), CheckError: r.CheckError}
	if r.Check != nil {
		c := CheckReportOf(*r.Check)
		out.Check = &c
	}
	return out
}

// Watch is the result as client/watch has it.
func (r HoldResult) Watch() watch.HoldResult {
	out := watch.HoldResult{Manga: r.Manga, Watches: Watches(r.Watches), CheckError: r.CheckError}
	if r.Check != nil {
		c := r.Check.Watch()
		out.Check = &c
	}
	return out
}

// RemovedRun is a watch run taken off the history on the API (watch.RemovedRun).
type RemovedRun struct {
	Run             WatchRun `json:"run"`
	CheckRunRemoved bool     `json:"check_run_removed,omitempty"`
	Snapshot        string   `json:"snapshot,omitempty"`
}

// RemovedRunOf is the removal on the API.
func RemovedRunOf(r watch.RemovedRun) RemovedRun {
	return RemovedRun{Run: watchRunOf(r.Run), CheckRunRemoved: r.CheckRunRemoved, Snapshot: r.Snapshot}
}

// Watch is the removal as client/watch has it.
func (r RemovedRun) Watch() watch.RemovedRun {
	return watch.RemovedRun{Run: r.Run.storage(), CheckRunRemoved: r.CheckRunRemoved, Snapshot: r.Snapshot}
}

// ProviderStatus is a provider's lock on the API (watch.ProviderStatus): who holds it and
// what it's doing.
type ProviderStatus struct {
	Provider   string    `json:"provider"`
	Since      time.Time `json:"since"`
	PID        int       `json:"pid,omitempty"`
	Host       string    `json:"host,omitempty"`
	Run        int64     `json:"run,omitempty"`
	Watch      int64     `json:"watch,omitempty"`
	Title      string    `json:"title,omitempty"`
	WatchSince time.Time `json:"watch_since,omitzero"`
	Chapter    *float32  `json:"chapter,omitempty"`
	State      string    `json:"state,omitempty"`
}

// ProviderStatusesOf are the providers' locks on the API, never nil.
func ProviderStatusesOf(ps []watch.ProviderStatus) []ProviderStatus {
	return append([]ProviderStatus{}, convertSlice(ps, func(p watch.ProviderStatus) ProviderStatus { return ProviderStatus(p) })...)
}

// The API's watch requests: client/watch's, converted as they are.

// AddWatchRequest adds a watch (watch.AddRequest).
type AddWatchRequest struct {
	Offline   bool     `json:"offline,omitempty"`
	Title     string   `json:"title,omitempty"`
	Enabled   *bool    `json:"enabled,omitempty"`
	Provider  string   `json:"provider"`
	MangaID   string   `json:"manga_id,omitempty"`
	Query     string   `json:"query,omitempty"`
	Selector  string   `json:"selector,omitempty"`
	AnilistID int      `json:"anilist_id,omitempty"`
	From      *float32 `json:"from,omitempty"`
	Gaps      *bool    `json:"gaps,omitempty"`
	Schedule  string   `json:"schedule,omitempty"`
}

// PatchWatchRequest changes a watch (watch.PatchRequest).
type PatchWatchRequest struct {
	Enabled   *bool      `json:"enabled,omitempty"`
	Schedule  *string    `json:"schedule,omitempty"`
	Gaps      *bool      `json:"gaps,omitempty"`
	AnilistID *int       `json:"anilist_id,omitempty"`
	From      *float32   `json:"from,omitempty"`
	Skip      *[]float32 `json:"skip,omitempty"`
}

// RelinkRequest re-links a watch (watch.RelinkOptions).
type RelinkRequest struct {
	Provider  string `json:"provider,omitempty"`
	MangaID   string `json:"manga_id,omitempty"`
	Query     string `json:"query,omitempty"`
	Selector  string `json:"selector,omitempty"`
	AnilistID int    `json:"anilist_id,omitempty"`
}

// HoldRequest marks a watch or library manga (watch.HoldRequest).
type HoldRequest struct {
	Mark    string `json:"mark"`
	Reason  string `json:"reason,omitempty"`
	NoCheck bool   `json:"no_check,omitempty"`
}

// CheckRequest starts a watch check (watch.CheckRequest).
type CheckRequest struct {
	IDs    []int64 `json:"ids,omitempty"`
	Gaps   bool    `json:"gaps,omitempty"`
	Hold   bool    `json:"hold,omitempty"`
	DryRun bool    `json:"dry_run,omitempty"`
}

// CheckResponse is a started check (watch.CheckResponse).
type CheckResponse struct {
	Run  int64    `json:"run"`
	Busy []string `json:"busy,omitempty"`
}
