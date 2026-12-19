// Package health is the TUI's health screen: the problems of the library and the watches
// (package health), what fixes them, and the fixes it can apply.
package health

import (
	"errors"
	gocolor "image/color"

	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/accounts"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/list"
	tuilibrary "github.com/luevano/mangal/v5/tui/state/library"
	"github.com/luevano/mangal/v5/tui/state/migrate"
	"github.com/luevano/mangal/v5/tui/state/watches"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*state)(nil)

var severityColors = map[health.Severity]gocolor.Color{
	health.Error:   color.Error,
	health.Warning: color.Warning,
	health.Info:    color.Secondary,
}

type item struct {
	s *state
	f health.Finding
}

func (i *item) FilterValue() string {
	return i.f.Subject.String() + " " + i.f.Check + " " + i.f.Message
}

func (i *item) Title() string {
	// with a filter on, the list highlights the matches by rune position: plain then
	subject := i.f.Subject.String()
	if i.s != nil && !i.s.List.Unfiltered() {
		return subject + " " + i.f.Check
	}
	sev := lipgloss.NewStyle().Foreground(severityColors[i.f.Severity])
	return subject + " " + sev.Render(i.f.Check+" "+string(i.f.Severity))
}

func (i *item) Description() string {
	if i.f.Dismissed {
		return i.f.Message + "\n" + i18n.T("tui.health.dismissed_hint", map[string]string{"key": i.s.keys.dismiss.Help().Key})
	}
	return i.f.Message + "\n" + i.s.hint(i.f)
}

// hint is what the keys do on the finding: "enter watch details · x resume".
func (s *state) hint(f health.Finding) string {
	var parts []string
	if what := jumpLabel(f); what != "" {
		parts = append(parts, "enter "+i18n.T(what, map[string]string{"count": strconv.Itoa(len(f.Items))}))
	}
	if what := applyLabel(f); what != "" {
		parts = append(parts, s.keys.apply.Help().Key+" "+what)
	}
	if a := f.Fix.Action; a != nil && a.Kind == health.ActionMerge {
		parts = append(parts, s.keys.merge.Help().Key+" "+i18n.T("tui.health.hint.merge", nil))
	}
	if f.Check == "L12" && len(f.Items) != 0 {
		parts = append(parts, s.keys.upgrade.Help().Key+" "+i18n.T("tui.health.hint.upgrade", nil))
	}
	if f.Check == "L12" && (f.Subject.Kind != "manga" || noSourceID(f)) {
		parts = append(parts, s.keys.ids.Help().Key+" "+i18n.T("tui.health.hint.look_up_ids", nil))
	}
	if noSourceID(f) {
		parts = append(parts, s.keys.origin.Help().Key+" "+i18n.T("tui.health.hint.set_origin", nil))
	}
	if where := stepsWhere(f.Fix.Steps); len(parts) == 0 && len(where) != 0 {
		parts = append(parts, where[0])
	}
	return strings.Join(parts, " · ")
}

// noSourceID is true for an L12 item: a manga's chapters of a provider (Part) without a
// source id, fixed by setting their site manga (not those their site no longer has).
func noSourceID(f health.Finding) bool {
	return f.Check == "L12" && f.Subject.Kind == "manga" && f.Part != "" &&
		slices.ContainsFunc(f.Fix.Steps, func(a health.Action) bool { return a.Kind == health.ActionOrigin })
}

