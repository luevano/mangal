// Package tracking is a manga's tracking form: per tracker on/off, the status, score,
// start and finish dates and the chapters read, for a library manga or a provider's manga
// (its library manga's when the library has it).
package tracking

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/state/anilist"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*state)(nil)

// state is the form: per tracker on/off, the start date and the chapters read (the read
// history's suggestion when it's not tracked yet), what the tracker has in the hints, and
// a "send now" toggle.
type state struct {
	key    storage.TrackKey
	title  string
	tracks []core.Track
	form   *huhform.Form
	// on, id, status, score, started, finished, read and private (nil without private
	// entries) are each tracker's fields
	on, id, status, score, started, finished, read, private []*huhform.Field
	// ownIDs are each tracker's own id of the user as picked (TrackReq.ID), "" for the manga's
	ownIDs []string
	send   *huhform.Field
	// removeThere removes the trackers turned off from the user's lists there too
	removeThere *huhform.Field
	// markAhead marks the chapters up to ahead read here, nil when no tracker is ahead of
	// the read history
	markAhead *huhform.Field
	ahead     int
}

// Msg is a manga's tracking loaded by Load, nil when it can't be told.
type Msg struct {
	Key    storage.TrackKey
	Tracks []core.Track
}

type savedMsg struct{ notify string }

// idPickedMsg is the id picked for the i-th tracker.
type idPickedMsg struct {
	i  int
	id string
}

// Load loads the manga's tracking (without what the trackers have: no requests).
func Load(ctx context.Context, key storage.TrackKey) tea.Cmd {
	return base.Load(ctx, "", func(ctx context.Context) (Msg, error) {
		c, err := base.Services()
		if err != nil {
			return Msg{}, err
		}
		if c.Tracking == nil {
			return Msg{Key: key}, nil
		}
		tracks, err := c.Tracking.Of(ctx, key, false)
		return Msg{Key: key, Tracks: tracks}, err
	}, func(m Msg) tea.Msg { return m })
}

