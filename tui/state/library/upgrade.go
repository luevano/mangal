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
	s.keys.open, s.keys.expand, s.keys.upgrade, s.keys.ids = util.Bind("its chapters", "enter"), base.KeyExpandAll, base.KeyUpgrade, base.KeyLookUpIDs
	one, many := "manga", "mangas"
	if manga != 0 {
		one, many = "entry", "entries"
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
		return base.Title{Text: "Upgrade the chapters"}
	}
	return base.Title{Text: "Upgrade " + s.title}
}

func (s *upgradeState) Subtitle() string {
	var parts []string
	for _, k := range s.plan.Kinds {
		parts = append(parts, fmt.Sprintf("%s %s", k.Kind, stringutil.Quantify(k.Chapters, "chapter", "chapters")))
	}
	if s.plan.Unfillable != 0 {
		parts = append(parts, fmt.Sprintf("no source %d", s.plan.Unfillable))
	}
	if s.manga == 0 {
		parts = append(parts, fmt.Sprintf("%d up to date", s.plan.UpToDate))
	}
	if len(parts) == 0 {
		return "nothing to upgrade"
	}
	return strings.Join(parts, " · ")
}

func (s *upgradeState) Init(ctx context.Context) tea.Cmd { return s.reload(ctx) }

func (s *upgradeState) reload(ctx context.Context) tea.Cmd {
	manga := s.manga
	return base.Load(ctx, "Looking at the chapters", func(ctx context.Context) (upgradeLoadedMsg, error) {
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
				parts = append(parts, fmt.Sprintf("no source %d", len(m.Unfillable)))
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
				items = append(items, &upgradeItem{title: "chapter " + stringutil.FormatFloat32(ch.Chapter) + ": " + strings.Join(gains, ", "), desc: desc})
			}
		} else {
			for _, k := range m.Kinds {
				items = append(items, &upgradeItem{title: library.ChaptersLabel(k.Ranges), desc: k.What})
			}
		}
		if m.UnfillableRanges != "" {
			items = append(items, &upgradeItem{title: library.ChaptersLabel(m.UnfillableRanges), desc: "no source to give them a provider manga (library move, watch add)"})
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
			return base.PlanChange(ctx, "Planning the upgrade", core.UpgradeReq{Manga: s.manga}, func(p core.Plan) tea.Msg { return upgradePlannedMsg{plan: p} })
		case key.Matches(msg, s.keys.ids):
			if base.Busy(ctx) {
				return base.Notify(busyNotice)
			}
			return base.PlanChange(ctx, "Planning the id lookup", core.IDLookupReq{Manga: s.manga}, func(p core.Plan) tea.Msg { return idsPlannedMsg{plan: p} })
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
		return base.Notify("Nothing to upgrade")
	}
	lines := append(append([]string{}, plan.Lines...), plan.Warnings...)
	summary := plan.Summary
	s.Confirm.Ask("Upgrade", strings.Join(lines, "\n")+"\n\n"+strings.ToUpper(summary[:1])+summary[1:]+"?", s.View(), func() tea.Msg {
		return actionMsg{label: "Upgrading the chapters", do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			if _, err := base.ApplyPlan(ctx, plan, status); err != nil {
				return reloadMsg{}, err
			}
			return reloadMsg{notify: undoNotice("upgraded")}, nil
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
	s.Confirm.Ask("Look up", IDsQuestion(plan), s.View(), func() tea.Msg {
		return actionMsg{label: "Looking up the manga ids", do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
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
	return strings.Join(plan.Lines, "\n") + "\n\nAsk the sites, " + plan.Summary + "?"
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
		notice := fmt.Sprintf("recorded the manga id of %s", stringutil.Quantify(n, "chapter", "chapters"))
		if len(lines) != 0 {
			notice += ": " + strings.Join(lines, "; ")
		}
		if n == 0 {
			return notice, nil
		}
		return undoNotice(notice), nil
	}
}
