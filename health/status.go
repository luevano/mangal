package health

import (
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/storage"
)

// Status is how the server is doing: what the health page shows beside the findings, all
// from the databases and the file system (FlareSolverr's reachability aside). The
// status checks (A4-A8, W17) warn from its flags, set by whoever fills it in with its
// thresholds (the health.* settings).
type Status struct {
	Taken time.Time `json:"taken"`
	// Version is mangal's, Started when mangal serve started (zero without one).
	Version string    `json:"version"`
	Started time.Time `json:"started,omitzero"`

	// Disks are the file systems the library, the databases and the logs are on.
	Disks []Disk `json:"disks"`
	// Databases are the data and cache databases.
	Databases []Database `json:"databases"`
	// Logs, Trash, Backups (the databases' copies before a schema migration) and
	// Snapshots (before each library operation, what an undo restores) are folders,
	// Covers the files of the mangas' .covers/ (from the covers table, Oldest when the
	// oldest was added), Versions the chapters' versions not in use (in .versions/: their
	// recorded sizes, else their files').
	Logs      Folder `json:"logs"`
	Covers    Folder `json:"covers"`
	Versions  Folder `json:"versions"`
	Trash     Folder `json:"trash"`
	Backups   Folder `json:"backups"`
	Snapshots Folder `json:"snapshots"`
	// Days are the storage numbers recorded once a day, oldest first (the last 30 days);
	// GrowthWeek and GrowthMonth how much the library grew since the day recorded 7 and
	// 30 days ago (or the closest before), nil without one.
	Days        []storage.StorageDay `json:"days"`
	GrowthWeek  *int64               `json:"growth_week,omitempty"`
	GrowthMonth *int64               `json:"growth_month,omitempty"`

	Library   LibraryStatus    `json:"library"`
	Watches   WatchesStatus    `json:"watches"`
	Providers []ProviderStatus `json:"providers"`
	// Jobs is nil where there's no job queue (the CLI).
	Jobs *JobsStatus `json:"jobs,omitempty"`
	// Accounts are the trackers' saved logins, FlareSolverr whether it answers (nil when
	// it isn't used); only for admins.
	Accounts     []Account     `json:"accounts,omitempty"`
	FlareSolverr *FlareSolverr `json:"flaresolverr,omitempty"`

	// Errors are the parts that couldn't be read.
	Errors []string `json:"errors,omitempty"`
}

// StorageDayOf is the status' storage numbers as the day's record.
func StorageDayOf(s Status, day string) storage.StorageDay {
	d := storage.StorageDay{Day: day, Library: s.Library.Bytes, Logs: s.Logs.Bytes, Trash: s.Trash.Bytes, Backups: s.Backups.Bytes + s.Snapshots.Bytes, Covers: s.Covers.Bytes, Versions: s.Versions.Bytes}
	for _, db := range s.Databases {
		switch db.Name {
		case "data":
			d.Data = db.Size + db.WAL
		case "cache":
			d.Cache = db.Size + db.WAL
		}
	}
	return d
}

// StoragePiece is a part of the storage: its name, the dictionary's code for it and its
// bytes.
type StoragePiece struct {
	Name  string `json:"name"`
	Code  string `json:"code"`
	Bytes int64  `json:"bytes"`
}

// Storage are the parts of the storage, in a fixed order (the web's bar colours follow
// it): the library's chapters in use, their other versions, the covers, the databases
// (with their WALs), the logs, the trash, the backups with the undo snapshots (as the
// daily record has them).
func (s Status) Storage() []StoragePiece {
	d := StorageDayOf(s, "")
	out := make([]StoragePiece, 0, 8)
	for _, p := range []struct {
		name  string
		bytes int64
	}{{"library", d.Library}, {"versions", d.Versions}, {"covers", d.Covers}, {"data", d.Data}, {"cache", d.Cache},
		{"logs", d.Logs}, {"trash", d.Trash}, {"backups", d.Backups}} {
		out = append(out, StoragePiece{Name: p.name, Code: "health.storage." + p.name, Bytes: p.bytes})
	}
	return out
}

// Disk is a file system and what's on it.
type Disk struct {
	// Uses are what's on it: library, data, cache, logs.
	Uses []string `json:"uses"`
	// Mount is where it's mounted, "" when unknown (or not an admin's to see).
	Mount string `json:"mount,omitempty"`
	Total int64  `json:"total"`
	Free  int64  `json:"free"`
	// Low is free space under the health.disk_free_* settings (A4).
	Low bool `json:"low,omitempty"`
}

// Database is a database file.
type Database struct {
	// Name is data or cache.
	Name string `json:"name"`
	Size int64  `json:"size"`
	// WAL is its write-ahead log's size, Backlog what a checkpoint couldn't write back.
	WAL     int64 `json:"wal"`
	Backlog int64 `json:"backlog"`
	// Stuck is a backlog over health.wal_max (A5).
	Stuck bool `json:"stuck,omitempty"`
}

