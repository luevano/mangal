package health

import (
	"context"
	"testing"
	"time"
)

func TestStatusChecks(t *testing.T) {
	due := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	s := Status{
		Disks:        []Disk{{Uses: []string{"library"}, Total: 1000, Free: 50, Low: true}, {Uses: []string{"data", "cache"}, Total: 1000, Free: 900}},
		Databases:    []Database{{Name: "data", WAL: 900, Backlog: 800, Stuck: true}, {Name: "cache"}},
		Providers:    []ProviderStatus{{Provider: "mango-mangadex", Day: ProviderCounts{Checks: 4, Errors: 3, RateLimited: 1, Down: 1}, Failing: true}, {Provider: "ok"}},
		Jobs:         &JobsStatus{Queued: 2, OldestQueued: due, Stuck: true},
		Watches:      WatchesStatus{Overdue: []OverdueWatch{{ID: 4, Title: "Dandadan", Provider: "mango-mangadex", Due: due}}},
		FlareSolverr: &FlareSolverr{Error: "connection refused"},
	}
	c := Checker{Status: func(context.Context) (Status, error) { return s, nil }}
	report, err := c.Run(context.Background(), Options{Only: []string{"A4", "A5", "A6", "A7", "A8", "W17"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Errors) != 0 {
		t.Fatalf("errors: %v", report.Errors)
	}
	want := map[string]string{
		"W17/library":                "1 watch not checked for two ticks of their schedule",
		"A4/disk/library":            "50 B free of 1.0 kB (5%)",
		"A5/database/data":           "its write-ahead log holds 800 B that can't be written back (the file is 900 B)",
		"A6/provider/mango-mangadex": "3 of 4 watch checks failed in the last 24 hours (1 rate-limited, 1 site down, 1 failed)",
		"A7/jobs":                    "2 jobs queued, the oldest since 2026-12-12 08:00:00",
		"A8/account/FlareSolverr":    "FlareSolverr doesn't answer: connection refused",
	}
	if len(report.Findings) != len(want) {
		t.Fatalf("findings: %+v", report.Findings)
	}
	for _, f := range report.Findings {
		if want[f.Key] != f.Message {
			t.Errorf("%s: %q, want %q", f.Key, f.Message, want[f.Key])
		}
	}
	if items := report.Findings[0].Items; len(items) != 1 || items[0].Key != "W17/watch/4" {
		t.Errorf("W17 items: %+v", items)
	}

	// without the status hook the checks have nothing to say
	report, err = Checker{}.Run(context.Background(), Options{Only: []string{"A4", "W17"}})
	if err != nil || len(report.Findings) != 0 || len(report.Errors) != 0 {
		t.Fatalf("no status: %+v, %v", report, err)
	}
}

func TestErrorKind(t *testing.T) {
	for msg, want := range map[string]string{
		`get manga "1": 429 too many requests (retry after 1s)`:                        ErrorRateLimited,
		`get manga "1": cloudflare challenge, enable FlareSolverr`:                     ErrorChallenged,
		`get manga "100330": mangoplus: GET /title_detailV3: error action MAINTENANCE`: ErrorDown,
		`dial tcp: lookup x: no such host`:                                             ErrorDown,
		`get manga "x": series "x": no series in the response`:                         ErrorFailed,
	} {
		if got := ErrorKind(msg); got != want {
			t.Errorf("%q: %s, want %s", msg, got, want)
		}
	}
}
