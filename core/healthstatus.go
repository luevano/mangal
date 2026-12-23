package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/client/mangaupdates"
	"github.com/luevano/mangal/v5/client/myanimelist"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/meta"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/disk"
	"github.com/spf13/afero"
)

// statusDays is how many recorded days the status has.
const statusDays = 30

// SetJobs are the jobs the health status counts (mangal serve's queue).
func (c *Core) SetJobs(m *jobs.Manager) { c.jobs.Store(m) }

// HealthStatus is how the server is doing (health.Status), the flags set from the
// health.* settings: the databases, files and jobs here, the watches of m. It records
// today's storage numbers when they aren't yet.
func (c *Core) HealthStatus(ctx context.Context, m watch.Manager) (health.Status, error) {
	now := c.env.Now()
	s := health.Status{Taken: now, Version: meta.Version}
	fail := func(what string, err error) {
		s.Errors = append(s.Errors, fmt.Sprintf("%s: %s", what, err))
	}

	s.Disks = c.disks(fail)
	for _, db := range []struct {
		name string
		db   *storage.DB
	}{{"data", c.env.Storage.Data}, {"cache", c.env.Storage.Cache}} {
		d := health.Database{Name: db.name}
		if info, err := os.Stat(db.db.Path); err == nil {
			d.Size = info.Size()
		}
		var err error
		if d.WAL, d.Backlog, err = db.db.WAL(); err != nil {
			fail(db.name+" database", err)
		}
		if limit := config.Health.WALMax.Get(); limit > 0 && d.Backlog > limit {
			d.Stuck = true
		}
		s.Databases = append(s.Databases, d)
	}
	var err error
	if s.Logs, err = folderOf(afero.NewOsFs(), c.env.LogDir(), nil); err != nil {
		fail("logs", err)
	}
	if s.Trash, err = folderOf(c.env.FS, filepath.Join(c.env.Root(), library.TrashDir), nil); err != nil {
		fail("trash", err)
	}
	schema := func(name string) bool { return strings.Contains(name, "-schema") }
	if s.Backups, err = folderOf(afero.NewOsFs(), c.ops.backupsDir(), schema); err != nil {
		fail("backups", err)
	}
	if s.Snapshots, err = folderOf(afero.NewOsFs(), c.ops.backupsDir(), func(name string) bool { return !schema(name) }); err != nil {
		fail("snapshots", err)
	}

	stats, err := c.env.Storage.Library().Stats()
	if err != nil {
		fail("library", err)
	}
	s.Library = health.LibraryStatus{Mangas: stats.Mangas, Chapters: stats.Chapters, Added: stats.Added, Files: stats.Files, Bytes: stats.Bytes,
		NoMetadata: stats.NoMetadata, Unapproved: stats.Unapproved}
	s.Covers = health.Folder{Count: stats.Covers, Bytes: stats.CoverBytes, Oldest: stats.CoversOldest}
	s.Versions = health.Folder{Count: stats.VersionFiles}
	if mangas, err := c.env.Storage.Library().Mangas(); err != nil {
		fail("versions", err)
	} else {
		for _, m := range mangas {
			c.statVersions(&m)
			s.Versions.Bytes += m.SizeWithVersions - m.Size
		}
	}
	c.storageDays(&s, now, fail)

	if m != nil {
		c.watchesStatus(ctx, &s, m, now, fail)
	}
	if outcomes, err := c.env.Storage.Watches().Outcomes(now.Add(-7 * 24 * time.Hour)); err != nil {
		fail("watch checks", err)
	} else {
		s.Providers = providerStatuses(outcomes, now, config.Health.ProviderErrorRate.Get())
	}
	if jm := c.jobs.Load(); jm != nil {
		s.Jobs = jobsStatus(jm.Jobs(), now, config.Health.JobStuck.Get())
	}
	s.Accounts = trackerAccounts()
	if config.Providers.Headless.UseFlaresolverr.Get() {
		s.FlareSolverr = flareSolverr(ctx, config.Providers.Headless.FlaresolverrURL.Get())
	}
	return s, ctx.Err()
}