// Folder is a folder's files.
type Folder struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
	// Oldest is its oldest file's time, zero when empty.
	Oldest time.Time `json:"oldest,omitzero"`
}

// LibraryStatus are the library's numbers.
type LibraryStatus struct {
	Mangas   int `json:"mangas"`
	Chapters int `json:"chapters"`
	// Added are the mangas added before any download, their folder still to be made.
	Added int `json:"added"`
	// Files are the recorded chapter files, Bytes their size.
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
	// NoMetadata are the mangas without any metadata id.
	NoMetadata int `json:"no_metadata"`
	// Unapproved are the automatic matches nobody approved, by score in whole percents.
	Unapproved map[int]int `json:"unapproved,omitempty"`
}

// WatchesStatus are the watches by state and their checks.
type WatchesStatus struct {
	Total int `json:"total"`
	// Active are checked on schedule, Paused turned off, Held on hold, Failing failed
	// their last check, Relink need a re-link or another provider.
	Active  int `json:"active"`
	Paused  int `json:"paused"`
	Held    int `json:"held"`
	Failing int `json:"failing"`
	Relink  int `json:"relink"`
	// LastRun is the last check run, nil before the first.
	LastRun *Run `json:"last_run,omitempty"`
	// NextCheck is when the next scheduled check is due, zero when none is.
	NextCheck time.Time `json:"next_check,omitzero"`
	// Overdue are the active watches not checked for two ticks of their schedule (W17).
	Overdue []OverdueWatch `json:"overdue,omitempty"`
}

// Run is a check run.
type Run struct {
	ID       int64     `json:"id"`
	Kind     string    `json:"kind"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`
	Watches  int       `json:"watches"`
	Errors   int       `json:"errors"`
}

// OverdueWatch is a watch whose check is overdue.
type OverdueWatch struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Provider string `json:"provider"`
	// Due is when it was due.
	Due time.Time `json:"due"`
}

// ProviderStatus is how a provider's watch checks went in the last day and week.
type ProviderStatus struct {
	Provider string         `json:"provider"`
	Day      ProviderCounts `json:"day"`
	Week     ProviderCounts `json:"week"`
	// Failing is a day's error rate over health.provider_error_rate (A6).
	Failing bool `json:"failing,omitempty"`
}

// ProviderCounts are watch checks and how many failed: Errors all of them, of which
// RateLimited, Challenged (Cloudflare) and Down (the site didn't answer or is in
// maintenance), the rest failed otherwise.
type ProviderCounts struct {
	Checks      int `json:"checks"`
	Errors      int `json:"errors"`
	RateLimited int `json:"rate_limited"`
	Challenged  int `json:"challenged"`
	Down        int `json:"down"`
}

// Kinds of a failed check (ErrorKind).
const (
	ErrorRateLimited = "rate-limited"
	ErrorChallenged  = "challenged"
	ErrorDown        = "down"
	ErrorFailed      = "failed"
)

// ErrorKind tells a check's error apart by its message (the runs keep only that).
func ErrorKind(msg string) string {
	m := strings.ToLower(msg)
	has := func(parts ...string) bool {
		return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(m, p) })
	}
	switch {
	case has("429", "too many requests", "rate limit"):
		return ErrorRateLimited
	case has("challenge", "cloudflare"):
		return ErrorChallenged
	case has("maintenance", "connection refused", "no such host", "timeout", "deadline exceeded", "connection reset",
		"502 ", "503 ", "504 ", "520 ", "521 ", "522 ", "523 ", "524 ", "bad gateway", "service unavailable", "gateway timeout"):
		return ErrorDown
	}
	return ErrorFailed
}

// Add counts a check, failed with msg unless ok.
func (c *ProviderCounts) Add(ok bool, msg string) {
	c.Checks++
	if ok {
		return
	}
	c.Errors++
	switch ErrorKind(msg) {
	case ErrorRateLimited:
		c.RateLimited++
	case ErrorChallenged:
		c.Challenged++
	case ErrorDown:
		c.Down++
	}
}

// JobsStatus are the job queue's jobs by state.
type JobsStatus struct {
	Queued  int `json:"queued"`
	Running int `json:"running"`
	Failed  int `json:"failed"`
	// OldestQueued is when the job queued longest was added, zero without one.
	OldestQueued time.Time `json:"oldest_queued,omitzero"`
	// Stuck is a job queued for longer than health.job_stuck (A7).
	Stuck bool `json:"stuck,omitempty"`
}

// Account is a tracker's saved login.
type Account struct {
	// Service is AniList, Kitsu, MyAnimeList or MangaUpdates.
	Service string    `json:"service"`
	User    string    `json:"user"`
	Expires time.Time `json:"expires,omitzero"`
	Expired bool      `json:"expired,omitempty"`
}

// FlareSolverr is whether FlareSolverr answers.
type FlareSolverr struct {
	Reachable bool   `json:"reachable"`
	Error     string `json:"error,omitempty"`
}

