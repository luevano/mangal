package apiconv

import (
	"strconv"

	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func optTrue(b bool) *bool {
	if !b {
		return nil
	}
	return &b
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optList[T any](list []T) *[]T {
	if list == nil {
		return nil
	}
	return &list
}

func mapList[A, B any](list []A, f func(A) B) []B {
	if list == nil {
		return nil
	}
	out := make([]B, len(list))
	for i, a := range list {
		out[i] = f(a)
	}
	return out
}

// HealthStatus is the server's status as the API answers it.
func HealthStatus(s health.Status) apiv1.HealthStatus {
	out := apiv1.HealthStatus{
		Taken: s.Taken, Version: s.Version, Started: optTime(s.Started),
		Disks: orEmpty(mapList(s.Disks, func(d health.Disk) apiv1.StatusDisk {
			return apiv1.StatusDisk{Uses: orEmpty(d.Uses), Mount: optString(d.Mount), Total: d.Total, Free: d.Free, Low: optTrue(d.Low)}
		})),
		Databases: orEmpty(mapList(s.Databases, func(d health.Database) apiv1.StatusDatabase {
			return apiv1.StatusDatabase{Name: apiv1.StatusDatabaseName(d.Name), Size: d.Size, Wal: d.WAL, Backlog: d.Backlog, Stuck: optTrue(d.Stuck)}
		})),
		Logs: folder(s.Logs), Covers: folder(s.Covers), Versions: folder(s.Versions), Trash: folder(s.Trash), Backups: folder(s.Backups), Snapshots: folder(s.Snapshots),
		Storage: mapList(s.Storage(), func(p health.StoragePiece) apiv1.StoragePiece {
			return apiv1.StoragePiece{Name: p.Name, Code: p.Code, Bytes: p.Bytes}
		}),
		Days: orEmpty(mapList(s.Days, func(d storage.StorageDay) apiv1.StorageDay {
			return apiv1.StorageDay{Day: d.Day, Library: d.Library, Data: d.Data, Cache: d.Cache, Logs: d.Logs, Trash: d.Trash, Backups: d.Backups, Covers: d.Covers, Versions: d.Versions}
		})),
		GrowthWeek: s.GrowthWeek, GrowthMonth: s.GrowthMonth,
		Library: apiv1.StatusLibrary{Mangas: s.Library.Mangas, Chapters: s.Library.Chapters, Added: s.Library.Added, Files: s.Library.Files, Bytes: s.Library.Bytes,
			NoMetadata: s.Library.NoMetadata},
		Watches: apiv1.StatusWatches{Total: s.Watches.Total, Active: s.Watches.Active, Paused: s.Watches.Paused, Held: s.Watches.Held,
			Failing: s.Watches.Failing, Relink: s.Watches.Relink, NextCheck: optTime(s.Watches.NextCheck),
			Overdue: optList(mapList(s.Watches.Overdue, func(w health.OverdueWatch) apiv1.StatusOverdueWatch {
				return apiv1.StatusOverdueWatch{Id: w.ID, Title: w.Title, Provider: w.Provider, Due: w.Due}
			}))},
		Providers: orEmpty(mapList(s.Providers, func(p health.ProviderStatus) apiv1.StatusProvider {
			return apiv1.StatusProvider{Provider: p.Provider, Day: counts(p.Day), Week: counts(p.Week), Failing: optTrue(p.Failing)}
		})),
		Accounts: optList(mapList(s.Accounts, func(a health.Account) apiv1.StatusAccount {
			return apiv1.StatusAccount{Service: a.Service, User: a.User, Expires: optTime(a.Expires), Expired: optTrue(a.Expired)}
		})),
		Errors: optList(s.Errors),
	}
	if s.Library.Unapproved != nil {
		m := map[string]int{}
		for score, n := range s.Library.Unapproved {
			m[strconv.Itoa(score)] = n
		}
		out.Library.Unapproved = &m
	}
	if r := s.Watches.LastRun; r != nil {
		out.Watches.LastRun = &apiv1.StatusRun{Id: r.ID, Kind: r.Kind, Started: r.Started, Finished: optTime(r.Finished), Watches: r.Watches, Errors: r.Errors}
	}
	if j := s.Jobs; j != nil {
		out.Jobs = &apiv1.StatusJobs{Queued: j.Queued, Running: j.Running, Failed: j.Failed, OldestQueued: optTime(j.OldestQueued), Stuck: optTrue(j.Stuck)}
	}
	if f := s.FlareSolverr; f != nil {
		out.Flaresolverr = &apiv1.StatusFlareSolverr{Reachable: f.Reachable, Error: optString(f.Error)}
	}
	return out
}

func counts(c health.ProviderCounts) apiv1.StatusProviderCounts {
	return apiv1.StatusProviderCounts{Checks: c.Checks, Errors: c.Errors, RateLimited: c.RateLimited, Challenged: c.Challenged, Down: c.Down}
}

func countsOf(c apiv1.StatusProviderCounts) health.ProviderCounts {
	return health.ProviderCounts{Checks: c.Checks, Errors: c.Errors, RateLimited: c.RateLimited, Challenged: c.Challenged, Down: c.Down}
}

func folder(f health.Folder) apiv1.StatusFolder {
	return apiv1.StatusFolder{Count: f.Count, Bytes: f.Bytes, Oldest: optTime(f.Oldest)}
}

func folderOf(f apiv1.StatusFolder) health.Folder {
	return health.Folder{Count: f.Count, Bytes: f.Bytes, Oldest: deref(f.Oldest)}
}

// HealthStatusOf is the API's status as the health package's.
func HealthStatusOf(s apiv1.HealthStatus) health.Status {
	out := health.Status{
		Taken: s.Taken, Version: s.Version, Started: deref(s.Started),
		Disks: mapList(s.Disks, func(d apiv1.StatusDisk) health.Disk {
			return health.Disk{Uses: d.Uses, Mount: deref(d.Mount), Total: d.Total, Free: d.Free, Low: deref(d.Low)}
		}),
		Databases: mapList(s.Databases, func(d apiv1.StatusDatabase) health.Database {
			return health.Database{Name: string(d.Name), Size: d.Size, WAL: d.Wal, Backlog: d.Backlog, Stuck: deref(d.Stuck)}
		}),
		Logs: folderOf(s.Logs), Covers: folderOf(s.Covers), Versions: folderOf(s.Versions), Trash: folderOf(s.Trash), Backups: folderOf(s.Backups), Snapshots: folderOf(s.Snapshots),
		Days: mapList(s.Days, func(d apiv1.StorageDay) storage.StorageDay {
			return storage.StorageDay{Day: d.Day, Library: d.Library, Data: d.Data, Cache: d.Cache, Logs: d.Logs, Trash: d.Trash, Backups: d.Backups, Covers: d.Covers, Versions: d.Versions}
		}),
		GrowthWeek: s.GrowthWeek, GrowthMonth: s.GrowthMonth,
		Library: health.LibraryStatus{Mangas: s.Library.Mangas, Chapters: s.Library.Chapters, Added: s.Library.Added, Files: s.Library.Files, Bytes: s.Library.Bytes,
			NoMetadata: s.Library.NoMetadata},
		Watches: health.WatchesStatus{Total: s.Watches.Total, Active: s.Watches.Active, Paused: s.Watches.Paused, Held: s.Watches.Held,
			Failing: s.Watches.Failing, Relink: s.Watches.Relink, NextCheck: deref(s.Watches.NextCheck),
			Overdue: mapList(deref(s.Watches.Overdue), func(w apiv1.StatusOverdueWatch) health.OverdueWatch {
				return health.OverdueWatch{ID: w.Id, Title: w.Title, Provider: w.Provider, Due: w.Due}
			})},
		Providers: mapList(s.Providers, func(p apiv1.StatusProvider) health.ProviderStatus {
			return health.ProviderStatus{Provider: p.Provider, Day: countsOf(p.Day), Week: countsOf(p.Week), Failing: deref(p.Failing)}
		}),
		Accounts: mapList(deref(s.Accounts), func(a apiv1.StatusAccount) health.Account {
			return health.Account{Service: a.Service, User: a.User, Expires: deref(a.Expires), Expired: deref(a.Expired)}
		}),
		Errors: deref(s.Errors),
	}
	if s.Library.Unapproved != nil {
		out.Library.Unapproved = map[int]int{}
		for score, n := range *s.Library.Unapproved {
			if i, err := strconv.Atoi(score); err == nil {
				out.Library.Unapproved[i] = n
			}
		}
	}
	if r := s.Watches.LastRun; r != nil {
		out.Watches.LastRun = &health.Run{ID: r.Id, Kind: r.Kind, Started: r.Started, Finished: deref(r.Finished), Watches: r.Watches, Errors: r.Errors}
	}
	if j := s.Jobs; j != nil {
		out.Jobs = &health.JobsStatus{Queued: j.Queued, Running: j.Running, Failed: j.Failed, OldestQueued: deref(j.OldestQueued), Stuck: deref(j.Stuck)}
	}
	if f := s.Flaresolverr; f != nil {
		out.FlareSolverr = &health.FlareSolverr{Reachable: f.Reachable, Error: deref(f.Error)}
	}
	return out
}