// disks are the file systems of the library, the databases and the logs.
func (c *Core) disks(fail func(string, error)) []health.Disk {
	minPercent, minFree := int64(config.Health.DiskFreePercent.Get()), config.Health.DiskFreeMin.Get()
	var out []health.Disk
	index := map[string]int{}
	for _, use := range []struct{ name, path string }{
		{"library", c.env.Root()}, {"data", filepath.Dir(c.env.Storage.Data.Path)},
		{"cache", filepath.Dir(c.env.Storage.Cache.Path)}, {"logs", c.env.LogDir()},
	} {
		if use.path == "" || use.path == "." {
			continue
		}
		u, err := disk.Of(use.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			fail(use.name+" disk", err)
			continue
		}
		if i, ok := index[u.ID]; ok {
			out[i].Uses = append(out[i].Uses, use.name)
			continue
		}
		index[u.ID] = len(out)
		low := minFree > 0 && u.Free < minFree || minPercent > 0 && u.Total > 0 && u.Free*100 < u.Total*minPercent
		out = append(out, health.Disk{Uses: []string{use.name}, Mount: u.Mount, Total: u.Total, Free: u.Free, Low: low})
	}
	return out
}

// folderOf is the files under dir (those whose names keep picks, every one when nil).
func folderOf(fsys afero.Fs, dir string, keep func(string) bool) (health.Folder, error) {
	var f health.Folder
	if dir == "" {
		return f, nil
	}
	err := afero.Walk(fsys, dir, func(_ string, info fs.FileInfo, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return err
		case info.IsDir() || keep != nil && !keep(info.Name()):
			return nil
		}
		f.Count++
		f.Bytes += info.Size()
		if f.Oldest.IsZero() || info.ModTime().Before(f.Oldest) {
			f.Oldest = info.ModTime()
		}
		return nil
	})
	return f, err
}

// storageDays records today's numbers when they aren't yet, and sets the days recorded
// and the library's growth.
func (c *Core) storageDays(s *health.Status, now time.Time, fail func(string, error)) {
	days := c.env.Storage.StorageDays()
	today := health.StorageDayOf(*s, storage.DayOf(now))
	if ok, err := days.Has(today.Day); err != nil {
		fail("storage days", err)
	} else if !ok {
		if err := days.Record(today); err != nil {
			fail("storage days", err)
		}
	}
	all, err := days.Since(storage.DayOf(now.AddDate(0, 0, -statusDays)))
	if err != nil {
		fail("storage days", err)
		return
	}
	s.Days = all
	growth := func(back int) *int64 {
		before := storage.DayOf(now.AddDate(0, 0, -back))
		// the closest day recorded on or before it
		i := slices.IndexFunc(all, func(d storage.StorageDay) bool { return d.Day > before }) - 1
		if i == -2 {
			i = len(all) - 1
		}
		if i < 0 || all[i].Day == today.Day {
			return nil
		}
		g := s.Library.Bytes - all[i].Library
		return &g
	}
	s.GrowthWeek, s.GrowthMonth = growth(7), growth(statusDays)
}

// RecordStorage records today's storage numbers when they aren't yet (mangal serve, once
// a day).
func (c *Core) RecordStorage(ctx context.Context) error {
	day := storage.DayOf(c.env.Now())
	ok, err := c.env.Storage.StorageDays().Has(day)
	if err != nil || ok {
		return err
	}
	s, err := c.HealthStatus(ctx, nil)
	if err != nil {
		return err
	}
	if len(s.Errors) != 0 {
		return errors.New(strings.Join(s.Errors, "; "))
	}
	return nil
}

func (c *Core) watchesStatus(ctx context.Context, s *health.Status, m watch.Manager, now time.Time, fail func(string, error)) {
	list, err := m.List(ctx)
	if err != nil {
		fail("watches", err)
		return
	}
	svc := watch.Service{Options: watch.ConfigOptions()}
	w := &s.Watches
	w.Total = len(list)
	for _, x := range list {
		switch {
		case x.NeedsRelink:
			w.Relink++
		case x.Hold != "":
			w.Held++
		case !x.Enabled, x.WaitingFor != "":
			w.Paused++
		case x.Scheduled():
			w.Active++
		}
		if x.Failures > 0 {
			w.Failing++
		}
		if !x.Scheduled() {
			continue
		}
		if w.NextCheck.IsZero() || x.NextScheduled.Before(w.NextCheck) {
			w.NextCheck = x.NextScheduled
		}
		if due := x.NextCheck; !due.IsZero() {
			// two ticks since the last check went by: the one it was due at and the next
			// (with its provider's jitter and a check's time)
			if next := svc.Schedule(x.Watch).Next(due); !next.IsZero() && now.After(next.Add(svc.Options.Jitter+15*time.Minute)) {
				w.Overdue = append(w.Overdue, health.OverdueWatch{ID: x.ID, Title: x.Title, Provider: x.Provider, Due: due})
			}
		}
	}
	runs, err := m.Runs(ctx, watch.RunFilter{Limit: 1})
	if err != nil {
		fail("check runs", err)
	} else if len(runs) != 0 {
		r := runs[0]
		w.LastRun = &health.Run{ID: r.ID, Kind: r.Kind, Started: r.Started, Finished: r.Finished, Watches: r.Watches, Errors: r.Errors}
	}
	if st, err := m.Status(ctx); err == nil && st.Server {
		s.Started = st.Started
	}
}

