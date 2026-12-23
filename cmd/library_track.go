package cmd

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/cobra"
)

var libraryTrackArgs = struct {
	Progress  int
	Started   string
	Finished  string
	Status    string
	Score     string
	Private   bool
	ID        string
	Off       bool
	OnTracker bool
	Sync      bool
	Remote    bool
	MarkRead  bool
	Provider  string
	MangaID   string
}{}

func init() {
	libraryCmd.AddCommand(libraryTrackCmd)
	f := libraryTrackCmd.Flags()
	f.IntVar(&libraryTrackArgs.Progress, "progress", 0, "The chapters read, set exactly on the tracker (default: kept; tracked anew, the read history's highest chapter or the tracker's)")
	f.StringVar(&libraryTrackArgs.Started, "started", "", "The start date (YYYY-MM-DD), set on the tracker (default: kept; tracked anew, the tracker's; empty clears it there too, the next read sets it)")
	f.StringVar(&libraryTrackArgs.Finished, "finished", "", "The finish date (YYYY-MM-DD), set on the tracker (default: kept; empty clears it there too)")
	f.StringVar(&libraryTrackArgs.Status, "status", "", "The status: reading, completed, on_hold, dropped, plan_to_read or rereading")
	f.StringVar(&libraryTrackArgs.Score, "score", "", "The score as your score format there shows it (the list shows the choices; 0 or - for none)")
	f.BoolVar(&libraryTrackArgs.Private, "private", false, "Hide it from others there (AniList, Kitsu); --private=false shows it")
	f.BoolVar(&libraryTrackArgs.OnTracker, "on-tracker", false, "With --off: remove it from your list on the tracker too")
	f.StringVar(&libraryTrackArgs.ID, "id", "", "Your own id of the manga on the tracker, used instead of the manga's (its link or binding) for your tracking; empty goes back to the manga's")
	f.BoolVar(&libraryTrackArgs.Off, "off", false, "Stop tracking it there (nothing is sent to the tracker, unless --on-tracker)")
	f.BoolVar(&libraryTrackArgs.Sync, "sync", false, "Send the manga's tracking now, checked against the trackers; without a manga, everything pending")
	f.BoolVar(&libraryTrackArgs.Remote, "remote", false, "List what the trackers have too (a request to each)")
	f.BoolVar(&libraryTrackArgs.MarkRead, "mark-read", false, "Mark every chapter up to the tracker's chapters read as read in the read history, when the tracker is ahead (asks it)")
	f.StringVar(&libraryTrackArgs.Provider, "provider", "", "Track this provider's manga (--manga-id) instead of a library manga, in the library or not")
	f.StringVar(&libraryTrackArgs.MangaID, "manga-id", "", "The --provider's manga to track")
	_ = libraryTrackCmd.RegisterFlagCompletionFunc("provider", completionProviderIDs)
	_ = libraryTrackCmd.RegisterFlagCompletionFunc("status", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, s := range metadata.ListStatuses {
			out = append(out, string(s))
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
	libraryTrackCmd.MarkFlagsRequiredTogether("provider", "manga-id")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "progress")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "started")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "sync")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "id")
	for _, f := range []string{"finished", "status", "score", "private"} {
		libraryTrackCmd.MarkFlagsMutuallyExclusive("off", f)
		libraryTrackCmd.MarkFlagsMutuallyExclusive("mark-read", f)
		libraryTrackCmd.MarkFlagsMutuallyExclusive("sync", f)
	}
	libraryTrackCmd.MarkFlagsMutuallyExclusive("mark-read", "off", "sync", "progress", "started", "id")
}