// jumpLabel is where enter goes from the finding (its message id, args count), "" when nowhere.
func jumpLabel(f health.Finding) string {
	switch {
	case len(f.Items) != 0:
		return "tui.health.jump.list"
	case f.Fix.Action != nil && f.Fix.Action.Kind == health.ActionRename:
		return "tui.health.jump.rename"
	case f.Check == "M1" || f.Check == "M2" || f.Check == "M3" || f.Check == "M5":
		return "tui.health.jump.links"
	case f.Check == "L3" || f.Check == "W8":
		return "tui.health.jump.migrate"
	case f.Check == "L6":
		return "tui.health.jump.trash"
	case f.Check == "L12" && f.Subject.Kind != "manga":
		return "tui.health.jump.upgrade"
	case f.Check == "A1" && f.Subject.Name != "Lua providers" && f.Subject.Name != "storage":
		return "tui.health.jump.accounts"
	case f.Subject.Kind == "watch":
		return "tui.health.jump.watch"
	case f.Subject.Kind == "manga":
		return "tui.health.jump.manga"
	}
	return ""
}

// applyLabel is what the apply key does on the finding, "" when nothing.
func applyLabel(f health.Finding) string {
	a := f.Fix.Action
	if a == nil {
		return ""
	}
	switch a.Kind {
	case health.ActionResume:
		return i18n.T("tui.health.apply.resume", nil)
	case health.ActionHold:
		switch a.Mark {
		case "":
			return i18n.T("tui.health.apply.clear_hold", nil)
		case watch.MarkProvider:
			return i18n.T("tui.health.apply.hold", map[string]string{"mark": i18n.T("plan.health_fix.needs_provider", nil)})
		}
		return i18n.T("tui.health.apply.hold", map[string]string{"mark": a.Mark})
	case health.ActionWatch:
		return i18n.T("tui.health.apply.watch", nil)
	case health.ActionLink:
		name := client.SourceName(a.Source)
		if len(a.IDs) == 1 {
			return i18n.T("tui.health.apply.bind", map[string]string{"site": name, "site_id": a.IDs[0]})
		}
		return i18n.T("tui.health.apply.bind", map[string]string{"site": name, "site_id": strings.Join(a.IDs, " "+i18n.T("tui.health.or", nil)+" ")})
	case health.ActionPick:
		return i18n.T("tui.health.apply.pick", map[string]string{"ids": strings.Join(a.IDs, " "+i18n.T("tui.health.or", nil)+" ")})
	case health.ActionMerge:
		return i18n.T("tui.health.hint.merge", nil)
	case health.ActionMark:
		if len(a.Mangas) > 1 {
			return i18n.N("tui.health.apply.mark_folders", len(a.Mangas), nil)
		}
		return i18n.T("tui.health.apply.mark", nil)
	case health.ActionForget:
		return i18n.T("tui.health.apply.forget", nil)
	case health.ActionScan:
		return i18n.T("tui.health.apply.scan", nil)
	case health.ActionRename:
		if len(a.Paths) > 1 {
			return i18n.T("tui.health.apply.rename_n", map[string]string{"count": strconv.Itoa(len(a.Paths))})
		}
		return i18n.T("tui.health.apply.rename", nil)
	case health.ActionEmptyTrash:
		return i18n.T("tui.health.apply.empty", nil)
	case health.ActionUseVersion:
		return i18n.T("tui.health.apply.use_version", nil)
	case health.ActionVersionFiles:
		return i18n.T("tui.health.apply.version_files", nil)
	case health.ActionSources:
		switch {
		case len(a.IDs) > 1:
			return i18n.T("tui.health.apply.pick", map[string]string{"ids": strings.Join(a.IDs, " "+i18n.T("tui.health.or", nil)+" ")})
		case len(a.Mangas) > 1:
			return i18n.T("tui.health.apply.sources_n", map[string]string{"count": strconv.Itoa(len(a.Mangas))})
		}
		return i18n.T("tui.health.apply.sources", nil)
	case health.ActionBackups:
		if len(a.Mangas) > 1 {
			return i18n.T("tui.health.apply.backups_n", map[string]string{"count": strconv.Itoa(len(a.Mangas))})
		}
		return i18n.T("tui.health.apply.backups", nil)
	}
	return ""
}