// providerStatuses are the providers' watch checks of the last day and week, those of the
// day over rate percent failed (3 at least) failing.
func providerStatuses(outcomes []storage.RunOutcome, now time.Time, rate int) []health.ProviderStatus {
	var out []health.ProviderStatus
	index := map[string]int{}
	day := now.Add(-24 * time.Hour)
	for _, o := range outcomes {
		if o.Status == storage.StatusSkipped {
			continue
		}
		i, ok := index[o.Provider]
		if !ok {
			i = len(out)
			index[o.Provider] = i
			out = append(out, health.ProviderStatus{Provider: o.Provider})
		}
		ok = o.Status != storage.StatusError
		out[i].Week.Add(ok, o.Error)
		if !o.Started.Before(day) {
			out[i].Day.Add(ok, o.Error)
		}
	}
	for i, p := range out {
		out[i].Failing = rate > 0 && p.Day.Checks >= 3 && p.Day.Errors*100 > p.Day.Checks*rate
	}
	slices.SortFunc(out, func(a, b health.ProviderStatus) int { return strings.Compare(a.Provider, b.Provider) })
	return out
}

// jobsStatus counts the jobs, one queued for longer than stuck (a duration, 0 never)
// stuck.
func jobsStatus(list []jobs.Job, now time.Time, stuck string) *health.JobsStatus {
	s := &health.JobsStatus{}
	limit, _ := time.ParseDuration(stuck)
	for _, j := range list {
		switch j.Status {
		case jobs.Queued, jobs.Waiting:
			s.Queued++
			if s.OldestQueued.IsZero() || j.Added.Before(s.OldestQueued) {
				s.OldestQueued = j.Added
			}
		case jobs.Running:
			s.Running++
		case jobs.Failed:
			s.Failed++
		}
	}
	s.Stuck = limit > 0 && !s.OldestQueued.IsZero() && now.Sub(s.OldestQueued) > limit
	return s
}

// trackerAccounts are the trackers' saved logins (read locally).
func trackerAccounts() []health.Account {
	var out []health.Account
	add := func(service, user string, expires time.Time, expired bool) {
		out = append(out, health.Account{Service: service, User: user, Expires: expires, Expired: expired})
	}
	if l, ok, err := anilist.SavedLogin(); err == nil && ok {
		add("AniList", l.User, l.Expires, l.Expired())
	}
	// kitsu and myanimelist refresh their tokens: only a rejected refresh expires them
	if l, ok, err := kitsu.SavedLogin(); err == nil && ok {
		add("Kitsu", l.User, time.Time{}, l.Expired())
	}
	if l, ok, err := myanimelist.SavedLogin(); err == nil && ok {
		add("MyAnimeList", l.User, time.Time{}, l.Expired())
	}
	if l, ok, err := mangaupdates.SavedLogin(); err == nil && ok {
		add("MangaUpdates", l.User, time.Time{}, l.Expired())
	}
	return out
}

// flareSolverrTimeout is how long FlareSolverr gets to answer.
const flareSolverrTimeout = 3 * time.Second

// flareSolverr asks FlareSolverr's address (its root: any answer is one) whether it's up.
func flareSolverr(ctx context.Context, address string) *health.FlareSolverr {
	f := &health.FlareSolverr{}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" {
		f.Error = fmt.Sprintf("%q isn't a URL", address)
		return f
	}
	u.Path, u.RawQuery = "/", ""
	ctx, cancel := context.WithTimeout(ctx, flareSolverrTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err == nil {
		var resp *http.Response
		if resp, err = http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			f.Reachable = true
			return f
		}
	}
	f.Error = err.Error()
	return f
}