var libraryTrackCmd = &cobra.Command{
	Use:   "track (<id> | --provider <provider> --manga-id <id>) [al|kt|mal]",
	Short: "Track a manga's reading progress on AniList, Kitsu, MyAnimeList or MangaUpdates",
	Long: `Your reads of a library manga (id from "mangal library ls") sync only to the trackers it's
tracked on: AniList (al), Kitsu (kt), MyAnimeList (mal) and MangaUpdates (mu), when your read.history.<tracker>
is on. Nothing is sent for the others. With --provider and --manga-id it's that provider's
manga: its library manga's tracking when the library has it, else its own (read in the web
reader, or opened before it's downloaded), which moves to the library manga once it's
downloaded.

Without a tracker it lists the manga's tracking (--remote: with what the trackers have).
With one it tracks it there: a read of a higher chapter sets the chapters read to it (one
more each when reading in order), the first read sets the start date when there's none.
--progress, --started, --finished, --status, --score and --private are set exactly on the
tracker, lower ones too (an empty date clears it there); tracked anew
without them, the chapters read are the read history's highest chapter (or the tracker's
when higher) and the start date the tracker's, sent without lowering the tracker's. The
manga needs an id there: link it ("mangal library bind") or bind its source ("mangal bind"),
or give your own with --id (only your tracking uses it; the ids search: "mangal bind").
--mark-read asks the tracker and, when it has more chapters read than the read history,
marks every chapter up to them read here (mangal history mark).

A read moving the chapters read forward also sets the status, unless it's completed: the
tracker's last chapter (when it knows the total) completes it with the finish date, a
rereading stays rereading until then, anything else becomes reading. The score is in your
score format there (fetched when mangal uses your account; the list shows the choices).
--off --on-tracker also removes it from your list there.

What the tracker doesn't have yet (not logged in, a failed send) is pending: it's sent on
your next read, when you log in, or with --sync.`,
	Example: `  mangal library track 12
  mangal library track 12 --remote
  mangal library track 12 al
  mangal library track 12 al --progress 40 --started 2026-01-02
  mangal library track 12 al --status completed --score 8 --finished 2026-03-01
  mangal library track 12 kt --private --started ""
  mangal library track 12 al --id 30013
  mangal library track 12 mal --off
  mangal library track 12 al --off --on-tracker
  mangal library track 12 --sync
  mangal library track 12 al --mark-read
  mangal library track --sync
  mangal library track --provider mango-mangadex --manga-id d64b0768-bebe-433c-b923-99870503c0a3 al`,
	Args: cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := libraryTrackArgs
		var key storage.TrackKey
		switch {
		case a.Provider != "":
			if len(args) > 1 {
				return fmt.Errorf("with --provider, only the tracker is an argument")
			}
			key = storage.TrackKey{Provider: a.Provider, MangaID: a.MangaID}
		case len(args) > 0:
			id, err := parseMangaID(cmd, args[0])
			if err != nil {
				return err
			}
			key, args = storage.TrackKey{Manga: id}, args[1:]
		case !a.Sync:
			return fmt.Errorf("which manga: its id, or --provider and --manga-id")
		}
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		edits := a.Off
		for _, f := range []string{"progress", "started", "finished", "status", "score", "private", "id", "on-tracker"} {
			edits = edits || cmd.Flags().Changed(f)
		}
		if len(args) == 0 {
			if edits {
				return fmt.Errorf("which tracker: al, kt, mal or mu")
			}
			if a.Sync {
				r, err := c.Tracking.Sync(ctx, key)
				if err != nil {
					return err
				}
				cmd.Println(i18n.T("cli.track.sent", map[string]string{"sent": strconv.Itoa(r.Sent), "pending": strconv.Itoa(r.Pending)}))
				if r.Error != "" {
					cmd.PrintErrln(i18n.T("cli.plan.warning", map[string]string{"text": r.Error}))
				}
				if key == (storage.TrackKey{}) {
					return nil
				}
			}
			list, err := c.Tracking.Of(ctx, key, a.Remote)
			if err != nil {
				return err
			}
			for _, t := range list {
				cmd.Println(trackLine(t))
			}
			return nil
		}
		if a.Sync {
			return fmt.Errorf("--sync sends every tracker of the manga, without one")
		}
		tracker := args[0]
		if a.MarkRead {
			return markTracked(cmd, c.Services, key, tracker)
		}
		if a.OnTracker && !a.Off {
			return fmt.Errorf("--on-tracker goes with --off")
		}
		if a.Off {
			if err := c.Tracking.Off(ctx, key, tracker, a.OnTracker); err != nil {
				return err
			}
			code, _ := core.TrackerCode(tracker)
			src, _ := client.MetadataSourceOf(code)
			if a.OnTracker {
				cmd.Println(i18n.T("cli.track.off_removed", map[string]string{"name": src.Name}))
			} else {
				cmd.Println(i18n.T("cli.track.off", map[string]string{"name": src.Name}))
			}
			return nil
		}
		var req core.TrackReq
		if cmd.Flags().Changed("progress") {
			req.Progress = &a.Progress
		}
		if cmd.Flags().Changed("started") {
			req.Started = &a.Started
		}
		if cmd.Flags().Changed("id") {
			req.ID = &a.ID
		}
		if cmd.Flags().Changed("finished") {
			req.Finished = &a.Finished
		}
		if cmd.Flags().Changed("status") {
			req.Status = new(metadata.ListStatus(a.Status))
		}
		if cmd.Flags().Changed("private") {
			req.Private = &a.Private
		}
		if cmd.Flags().Changed("score") {
			score, err := parseScore(ctx, c.Tracking, key, tracker, a.Score)
			if err != nil {
				return err
			}
			req.Score = &score
		}
		t, err := c.Tracking.Set(ctx, key, tracker, req)
		if err != nil {
			return err
		}
		cmd.Println(trackLine(t))
		switch {
		case t.Error != "":
			cmd.PrintErrln(i18n.T("cli.track.not_sent", map[string]string{"name": t.Name, "error": t.Error}))
		case !t.Synced && !t.Enabled:
			cmd.PrintErrln(i18n.T("cli.track.history_off", map[string]string{"tracker": string(t.Tracker)}))
		case !t.Synced && t.Account == "":
			cmd.PrintErrln(i18n.T("cli.track.logged_out", map[string]string{"name": t.Name}))
		}
		return nil
	},
}

