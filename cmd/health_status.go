package cmd

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/spf13/cobra"
)

var healthStatusArgs = struct {
	JSON bool
}{}

func init() {
	healthCmd.AddCommand(healthStatusCmd)
	healthStatusCmd.Flags().BoolVarP(&healthStatusArgs.JSON, "json", "j", false, "Print the status as JSON")
}

var healthStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show how the server is doing: storage, library, watches, providers, jobs",
	Long: `Show how mangal is doing, from the databases and the files (no requests but whether
FlareSolverr answers, when it's used): free space of the disks the library, the databases
and the logs are on; the databases and their write-ahead logs; the logs, the trash, the
backups and the undo snapshots; the library's size and its growth over a week and a
month (from the numbers recorded once a day); the library's mangas, chapters, files,
those without metadata and the automatic matches nobody approved; the watches by state
and their last check run; each provider's watch checks of the last day and week and how
many failed; mangal serve's jobs; the trackers' logins.

What warns is a health finding too ("mangal health"): low disks (A4), a write-ahead log
that can't be written back (A5), providers failing too often (A6), jobs stuck in the queue
(A7), FlareSolverr not answering (A8), watches not checked for two ticks (W17). The limits
are the health.* settings.`,
	Example: `  mangal health status
  mangal health status --json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		s, err := c.Health.Status(cmd.Context())
		if err != nil {
			return err
		}
		for _, e := range s.Errors {
			cmd.PrintErrln(i18n.T("cli.plan.warning", map[string]string{"text": e}))
		}
		if healthStatusArgs.JSON {
			return printJSON(cmd.OutOrStdout(), s)
		}
		printStatus(cmd.OutOrStdout(), s)
		return nil
	},
}

func sizeText(n int64) string { return humanize.Bytes(uint64(max(n, 0))) }

func warnMark(b bool) string {
	if b {
		return " (" + i18n.T("cli.status.warning", nil) + ")"
	}
	return ""
}

// printStatus prints the status by section.
func printStatus(w io.Writer, s health.Status) {
	line := func(format string, args ...any) { fmt.Fprintf(w, "  "+format+"\n", args...) }
	server := "mangal " + s.Version
	if !s.Started.IsZero() {
		server = i18n.T("cli.status.serving_since", map[string]string{"server": server, "time": display.FormatTime(s.Started)})
	}
	fmt.Fprintln(w, server)

	fmt.Fprintln(w, i18n.T("cli.status.storage", nil))
	for _, d := range s.Disks {
		line("%s%s", i18n.T("cli.status.disk", map[string]string{"uses": strings.Join(d.Uses, ", "), "free": sizeText(d.Free), "total": sizeText(d.Total)}), warnMark(d.Low))
	}
	library := i18n.T("cli.status.library_size", map[string]string{"size": sizeText(s.Library.Bytes)})
	if s.GrowthWeek != nil {
		library += ", " + i18n.T("cli.status.this_week", map[string]string{"growth": growth(*s.GrowthWeek)})
	}
	if s.GrowthMonth != nil {
		library += ", " + i18n.T("cli.status.this_month", map[string]string{"growth": growth(*s.GrowthMonth)})
	}
	line("%s", library)
	for _, db := range s.Databases {
		line("%s%s", i18n.T("cli.status.database", map[string]string{"name": db.Name, "size": sizeText(db.Size), "wal": sizeText(db.WAL)}), warnMark(db.Stuck))
	}
	for _, f := range []struct {
		name string
		f    health.Folder
	}{{i18n.T("cli.status.versions", nil), s.Versions}, {i18n.T("cli.status.covers", nil), s.Covers}, {i18n.T("cli.status.logs", nil), s.Logs}, {i18n.T("cli.status.trash", nil), s.Trash},
		{i18n.T("cli.status.backups", nil), s.Backups}, {i18n.T("cli.status.snapshots", nil), s.Snapshots}} {
		args := map[string]string{"name": f.name, "size": sizeText(f.f.Bytes), "files": i18n.N("cli.common.files", f.f.Count, nil), "time": display.FormatTime(f.f.Oldest)}
		text := i18n.T("cli.status.folder", args)
		if !f.f.Oldest.IsZero() {
			text = i18n.T("cli.status.folder_oldest", args)
		}
		line("%s", text)
	}

	l := s.Library
	fmt.Fprintln(w, i18n.T("cli.status.library", nil))
	line("%s, %s, %s", i18n.N("cli.common.mangas", l.Mangas, nil), i18n.N("cli.common.chapters", l.Chapters, nil), i18n.N("cli.common.files", l.Files, nil))
	if l.Added != 0 {
		line("%s", i18n.T("cli.status.added", map[string]string{"count": strconv.Itoa(l.Added)}))
	}
	line("%s", i18n.T("cli.status.no_metadata", map[string]string{"count": strconv.Itoa(l.NoMetadata)}))
	if len(l.Unapproved) != 0 {
		var parts []string
		total := 0
		for _, score := range slices.Sorted(maps.Keys(l.Unapproved)) {
			parts = append(parts, fmt.Sprintf("%d%% ×%d", score, l.Unapproved[score]))
			total += l.Unapproved[score]
		}
		line("%s", i18n.T("cli.status.unapproved", map[string]string{"count": strconv.Itoa(total), "scores": strings.Join(parts, ", ")}))
	}

	ws := s.Watches
	fmt.Fprintln(w, i18n.T("cli.status.watches", nil))
	line("%s", i18n.T("cli.status.watch_counts", map[string]string{"total": strconv.Itoa(ws.Total), "active": strconv.Itoa(ws.Active), "paused": strconv.Itoa(ws.Paused),
		"held": strconv.Itoa(ws.Held), "failing": strconv.Itoa(ws.Failing), "relink": strconv.Itoa(ws.Relink)}))
	if r := ws.LastRun; r != nil {
		run := i18n.T("cli.status.last_run", map[string]string{"run": strconv.FormatInt(r.ID, 10), "kind": r.Kind, "time": display.FormatTime(r.Started), "watches": i18n.N("cli.common.watches", r.Watches, nil)})
		if !r.Finished.IsZero() {
			run += ", " + i18n.T("cli.status.took", map[string]string{"duration": r.Finished.Sub(r.Started).Round(time.Second).String()})
		}
		if r.Errors != 0 {
			run += ", " + i18n.T("cli.status.failed", map[string]string{"count": strconv.Itoa(r.Errors)})
		}
		line("%s", run)
	}
	if !ws.NextCheck.IsZero() {
		line("%s", i18n.T("cli.status.next_check", map[string]string{"time": display.FormatTime(ws.NextCheck)}))
	}
	if len(ws.Overdue) != 0 {
		line("%s", i18n.N("cli.status.overdue", len(ws.Overdue), nil))
	}

	if len(s.Providers) != 0 {
		fmt.Fprintln(w, i18n.T("cli.status.providers", nil))
		for _, p := range s.Providers {
			line("%s: %s / %s%s", p.Provider, providerCounts(p.Day), providerCounts(p.Week), warnMark(p.Failing))
		}
	}
	if j := s.Jobs; j != nil {
		fmt.Fprintln(w, i18n.T("cli.status.jobs", nil))
		text := i18n.T("cli.status.job_counts", map[string]string{"queued": strconv.Itoa(j.Queued), "running": strconv.Itoa(j.Running), "failed": strconv.Itoa(j.Failed)})
		if !j.OldestQueued.IsZero() {
			text += ", " + i18n.T("cli.status.oldest_queued", map[string]string{"time": display.FormatTime(j.OldestQueued)})
		}
		line("%s%s", text, warnMark(j.Stuck))
	}
	if len(s.Accounts) != 0 || s.FlareSolverr != nil {
		fmt.Fprintln(w, i18n.T("cli.status.accounts", nil))
		for _, a := range s.Accounts {
			text := a.Service + ": " + a.User
			switch {
			case a.Expired:
				text += ", " + i18n.T("cli.status.expired", nil)
			case !a.Expires.IsZero():
				text += ", " + i18n.T("cli.status.expires", map[string]string{"time": display.FormatTime(a.Expires)})
			}
			line("%s", text)
		}
		if f := s.FlareSolverr; f != nil {
			if f.Reachable {
				line("%s", i18n.T("cli.status.flaresolverr_ok", nil))
			} else {
				line("%s", i18n.T("cli.status.flaresolverr_down", map[string]string{"error": f.Error}))
			}
		}
	}
}

func growth(n int64) string {
	if n < 0 {
		return "-" + sizeText(-n)
	}
	return "+" + sizeText(n)
}

func providerCounts(c health.ProviderCounts) string {
	text := i18n.T("cli.status.of", map[string]string{"errors": strconv.Itoa(c.Errors), "checks": strconv.Itoa(c.Checks)})
	var kinds []string
	for _, k := range []struct {
		n    int
		what string
	}{{c.RateLimited, i18n.T("cli.status.rate_limited", nil)}, {c.Challenged, i18n.T("cli.status.challenged", nil)}, {c.Down, i18n.T("cli.status.down", nil)}} {
		if k.n != 0 {
			kinds = append(kinds, fmt.Sprintf("%d %s", k.n, k.what))
		}
	}
	if len(kinds) != 0 {
		text += " (" + strings.Join(kinds, ", ") + ")"
	}
	return text
}
