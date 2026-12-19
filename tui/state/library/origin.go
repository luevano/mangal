package library

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/state/pick"
)

var _ base.State = (*originState)(nil)

// originState searches the provider the chapters came from for their manga (the library
// title first; alt+i an id): enter shows what setting it does, yes sets it and goes back.
type originState struct {
	*pick.Manga
	confirm.Host
	manga    storage.Manga
	provider string
	// paths are the chapters, none: the provider's chapters without a manga id
	paths []string
}

type originPlannedMsg struct{ plan core.Plan }

// NewOrigin is the search for the site manga of the library manga's chapters from the
// provider: the paths, else those without a manga id.
func NewOrigin(m storage.Manga, provider string, paths []string) base.State {
	s := &originState{manga: m, provider: provider, paths: paths, Host: confirm.NewHost(72, color.Warning)}
	what := i18n.T("tui.library.origin.without_id", nil)
	if len(paths) != 0 {
		what = i18n.N("tui.library.chapters", len(paths), nil)
	}
	s.Manga = pick.NewManga(pick.MangaOptions{
		Title:    i18n.T("tui.library.origin.title", map[string]string{"provider": provider, "what": what, "title": m.Title}),
		Provider: provider,
		Query:    m.Title,
		Action:   i18n.T("tui.library.origin.key.set", nil),
		Pick:     s.planCmd,
	})
	return s
}

func (s *originState) Key() string { return fmt.Sprintf("library-origin/%d", s.manga.ID) }

func (s *originState) Backable() bool                { return s.Host.Backable(s.Manga.Backable()) }
func (s *originState) Inputting() bool               { return s.Host.Inputting(s.Manga.Inputting()) }
func (s *originState) KeyMap() help.KeyMap           { return s.Host.KeyMap(s.Manga.KeyMap()) }
func (s *originState) Resize(size base.Size) tea.Cmd { return s.Host.Resize(size, s.Manga.Resize) }
func (s *originState) View() string                  { return s.Host.View(s.Manga.View) }

func (s *originState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case originPlannedMsg:
		return s.ask(msg.plan)
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return tea.Sequence(base.Back, base.Notify(msg.notify))
	}
	return s.Manga.Update(ctx, msg)
}

func (s *originState) planCmd(ctx context.Context, provider string, manga mangadata.Manga) tea.Cmd {
	// the chapters keep their provider: another one's manga isn't theirs
	if client.CurrentProviderID(provider) != client.CurrentProviderID(s.provider) {
		return base.Notify(i18n.T("tui.library.origin.wrong_provider", map[string]string{"provider": s.provider}))
	}
	info := manga.Info()
	req := core.OriginReq{Manga: s.manga.ID, Provider: s.provider, MangaID: info.ID, Title: info.Title, Paths: s.paths}
	return base.PlanChange(ctx, i18n.T("tui.library.planning", nil), req, func(p core.Plan) tea.Msg { return originPlannedMsg{plan: p} })
}

// ask confirms setting the manga, or says there's nothing to set.
func (s *originState) ask(plan core.Plan) tea.Cmd {
	if plan.Nothing {
		return base.Notify(i18n.T("tui.library.origin.nothing", map[string]string{"lines": strings.Join(plan.Lines, "; ")}))
	}
	s.Confirm.Ask(i18n.T("tui.library.origin.confirm", nil), strings.Join(plan.Lines, "\n"), s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.origin.setting", nil), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			res, err := base.ApplyPlan(ctx, plan, status)
			if err != nil {
				return reloadMsg{}, err
			}
			n, _ := res.Detail.(int)
			return reloadMsg{notify: undoNotice(i18n.T("tui.library.origin.done", map[string]string{"chapters": i18n.N("tui.library.chapters", n, nil), "title": s.manga.Title}))}, nil
		}}
	})
	return nil
}
