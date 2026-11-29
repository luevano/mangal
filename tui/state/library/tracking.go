package library

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*trackingState)(nil)

// trackingState is a library manga's tracking form: per tracker on/off, the start date and
// the chapters read (the read history's suggestion when it's not tracked yet).
type trackingState struct {
	manga  storage.Manga
	tracks []core.Track
	form   *huhform.Form
	// on, started and read are each tracker's fields
	on, started, read []*huhform.Field
}

type trackingMsg []core.Track

type trackingSavedMsg struct{ notify string }

// trackingCmd loads the manga's tracking.
func trackingCmd(ctx context.Context, manga int64) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (trackingMsg, error) {
		c, err := base.Services()
		if err != nil {
			return nil, err
		}
		if c.Tracking == nil {
			return nil, nil
		}
		return c.Tracking.Of(ctx, manga)
	}, func(t trackingMsg) tea.Msg { return t })
}

// openTrackingCmd opens the manga's tracking form.
func openTrackingCmd(ctx context.Context, manga storage.Manga) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (base.State, error) {
		c, err := base.Services()
		if err != nil {
			return nil, err
		}
		if c.Tracking == nil {
			return nil, errors.New("tracking isn't available here")
		}
		tracks, err := c.Tracking.Of(ctx, manga.ID)
		if err != nil {
			return nil, err
		}
		return newTrackingState(manga, tracks), nil
	}, func(s base.State) tea.Msg { return s })
}

func validDate(v string) error {
	if v == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return errors.New("YYYY-MM-DD")
	}
	return nil
}

func validCount(v string) error {
	if n, err := strconv.Atoi(v); err != nil || n < 0 {
		return errors.New("a number, 0 or more")
	}
	return nil
}

func newTrackingState(manga storage.Manga, tracks []core.Track) *trackingState {
	s := &trackingState{manga: manga, tracks: tracks}
	var fields []*huhform.Field
	for _, t := range tracks {
		read := t.Progress
		if !t.Tracked {
			read = t.Suggestion
		}
		on := huhform.Toggle(t.Name, t.Tracked, trackingHint(t))
		started := huhform.Text("  started", t.Started, "YYYY-MM-DD; empty, the next read sets it", validDate)
		chapters := huhform.Text("  chapters read", strconv.Itoa(read), fmt.Sprintf("set exactly there when changed; read history: %d", t.Suggestion), validCount)
		s.on, s.started, s.read = append(s.on, on), append(s.started, started), append(s.read, chapters)
		fields = append(fields, on, started, chapters)
	}
	s.form = huhform.New(fields...)
	return s
}

// trackingHint is what the tracker's toggle says: the account, the id, or why it can't sync.
func trackingHint(t core.Track) string {
	var parts []string
	switch {
	case t.ID == "":
		parts = append(parts, "no id: link it first ("+base.KeyBindings.Help().Key+" on the manga)")
	default:
		parts = append(parts, "id "+t.ID)
	}
	switch {
	case !t.Enabled:
		parts = append(parts, "off (read.history."+t.Tracker+")")
	case t.Account == "":
		parts = append(parts, "not logged in ("+base.KeyAccounts.Help().Key+" logs in)")
	default:
		parts = append(parts, "as "+t.Account)
	}
	return strings.Join(parts, " · ")
}

func (s *trackingState) Backable() bool               { return true }
func (s *trackingState) Inputting() bool              { return true }
func (s *trackingState) KeyMap() help.KeyMap          { return util.KeyMap{Short: s.form.Keys()} }
func (s *trackingState) Key() string                  { return fmt.Sprintf("library-tracking/%d", s.manga.ID) }
func (s *trackingState) Title() base.Title            { return base.Title{Text: s.manga.Title + " tracking"} }
func (s *trackingState) Status() string               { return "" }
func (s *trackingState) Resize(base.Size) tea.Cmd     { return nil }
func (s *trackingState) Init(context.Context) tea.Cmd { return s.form.Focus(0) }
func (s *trackingState) View() string                 { return s.form.View() }
func (s *trackingState) Subtitle() string {
	return "your reads sync only to the trackers it's tracked on"
}

// trackingChange is a tracker's change: off, or on with what's set (nil: kept).
type trackingChange struct {
	tracker string
	name    string
	off     bool
	req     core.TrackReq
}

// changes are the trackers changed, valid once the form is. A tracker turned on gets only
// the values changed from what the form showed: the rest syncs as a read, never lowering.
func (s *trackingState) changes() []trackingChange {
	var out []trackingChange
	for i, t := range s.tracks {
		c := trackingChange{tracker: t.Tracker, name: t.Name}
		on := s.on[i].On()
		if !on {
			if t.Tracked {
				c.off = true
				out = append(out, c)
			}
			continue
		}
		shown := t.Progress
		if !t.Tracked {
			shown = t.Suggestion
		}
		if n, _ := strconv.Atoi(s.read[i].Value()); n != shown {
			c.req.Progress = &n
		}
		if v := s.started[i].Value(); v != t.Started {
			c.req.Started = &v
		}
		if t.Tracked && c.req.Progress == nil && c.req.Started == nil {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (s *trackingState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case trackingSavedMsg:
		return tea.Sequence(base.Back, base.Notify(msg.notify))
	case tea.KeyPressMsg:
		if base.Busy(ctx) {
			return nil
		}
	}
	submitted, cmd := s.form.Update(msg)
	if !submitted {
		return cmd
	}
	changes := s.changes()
	if len(changes) == 0 {
		return tea.Sequence(base.Back, base.Notify("Nothing changed"))
	}
	manga := s.manga.ID
	return base.Load(ctx, "Saving", func(ctx context.Context) (trackingSavedMsg, error) {
		c, err := base.Services()
		if err != nil {
			return trackingSavedMsg{}, err
		}
		var notes []string
		var errs []error
		for _, ch := range changes {
			if ch.off {
				if err := c.Tracking.Off(ctx, manga, ch.tracker); err != nil {
					errs = append(errs, err)
					continue
				}
				notes = append(notes, ch.name+" off")
				continue
			}
			t, err := c.Tracking.Set(ctx, manga, ch.tracker, ch.req)
			switch {
			case err != nil:
				errs = append(errs, err)
			case t.Error != "":
				notes = append(notes, fmt.Sprintf("%s saved, not sent: %s", t.Name, t.Error))
			case t.Synced:
				notes = append(notes, fmt.Sprintf("%s %d (sent)", t.Name, t.Progress))
			default:
				notes = append(notes, fmt.Sprintf("%s %d", t.Name, t.Progress))
			}
		}
		return trackingSavedMsg{notify: "Tracking: " + strings.Join(notes, ", ")}, errors.Join(errs...)
	}, func(msg trackingSavedMsg) tea.Msg { return msg })
}

// trackingLine is the manga's tracking for its header, "" when it can't be told.
func trackingLine(tracks []core.Track, key string) string {
	if tracks == nil {
		return ""
	}
	var parts []string
	for _, t := range tracks {
		if !t.Tracked {
			continue
		}
		p := fmt.Sprintf("%s %d", t.Name, t.Progress)
		if t.Started != "" {
			p += " since " + t.Started
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "tracking: none, reads aren't synced (" + key + ")"
	}
	return "tracking: " + strings.Join(parts, ", ") + " (" + key + ")"
}
