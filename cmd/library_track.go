package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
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
	f.StringVar(&libraryTrackArgs.Status, "status", "", "The status: reading, completed, on_hold, dropped, plan_to_read or rereading (not on Kitsu)")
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
	Short: "Track a manga's reading progress on AniList, Kitsu or MyAnimeList",
	Long: `Your reads of a library manga (id from "mangal library ls") sync only to the trackers it's
tracked on: AniList (al), Kitsu (kt) and MyAnimeList (mal), when your read.history.<tracker>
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
			id, err := parseMangaID(args[0])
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
				return fmt.Errorf("which tracker: al, kt or mal")
			}
			if a.Sync {
				r, err := c.Tracking.Sync(ctx, key)
				if err != nil {
					return err
				}
				cmd.Printf("sent %d, %d pending\n", r.Sent, r.Pending)
				if r.Error != "" {
					cmd.PrintErrf("warning: %s\n", r.Error)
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
				cmd.Printf("not tracked on %s anymore, removed from your list there\n", src.Name)
			} else {
				cmd.Printf("not tracked on %s anymore\n", src.Name)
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
			cmd.PrintErrf("warning: saved, but not sent to %s (pending): %s\n", t.Name, t.Error)
		case !t.Synced && !t.Enabled:
			cmd.PrintErrf("note: your read.history.%s is off, nothing of yours syncs there\n", t.Tracker)
		case !t.Synced && t.Account == "":
			cmd.PrintErrf("note: not logged into %s, it's sent once you are\n", t.Name)
		}
		return nil
	},
}

// trackLine is a tracker's tracking of a manga on one line.
func trackLine(t core.Track) string {
	fields := []string{t.Name}
	switch {
	case t.Tracked:
		chapters := "chapters"
		if t.Progress == 1 {
			chapters = "chapter"
		}
		fields = append(fields, fmt.Sprintf("tracked, %d %s read", t.Progress, chapters))
		if t.Status != "" {
			fields = append(fields, strings.ReplaceAll(string(t.Status), "_", " "))
		}
		if t.Started != "" {
			fields = append(fields, "started "+t.Started)
		}
		if t.Finished != "" {
			fields = append(fields, "finished "+t.Finished)
		}
		if t.Score != 0 {
			fields = append(fields, "score "+t.ScoreLabel)
		}
		if t.Private {
			fields = append(fields, "private")
		}
	case t.ID == "" && t.LibraryManga == 0:
		fields = append(fields, "not tracked (no id: bind it first, or --id)")
	case t.ID == "":
		fields = append(fields, "not tracked (no id: link it first, or --id)")
	default:
		fields = append(fields, "not tracked")
	}
	switch {
	case t.OwnID != "":
		fields = append(fields, "your id "+t.OwnID)
	case t.ID != "":
		fields = append(fields, "id "+t.ID)
	}
	if t.Pending {
		fields = append(fields, "pending")
	}
	if t.Suggestion > 0 {
		fields = append(fields, fmt.Sprintf("read history: %d", t.Suggestion))
	}
	switch {
	case !t.Enabled:
		fields = append(fields, "off (your read.history."+t.Tracker+")")
	case t.Account == "":
		fields = append(fields, "not logged in")
	default:
		fields = append(fields, "as "+t.Account)
	}
	switch r := t.Remote; {
	case t.RemoteError != "":
		fields = append(fields, "there: "+t.RemoteError)
	case r != nil && !r.Found:
		fields = append(fields, "there: not in the list")
	case r != nil:
		there := fmt.Sprintf("there: %d read", r.Progress)
		if r.Started != "" {
			there += " since " + r.Started
		}
		if r.Status != "" {
			there += " (" + strings.ToLower(r.Status) + ")"
		}
		fields = append(fields, there)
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
			cmd.Printf("%s isn't ahead of the read history (%d there, %d here): nothing to mark\n", t.Name, t.Remote.Progress, t.Suggestion)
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