// Open opens the manga's tracking form, with what the trackers have.
func Open(ctx context.Context, key storage.TrackKey, title string) tea.Cmd {
	return base.Load(ctx, "Asking the trackers", func(ctx context.Context) (base.State, error) {
		c, err := base.Services()
		if err != nil {
			return nil, err
		}
		if c.Tracking == nil {
			return nil, errors.New("tracking isn't available here")
		}
		tracks, err := c.Tracking.Of(ctx, key, true)
		if err != nil {
			return nil, err
		}
		return newState(key, title, tracks), nil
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

// shown are a tracker's values the form starts from.
type shown struct {
	read                      int
	started, finished, status string
	score                     int
	private                   bool
}

// startsFrom is what the form starts from: the row when tracked, else the read history's
// suggestion and what the tracker has (the form asks when it opens), so turning it on and
// saving sends nothing more than tracking it. The score is its choice's.
func startsFrom(t core.Track) shown {
	v := shown{read: t.Suggestion}
	if t.Tracked {
		v = shown{t.Progress, t.Started, t.Finished, string(t.Status), t.Score, t.Private}
	} else if r := t.Remote; r != nil && r.Found {
		v = shown{max(v.read, r.Progress), r.Started, r.Finished, string(r.ListStatus), r.Score, r.Private}
	}
	v.score = t.ScoreFormat.Nearest(v.score).Raw
	return v
}

// statusOptions are the tracker's statuses, "" (unknown, kept) first.
func statusOptions(t core.Track) []huh.Option[string] {
	options := []huh.Option[string]{huh.NewOption("-", "")}
	for _, st := range t.Statuses {
		options = append(options, huh.NewOption(strings.ReplaceAll(string(st), "_", " "), string(st)))
	}
	return options
}

// scoreOptions are the choices of the user's score format there, the raw score as value.
func scoreOptions(t core.Track) []huh.Option[string] {
	var options []huh.Option[string]
	for _, sc := range t.Scores {
		options = append(options, huh.NewOption(sc.Label, strconv.Itoa(sc.Raw)))
	}
	return options
}

func newState(key storage.TrackKey, title string, tracks []core.Track) *state {
	s := &state{key: key, title: title, tracks: tracks}
	var fields []*huhform.Field
	for i, t := range tracks {
		v := startsFrom(t)
		on := huhform.Toggle(t.Name, t.Tracked, hint(t))
		id := huhform.Action("  id", idDisplay(t, t.OwnID), "enter: search "+t.Name+" for your own id (a number is that id); the manga's again follows its link",
			util.Bind("search the tracker", "enter"), func() tea.Cmd { return s.searchID(i) })
		status := huhform.Choice("  status", statusOptions(t), v.status, "a read sets reading, the last chapter completed")
		score := huhform.Choice("  score", scoreOptions(t), strconv.Itoa(v.score), "your score format there: "+string(t.ScoreFormat))
		started := huhform.Text("  started", v.started, "YYYY-MM-DD; empty clears it there too, the next read sets it", validDate)
		finished := huhform.Text("  finished", v.finished, "YYYY-MM-DD; empty clears it there too", validDate)
		chapters := huhform.Text("  chapters read", strconv.Itoa(v.read), fmt.Sprintf("set exactly there when changed; read history: %d", t.Suggestion), validCount)
		s.on, s.id, s.status, s.score = append(s.on, on), append(s.id, id), append(s.status, status), append(s.score, score)
		s.started, s.finished, s.read = append(s.started, started), append(s.finished, finished), append(s.read, chapters)
		s.ownIDs = append(s.ownIDs, t.OwnID)
		fields = append(fields, on, id, status, score, started, finished, chapters)
		var private *huhform.Field
		if t.HasPrivate {
			private = huhform.Toggle("  private", v.private, "hidden from others there")
			fields = append(fields, private)
		}
		s.private = append(s.private, private)
	}
	s.send = huhform.Toggle("Send now", false, "send the tracked ones now, checked against the trackers (and anything pending)")
	s.removeThere = huhform.Toggle("Remove there too", false, "the trackers turned off: remove it from your lists there too")
	fields = append(fields, s.send, s.removeThere)
	var ahead string
	for _, t := range tracks {
		if n := t.Ahead(); n > s.ahead {
			s.ahead, ahead = n, t.Name
		}
	}
	if s.ahead > 0 {
		s.markAhead = huhform.Toggle(fmt.Sprintf("Mark 1–%d read", s.ahead), false,
			fmt.Sprintf("%s has %d read: every chapter up to it read in the read history (%d there now)", ahead, s.ahead, tracks[0].Suggestion))
		fields = append(fields, s.markAhead)
	}
	s.form = huhform.New(fields...)
	return s
}

// idDisplay is the id the user's tracking uses there: own, else the manga's.
func idDisplay(t core.Track, own string) string {
	switch {
	case own != "":
		return own + " (yours)"
	case t.ID != "":
		return t.ID + " (the manga's)"
	}
	return "none"
}

// searchID opens the search of the i-th tracker's manga, the pick is the user's id there.
func (s *state) searchID(i int) tea.Cmd {
	t := s.tracks[i]
	code, err := core.TrackerCode(t.Tracker)
	if err != nil {
		return func() tea.Msg { return err }
	}
	src, _ := client.MetadataSourceOf(code)
	p, err := base.MetadataSearcher(src)
	if err != nil {
		return func() tea.Msg { return err }
	}
	title := s.title
	return func() tea.Msg {
		return anilist.NewPick(src, p, title, func(meta lmmeta.Metadata) tea.Cmd {
			return func() tea.Msg { return idPickedMsg{i: i, id: meta.ID().Raw} }
		})
	}
}

// hint is what the tracker's toggle says: the account, the id, or why it can't sync, and
// what the tracker has.
func hint(t core.Track) string {
	var parts []string
	switch {
	case t.OwnID != "":
	case t.ID == "" && t.LibraryManga == 0:
		parts = append(parts, "no id: bind it first ("+base.KeyBindings.Help().Key+") or pick yours")
	case t.ID == "":
		parts = append(parts, "no id: link it first ("+base.KeyBindings.Help().Key+" on the manga) or pick yours")
	}
	switch {
	case !t.Enabled:
		parts = append(parts, "off (your read.history."+t.Tracker+")")
	case t.Account == "":
		parts = append(parts, "not logged in ("+base.KeyAccounts.Help().Key+" logs in)")
	default:
		parts = append(parts, "as "+t.Account)
	}
	if t.Pending {
		parts = append(parts, "pending")
	}
	switch r := t.Remote; {
	case t.RemoteError != "":
		parts = append(parts, "there: "+t.RemoteError)
	case r != nil && !r.Found:
		parts = append(parts, "there: not in the list")
	case r != nil:
		p := fmt.Sprintf("there: %d read", r.Progress)
		if r.Started != "" {
			p += " since " + r.Started
		}
		if r.Status != "" {
			p += " (" + strings.ToLower(r.Status) + ")"
		}
		if r.Chapters > 0 {
			p += fmt.Sprintf(" of %d", r.Chapters)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}

func (s *state) Backable() bool               { return true }
func (s *state) Inputting() bool              { return true }
func (s *state) KeyMap() help.KeyMap          { return util.KeyMap{Short: s.form.Keys()} }
func (s *state) Key() string                  { return "tracking/" + s.key.String() }
func (s *state) Title() base.Title            { return base.Title{Text: s.title + " tracking"} }
func (s *state) Status() string               { return "" }
func (s *state) Resize(base.Size) tea.Cmd     { return nil }
func (s *state) Init(context.Context) tea.Cmd { return s.form.Focus(0) }
func (s *state) View() string                 { return s.form.View() }
func (s *state) Subtitle() string {
	return "your reads sync only to the trackers it's tracked on"
}

// change is a tracker's change: off (there too: offThere), or on with what's set (nil:
// kept).
type change struct {
	tracker  string
	name     string
	off      bool
	offThere bool
	req      core.TrackReq
}

// changes are the trackers changed, valid once the form is. A tracker turned on gets only
// the values changed from what the form showed: the rest syncs as a read, never lowering.
func (s *state) changes() []change {
	var out []change
	for i, t := range s.tracks {
		c := change{tracker: t.Tracker, name: t.Name}
		on := s.on[i].On()
		if !on {
			if t.Tracked {
				c.off, c.offThere = true, s.removeThere.On()
				out = append(out, c)
			}
			continue
		}
		from := startsFrom(t)
		if n, _ := strconv.Atoi(s.read[i].Value()); n != from.read {
			c.req.Progress = &n
		}
		if v := s.started[i].Value(); v != from.started {
			c.req.Started = &v
		}
		if v := s.finished[i].Value(); v != from.finished {
			c.req.Finished = &v
		}
		if v := s.status[i].Choice(); v != from.status && v != "" {
			c.req.Status = new(lmmeta.ListStatus(v))
		}
		if n, _ := strconv.Atoi(s.score[i].Choice()); n != from.score {
			c.req.Score = &n
		}
		if p := s.private[i]; p != nil && p.On() != from.private {
			c.req.Private = new(p.On())
		}
		if s.ownIDs[i] != t.OwnID {
			c.req.ID = &s.ownIDs[i]
		}
		if t.Tracked && c.req == (core.TrackReq{}) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case savedMsg:
		return tea.Sequence(base.Back, base.Notify(msg.notify))
	case idPickedMsg:
		t := s.tracks[msg.i]
		if msg.id == t.ID {
			// the manga's: followed, not copied
			msg.id = ""
		}
		s.ownIDs[msg.i] = msg.id
		s.id[msg.i].SetDisplay(idDisplay(t, msg.id))
		s.on[msg.i].SetOn(true)
		return nil
	case tea.KeyPressMsg:
		if base.Busy(ctx) {
			return nil
		}
	}
	submitted, cmd := s.form.Update(msg)
	if !submitted {
		return cmd
	}
	changes, send := s.changes(), s.send.On()
	mark := 0
	if s.markAhead != nil && s.markAhead.On() {
		mark = s.ahead
	}
	if len(changes) == 0 && !send && mark == 0 {
		return tea.Sequence(base.Back, base.Notify("Nothing changed"))
	}
	key := s.key
	return base.Load(ctx, "Saving", func(ctx context.Context) (savedMsg, error) {
		c, err := base.Services()
		if err != nil {
			return savedMsg{}, err
		}
		var notes []string
		var errs []error
		for _, ch := range changes {
			if ch.off {
				if err := c.Tracking.Off(ctx, key, ch.tracker, ch.offThere); err != nil {
					errs = append(errs, err)
					continue
				}
				if ch.offThere {
					notes = append(notes, ch.name+" off, removed there")
				} else {
					notes = append(notes, ch.name+" off")
				}
				continue
			}
			t, err := c.Tracking.Set(ctx, key, ch.tracker, ch.req)
			switch {
			case err != nil:
				errs = append(errs, err)
			case t.Error != "":
				notes = append(notes, fmt.Sprintf("%s saved, not sent: %s", t.Name, t.Error))
			case t.Synced:
				notes = append(notes, fmt.Sprintf("%s %d (sent)", t.Name, t.Progress))
			default:
				notes = append(notes, fmt.Sprintf("%s %d (pending)", t.Name, t.Progress))
			}
		}
		if mark > 0 {
			m, err := c.History.Mark(ctx, core.MarkTrackedReq(key, mark))
			if err != nil {
				errs = append(errs, err)
			} else {
				notes = append(notes, fmt.Sprintf("%d chapters marked read", m.Changed))
			}
		}
		if send {
			r, err := c.Tracking.Sync(ctx, key)
			switch {
			case err != nil:
				errs = append(errs, err)
			case r.Error != "":
				notes = append(notes, fmt.Sprintf("sent %d, %d pending: %s", r.Sent, r.Pending, r.Error))
			default:
				notes = append(notes, fmt.Sprintf("sent %d, %d pending", r.Sent, r.Pending))
			}
		}
		return savedMsg{notify: "Tracking: " + strings.Join(notes, ", ")}, errors.Join(errs...)
	}, func(msg savedMsg) tea.Msg { return msg })
}

// Line is the manga's tracking for a header, "" when it can't be told; key is the form's.
func Line(tracks []core.Track, key string) string {
	if tracks == nil {
		return ""
	}
	var parts []string
	for _, t := range tracks {
		if !t.Tracked {
			continue
		}
		p := fmt.Sprintf("%s %d", t.Name, t.Progress)
		if t.Status != "" {
			p += " " + strings.ReplaceAll(string(t.Status), "_", " ")
		}
		if t.Started != "" {
			p += " since " + t.Started
		}
		if t.Pending {
			p += " (pending)"
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return "tracking: none, reads aren't synced (" + key + ")"
	}
	return "tracking: " + strings.Join(parts, ", ") + " (" + key + ")"
}
