package library

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

var _ base.State = (*upgradeState)(nil)

type upgradeItem struct {
	title, desc string
	// manga is the library manga it opens (the library-wide list), 0 for none
	manga int64
	name  string
}

func (i *upgradeItem) FilterValue() string { return i.title }
func (i *upgradeItem) Title() string       { return i.title }
func (i *upgradeItem) Description() string { return i.desc }

// upgradeState is "mangal library upgrade": library-wide the mangas to upgrade (enter
// opens one), a manga's kinds of change with their chapters as ranges, expanded every
// chapter with what it gains. The upgrade key applies it (the library, or the manga); the
// ids key looks up the manga of the chapters without a source id (library ids).
type upgradeState struct {
	list.Screen
	// manga is the library manga (0: the library), title its title
	manga int64
	title string
	// chapters lists every chapter instead of the ranges (a manga's)
	chapters bool
	plan     library.UpgradePlan
	keys     struct{ open, expand, upgrade, ids key.Binding }
}

type upgradeLoadedMsg struct{ plan library.UpgradePlan }

type upgradePlannedMsg struct{ plan core.Plan }

type idsPlannedMsg struct{ plan core.Plan }

// NewUpgrade is the library upgrade screen: of the library manga, 0 for the library.
func NewUpgrade(manga int64, title string) base.State {
	s := &upgradeState{manga: manga, title: title}
	s.keys.open, s.keys.expand, s.keys.upgrade, s.keys.ids = util.Bind(i18n.T("tui.library.upgrade.key.open", nil), "enter"), base.KeyExpandAll, base.KeyUpgrade, base.KeyLookUpIDs
	one, many := i18n.N("tui.library.upgrade.item_manga", 1, nil), i18n.N("tui.library.upgrade.item_manga", 2, nil)
	if manga != 0 {
		one, many = i18n.N("tui.library.upgrade.item_entry", 1, nil), i18n.N("tui.library.upgrade.item_entry", 2, nil)
	}
	s.Screen = list.NewScreen(list.New(2, 1, one, many, []*upgradeItem{}, func(i *upgradeItem) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = newDialog()
	return s
}

func (s *upgradeState) keyMap() help.KeyMap {
	if s.manga == 0 {
		return util.KeyMap{Short: []key.Binding{s.keys.open, s.keys.upgrade, s.keys.ids}}
	}
	return util.KeyMap{Short: []key.Binding{s.keys.expand, s.keys.upgrade, s.keys.ids}}
}

func (s *upgradeState) Key() string { return "library-upgrade/" + strconv.FormatInt(s.manga, 10) }

func (s *upgradeState) Title() base.Title {
	if s.manga == 0 {
		return base.Title{Text: i18n.T("tui.library.upgrade.title", nil)}
	}
	return base.Title{Text: i18n.T("tui.library.upgrade.title_manga", map[string]string{"title": s.title})}
}

func (s *upgradeState) Subtitle() string {
	var parts []string
	for _, k := range s.plan.Kinds {
		parts = append(parts, fmt.Sprintf("%s %s", k.Kind, i18n.N("tui.library.chapters", k.Chapters, nil)))
	}
	if s.plan.Unfillable != 0 {
		parts = append(parts, i18n.T("tui.library.upgrade.no_provider", map[string]string{"count": strconv.Itoa(s.plan.Unfillable)}))
	}
	if s.manga == 0 {
		parts = append(parts, i18n.T("tui.library.upgrade.up_to_date", map[string]string{"count": strconv.Itoa(s.plan.UpToDate)}))
	}
	if len(parts) == 0 {
		return i18n.T("tui.library.upgrade.nothing_lower", nil)
	}
	return strings.Join(parts, " · ")
}

func (s *upgradeState) Init(ctx context.Context) tea.Cmd { return s.reload(ctx) }

func (s *upgradeState) reload(ctx context.Context) tea.Cmd {
	manga := s.manga
	return base.Load(ctx, i18n.T("tui.library.upgrade.loading", nil), func(ctx context.Context) (upgradeLoadedMsg, error) {
		lib, err := base.Library()
		if err != nil {
			return upgradeLoadedMsg{}, err
		}
		plan, err := lib.Upgrade(ctx, manga, false)
		return upgradeLoadedMsg{plan: plan}, err
	}, func(msg upgradeLoadedMsg) tea.Msg { return msg })
}

// items are the plan's lines at the screen's level.
func (s *upgradeState) items() []_list.Item {
	var items []_list.Item
	for _, m := range s.plan.Mangas {
		if s.manga == 0 {
			var parts []string
			for _, k := range m.Kinds {
				parts = append(parts, fmt.Sprintf("%s %d", k.Kind, k.Chapters))
			}
			if len(m.Unfillable) != 0 {
				parts = append(parts, i18n.T("tui.library.upgrade.no_provider", map[string]string{"count": strconv.Itoa(len(m.Unfillable))}))
			}
			items = append(items, &upgradeItem{title: m.Title, desc: strings.Join(parts, ", "), manga: m.ID, name: m.Title})
			continue
		}
		if s.chapters {
			for _, ch := range m.Chapters {
				var gains []string
				for _, c := range ch.Changes {
					g := c.Field
					if c.After != "" {
						g += " " + strings.TrimSpace(c.Before) + " -> " + c.After
					}
					gains = append(gains, g)
				}
				desc := ch.Path
				if ch.Writer != "" {
					desc = ch.Writer + " · " + desc
				}
				items = append(items, &upgradeItem{title: i18n.T("tui.library.upgrade.chapter", map[string]string{"chapter": stringutil.FormatFloat32(ch.Chapter), "gains": strings.Join(gains, ", ")}), desc: desc})
			}
		} else {
			for _, k := range m.Kinds {
				items = append(items, &upgradeItem{title: library.ChaptersLabel(k.Ranges), desc: k.What})
			}
		}
		if m.UnfillableRanges != "" {
			items = append(items, &upgradeItem{title: library.ChaptersLabel(m.UnfillableRanges), desc: i18n.T("tui.library.upgrade.unfillable", nil)})
		}
	}
	return items
}

func (s *upgradeState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case upgradeLoadedMsg:
		s.plan = msg.plan
		return s.List.SetItemsKeep(s.items())
	case upgradePlannedMsg:
		return s.ask(msg.plan)
	case idsPlannedMsg:
		return s.askIDs(msg.plan)
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return withNotify(s.reload(ctx), msg.notify)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		switch {
		case key.Matches(msg, s.keys.upgrade):
			if base.Busy(ctx) {
				return base.Notify(busyNotice)
			}
			return base.PlanChange(ctx, i18n.T("tui.library.upgrade.planning", nil), core.UpgradeReq{Manga: s.manga}, func(p core.Plan) tea.Msg { return upgradePlannedMsg{plan: p} })
		case key.Matches(msg, s.keys.ids):
			if base.Busy(ctx) {
				return base.Notify(busyNotice)
			}
			return base.PlanChange(ctx, i18n.T("tui.library.upgrade.planning_lookup", nil), core.IDLookupReq{Manga: s.manga}, func(p core.Plan) tea.Msg { return idsPlannedMsg{plan: p} })
		case s.manga != 0 && key.Matches(msg, s.keys.expand):
			s.chapters = !s.chapters
			return s.List.SetItems(s.items())
		case s.manga == 0 && key.Matches(msg, s.keys.open):
			if i, ok := s.List.SelectedItem().(*upgradeItem); ok && i.manga != 0 {
				id, title := i.manga, i.name
				return func() tea.Msg { return NewUpgrade(id, title) }
			}
			return nil
		}
	}
	return s.List.Update(msg)
}

// ask confirms the upgrade's plan, or says there's nothing to upgrade.
func (s *upgradeState) ask(plan core.Plan) tea.Cmd {
	if plan.Nothing {
		return base.Notify(i18n.T("tui.library.upgrade.nothing", nil))
	}
	lines := append(append([]string{}, plan.Lines...), plan.Warnings...)
	summary := plan.Summary
	s.Confirm.Ask(i18n.T("health.step.upgrade", nil), strings.Join(lines, "\n")+"\n\n"+strings.ToUpper(summary[:1])+summary[1:]+"?", s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.upgrade.upgrading", nil), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			if _, err := base.ApplyPlan(ctx, plan, status); err != nil {
				return reloadMsg{}, err
			}
			return reloadMsg{notify: undoNotice(i18n.T("tui.library.upgrade.done", nil))}, nil
		}}
	})
	return nil
}