// trackLine is a tracker's tracking of a manga on one line.
func trackLine(t core.Track) string {
	fields := []string{t.Name}
	switch {
	case t.Tracked:
		fields = append(fields, i18n.N("cli.track.line.tracked", t.Progress, nil))
		if t.Status != "" {
			fields = append(fields, strings.ReplaceAll(string(t.Status), "_", " "))
		}
		if t.Started != "" {
			fields = append(fields, i18n.T("cli.track.line.started", map[string]string{"date": t.Started}))
		}
		if t.Finished != "" {
			fields = append(fields, i18n.T("cli.track.line.finished", map[string]string{"date": t.Finished}))
		}
		if t.Score != 0 {
			fields = append(fields, i18n.T("cli.track.line.score", map[string]string{"score": t.ScoreLabel}))
		}
		if t.Private {
			fields = append(fields, i18n.T("cli.track.line.private", nil))
		}
	case t.ID == "":
		fields = append(fields, i18n.T("cli.track.line.no_id", nil))
	default:
		fields = append(fields, i18n.T("cli.track.line.not_tracked", nil))
	}
	switch {
	case t.OwnID != "":
		fields = append(fields, i18n.T("tracking.own_id", map[string]string{"id": t.OwnID}))
	case t.ID != "":
		fields = append(fields, i18n.T("cli.track.line.manga_id", map[string]string{"id": t.ID}))
	}
	if t.Pending {
		fields = append(fields, i18n.T("cli.track.line.pending", nil))
	}
	if t.Suggestion > 0 {
		fields = append(fields, i18n.T("cli.track.line.history", map[string]string{"read": strconv.Itoa(t.Suggestion)}))
	}
	switch {
	case !t.Enabled:
		fields = append(fields, i18n.T("cli.track.line.off", map[string]string{"tracker": string(t.Tracker)}))
	case t.Account == "":
		fields = append(fields, i18n.T("cli.track.line.logged_out", nil))
	default:
		fields = append(fields, i18n.T("cli.track.line.account", map[string]string{"account": t.Account}))
	}
	switch r := t.Remote; {
	case t.RemoteError != "":
		fields = append(fields, i18n.T("cli.track.line.there_error", map[string]string{"error": t.RemoteError}))
	case r != nil && !r.Found:
		fields = append(fields, i18n.T("cli.track.line.there_not_listed", nil))
	case r != nil:
		args := map[string]string{"progress": strconv.Itoa(r.Progress), "date": r.Started, "status": strings.ToLower(r.Status)}
		switch {
		case r.Started != "" && r.Status != "":
			fields = append(fields, i18n.T("cli.track.line.there_since_status", args))
		case r.Started != "":
			fields = append(fields, i18n.T("cli.track.line.there_since", args))
		case r.Status != "":
			fields = append(fields, i18n.T("cli.track.line.there_status", args))
		default:
			fields = append(fields, i18n.T("cli.track.line.there", args))
		}
	}
	return strings.Join(fields, "  ")
}

// parseScore is the raw score of the label in the user's score format on the tracker.
func parseScore(ctx context.Context, t core.Tracking, key storage.TrackKey, tracker, label string) (int, error) {
	code, err := core.TrackerCode(tracker)
	if err != nil {
		return 0, err
	}
	list, err := t.Of(ctx, key, false)
	if err != nil {
		return 0, err
	}
	for _, tr := range list {
		if tr.Tracker == client.TrackerKey(code) {
			return tr.ScoreFormat.Parse(label)
		}
	}
	return 0, fmt.Errorf("no tracker %s", tracker)
}

