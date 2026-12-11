package display

import (
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/storage"
)

func TestCheckLines(t *testing.T) {
	r := watch.Result{Title: "Dandadan", Provider: "mango-mangaplus", From: new(float32(65)), Status: storage.StatusNew,
		Chapters: []storage.RunChapter{{Number: 65.5}, {Number: 66}, {Number: 70}}}
	line := Describe(r, false)
	if line != "Checking for new chapters [65-] for Dandadan from mango-mangaplus... downloaded 3 (65 → 70)" {
		t.Errorf("got %q", line)
	}
	if got := watch.Outcome(r, true); got != "would download 3 (65.5, 66, 70)" {
		t.Errorf("dry run %q", got)
	}
	r.From, r.Gaps = nil, true
	if got := Describe(r, false); !strings.HasPrefix(got, "Downloading all chapters and gaps for Dandadan") {
		t.Errorf("first %q", got)
	}
	gaps := watch.Result{Gaps: true, Title: "OPM", Provider: "p", From: new(float32(241)), Status: storage.StatusNew,
		Chapters: []storage.RunChapter{{Number: 233}, {Number: 234}}}
	if got := watch.Outcome(gaps, false); got != "downloaded 2 (233 → 234)" {
		t.Errorf("gaps %q", got)
	}
	none := watch.Result{Status: storage.StatusNone, Unavailable: 2}
	if got := watch.Outcome(none, false); got != "no new chapters, 2 unavailable" {
		t.Errorf("none %q", got)
	}
	failed := watch.Result{Status: storage.StatusError, Error: "site down"}
	if got := watch.Outcome(failed, false); got != "ERROR site down" {
		t.Errorf("error %q", got)
	}
}

func TestFormatNext(t *testing.T) {
	now := time.Date(2026, 10, 11, 13, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		next time.Time
		want string
	}{
		{time.Time{}, "never"},
		{now, "due"},
		{now.Add(-time.Hour), "due"},
		{time.Date(2026, 10, 11, 16, 0, 0, 0, time.UTC), "in 2h (16:00)"},
		{time.Date(2026, 10, 11, 13, 30, 40, 0, time.UTC), "in 40s (13:30)"},
		{time.Date(2026, 10, 12, 4, 0, 0, 0, time.UTC), "in 14h (tomorrow 04:00)"},
		{time.Date(2026, 10, 14, 4, 0, 0, 0, time.UTC), "in 2d (Wed 04:00)"},
		{time.Date(2026, 10, 23, 4, 0, 0, 0, time.UTC), "in 11d (Oct 23 04:00)"},
		{time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC), "in 82d (Jan 2 2027 04:00)"},
	} {
		if got := FormatNext(c.next, now); got != c.want {
			t.Errorf("FormatNext(%s) = %q, want %q", c.next, got, c.want)
		}
	}
}

func TestDescribeSkipped(t *testing.T) {
	r := watch.Result{Title: "M", Provider: "p", Status: storage.StatusSkipped, Error: "provider busy"}
	if got := Describe(r, false); got != "M from p... skipped (provider busy)" {
		t.Errorf("got %q", got)
	}
}

func TestNextLabel(t *testing.T) {
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	later := now.Add(5 * time.Hour)
	for _, tc := range []struct {
		w    watch.Watch
		want string
	}{
		{watch.Watch{Enabled: true, NextScheduled: later}, "in 5h (17:00)"},
		{watch.Watch{Enabled: true, Failures: 3, NextScheduled: later}, "in 5h (17:00) (backing off)"},
		{watch.Watch{Enabled: true, NextScheduled: now}, "due"},
		{watch.Watch{Watch: storage.Watch{}, NextScheduled: later}, "paused"},
		{watch.Watch{Enabled: true, Hold: storage.HoldHiatus}, "on hold: hiatus"},
		{watch.Watch{Enabled: true, NeedsRelink: true, Hold: storage.HoldEnded}, "on hold: ended, " + (watch.Watch{NeedsRelink: true}).RelinkLabel()},
	} {
		if got := NextLabel(tc.w, now, 3); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.w.Watch, got, tc.want)
		}
	}
}
