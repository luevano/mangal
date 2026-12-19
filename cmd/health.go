package cmd

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/cobra"
)

var healthArgs = struct {
	JSON      bool
	Network   bool
	Only      []string
	All       bool
	Dismiss   []string
	Undismiss []string
}{}

func init() {
	rootCmd.AddCommand(healthCmd)
	f := healthCmd.Flags()
	f.BoolVarP(&healthArgs.JSON, "json", "j", false, "Print the report as JSON")
	f.BoolVar(&healthArgs.Network, "network", false, "Also run the checks that make requests (W12, G2, A2, M2, M5, L11, L14, M1's AniList lookups) and look the publication statuses up on AniList")
	f.BoolVar(&healthArgs.All, "all", false, "Also show the dismissed findings")
	f.StringArrayVar(&healthArgs.Dismiss, "dismiss", nil, "Dismiss the finding with this key (fine as it is: hidden from then on), repeatable")
	f.StringArrayVar(&healthArgs.Undismiss, "undismiss", nil, "Bring back the dismissed finding with this key, repeatable")
	f.StringSliceVar(&healthArgs.Only, "only", nil, "Only these categories (watches, gaps, metadata, library, global) or checks (W1, G1, ...); a summary check named here (W10) lists its mangas")
}

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Check the library and the watches for problems",
	Long: `Check the library and the watches for problems and say how to fix each one. It
fixes nothing and makes no requests unless --network; it only writes the publication
statuses it works out (as "mangal library ls" does, they don't block an undo) and what
--dismiss and --undismiss say.

Watches: needing a re-link or a new provider (W1), not in the library (W2), paused or on
hold (W3), failing (W4), no new
chapter for 90 days (W5), provider not installed (W6), every watch of a provider failing
(W7, two or more: the provider or its site is broken), old provider id (W8), invalid
schedule (W9), library mangas not watched (W10: one line by publication status, "--only
W10" lists them), watched on two providers (W11), unwatched mangas with new chapters on
their source (W12, --network), manga ids of a provider's old site (W13: the downloads'
chapter URLs are all on it, e.g. MangaSee slugs on Weeb Central), not on hold but on
hiatus or ended on AniList (W14: "mangal watch hold"), the provider missing the library's
chapters (W15: its last check found it; --network, the unwatched mangas' providers too;
see watch.coverage_min), a hold of its own other than its library manga's (W16: the
manga's applies meanwhile, "mangal library hold" either one), not checked for two ticks
of their schedule (W17: is mangal serve running?).
Gaps: chapters missing between the first and last downloaded (G1, whole numbers only, not
up to a watch's --from or in its skip list), which of them the provider has (G2,
--network), chapters to retry (G3).
Metadata: no AniList link (M1, with the folder tag's id; with --network the AniList id of
its MyAnimeList id, else AniList's closest match to its title), Kitsu and MyAnimeList ids
mangas linked to AniList can get (M2, --network, MyAnimeList only when
metadata.myanimelist.enabled; "--only M2" lists them), links that disagree (M3, also
a .libmangal.json whose provider manga isn't one of the library's sources), broken
.libmangal.json files (M4), ids of adopted folders that look wrong (M5, --network: not
found, or unlike the folder's title, as "library scan --check"), mangas sharing a metadata
id (M6, with the one to keep).
Library: folders that are gone (L1), folders without a .libmangal.json (L2: what
"scan --mark" would write, "--only L2" lists them), data under old provider ids (L3),
provider directories "library rename" would rename (L4: a provider's old name), folder
names off the manga template (L5: from the cached AniList metadata, --network looks the
rest up; "--only L5" lists them), the trash (L6), mangas whose providers are all gone
(L7), mangas without chapters (L8), folders not in the library (L9), sources with a manga
id of the provider's old site (L10, as W13), current sources their provider doesn't have
any more (L11, --network: each looked up by id, a pause of jobs.delay_min to jobs.delay_max
between them, not the providers off in jobs.sources.providers; "mangal serve" runs it on its
own every health.source_check_interval), chapter records to fill in (L12: a provider manga
missing though the manga has a source, content hashes, page formats; "library upgrade"),
history of a provider manga the library has under its new provider id (L13, provider renamed: "mangal migrate"),
mangas without a source that MangaDex has (one manga linking their AniList id) or doesn't
(L14, --network: "library move --anilist"; several are M3's picks).
Global: expired logins, Lua providers that didn't load, notifications without a Discord
webhook (A1); the providers the library and the watches use, each asked for one of its
mangas (A2, --network: answered, Cloudflare challenge, site down, rate limited, account;
not the providers off in jobs.health.providers, MangaPlus by default; "--only A2" lists them).
How mangal is doing ("mangal health status" shows it all): a disk of the library, the
databases or the logs short of space (A4, health.disk_free_percent and
health.disk_free_min), a database's write-ahead log that can't be written back (A5,
health.wal_max), a provider whose watch checks of the last 24 hours fail too often (A6,
health.provider_error_rate), a job of mangal serve stuck in the queue (A7,
health.job_stuck), FlareSolverr not answering when it's used (A8: the only request
without --network).

--network: the publication statuses come from AniList (batched; else from the cached
metadata), and the unwatched mangas that may still get chapters (ongoing or unknown, with
an installed source) have their providers' chapter lists checked for chapters newer than
the library's (W12, "watch it?"; one provider's mangas at a time, holding its lock, like a
watch check; watch.parallel_providers at once), and the gaps' mangas too (G2). A provider
that didn't answer A2 isn't asked for chapters. The mangas without an AniList link or
suggestion are searched on AniList by title (batched): a good match is a fix to apply
("mangal library bind <id> --anilist N --apply", x in the TUI). W7 says whether the
provider answers A2 now.

Each finding starts with its key, <check>/<subject> (W1/watch/4, M3/manga/5/al,
L6/library/trash; a summary's items have theirs, listed by --only <check>): --dismiss
<key> hides a finding that's fine as it is (not counted, "N dismissed" at the end, --all
shows them), --undismiss <key> brings it back. Dismissing checks that the finding is
there now.

With "mangal serve" running the watches are its. The exit code is 1 when something is an
error (a watch that isn't checked any more).`,
	Example: `  mangal health
  mangal health --only watches,gaps
  mangal health --only M6 --json
  mangal health --only W10
  mangal health --network --only watches
  mangal health --dismiss W10/manga/12 --dismiss L6/library/trash
  mangal health --all --only library`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		st := newStatus(cmd)
		defer st.Done()
		c, err := newServices(cmd)
		if err != nil {
			return err
		}
		if len(healthArgs.Dismiss) != 0 || len(healthArgs.Undismiss) != 0 {
			return dismissFindings(cmd, c, st)
		}
		report, err := c.Health.Report(changeCtx(cmd, st), health.Options{Only: healthArgs.Only, Network: healthArgs.Network, All: healthArgs.All})
		st.Done()
		if err != nil {
			return err
		}
		for _, e := range report.Errors {
			cmd.PrintErrln(i18n.T("cli.plan.warning", map[string]string{"text": e}))
		}
		if healthArgs.JSON {
			if err := printJSON(cmd.OutOrStdout(), report); err != nil {
				return err
			}
		} else {
			printHealth(cmd.OutOrStdout(), report, healthArgs.Only)
		}
		if n := report.Counts.Error; n > 0 {
			return fmt.Errorf("%s found", stringutil.Quantify(n, "error", "errors"))
		}
		return nil
	},
}

