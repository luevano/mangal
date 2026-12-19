package library

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/state/pick"
)

// acquireInfo is the provider's info (its current id). Swapped in tests.
var acquireInfo = func(ctx context.Context, provider string) (libmangal.ProviderInfo, error) {
	c, release, err := base.HoldProvider(ctx, provider)
	if err != nil {
		return libmangal.ProviderInfo{}, err
	}
	defer release()
	return c.Info(), nil
}

// moveCmd opens the provider picker of a move, the provider picked opens the search.
func moveCmd(m storage.Manga) tea.Cmd {
	current := ""
	if len(m.Sources) != 0 {
		current = m.Sources[0].Provider
	}
	return func() tea.Msg {
		return pick.NewProviders(current, func(provider string) tea.Cmd {
			return tea.Sequence(base.Back, func() tea.Msg { return newMoveState(m, provider) })
		})
	}
}

var _ base.State = (*moveState)(nil)

// moveState searches a provider for the manga to move a library manga to: enter shows
// what the move does, yes does it and goes back to the library.
type moveState struct {
	*pick.Manga
	confirm.Host
	manga storage.Manga
}

// movePlannedMsg is the planned move, and the full one (adopting the new title) when the
// titles differ, or why it can't be.
type movePlannedMsg struct {
	plan    core.Plan
	full    *core.Plan
	fullErr error
}

// moveChosenMsg is the move picked (keeping the title or adopting the new one), to confirm.
type moveChosenMsg struct {
	plan core.Plan
}

func newMoveState(m storage.Manga, provider string) *moveState {
	s := &moveState{manga: m, Host: confirm.NewHost(72, color.Warning)}
	s.Manga = pick.NewManga(pick.MangaOptions{
		Title:    i18n.T("tui.library.move.title", map[string]string{"title": m.Title}),
		Provider: provider,
		Query:    m.Title,
		Action:   i18n.T("tui.library.move.key.move", nil),
		Current: func(provider, current string, manga mangadata.Manga) bool {
			return slices.ContainsFunc(m.Sources, func(src storage.Source) bool {
				return (src.Provider == provider || src.Provider == current) && src.MangaID == manga.Info().ID
			})
		},
		Subtitle: func(string) []string {
			var sources []string
			for _, src := range m.Sources {
				sources = append(sources, src.Provider)
			}
			if len(sources) == 0 {
				return []string{i18n.T("tui.library.move.no_provider", nil)}
			}
			return []string{i18n.T("tui.library.move.now", map[string]string{"providers": strings.Join(sources, ", ")})}
		},
		Pick: s.planCmd,
	})
	return s
}

func (s *moveState) Key() string { return fmt.Sprintf("library-move/%d", s.manga.ID) }

func (s *moveState) Backable() bool                { return s.Host.Backable(s.Manga.Backable()) }
func (s *moveState) Inputting() bool               { return s.Host.Inputting(s.Manga.Inputting()) }
func (s *moveState) KeyMap() help.KeyMap           { return s.Host.KeyMap(s.Manga.KeyMap()) }
func (s *moveState) Resize(size base.Size) tea.Cmd { return s.Host.Resize(size, s.Manga.Resize) }
func (s *moveState) View() string                  { return s.Host.View(s.Manga.View) }

func (s *moveState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case movePlannedMsg:
		s.askTitle(msg)
		return nil
	case moveChosenMsg:
		s.askMove(msg.plan)
		return nil
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return tea.Sequence(base.Back, base.Notify(msg.notify))
	}
	return s.Manga.Update(ctx, msg)
}

func (s *moveState) planCmd(ctx context.Context, provider string, to mangadata.Manga) tea.Cmd {
	m := s.manga
	return base.LoadWithStatus(ctx, i18n.T("tui.library.move.planning", map[string]string{"title": to.Info().Title}), func(ctx context.Context, status func(string)) (movePlannedMsg, error) {
		return planMove(ctx, m, provider, to, func(p library.Progress) { status(p.String()) })
	}, func(msg movePlannedMsg) tea.Msg { return msg })
}