// state is the findings, or a summary finding's items (summary set): those don't reload.
type state struct {
	list.Screen
	report health.Report
	// network is true when the last run did the network checks
	network bool
	loaded  bool
	// category shows only its findings, "" all
	category health.Category
	summary  *health.Finding
	// applied are the library mangas whose watch was added here
	applied map[int64]bool
	// fixing is the finding whose library fix was asked last
	fixing *health.Finding
	// all shows the dismissed findings too
	all  bool
	keys keyMap
}

type keyMap struct {
	jump, apply, merge, ids, origin, upgrade, info, network, refresh, next, dismiss, showAll key.Binding
}

// loadedMsg is a finished run.
type loadedMsg struct {
	report  health.Report
	network bool
}

// changedMsg is a fix applied: reload, then notify. applied is the library manga a watch
// was added for, 0 if none.
type changedMsg struct {
	notify  string
	applied int64
	// lib is a library fix: a summary drops the finding it was applied to
	lib bool
}

// linkMsg opens the links screen of the library manga, planning the link.
type linkMsg struct {
	manga int64
	code  lmmeta.IDCode
	id    string
}

// pushMsg opens a screen once its data loaded.
type pushMsg struct{ state base.State }

// maxChoices is how many numbered choices a question has: one key each, 1 to 9.
const maxChoices = 9

// choiceMsg asks to choose (the link's id, the merge's keep), once its data loaded.
type choiceMsg struct {
	title, message string
	choices        []confirm.Choice
}

// New is the health screen.
func New() base.State {
	return newState(nil)
}

