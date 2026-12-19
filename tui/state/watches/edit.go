package watches

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/huhform"
	"github.com/luevano/mangal/v5/tui/util"
)

func validateSchedule(s string) error {
	_, err := watch.ParseSchedule(s)
	return err
}

// parseAnilistID is an AniList id, empty or 0 for none.
func parseAnilistID(s string) (int, error) {
	if s == "" {
		return 0, nil
	}
	id, err := strconv.Atoi(s)
	if err != nil || id < 0 {
		return 0, errors.New(i18n.T("tui.watches.bad_anilist_id", map[string]string{"value": strconv.Quote(s)}))
	}
	return id, nil
}

func validateAnilistID(s string) error {
	_, err := parseAnilistID(s)
	return err
}

func validateSkip(s string) error {
	_, err := watch.ParseNumbers(s)
	return err
}

func formatAnilistID(id int) string {
	if id == 0 {
		return ""
	}
	return strconv.Itoa(id)
}

var _ base.State = (*editState)(nil)

// editState changes a watch's settings, and its manga (the re-link search).
type editState struct {
	manager                        watch.Manager
	w                              watch.Watch
	form                           *huhform.Form
	manga, schedule, gaps, anilist *huhform.Field
	skip                           *huhform.Field
}

// mangaDisplay is the watch's manga for the edit screen.
func mangaDisplay(w watch.Watch) string {
	display := fmt.Sprintf("%s · %s · %s", w.Title, w.Provider, w.MangaID)
	if w.NeedsRelink {
		display += " · " + relinkStyle.Render(w.RelinkLabel()+": "+w.RelinkReason)
	} else if w.ProviderMissing {
		display += " · " + relinkStyle.Render(i18n.T("tui.watches.provider_missing", nil))
	}
	if p := w.LibraryProblem(); p != "" {
		display += " · " + libraryStyle.Render(i18n.T("tui.watches.not_in_library", map[string]string{"problem": p}))
	}
	return display
}

type savedMsg struct{ notify string }

func newEditState(m watch.Manager, w watch.Watch) *editState {
	s := &editState{
		manager:  m,
		w:        w,
		schedule: huhform.Text(i18n.T("tui.watches.field_schedule", nil), w.Schedule, i18n.T("tui.watches.field_schedule_about", map[string]string{"default": config.Watch.Schedule.Get()}), validateSchedule),
		gaps:     huhform.Toggle(i18n.T("tui.watches.field_gaps", nil), w.Gaps, i18n.T("tui.watches.field_gaps_about", nil)),
		anilist:  huhform.Text(i18n.T("tui.watches.field_anilist", nil), formatAnilistID(w.AnilistID), i18n.T("tui.watches.field_anilist_edit", nil), validateAnilistID),
		skip:     huhform.Text(i18n.T("tui.watches.field_skip", nil), watch.FormatNumbers(w.Skip), i18n.T("tui.watches.field_skip_about", nil), validateSkip),
	}
	s.manga = huhform.Action(i18n.T("tui.watches.field_manga", nil), mangaDisplay(w), i18n.T("tui.watches.field_manga_about", nil),
		util.Bind(i18n.T("tui.watches.key_change_manga", nil), "enter"), s.relink)
	s.form = huhform.New(s.manga, s.schedule, s.gaps, s.anilist, s.skip)
	s.form.Focus(1)
	return s
}

// relink opens the re-link search of the watch's manga.
func (s *editState) relink() tea.Cmd {
	m, w := s.manager, s.w
	return func() tea.Msg { return newRelinkState(m, w) }
}

func (s *editState) Backable() bool      { return true }
func (s *editState) Inputting() bool     { return true }
func (s *editState) KeyMap() help.KeyMap { return util.KeyMap{Short: s.form.Keys()} }
func (s *editState) Key() string         { return fmt.Sprintf("watch-edit/%d", s.w.ID) }
func (s *editState) Title() base.Title {
	return base.Title{Text: i18n.T("tui.watches.edit_title", map[string]string{"title": s.w.Title})}
}
func (s *editState) Subtitle() string {
	return i18n.T("tui.watches.edit_subtitle", map[string]string{"provider": s.w.Provider, "id": s.w.MangaID})
}
func (s *editState) Status() string                { return "" }
func (s *editState) Resize(size base.Size) tea.Cmd { return nil }
func (s *editState) Init(ctx context.Context) tea.Cmd {
	return s.form.Focus(s.form.Current())
}

// options are the changed settings, valid once the form is.
func (s *editState) options() watch.UpdateOptions {
	var opts watch.UpdateOptions
	if sched := strings.TrimSpace(s.schedule.Value()); sched != s.w.Schedule {
		opts.Schedule = &sched
	}
	if s.gaps.On() != s.w.Gaps {
		gaps := s.gaps.On()
		opts.Gaps = &gaps
	}
	if id, _ := parseAnilistID(s.anilist.Value()); id != s.w.AnilistID {
		opts.AnilistID = &id
	}
	if skip, _ := watch.ParseNumbers(s.skip.Value()); !slices.Equal(watch.AddNumbers(nil, skip), s.w.Skip) {
		skip = watch.AddNumbers(nil, skip)
		if skip == nil {
			skip = []float32{}
		}
		opts.Skip = &skip
	}
	return opts
}

func (s *editState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case savedMsg:
		return tea.Sequence(base.Back, base.Notify(msg.notify))
	case relinkedMsg:
		// the bindings moved with it, the AniList field stays right
		s.w.Provider, s.w.MangaID, s.w.Title = msg.w.Provider, msg.w.MangaID, msg.w.Title
		s.w.NeedsRelink, s.w.RelinkReason, s.w.ProviderMissing = msg.w.NeedsRelink, msg.w.RelinkReason, msg.w.ProviderMissing
		s.manga.SetDisplay(mangaDisplay(s.w))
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
	opts := s.options()
	if opts == (watch.UpdateOptions{}) {
		return tea.Sequence(base.Back, base.Notify(i18n.T("tui.watches.nothing_changed", nil)))
	}
	m, w := s.manager, s.w
	return base.Load(ctx, i18n.T("tui.watches.saving", nil), func(ctx context.Context) (savedMsg, error) {
		_, err := m.Update(ctx, w.ID, opts)
		return savedMsg{notify: i18n.T("tui.watches.saved", map[string]string{"title": w.Title})}, err
	}, func(msg savedMsg) tea.Msg { return msg })
}

func (s *editState) View() string { return s.form.View() }