// A4: disks short of free space.
func checkDisks(s *snapshot) []Finding {
	var out []Finding
	for _, d := range s.status.Disks {
		if !d.Low {
			continue
		}
		uses := strings.Join(d.Uses, ",")
		holds := []i18n.Msg{{Code: "health.detail.disk_holds", Args: map[string]string{"uses": strings.Join(d.Uses, ", ")}}}
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "disk", Name: uses},
			MessageCode: "health.message.disk_free", MessageArgs: map[string]string{"free": humanize.Bytes(uint64(d.Free)), "total": humanize.Bytes(uint64(d.Total)), "percent": percentOf(d.Free, d.Total)},
			Details: i18n.Strings(holds), DetailCodes: holds,
			Fix: Fix{NoteCode: "health.note.disk_low",
				Steps: []Action{{Kind: ActionTrash}}}})
	}
	return out
}

func percentOf(n, total int64) string {
	if total <= 0 {
		return "?"
	}
	return fmt.Sprintf("%.0f%%", float64(n)*100/float64(total))
}

// A5: a database whose write-ahead log isn't written back.
func checkWAL(s *snapshot) []Finding {
	var out []Finding
	for _, db := range s.status.Databases {
		if !db.Stuck {
			continue
		}
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "database", Name: db.Name},
			MessageCode: "health.message.wal", MessageArgs: map[string]string{"backlog": humanize.Bytes(uint64(db.Backlog)), "size": humanize.Bytes(uint64(db.WAL))},
			Fix: Fix{NoteCode: "health.note.wal_stuck"}})
	}
	return out
}

// A6: providers whose watch checks fail too often.
func checkProviderErrors(s *snapshot) []Finding {
	var out []Finding
	for _, p := range s.status.Providers {
		if !p.Failing {
			continue
		}
		c := p.Day
		var kinds []string
		for _, k := range []struct {
			n    int
			what string
		}{{c.RateLimited, "rate-limited"}, {c.Challenged, "challenged"}, {c.Down, "site down"}, {c.Errors - c.RateLimited - c.Challenged - c.Down, "failed"}} {
			if k.n != 0 {
				kinds = append(kinds, fmt.Sprintf("%d %s", k.n, k.what))
			}
		}
		out = append(out, Finding{Severity: Warning, Subject: Subject{Kind: "provider", Name: p.Provider},
			MessageCode: "health.message.provider_errors", MessageArgs: map[string]string{"errors": strconv.Itoa(c.Errors), "n": strconv.Itoa(c.Checks), "kinds": strings.Join(kinds, ", ")},
			Fix: Fix{Steps: []Action{{Kind: ActionLog, Provider: p.Provider}},
				NoteCode: "health.note.provider_errors_limit"}})
	}
	return out
}

// A7: jobs queued for too long.
func checkJobs(s *snapshot) []Finding {
	j := s.status.Jobs
	if j == nil || !j.Stuck {
		return nil
	}
	return []Finding{{Severity: Warning, Subject: Subject{Kind: "jobs", Name: "jobs"},
		MessageCode: "health.message.jobs_queued", MessageArgs: map[string]string{"n": strconv.Itoa(j.Queued), "since": j.OldestQueued.Format(time.DateTime)},
		Fix: Fix{NoteCode: "health.note.job_stuck"}}}
}

// A8: FlareSolverr doesn't answer.
func checkFlareSolverr(s *snapshot) []Finding {
	f := s.status.FlareSolverr
	if f == nil || f.Reachable {
		return nil
	}
	return []Finding{{Severity: Warning, Subject: Subject{Kind: "account", Name: "FlareSolverr"},
		MessageCode: "health.message.flaresolverr", MessageArgs: map[string]string{"error": f.Error},
		Fix: Fix{Steps: []Action{{Kind: ActionConfigSet, Key: "providers.headless.flaresolverr_url"}},
			NoteCode: "health.note.flaresolverr_down"}}}
}

// W17: active watches not checked for two ticks of their schedule.
func checkOverdue(s *snapshot) []Finding {
	var items []Finding
	for _, w := range s.status.Watches.Overdue {
		items = append(items, Finding{Check: "W17", Category: Watches, Severity: Warning,
			Subject:     Subject{Kind: "watch", ID: w.ID, Name: w.Title},
			MessageCode: "health.message.overdue_watch", MessageArgs: map[string]string{"since": w.Due.Format(time.DateTime)},
			Fix: Fix{Steps: []Action{{Kind: ActionCheck, Watch: w.ID}}}})
	}
	if len(items) == 0 {
		return nil
	}
	return []Finding{{Severity: Warning, Subject: Subject{Kind: "library", Name: "library"},
		MessageCode: "health.message.overdue", MessageArgs: map[string]string{"n": strconv.Itoa(len(items))},
		Fix: Fix{Steps: []Action{{Kind: ActionFindings, Checks: []string{"W17"}}},
			NoteCode: "health.note.serve_running"},
		Items: items}}
}