// askIDs confirms the id lookup's plan (the chapters per site), or says there's none.
func (s *upgradeState) askIDs(plan core.Plan) tea.Cmd {
	if plan.Nothing {
		return base.Notify(NoIDsToLookUp(plan))
	}
	apply := ApplyIDs(plan)
	s.Confirm.Ask(i18n.T("tui.library.upgrade.look_up_title", nil), IDsQuestion(plan), s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.upgrade.looking_up", nil), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			notice, err := apply(ctx, status)
			return reloadMsg{notify: notice}, err
		}}
	})
	return nil
}

// NoIDsToLookUp says why an id lookup has nothing to ask: its plan's lines (the sites that
// can't be looked up).
func NoIDsToLookUp(plan core.Plan) string {
	return strings.Join(plan.Lines, "; ")
}

// IDsQuestion asks to apply the id lookup's plan: the chapters per site.
func IDsQuestion(plan core.Plan) string {
	return strings.Join(plan.Lines, "\n") + "\n\n" + i18n.T("tui.library.upgrade.ask_sites", map[string]string{"summary": plan.Summary})
}

// ApplyIDs applies the id lookup's plan, its notice what each site gave.
func ApplyIDs(plan core.Plan) func(ctx context.Context, status func(string)) (string, error) {
	return func(ctx context.Context, status func(string)) (string, error) {
		res, err := base.ApplyPlan(ctx, plan, status)
		if err != nil {
			return "", err
		}
		var lines []string
		for _, l := range res.Lines {
			lines = append(lines, l.Text)
		}
		n, _ := res.Detail.(int)
		notice := i18n.T("tui.library.upgrade.recorded", map[string]string{"chapters": i18n.N("tui.library.chapters", n, nil)})
		if len(lines) != 0 {
			notice += ": " + strings.Join(lines, "; ")
		}
		if n == 0 {
			return notice, nil
		}
		return undoNotice(notice), nil
	}
}