// markTracked marks the manga's chapters up to the tracker's progress read, when it's ahead
// of the read history.
func markTracked(cmd *cobra.Command, c core.Services, key storage.TrackKey, tracker string) error {
	code, err := core.TrackerCode(tracker)
	if err != nil {
		return err
	}
	list, err := c.Tracking.Of(cmd.Context(), key, true)
	if err != nil {
		return err
	}
	for _, t := range list {
		if t.Tracker != client.TrackerKey(code) {
			continue
		}
		n := t.Ahead()
		switch {
		case t.RemoteError != "":
			return fmt.Errorf("%s: %s", t.Name, t.RemoteError)
		case t.Remote == nil:
			return fmt.Errorf("%s can't be asked (off, not logged in or no id): %s", t.Name, trackLine(t))
		case n == 0:
			cmd.Println(i18n.T("cli.track.not_ahead", map[string]string{"name": t.Name, "there": strconv.Itoa(t.Remote.Progress), "here": strconv.Itoa(t.Suggestion)}))
			return nil
		}
		m, err := c.History.Mark(cmd.Context(), core.MarkTrackedReq(key, n))
		if err != nil {
			return err
		}
		printMarked(cmd, m, false)
		return nil
	}
	return fmt.Errorf("no tracker %s", tracker)
}

var trackReadsArgs struct{ Apply, Auto bool }

func init() {
	libraryTrackCmd.AddCommand(libraryTrackReadsCmd)
	f := libraryTrackReadsCmd.Flags()
	f.BoolVar(&trackReadsArgs.Apply, "apply", false, "Mark them read")
	f.BoolVar(&trackReadsArgs.Auto, "auto", true, "With a manga: --auto=false leaves it out of your reads from the trackers, --auto puts it back")
}

var libraryTrackReadsCmd = &cobra.Command{
	Use:   "reads [<id>]",
	Short: "Mark read what your trackers say you read",
	Long: `Asks each tracker for your list (one request, more for a long one) and, for the library mangas you
track there, marks read the downloaded chapters up to its chapters read, when it has more than your
read history and more than the last time: what you mark unread since stays unread. Nothing is marked
unread or sent to a tracker. Only lists what it would mark; --apply marks it.

With your read.from_trackers on ("mangal config set read.from_trackers true"), "mangal serve" does it
on its own every jobs.trackers.interval. With a library manga's id and --auto, that manga is left out
or put back.`,
	Example: "  mangal library track reads\n  mangal library track reads --apply\n  mangal library track reads 12 --auto=false",
	Args:    cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		if len(args) > 0 {
			if !cmd.Flags().Changed("auto") || trackReadsArgs.Apply {
				return fmt.Errorf("with a manga, only --auto")
			}
			id, err := parseMangaID(cmd, args[0])
			if err != nil {
				return err
			}
			r, err := c.Tracking.SetReads(ctx, id, !trackReadsArgs.Auto)
			if err != nil {
				return err
			}
			code := "cli.track.reads.manga_on"
			if r.Off {
				code = "cli.track.reads.manga_off"
			}
			cmd.Println(i18n.T(code, map[string]string{"manga": strconv.FormatInt(id, 10)}))
			return nil
		}
		if cmd.Flags().Changed("auto") {
			return fmt.Errorf("--auto goes with a manga's id")
		}
		st, err := c.Tracking.Reads(ctx, 0)
		if err != nil {
			return err
		}
		res, err := c.Tracking.SyncReads(ctx, core.TrackerReadOptions{Plan: !trackReadsArgs.Apply})
		if err != nil {
			return err
		}
		for _, m := range res.Mangas {
			cmd.Println(i18n.T("cli.track.reads.line", map[string]string{"title": m.Title, "chapters": library.Ranges(m.Chapters), "trackers": strings.Join(m.Trackers, ", ")}))
		}
		if res.Error != "" {
			cmd.PrintErrln(i18n.T("cli.plan.warning", map[string]string{"text": res.Error}))
		}
		if trackReadsArgs.Apply {
			cmd.Println(i18n.N("cli.reader.marked", res.Marked, nil))
		} else {
			cmd.Println(i18n.N("cli.reader.plan", res.Marked, nil))
		}
		if l := st.Last; l != nil {
			cmd.Println(i18n.T("cli.track.reads.last", map[string]string{"at": display.Time(l.At).Format(time.DateTime), "marked": strconv.Itoa(l.Marked), "error": l.Error}))
		}
		switch {
		case !st.Auto:
			cmd.Println(i18n.T("cli.track.reads.not_auto", nil))
		case !st.Next.IsZero():
			cmd.Println(i18n.T("cli.track.reads.next", map[string]string{"at": display.Time(st.Next).Format(time.DateTime)}))
		}
		return nil
	},
}
