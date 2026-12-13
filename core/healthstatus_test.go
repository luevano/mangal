package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

func TestHealthStatus(t *testing.T) {
	c, root := testCore(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	c.env.Now = func() time.Time { return now }
	c.env.LogDir = func() string { return "" }
	addManga(t, c, "Dandadan", "p", "1", "Dandadan", 1, 2)
	trash := filepath.Join(root, library.TrashDir, "batch")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trash, "x.cbz"), make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	days := c.env.Storage.StorageDays()
	if err := days.Record(storage.StorageDay{Day: "2026-12-05", Library: -50}); err != nil {
		t.Fatal(err)
	}

	s, err := c.HealthStatus(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Errors) != 0 {
		t.Fatalf("errors: %v", s.Errors)
	}
	if s.Library.Mangas != 1 || s.Library.Chapters != 2 || s.Trash.Count != 1 || s.Trash.Bytes != 100 {
		t.Errorf("library %+v, trash %+v", s.Library, s.Trash)
	}
	if len(s.Disks) == 0 || s.Disks[0].Uses[0] != "library" || len(s.Databases) != 2 {
		t.Errorf("disks %+v, databases %+v", s.Disks, s.Databases)
	}
	if s.GrowthWeek == nil || *s.GrowthWeek != s.Library.Bytes+50 || s.GrowthMonth != nil {
		t.Errorf("growth %v %v", s.GrowthWeek, s.GrowthMonth)
	}
	if ok, err := days.Has("2026-12-13"); err != nil || !ok || len(s.Days) != 2 {
		t.Errorf("today not recorded: %v %v, days %+v", ok, err, s.Days)
	}
}

func TestProviderStatuses(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	var outcomes []storage.RunOutcome
	add := func(provider, status, msg string, ago time.Duration) {
		outcomes = append(outcomes, storage.RunOutcome{Provider: provider, Status: status, Error: msg, Started: now.Add(-ago)})
	}
	add("a", storage.StatusError, "429 too many requests", time.Hour)
	add("a", storage.StatusError, "no such host", time.Hour)
	add("a", storage.StatusNone, "", time.Hour)
	add("a", storage.StatusError, "x", 3*24*time.Hour)
	add("a", storage.StatusSkipped, "", time.Hour)
	add("b", storage.StatusError, "x", time.Hour)
	got := providerStatuses(outcomes, now, 50)
	if len(got) != 2 || got[0].Provider != "a" || !got[0].Failing || got[1].Failing {
		t.Fatalf("%+v", got)
	}
	if d, w := got[0].Day, got[0].Week; d.Checks != 3 || d.Errors != 2 || d.RateLimited != 1 || d.Down != 1 || w.Checks != 4 || w.Errors != 3 {
		t.Errorf("a: day %+v, week %+v", d, w)
	}

	j := jobsStatus([]jobs.Job{{Status: jobs.Queued, Added: now.Add(-2 * time.Hour)}, {Status: jobs.Running}, {Status: jobs.Failed}}, now, "1h")
	if j.Queued != 1 || j.Running != 1 || j.Failed != 1 || !j.Stuck {
		t.Errorf("jobs %+v", j)
	}
}