func newState(summary *health.Finding) *state {
	s := &state{
		summary: summary,
		applied: map[int64]bool{},
		keys: keyMap{
			jump:    util.Bind(i18n.T("tui.health.key.open", nil), "enter"),
			apply:   base.KeyApplyFix,
			merge:   base.KeyMerge,
			ids:     base.KeyLookUpIDs,
			origin:  base.KeySetOrigin,
			upgrade: base.KeyUpgrade,
			info:    base.KeyInfo,
			network: base.KeyNetwork,
			refresh: base.KeyRefresh,
			next:    base.KeyNext,
			dismiss: base.KeyDismiss,
			showAll: base.KeyShowDismissed,
		},
	}
	s.Screen = list.NewScreen(list.New(3, 1, i18n.N("tui.health.item", 1, nil), i18n.N("tui.health.item", 2, nil), []*item{}, func(i *item) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = confirm.NewDialog(50, color.Warning)
	if summary != nil {
		s.report = health.Report{Findings: summary.Items}
		s.loaded = true
		s.setItems()
	}
	return s
}

func (s *state) keyMap() help.KeyMap {
	k := s.keys
	if s.summary != nil && s.summary.Check == "L12" {
		return util.KeyMap{Short: []key.Binding{k.jump, k.origin, k.ids, k.info, k.dismiss}}
	}
	if s.summary != nil {
		return util.KeyMap{Short: []key.Binding{k.jump, k.apply, k.info, k.dismiss}}
	}
	short := []key.Binding{k.jump, k.apply, k.merge, k.network, k.next, k.dismiss}
	return util.KeyMap{Short: short, Full: [][]key.Binding{append(short, k.ids, k.upgrade, k.info, k.refresh, k.showAll)}}
}

func (s *state) Key() string {
	if s.summary != nil {
		return "health/" + s.summary.Check + "/" + s.summary.Subject.String()
	}
	return "health"
}

func (s *state) Title() base.Title {
	if s.summary != nil {
		return base.Title{Text: i18n.T("tui.health.title_check", map[string]string{"check": s.summary.Check})}
	}
	return base.Title{Text: i18n.T("tui.health.title", nil)}
}

func (s *state) Subtitle() string {
	parts := []string{s.List.Subtitle()}
	if s.summary != nil {
		return strings.Join(append(parts, s.summary.Message), " · ")
	}
	if s.category != "" {
		parts = append(parts, string(s.category))
	} else if s.loaded {
		parts = append(parts, i18n.T("tui.health.all", map[string]string{"key": s.keys.next.Help().Key}))
	}
	if s.network {
		parts = append(parts, i18n.T("tui.health.network", nil))
	} else if s.loaded {
		parts = append(parts, i18n.T("tui.health.offline", map[string]string{"key": s.keys.network.Help().Key}))
	}
	return strings.Join(parts, " · ")
}

func (s *state) Status() string {
	if !s.loaded || s.summary != nil {
		return s.List.Status()
	}
	c := s.report.Counts
	status := i18n.T("tui.health.counts", map[string]string{"errors": i18n.N("tui.health.errors", c.Error, nil), "warnings": i18n.N("tui.health.warnings", c.Warning, nil), "info": strconv.Itoa(c.Info)})
	if n := s.report.Dismissed; n > 0 {
		hidden := i18n.T("tui.health.dismissed_shows", map[string]string{"count": strconv.Itoa(n), "key": s.keys.showAll.Help().Key})
		if s.all {
			hidden = i18n.T("tui.health.dismissed_hides", map[string]string{"count": strconv.Itoa(n), "key": s.keys.showAll.Help().Key})
		}
		status += " · " + hidden
	}
	if n := len(s.report.Errors); n > 0 {
		status += " · " + i18n.N("tui.health.couldnt_run_n", n, map[string]string{"key": s.keys.info.Help().Key})
	}
	return status
}

func (s *state) Init(ctx context.Context) tea.Cmd {
	if s.summary != nil {
		return nil
	}
	return s.load(ctx, false)
}

// load runs the checks, the network ones too with network.
func (s *state) load(ctx context.Context, network bool) tea.Cmd {
	label := i18n.T("tui.health.checking", nil)
	if network {
		label = i18n.T("tui.health.checking_network", nil)
	}
	all := s.all
	return base.LoadWithStatus(ctx, label, func(ctx context.Context, status func(string)) (loadedMsg, error) {
		c, err := base.Services()
		if err != nil {
			return loadedMsg{}, err
		}
		report, err := c.Health.Report(base.WithStatus(ctx, status), health.Options{Network: network, All: all})
		return loadedMsg{report: report, network: network}, err
	}, func(msg loadedMsg) tea.Msg { return msg })
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case loadedMsg:
		if s.summary != nil {
			s.onSummaryLoaded(msg.report)
			return s.setItems()
		}
		s.onLoaded(msg)
		return s.setItems()
	case base.RestoredMsg:
		if s.summary != nil {
			// back from a fix's screen (L12's set source manga): its items again, offline
			if s.summary.Network || health.IsNetwork(s.summary.Check) {
				return nil
			}
			return s.load(ctx, false)
		}
		// offline: the network findings stay while their manga isn't watched
		return s.load(ctx, false)
	case fixMsg:
		return s.runFix(ctx, msg)
	case libMsg:
		return s.runLib(ctx, msg)
	case fixPlannedMsg:
		return s.askPlanned(msg)
	case trashCheckedMsg:
		return s.askEmptyTrash(msg)
	case idsPlannedMsg:
		return s.askIDs(msg.plan)
	case linkMsg:
		return loadManga(ctx, msg.manga, func(m storage.Manga) (tea.Msg, error) {
			return pushMsg{state: tuilibrary.NewLinks(m, library.Links{msg.code: msg.id})}, nil
		})
	case dismissedMsg:
		return s.onDismissed(ctx, msg)
	case changedMsg:
		if msg.applied != 0 {
			s.applied[msg.applied] = true
		}
		if s.summary != nil {
			s.dropApplied()
			if msg.lib && s.fixing != nil {
				fixed := *s.fixing
				s.report.Findings = slices.DeleteFunc(s.report.Findings, func(f health.Finding) bool {
					return f.Check == fixed.Check && f.Subject == fixed.Subject && f.Message == fixed.Message
				})
			}
			return tea.Batch(s.setItems(), base.Notify(msg.notify))
		}
		return tea.Batch(s.load(ctx, false), base.Notify(msg.notify))
	case pushMsg:
		return func() tea.Msg { return msg.state }
	case choiceMsg:
		s.Confirm.Choose(msg.title, msg.message, s.View(), msg.choices...)
		return nil
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		if cmd, ok := s.updateKey(ctx, msg); ok {
			return cmd
		}
	}
	return s.List.Update(msg)
}

// onLoaded keeps the run, with the network findings of the last network run that still
// hold when this one is offline (health.KeepNetwork).
func (s *state) onLoaded(msg loadedMsg) {
	if !msg.network && s.network {
		msg.report = health.KeepNetwork(s.report, msg.report)
		msg.network = true
	}
	s.report, s.network, s.loaded = msg.report, msg.network, true
	if s.category != "" && !slices.ContainsFunc(s.report.Findings, func(f health.Finding) bool { return f.Category == s.category }) {
		s.category = ""
	}
}

// onSummaryLoaded takes the summary's items from a new report: none once it's gone.
func (s *state) onSummaryLoaded(report health.Report) {
	s.report.Findings = nil
	for _, f := range report.Findings {
		if f.Check == s.summary.Check && f.Subject == s.summary.Subject {
			s.report.Findings = f.Items
		}
	}
	s.dropApplied()
}

// dropApplied drops the summary's items whose watch was added (they're watched now).
func (s *state) dropApplied() {
	s.report.Findings = slices.DeleteFunc(s.report.Findings, func(f health.Finding) bool {
		return f.Fix.Action != nil && f.Fix.Action.Kind == health.ActionWatch && s.applied[f.Subject.ID]
	})
}

func (s *state) setItems() tea.Cmd {
	var items []_list.Item
	for _, f := range s.report.Findings {
		if s.category == "" || f.Category == s.category {
			items = append(items, &item{s: s, f: f})
		}
	}
	return s.List.SetItemsKeep(items)
}

// nextCategory is the category after the shown one that has findings, "" (all) after the
// last.
func (s *state) nextCategory() health.Category {
	i := slices.Index(health.Categories, s.category)
	for _, c := range health.Categories[i+1:] {
		if s.report.Counts.ByCategory[c] > 0 {
			return c
		}
	}
	return ""
}

func (s *state) updateKey(ctx context.Context, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if s.summary == nil {
		switch {
		case key.Matches(msg, s.keys.refresh):
			if base.Busy(ctx) {
				return nil, true
			}
			return s.load(ctx, s.network), true
		case key.Matches(msg, s.keys.network):
			if base.Busy(ctx) {
				return nil, true
			}
			return s.load(ctx, true), true
		case key.Matches(msg, s.keys.next):
			s.category = s.nextCategory()
			return s.setItems(), true
		case key.Matches(msg, s.keys.showAll):
			if base.Busy(ctx) {
				return nil, true
			}
			s.all = !s.all
			return s.load(ctx, s.network), true
		}
	}
	it, ok := s.List.SelectedItem().(*item)
	if !ok {
		if key.Matches(msg, s.keys.info) && len(s.report.Errors) != 0 {
			return base.Viewport(i18n.T("tui.health.title", nil), i18n.T("tui.health.couldnt_run", nil)+"\n  "+strings.Join(s.report.Errors, "\n  "), color.Warning), true
		}
		return nil, false
	}
	f := it.f
	switch {
	case key.Matches(msg, s.keys.jump):
		return s.jump(ctx, f), true
	case key.Matches(msg, s.keys.info):
		return base.Viewport(f.Subject.String(), s.info(f), severityColor(f.Severity)), true
	case key.Matches(msg, s.keys.apply):
		return s.apply(ctx, f), true
	case key.Matches(msg, s.keys.dismiss):
		return s.dismiss(ctx, f), true
	case key.Matches(msg, s.keys.merge):
		if a := f.Fix.Action; a != nil && a.Kind == health.ActionMerge {
			return s.merge(ctx, a), true
		}
		return base.Notify(i18n.T("tui.health.not_duplicate", nil)), true
	case key.Matches(msg, s.keys.ids):
		if f.Check != "L12" || f.Subject.Kind == "manga" && !noSourceID(f) {
			return base.Notify(i18n.T("tui.health.not_l12", nil)), true
		}
		req := core.IDLookupReq{}
		if noSourceID(f) {
			req = core.IDLookupReq{Manga: f.Subject.ID, Providers: []string{f.Part}}
		}
		return base.PlanChange(ctx, i18n.T("tui.health.planning_lookup", nil), req, func(p core.Plan) tea.Msg { return idsPlannedMsg{plan: p} }), true
	case key.Matches(msg, s.keys.upgrade) && f.Check == "L12":
		return func() tea.Msg { return tuilibrary.NewUpgrade(0, "") }, true
	case key.Matches(msg, s.keys.origin):
		if !noSourceID(f) {
			return base.Notify(i18n.T("tui.health.not_l12_origin", nil)), true
		}
		provider := f.Part
		return loadManga(ctx, f.Subject.ID, func(m storage.Manga) (tea.Msg, error) {
			return pushMsg{state: tuilibrary.NewOrigin(m, provider, nil)}, nil
		}), true
	}
	return nil, false
}

func severityColor(sev health.Severity) gocolor.Color {
	switch sev {
	case health.Error:
		return color.Error
	case health.Warning:
		return color.Warning
	}
	return color.Accent
}

// info is the whole finding: details, fix commands and note, and the run's errors.
func (s *state) info(f health.Finding) string {
	lines := []string{fmt.Sprintf("%s (%s, %s): %s", f.Check, f.Category, f.Severity, f.Message)}
	for _, d := range f.Details {
		lines = append(lines, "  "+d)
	}
	for _, w := range stepsWhere(f.Fix.Steps) {
		lines = append(lines, i18n.T("tui.health.fix", map[string]string{"where": w}))
	}
	if note := f.Fix.NoteText(); note != "" {
		lines = append(lines, "("+note+")")
	}
	if len(s.report.Errors) != 0 {
		lines = append(lines, "", i18n.T("tui.health.couldnt_run", nil))
		for _, e := range s.report.Errors {
			lines = append(lines, "  "+e)
		}
	}
	return strings.Join(lines, "\n")
}

// jump opens the screen of the finding.
func (s *state) jump(ctx context.Context, f health.Finding) tea.Cmd {
	switch what := jumpLabel(f); {
	case what == "":
		return base.Notify(i18n.T("tui.health.nothing_to_open", nil))
	case len(f.Items) != 0:
		summary := f
		return func() tea.Msg { return newState(&summary) }
	case what == "tui.health.jump.migrate":
		return func() tea.Msg { return migrate.New() }
	case what == "tui.health.jump.upgrade":
		return func() tea.Msg { return tuilibrary.NewUpgrade(0, "") }
	case what == "tui.health.jump.rename":
		paths := f.Fix.Action.Paths
		return func() tea.Msg {
			state, err := tuilibrary.NewRename(paths)
			if err != nil {
				return err
			}
			return state
		}
	case what == "tui.health.jump.accounts":
		return func() tea.Msg { return accounts.New(false) }
	case what == "tui.health.jump.trash":
		return func() tea.Msg {
			state, err := tuilibrary.NewTrash()
			if err != nil {
				return err
			}
			return state
		}
	case what == "tui.health.jump.links":
		return loadManga(ctx, f.Subject.ID, func(m storage.Manga) (tea.Msg, error) {
			return pushMsg{state: tuilibrary.NewLinks(m, nil)}, nil
		})
	case what == "tui.health.jump.watch":
		id := f.Subject.ID
		return base.Load(ctx, i18n.T("tui.health.loading_watch", nil), func(ctx context.Context) (pushMsg, error) {
			m, err := watches.Connect(ctx)
			if err != nil {
				return pushMsg{}, err
			}
			w, err := m.Get(ctx, id)
			if err != nil {
				return pushMsg{}, err
			}
			return pushMsg{state: watches.NewDetails(w)}, nil
		}, func(msg pushMsg) tea.Msg { return msg })
	default:
		return loadManga(ctx, f.Subject.ID, func(m storage.Manga) (tea.Msg, error) {
			state, err := tuilibrary.NewManga(m)
			return pushMsg{state: state}, err
		})
	}
}

// loadManga loads the library manga, then makes the msg of it.
func loadManga(ctx context.Context, id int64, then func(storage.Manga) (tea.Msg, error)) tea.Cmd {
	return base.Load(ctx, i18n.T("tui.health.loading_manga", nil), func(ctx context.Context) (tea.Msg, error) {
		lib, err := base.Library()
		if err != nil {
			return nil, err
		}
		m, err := lib.Manga(ctx, id)
		if errors.Is(err, core.ErrNotFound) {
			return base.NotificationMsg{Message: i18n.T("tui.health.manga_gone", map[string]string{"manga": strconv.FormatInt(id, 10)})}, nil
		}
		if err != nil {
			return nil, err
		}
		return then(m)
	}, func(msg tea.Msg) tea.Msg { return msg })
}

// apply applies the finding's fix, after a confirm (the links' and merge's screens ask
// theirs).
func (s *state) apply(ctx context.Context, f health.Finding) tea.Cmd {
	a := f.Fix.Action
	if a == nil {
		if where := stepsWhere(f.Fix.Steps); len(where) != 0 {
			return base.Notify(i18n.T("tui.health.no_fix_see", map[string]string{"where": where[0]}))
		}
		return base.Notify(i18n.T("tui.health.no_fix", nil))
	}
	if base.Busy(ctx) {
		return nil
	}
	switch a.Kind {
	case health.ActionResume:
		s.Confirm.Ask(i18n.T("health.fix.resume", nil), i18n.T("tui.health.resume_ask", map[string]string{"watch": strconv.FormatInt(a.Watch, 10), "title": f.Subject.Name}), s.View(), fix(i18n.T("tui.health.resuming", nil), f, true, 0))
	case health.ActionHold:
		var message, label string
		switch a.Mark {
		case "":
			message, label = i18n.T("tui.health.clear_hold_ask", map[string]string{"title": f.Subject.Name}), i18n.T("tui.health.clearing_hold", nil)
		case watch.MarkProvider:
			message, label = i18n.T("tui.health.hold_provider_ask", map[string]string{"title": f.Subject.Name}), i18n.T("tui.health.holding", nil)
		default:
			if f.Check == "W16" {
				message, label = i18n.T("tui.health.keep_hold_ask", map[string]string{"title": f.Subject.Name, "mark": a.Mark}), i18n.T("tui.health.holding", nil)
				break
			}
			message = i18n.T("tui.health.hold_ask", map[string]string{"title": f.Subject.Name, "mark": a.Mark})
			label = i18n.T("tui.health.checking_holding", nil)
		}
		s.Confirm.Ask(i18n.T("tui.health.hold_title", nil), message, s.View(), fix(label, f, true, 0))
	case health.ActionWatch:
		message := i18n.T("tui.health.watch_ask", map[string]string{"title": f.Subject.Name, "provider": a.Provider})
		s.Confirm.Ask(i18n.T("tui.health.watch_title", nil), message, s.View(), fix(i18n.T("tui.health.adding_watch", nil), f, true, f.Subject.ID))
	case health.ActionLink:
		manga, code := a.Manga, a.Source
		if len(a.IDs) == 1 {
			id := a.IDs[0]
			return func() tea.Msg { return linkMsg{manga: manga, code: code, id: id} }
		}
		var choices []confirm.Choice
		ids := a.IDs[:min(len(a.IDs), maxChoices)]
		for i, id := range ids {
			choices = append(choices, confirm.Choice{Key: strconv.Itoa(i + 1), Label: i18n.T("tui.health.apply.bind", map[string]string{"site": client.SourceName(code), "site_id": id}),
				Cmd: func() tea.Msg { return linkMsg{manga: manga, code: code, id: id} }})
		}
		message := f.Message + "\n\n" + i18n.T("tui.health.bind_ask", nil)
		if n := len(a.IDs) - len(ids); n > 0 {
			message += "\n" + i18n.T("tui.health.bind_more", map[string]string{"count": strconv.Itoa(n)})
		}
		s.Confirm.Choose(i18n.T("tui.health.bind_title", nil), message, s.View(), choices...)
	case health.ActionPick:
		source := a.Source
		return loadManga(ctx, a.Manga, func(m storage.Manga) (tea.Msg, error) {
			return pushMsg{state: tuilibrary.NewLinksPick(m, source)}, nil
		})
	case health.ActionMerge:
		return s.merge(ctx, a)
	default:
		s.fixing = &f
		cmd, _ := s.applyLibrary(ctx, f)
		return cmd
	}
	return nil
}

// merge asks which of the duplicates to keep (the suggested one first), then opens the
// library's merge of the other into it (its plan and confirm).
func (s *state) merge(ctx context.Context, a *health.Action) tea.Cmd {
	ids := a.Mangas
	return base.Load(ctx, i18n.T("tui.health.loading_duplicates", nil), func(ctx context.Context) (tea.Msg, error) {
		lib, err := base.Library()
		if err != nil {
			return nil, err
		}
		var mangas []storage.Manga
		for _, id := range ids {
			if m, err := lib.Manga(ctx, id); err == nil {
				mangas = append(mangas, m)
			} else if !errors.Is(err, core.ErrNotFound) {
				return nil, err
			}
		}
		if len(mangas) < 2 {
			return base.NotificationMsg{Message: i18n.T("tui.health.nothing_to_merge", nil)}, nil
		}
		lines := []string{i18n.T("tui.health.merge_ask", nil)}
		var choices []confirm.Choice
		// a key each: the first ones, the next merges are asked again
		for i, keep := range mangas[:min(len(mangas), maxChoices)] {
			other := mangas[0]
			if i == 0 {
				other = mangas[1]
			}
			line := fmt.Sprintf("%d. %s  %s  %s", i+1, keep.Title, i18n.N("tui.health.chapters", keep.Chapters, nil), keep.Path())
			if i == 0 {
				line += " " + i18n.T("tui.health.suggested", nil)
			}
			lines = append(lines, line)
			keepID, otherID := keep.ID, other.ID
			choices = append(choices, confirm.Choice{Key: strconv.Itoa(i + 1), Label: i18n.T("health.fix.keep", map[string]string{"id": strconv.FormatInt(keep.ID, 10)}),
				Cmd: func() tea.Msg { return tuilibrary.NewMerge(keepID, otherID) }})
		}
		if len(mangas) > 2 {
			lines = append(lines, i18n.T("tui.health.merge_more", map[string]string{"count": strconv.Itoa(len(mangas))}))
		}
		return choiceMsg{title: i18n.T("health.fix.merge", nil), message: strings.Join(lines, "\n"), choices: choices}, nil
	}, func(msg tea.Msg) tea.Msg { return msg })
}

func (s *state) View() string {
	if s.Asking() {
		return s.Confirm.View()
	}
	if s.loaded && len(s.List.Items()) == 0 && s.List.Unfiltered() {
		return i18n.T("tui.health.no_problems", nil)
	}
	return s.List.View()
}