// planMove plans moving the library manga to the provider's manga, telling onProgress
// (may be nil) where it is.
func planMove(ctx context.Context, m storage.Manga, provider string, to mangadata.Manga, onProgress func(library.Progress)) (movePlannedMsg, error) {
	changes, err := base.Changes()
	if err != nil {
		return movePlannedMsg{}, err
	}
	info, err := acquireInfo(ctx, provider)
	if err != nil {
		return movePlannedMsg{}, err
	}
	if onProgress != nil {
		ctx = progress.WithReporter(ctx, onProgress)
	}
	req := core.MoveReq{Manga: m.ID, Provider: info, To: to}
	plan, err := changes.Plan(ctx, req)
	if err != nil {
		return movePlannedMsg{}, err
	}
	msg := movePlannedMsg{plan: plan}
	// the manga may have changed since the list was loaded: its title now. A new title is
	// a choice: keep it and the folder's name (source only), or the change's default
	if t := to.Info().Title; t != "" && t != plan.Detail.(library.MovePlan).Manga.Title {
		req.SourceOnly = true
		keep, err := changes.Plan(ctx, req)
		if err != nil {
			return movePlannedMsg{}, err
		}
		msg = movePlannedMsg{plan: keep, full: &plan}
	}
	return msg, nil
}

// askTitle asks whether to keep the library title or adopt the new manga's, when they
// differ; else it confirms the move.
func (s *moveState) askTitle(msg movePlannedMsg) {
	if msg.full == nil && msg.fullErr == nil {
		s.askMove(msg.plan)
		return
	}
	keep := msg.plan
	plan := keep.Detail.(library.MovePlan)
	lines := []string{
		i18n.T("tui.library.move.other_title", map[string]string{"title": plan.Manga.Title, "new_title": plan.To.Title, "provider": plan.Provider.ID}),
		"",
		i18n.T("tui.library.move.keep_lines", map[string]string{"key": "k"}),
	}
	indent := func(lines []string) []string {
		for i := range lines {
			lines[i] = "  " + lines[i]
		}
		return lines
	}
	lines = append(lines, indent(plan.FolderLines())...)
	choices := []confirm.Choice{{Key: "k", Label: i18n.T("tui.library.move.keep", nil), Cmd: func() tea.Msg { return moveChosenMsg{plan: keep} }}}
	if msg.full != nil {
		fullPlan := *msg.full
		full := fullPlan.Detail.(library.MovePlan)
		lines = append(lines, i18n.T("tui.library.move.adopt_lines", map[string]string{"key": "a"}), "  "+i18n.T("tui.library.move.title_change", map[string]string{"change": full.TitleChange()}))
		lines = append(lines, indent(full.FolderLines())...)
		choices = append(choices, confirm.Choice{Key: "a", Label: i18n.T("tui.library.move.adopt", nil), Cmd: func() tea.Msg { return moveChosenMsg{plan: fullPlan} }})
	} else {
		lines = append(lines, i18n.T("tui.library.move.cant_adopt", map[string]string{"error": msg.fullErr.Error()}))
	}
	s.Confirm.Choose(i18n.T("tui.library.move.library_title", nil), strings.Join(lines, "\n"), s.View(), choices...)
}

func (s *moveState) askMove(plan core.Plan) {
	mp := plan.Detail.(library.MovePlan)
	// with the screen's ctx: a copy across drives reports its progress, esc stops it
	s.Confirm.Ask(i18n.T("tui.library.move.confirm", nil), strings.Join(plan.Lines, "\n"), s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.move.moving", map[string]string{"title": mp.Manga.Title}), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			if _, err := base.ApplyPlan(ctx, plan, status); err != nil {
				return reloadMsg{}, err
			}
			return reloadMsg{notify: undoNotice(i18n.T("tui.library.move.done", map[string]string{"title": mp.Manga.Title, "provider": mp.Provider.ID, "new_title": mp.To.Title}))}, nil
		}}
	})
}
