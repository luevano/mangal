package display

import (
	"fmt"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// Describe is the line of a watch's check, like the old batch script's: "Checking for new
// chapters [65-] for X from mango-mangaplus... downloaded 5 (65 → 70)".
func Describe(r watch.Result, dryRun bool) string {
	if r.Status == storage.StatusSkipped {
		return fmt.Sprintf("%s from %s... %s", r.Title, r.Provider, watch.Outcome(r, dryRun))
	}
	what := "Downloading all chapters"
	if r.From != nil {
		what = fmt.Sprintf("Checking for new chapters [%s-]", stringutil.FormatFloat32(*r.From))
	}
	if r.Gaps {
		what += " and gaps"
	}
	return fmt.Sprintf("%s for %s from %s... %s", what, r.Title, r.Provider, watch.Outcome(r, dryRun))
}

// FormatTime is t in local time, "never" for none.
func FormatTime(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return Time(t).Format("2006-01-02 15:04")
}

// HoldLabel is a hold mark for people (library.HoldLabel), "needs a new provider" for
// watch.MarkProvider.
func HoldLabel(hold string) string {
	if hold == watch.MarkProvider {
		return "needs a new provider"
	}
	return library.HoldLabel(hold)
}

// NextLabel is when the watch is checked next, for people: its hold and re-link (both
// when both apply), paused, provider missing, its library hold, due, or in how long
// (backing off after backoff failures in a row, 0 for never).
func NextLabel(w watch.Watch, now time.Time, backoff int) string {
	var marks []string
	if w.Hold != "" {
		marks = append(marks, HoldLabel(w.Hold))
	}
	if w.NeedsRelink {
		marks = append(marks, w.RelinkLabel())
	}
	switch {
	case len(marks) != 0:
		return strings.Join(marks, ", ")
	case !w.Enabled && w.ProviderMissing:
		return "paused, provider missing"
	case !w.Enabled:
		return "paused"
	case w.WaitingFor != "":
		return "paused, waiting for " + w.WaitingFor
	case w.ProviderMissing:
		return "provider missing"
	case w.LibraryHold() == watch.LibraryMoved:
		return "not in library: move it"
	case w.LibraryHold() == watch.LibraryMissing:
		return "not in library: scan the library"
	case !w.NextScheduled.After(now):
		return "due"
	}
	next := FormatNext(w.NextScheduled, now)
	if backoff > 0 && w.Failures >= backoff {
		next += " (backing off)"
	}
	return next
}

// FormatNext is when a check is due, for people: "due" once it's past, else how long
// until then and the wall-clock time (in now's location): "in 2h (16:00)", "in 9h
// (tomorrow 04:00)", "in 3d (Wed 04:00)", "in 12d (Oct 23 04:00)".
func FormatNext(next, now time.Time) string {
	if next.IsZero() {
		return "never"
	}
	if !next.After(now) {
		return "due"
	}
	return fmt.Sprintf("in %s (%s)", ShortDuration(next.Sub(now)), WallClock(next, now))
}

// WallClock is t as a time of day, with the day when it isn't now's: 16:00, tomorrow
// 04:00, Wed 04:00 (within a week), Oct 23 04:00, Jan 2 2027 04:00 (another year).
func WallClock(t, now time.Time) string {
	t = t.In(now.Location())
	clock := t.Format("15:04")
	y, m, d := t.Date()
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	days := int(time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Sub(today).Round(time.Hour) / (24 * time.Hour))
	switch {
	case days == 0:
		return clock
	case days == 1:
		return "tomorrow " + clock
	case days > 1 && days < 7:
		return t.Format("Mon ") + clock
	case y == ny:
		return t.Format("Jan 2 ") + clock
	}
	return t.Format("Jan 2 2006 ") + clock
}

// ShortDuration is d in its largest unit, rounded down: 40s, 45m, 2h, 3d (from 48h).
func ShortDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}
