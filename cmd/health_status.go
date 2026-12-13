package cmd

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/health"
	stringutil "github.com/luevano/mangal/v5/util/string"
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
			cmd.PrintErrf("warning: %s\n", e)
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
		return " (warning)"
	}
	return ""
}

// printStatus prints the status by section.
func printStatus(w io.Writer, s health.Status) {
	line := func(format string, args ...any) { fmt.Fprintf(w, "  "+format+"\n", args...) }
	server := "mangal " + s.Version
	if !s.Started.IsZero() {
		server += ", serving since " + display.FormatTime(s.Started)
	}
	fmt.Fprintln(w, server)

	fmt.Fprintln(w, "storage:")
	for _, d := range s.Disks {
		line("disk of the %s: %s free of %s%s", strings.Join(d.Uses, ", "), sizeText(d.Free), sizeText(d.Total), warnMark(d.Low))
	}
	library := "library: " + sizeText(s.Library.Bytes)
	if s.GrowthWeek != nil {
		library += ", " + growth(*s.GrowthWeek) + " this week"
	}
	if s.GrowthMonth != nil {
		library += ", " + growth(*s.GrowthMonth) + " this month"
	}
	line("%s", library)
	for _, db := range s.Databases {
		line("%s database: %s, write-ahead log %s%s", db.Name, sizeText(db.Size), sizeText(db.WAL), warnMark(db.Stuck))
	}
	for _, f := range []struct {
		name string
		f    health.Folder
	}{{"covers", s.Covers}, {"logs", s.Logs}, {"trash", s.Trash}, {"backups", s.Backups}, {"undo snapshots", s.Snapshots}} {
		text := fmt.Sprintf("%s: %s in %s", f.name, sizeText(f.f.Bytes), stringutil.Quantify(f.f.Count, "file", "files"))
		if !f.f.Oldest.IsZero() {
			text += ", oldest " + display.FormatTime(f.f.Oldest)
		}
		line("%s", text)
	}

	l := s.Library
	fmt.Fprintln(w, "library:")
	line("%s, %s, %s", stringutil.Quantify(l.Mangas, "manga", "mangas"), stringutil.Quantify(l.Chapters, "chapter", "chapters"), stringutil.Quantify(l.Files, "file", "files"))
	if l.Added != 0 {
		line("added, no chapters yet: %d", l.Added)
	}
	line("without metadata: %d", l.NoMetadata)
	if len(l.Unapproved) != 0 {
		var parts []string
		total := 0
		for _, score := range slices.Sorted(maps.Keys(l.Unapproved)) {
			parts = append(parts, fmt.Sprintf("%d%% ×%d", score, l.Unapproved[score]))
			total += l.Unapproved[score]
		}
		line("automatic matches to approve: %d (%s)", total, strings.Join(parts, ", "))
	}

	ws := s.Watches
	fmt.Fprintln(w, "watches:")
	line("%d: %d active, %d paused, %d on hold, %d failing, %d to re-link", ws.Total, ws.Active, ws.Paused, ws.Held, ws.Failing, ws.Relink)
	if r := ws.LastRun; r != nil {
		run := fmt.Sprintf("last check run %d (%s): %s, %s", r.ID, r.Kind, display.FormatTime(r.Started), stringutil.Quantify(r.Watches, "watch", "watches"))
		if !r.Finished.IsZero() {
			run += ", took " + r.Finished.Sub(r.Started).Round(time.Second).String()
		}
		if r.Errors != 0 {
			run += fmt.Sprintf(", %d failed", r.Errors)
		}
		line("%s", run)
	}
	if !ws.NextCheck.IsZero() {
		line("next check %s", display.FormatTime(ws.NextCheck))
	}
	if len(ws.Overdue) != 0 {
		line("%s not checked for two ticks (warning)", stringutil.Quantify(len(ws.Overdue), "watch", "watches"))
	}

	if len(s.Providers) != 0 {
		fmt.Fprintln(w, "providers (watch checks failed, last 24 hours / 7 days):")
		for _, p := range s.Providers {
			line("%s: %s / %s%s", p.Provider, providerCounts(p.Day), providerCounts(p.Week), warnMark(p.Failing))
		}
	}
	if j := s.Jobs; j != nil {
		fmt.Fprintln(w, "jobs:")
		text := fmt.Sprintf("%d queued, %d running, %d failed", j.Queued, j.Running, j.Failed)
		if !j.OldestQueued.IsZero() {
			text += ", oldest queued " + display.FormatTime(j.OldestQueued)
		}
		line("%s%s", text, warnMark(j.Stuck))
	}
	if len(s.Accounts) != 0 || s.FlareSolverr != nil {
		fmt.Fprintln(w, "accounts:")
		for _, a := range s.Accounts {
			text := a.Service + ": " + a.User
			switch {
			case a.Expired:
				text += ", expired"
			case !a.Expires.IsZero():
				text += ", expires " + display.FormatTime(a.Expires)
			}
			line("%s", text)
		}
		if f := s.FlareSolverr; f != nil {
			if f.Reachable {
				line("FlareSolverr: answers")
			} else {
				line("FlareSolverr: doesn't answer: %s (warning)", f.Error)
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
	text := fmt.Sprintf("%d of %d", c.Errors, c.Checks)
	var kinds []string
	for _, k := range []struct {
		n    int
		what string
	}{{c.RateLimited, "rate-limited"}, {c.Challenged, "challenged"}, {c.Down, "site down"}} {
		if k.n != 0 {
			kinds = append(kinds, fmt.Sprintf("%d %s", k.n, k.what))
		}
	}
	if len(kinds) != 0 {
		text += " (" + strings.Join(kinds, ", ") + ")"
	}
	return text
}
