package cmd

import (
	"fmt"
	"strings"

	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/spf13/cobra"
)

var libraryTrackArgs = struct {
	Progress int
	Started  string
	Off      bool
}{}

func init() {
	libraryCmd.AddCommand(libraryTrackCmd)
	f := libraryTrackCmd.Flags()
	f.IntVar(&libraryTrackArgs.Progress, "progress", 0, "The chapters read, set exactly on the tracker (default: kept; tracked anew, the read history's highest chapter)")
	f.StringVar(&libraryTrackArgs.Started, "started", "", "The start date (YYYY-MM-DD), set on the tracker (default: kept; empty, the next read sets it)")
	f.BoolVar(&libraryTrackArgs.Off, "off", false, "Stop tracking it there (nothing is sent to the tracker)")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "progress")
	libraryTrackCmd.MarkFlagsMutuallyExclusive("off", "started")
}

var libraryTrackCmd = &cobra.Command{
	Use:   "track <id> [al|kt|mal]",
	Short: "Track a library manga's reading progress on AniList, Kitsu or MyAnimeList",
	Long: `Your reads of a library manga (id from "mangal library ls") sync only to the trackers it's
tracked on: AniList (al), Kitsu (kt) and MyAnimeList (mal), when read.history.<tracker> is on
and you're logged in. Nothing is sent for the others.

Without a tracker it lists the manga's tracking. With one it tracks it there: a read of a
higher chapter sets the chapters read to it (one more each when reading in order), the first
read sets the start date when there's none. --progress and --started are set exactly on the
tracker, lower ones too; tracked anew without them, the chapters read are the read history's
highest chapter, synced without lowering the tracker's. The manga needs an id there: link it
("mangal library bind") or bind its source ("mangal bind") first.`,
	Example: `  mangal library track 12
  mangal library track 12 al
  mangal library track 12 al --progress 40 --started 2026-01-02
  mangal library track 12 mal --off`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := parseMangaID(args[0])
		if err != nil {
			return err
		}
		c, err := newBackend(cmd)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		if len(args) == 1 {
			if cmd.Flags().Changed("progress") || cmd.Flags().Changed("started") || libraryTrackArgs.Off {
				return fmt.Errorf("which tracker: al, kt or mal")
			}
			list, err := c.Tracking.Of(ctx, id)
			if err != nil {
				return err
			}
			for _, t := range list {
				cmd.Println(trackLine(t))
			}
			return nil
		}
		tracker := args[1]
		if libraryTrackArgs.Off {
			if err := c.Tracking.Off(ctx, id, tracker); err != nil {
				return err
			}
			code, _ := core.TrackerCode(tracker)
			src, _ := client.MetadataSourceOf(code)
			cmd.Printf("not tracked on %s anymore\n", src.Name)
			return nil
		}
		var req core.TrackReq
		if cmd.Flags().Changed("progress") {
			req.Progress = &libraryTrackArgs.Progress
		}
		if cmd.Flags().Changed("started") {
			req.Started = &libraryTrackArgs.Started
		}
		t, err := c.Tracking.Set(ctx, id, tracker, req)
		if err != nil {
			return err
		}
		cmd.Println(trackLine(t))
		switch {
		case t.Error != "":
			cmd.PrintErrf("warning: saved, but not sent to %s: %s\n", t.Name, t.Error)
		case !t.Synced && !t.Enabled:
			cmd.PrintErrf("note: read.history.%s is off, nothing syncs there\n", t.Tracker)
		case !t.Synced && t.Account == "":
			cmd.PrintErrf("note: not logged into %s, it syncs once you are\n", t.Name)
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
		if t.Started != "" {
			fields = append(fields, "started "+t.Started)
		}
	case t.ID == "":
		fields = append(fields, "not tracked (no id: link it first)")
	default:
		fields = append(fields, "not tracked")
	}
	if t.ID != "" {
		fields = append(fields, "id "+t.ID)
	}
	if t.Suggestion > 0 {
		fields = append(fields, fmt.Sprintf("read history: %d", t.Suggestion))
	}
	switch {
	case !t.Enabled:
		fields = append(fields, "off (read.history."+t.Tracker+")")
	case t.Account == "":
		fields = append(fields, "not logged in")
	default:
		fields = append(fields, "as "+t.Account)
	}
	return strings.Join(fields, "  ")
}
