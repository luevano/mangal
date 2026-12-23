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
	"github.com/luevano/mangal/v5/i18n"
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
	return base.Load(ctx, i18n.T("tui.tracking.asking", nil), func(ctx context.Context) (base.State, error) {
		c, err := base.Services()
		if err != nil {
			return nil, err
		}
		if c.Tracking == nil {
			return nil, errors.New(i18n.T("tui.tracking.unavailable", nil))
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
		return errors.New(i18n.T("tui.tracking.date_format", nil))
	}
	return nil
}

func validCount(v string) error {
	if n, err := strconv.Atoi(v); err != nil || n < 0 {
		return errors.New(i18n.T("tui.tracking.count_invalid", nil))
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
		id := huhform.Action("  "+i18n.T("tui.tracking.field.tracker_id", nil), idDisplay(t, t.OwnID), i18n.T("tui.tracking.field.id_hint", map[string]string{"tracker": t.Name}),
			util.Bind(i18n.T("tui.tracking.key.search", nil), "enter"), func() tea.Cmd { return s.searchID(i) })
		status := huhform.Choice("  "+i18n.T("tui.tracking.field.status", nil), statusOptions(t), v.status, i18n.T("tui.tracking.field.status_hint", nil))
		score := huhform.Choice("  "+i18n.T("tui.tracking.field.score", nil), scoreOptions(t), strconv.Itoa(v.score), i18n.T("tui.tracking.field.score_hint", map[string]string{"format": string(t.ScoreFormat)}))
		started := huhform.Text("  "+i18n.T("tui.tracking.field.started", nil), v.started, i18n.T("tui.tracking.field.started_hint", nil), validDate)
		finished := huhform.Text("  "+i18n.T("tui.tracking.field.finished", nil), v.finished, i18n.T("tui.tracking.field.finished_hint", nil), validDate)
		chapters := huhform.Text("  "+i18n.T("tui.tracking.field.read", nil), strconv.Itoa(v.read), i18n.T("tui.tracking.field.read_hint", map[string]string{"read": strconv.Itoa(t.Suggestion)}), validCount)
		s.on, s.id, s.status, s.score = append(s.on, on), append(s.id, id), append(s.status, status), append(s.score, score)
		s.started, s.finished, s.read = append(s.started, started), append(s.finished, finished), append(s.read, chapters)
		s.ownIDs = append(s.ownIDs, t.OwnID)
		fields = append(fields, on, id, status, score)
		// out of the form they keep their value: nothing to change
		if !t.NoDates {
			fields = append(fields, started, finished)
		}
		fields = append(fields, chapters)
		var private *huhform.Field
		if t.HasPrivate {
			private = huhform.Toggle("  "+i18n.T("tui.tracking.field.private", nil), v.private, i18n.T("tui.tracking.field.private_hint", nil))
			fields = append(fields, private)
		}
		s.private = append(s.private, private)
	}
	s.send = huhform.Toggle(i18n.T("tui.tracking.field.send", nil), false, i18n.T("tui.tracking.field.send_hint", nil))
	s.removeThere = huhform.Toggle(i18n.T("tui.tracking.field.remove_there", nil), false, i18n.T("tui.tracking.field.remove_there_hint", nil))
	fields = append(fields, s.send, s.removeThere)
	var ahead string
	for _, t := range tracks {
		if n := t.Ahead(); n > s.ahead {
			s.ahead, ahead = n, t.Name
		}
	}
	if s.ahead > 0 {
		s.markAhead = huhform.Toggle(i18n.T("tui.tracking.field.mark_ahead", map[string]string{"to": strconv.Itoa(s.ahead)}), false,
			i18n.T("tui.tracking.field.mark_ahead_hint", map[string]string{"tracker": ahead, "read": strconv.Itoa(s.ahead), "history": strconv.Itoa(tracks[0].Suggestion)}))
		fields = append(fields, s.markAhead)
	}
	s.form = huhform.New(fields...)
	return s
}

// idDisplay is the id the user's tracking uses there: own, else the manga's.
func idDisplay(t core.Track, own string) string {
	switch {
	case own != "":
		return i18n.T("tui.tracking.id_yours", map[string]string{"tracker_id": own})
	case t.ID != "":
		return i18n.T("tui.tracking.id_mangas", map[string]string{"tracker_id": t.ID})
	}
	return i18n.T("tui.tracking.none", nil)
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
		parts = append(parts, i18n.T("tui.tracking.no_id", map[string]string{"key": base.KeyBindings.Help().Key}))
	case t.ID == "":
		parts = append(parts, i18n.T("tui.tracking.no_id_manga", map[string]string{"key": base.KeyBindings.Help().Key}))
	}
	switch {
	case !t.Enabled:
		parts = append(parts, i18n.T("tui.tracking.off_setting", map[string]string{"tracker": t.Tracker}))
	case t.Account == "":
		parts = append(parts, i18n.T("tui.tracking.not_logged_in", map[string]string{"key": base.KeyAccounts.Help().Key}))
	default:
		parts = append(parts, i18n.T("tui.tracking.as", map[string]string{"account": t.Account}))
	}
	if t.Pending {
		parts = append(parts, i18n.T("tui.tracking.pending", nil))
	}
	switch r := t.Remote; {
	case t.RemoteError != "":
		parts = append(parts, i18n.T("tui.tracking.there_error", map[string]string{"error": t.RemoteError}))
	case r != nil && !r.Found:
		parts = append(parts, i18n.T("tui.tracking.there_not_listed", nil))
	case r != nil:
		// shortcut: joined fragments like the web's tracker tooltip, whole messages when a language needs them
		p := i18n.T("tui.tracking.there_read", map[string]string{"read": strconv.Itoa(r.Progress)})
		if r.Started != "" {
			p += " " + i18n.T("tui.tracking.since", map[string]string{"date": r.Started})
		}
		if r.Status != "" {
			p += " (" + strings.ToLower(r.Status) + ")"
		}
		if r.Chapters > 0 {
			p += " " + i18n.T("tui.tracking.of", map[string]string{"chapters": strconv.Itoa(r.Chapters)})
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}

func (s *state) Backable() bool      { return true }
func (s *state) Inputting() bool     { return true }
func (s *state) KeyMap() help.KeyMap { return util.KeyMap{Short: s.form.Keys()} }
func (s *state) Key() string         { return "tracking/" + s.key.String() }
func (s *state) Title() base.Title {
	return base.Title{Text: i18n.T("tui.tracking.title", map[string]string{"title": s.title})}
}
func (s *state) Status() string               { return "" }
func (s *state) Resize(base.Size) tea.Cmd     { return nil }
func (s *state) Init(context.Context) tea.Cmd { return s.form.Focus(0) }
func (s *state) View() string                 { return s.form.View() }
func (s *state) Subtitle() string {
	return i18n.T("tui.tracking.subtitle", nil)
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
		return tea.Sequence(base.Back, base.Notify(i18n.T("tui.tracking.nothing_changed", nil)))
	}
	key := s.key
	return base.Load(ctx, i18n.T("tui.tracking.saving", nil), func(ctx context.Context) (savedMsg, error) {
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
					notes = append(notes, i18n.T("tui.tracking.off_removed", map[string]string{"tracker": ch.name}))
				} else {
					notes = append(notes, i18n.T("tui.tracking.off", map[string]string{"tracker": ch.name}))
				}
				continue
			}
			t, err := c.Tracking.Set(ctx, key, ch.tracker, ch.req)
			switch {
			case err != nil:
				errs = append(errs, err)
			case t.Error != "":
				notes = append(notes, i18n.T("tui.tracking.saved_not_sent", map[string]string{"tracker": t.Name, "error": t.Error}))
			case t.Synced:
				notes = append(notes, i18n.T("tui.tracking.sent", map[string]string{"tracker": t.Name, "read": strconv.Itoa(t.Progress)}))
			default:
				notes = append(notes, i18n.T("tui.tracking.saved_pending", map[string]string{"tracker": t.Name, "read": strconv.Itoa(t.Progress)}))
			}
		}
		if mark > 0 {
			m, err := c.History.Mark(ctx, core.MarkTrackedReq(key, mark))
			if err != nil {
				errs = append(errs, err)
			} else {
				notes = append(notes, i18n.N("tui.tracking.marked_read", m.Changed, nil))
			}
		}
		if send {
			r, err := c.Tracking.Sync(ctx, key)
			switch {
			case err != nil:
				errs = append(errs, err)
			case r.Error != "":
				notes = append(notes, i18n.T("tui.tracking.synced_error", map[string]string{"sent": strconv.Itoa(r.Sent), "pending": strconv.Itoa(r.Pending), "error": r.Error}))
			default:
				notes = append(notes, i18n.T("tui.tracking.synced", map[string]string{"sent": strconv.Itoa(r.Sent), "pending": strconv.Itoa(r.Pending)}))
			}
		}
		return savedMsg{notify: i18n.T("tui.tracking.saved", map[string]string{"notes": strings.Join(notes, ", ")})}, errors.Join(errs...)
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
			p += " " + i18n.T("tui.tracking.since", map[string]string{"date": t.Started})
		}
		if t.Pending {
			p += " " + i18n.T("tui.tracking.pending_mark", nil)
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return i18n.T("tui.tracking.line_none", map[string]string{"key": key})
	}
	return i18n.T("tui.tracking.line", map[string]string{"tracks": strings.Join(parts, ", "), "key": key})
}
