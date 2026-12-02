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
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/state/pick"
	stringutil "github.com/luevano/mangal/v5/util/string"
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
	what := "its chapters without a manga id"
	if len(paths) != 0 {
		what = stringutil.Quantify(len(paths), "chapter", "chapters")
	}
	s.Manga = pick.NewManga(pick.MangaOptions{
		Title:    fmt.Sprintf("The %s manga of %s of %s", provider, what, m.Title),
		Provider: provider,
		Query:    m.Title,
		Action:   "set it",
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
		return base.Notify(fmt.Sprintf("The chapters came from %s: pick one of its mangas", s.provider))
	}
	info := manga.Info()
	req := core.OriginReq{Manga: s.manga.ID, Provider: s.provider, MangaID: info.ID, Title: info.Title, Paths: s.paths}
	return base.PlanChange(ctx, "Planning", req, func(p core.Plan) tea.Msg { return originPlannedMsg{plan: p} })
}

// ask confirms setting the manga, or says there's nothing to set.
func (s *originState) ask(plan core.Plan) tea.Cmd {
	if plan.Nothing {
		return base.Notify("Nothing to set: " + strings.Join(plan.Lines, "; "))
	}
	s.Confirm.Ask("Set", strings.Join(plan.Lines, "\n"), s.View(), func() tea.Msg {
		return actionMsg{label: "Setting the site manga", do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			res, err := base.ApplyPlan(ctx, plan, status)
			if err != nil {
				return reloadMsg{}, err
			}
			n, _ := res.Detail.(int)
			return reloadMsg{notify: undoNotice(fmt.Sprintf("set the site manga of %s of %s", stringutil.Quantify(n, "chapter", "chapters"), s.manga.Title))}, nil
		}}
	})
	return nil
}