// dismissFindings dismisses (the findings must be there now) and undismisses findings by
// key.
func dismissFindings(cmd *cobra.Command, c core.Services, st *status) error {
	ctx := changeCtx(cmd, st)
	for _, key := range healthArgs.Undismiss {
		if err := c.Health.Undismiss(ctx, key); err != nil {
			return err
		}
		cmd.Println(i18n.T("cli.health.undismissed", map[string]string{"key": key}))
	}
	if len(healthArgs.Dismiss) == 0 {
		return nil
	}
	dismissed, err := c.Health.Dismiss(ctx, core.DismissReq{Keys: healthArgs.Dismiss, Network: healthArgs.Network})
	st.Done()
	for _, f := range dismissed {
		cmd.Println(i18n.T("cli.health.dismissed", map[string]string{"key": f.Key, "message": f.MessageText()}))
	}
	return err
}

// printHealth prints the findings by category: a header with the counts, each finding
// with its details and fixes, then the totals. The items of a summary finding are listed
// when only names its check.
func printHealth(w io.Writer, report health.Report, only []string) {
	for _, cat := range health.Categories {
		var of []health.Finding
		var counts health.Counts
		for _, f := range report.Findings {
			if f.Category != cat {
				continue
			}
			of = append(of, f)
			switch f.Severity {
			case health.Error:
				counts.Error++
			case health.Warning:
				counts.Warning++
			default:
				counts.Info++
			}
		}
		if len(of) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s: %d (%s)\n", cat, len(of), severityCounts(counts))
		for _, f := range of {
			sev := string(f.Severity)
			if f.Dismissed {
				sev = i18n.T("cli.health.severity_dismissed", map[string]string{"severity": sev})
			}
			fmt.Fprintf(w, "  [%s] %s: %s\n", sev, findingTitle(f), f.MessageText())
			for _, d := range f.Details {
				fmt.Fprintf(w, "      %s\n", d)
			}
			for _, c := range stepCommands(f.Fix.Steps) {
				fmt.Fprintf(w, "      %s\n", i18n.T("cli.health.fix", map[string]string{"command": c}))
			}
			if note := f.Fix.NoteText(); note != "" {
				fmt.Fprintf(w, "      (%s)\n", note)
			}
			if !slices.ContainsFunc(only, func(o string) bool { return strings.EqualFold(strings.TrimSpace(o), f.Check) }) {
				continue
			}
			for _, item := range f.Items {
				dismissed := ""
				if item.Dismissed {
					dismissed = " (" + i18n.T("cli.health.item_dismissed", nil) + ")"
				}
				fmt.Fprintf(w, "      %s: %s%s\n", findingTitle(item), item.MessageText(), dismissed)
				for _, c := range stepCommands(item.Fix.Steps) {
					fmt.Fprintf(w, "          %s\n", i18n.T("cli.health.fix", map[string]string{"command": c}))
				}
			}
		}
		fmt.Fprintln(w)
	}
	dismissed := ""
	if report.Dismissed != 0 {
		args := map[string]string{"count": strconv.Itoa(report.Dismissed)}
		if !slices.ContainsFunc(report.Findings, func(f health.Finding) bool { return f.Dismissed }) {
			dismissed = " (" + i18n.T("cli.health.dismissed_count_hidden", args) + ")"
		} else {
			dismissed = " (" + i18n.T("cli.health.dismissed_count", args) + ")"
		}
	}
	if report.Counts.Total() == 0 {
		fmt.Fprintln(w, i18n.T("cli.health.no_problems", nil)+dismissed)
		return
	}
	fmt.Fprintf(w, "%s: %s%s\n", i18n.N("cli.health.findings", report.Counts.Total(), nil), severityCounts(report.Counts), dismissed)
	if slices.ContainsFunc(report.Findings, func(f health.Finding) bool {
		return slices.ContainsFunc(f.Fix.Steps, func(a health.Action) bool { return slices.Contains(dryRunKinds, a.Kind) })
	}) {
		fmt.Fprintln(w, i18n.T("cli.health.dry_run_hint", nil))
	}
}

// findingTitle is the finding's key, then the subject's name when the key doesn't say it.
func findingTitle(f health.Finding) string {
	key := f.Key
	switch {
	case key != "":
	case f.Check == "":
		key = f.Subject.Key()
	default:
		key = f.Check + "/" + f.Subject.Key()
	}
	if f.Subject.ID != 0 && f.Subject.Name != "" {
		return key + " " + f.Subject.Name
	}
	return key
}

func severityCounts(c health.Counts) string {
	var parts []string
	if c.Error > 0 {
		parts = append(parts, i18n.N("cli.health.errors", c.Error, nil))
	}
	if c.Warning > 0 {
		parts = append(parts, i18n.N("cli.health.warnings", c.Warning, nil))
	}
	if c.Info > 0 {
		parts = append(parts, i18n.N("cli.health.infos", c.Info, nil))
	}
	return strings.Join(parts, ", ")
}
