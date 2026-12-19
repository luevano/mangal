package library

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*renameState)(nil)

type renameItem struct {
	s *renameState
	r library.Rename
	// selected renames it; the skipped ones never are
	selected bool
}

func (i *renameItem) ItemKey() string { return i.r.From }

func (i *renameItem) FilterValue() string {
	return i.s.plan.Rel(i.r.From) + " " + filepath.Base(i.r.To)
}

func (i *renameItem) Title() string {
	title := i.s.plan.Rel(i.r.From)
	if i.selected {
		title += " " + icon.Mark.Colored()
	}
	return title
}

func (i *renameItem) Description() string {
	r := i.r
	switch {
	case r.NoMetadata && r.Skip != "":
		return i18n.T("tui.library.rename.skip_fallback", map[string]string{"reason": r.Skip, "name": filepath.Base(r.To), "key": i.s.keys.fallback.Help().Key})
	case r.Skip != "":
		return i18n.T("tui.library.rename.skip", map[string]string{"reason": r.Skip})
	case r.RemoveEmpty:
		return i18n.T("tui.library.rename.remove_empty", nil)
	case r.Chapter:
		return "-> " + filepath.Base(r.To)
	}
	return "-> " + i.s.plan.Rel(r.To)
}

// renameState is library rename's plan (the CLI's, the same options): the renames start
// selected, enter renames the selected ones (asks) as one operation that U in the
// library undoes.
type renameState struct {
	list.Screen
	// paths keep only the renames of these folders and provider directories (a health
	// finding's), nil keeps every one
	paths []string
	opts  core.RenameReq
	// plan is the renames shown, of base
	plan   core.RenamePlan
	base   core.Plan
	loaded bool
	// unselected are the renames (by From) the user unselected: they stay so on a new plan
	unselected map[string]bool
	keys       renameKeyMap
}

type renameKeyMap struct {
	rename, toggle, all, none, chapters, fallback, refresh, info key.Binding
}

type renamePlannedMsg struct {
	plan core.RenamePlan
	base core.Plan
}

// NewRename is library rename's screen, of every folder (paths nil) or only the renames
// of paths (manga folders, provider directories).
func NewRename(paths []string) (base.State, error) {
	return newRenameState(paths), nil
}

func newRenameState(paths []string) *renameState {
	s := &renameState{
		paths:      paths,
		unselected: map[string]bool{},
		keys: renameKeyMap{
			rename:   util.Bind(i18n.T("tui.library.rename.key.rename", nil), "enter"),
			toggle:   base.KeyToggle,
			all:      base.KeySelectAll,
			none:     base.KeyUnselectAll,
			chapters: base.KeyChapterFiles,
			fallback: base.KeyFallback,
			refresh:  base.KeyRefresh,
			info:     base.KeyInfo,
		},
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.library.rename.item", 1, nil), i18n.N("tui.library.rename.item", 2, nil), []*renameItem{}, func(i *renameItem) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = newDialog()
	return s
}

func (s *renameState) keyMap() help.KeyMap {
	k := s.keys
	short := []key.Binding{k.rename, k.toggle, k.chapters, k.fallback, k.info}
	return util.KeyMap{Short: short, Full: [][]key.Binding{append(short, k.all, k.none, k.refresh)}}
}

func (s *renameState) Key() string {
	if len(s.paths) == 0 {
		return "library-rename"
	}
	return "library-rename/" + strings.Join(s.paths, "|")
}

func (s *renameState) Title() base.Title { return base.Title{Text: i18n.T("health.fix.rename", nil)} }

func (s *renameState) Subtitle() string {
	onOff := func(on bool) string {
		if on {
			return i18n.T("tui.library.on", nil)
		}
		return i18n.T("tui.library.off", nil)
	}
	parts := []string{s.List.Subtitle()}
	if len(s.paths) != 0 {
		parts = append(parts, i18n.N("tui.library.rename.only_finding", len(s.paths), nil))
	}
	parts = append(parts,
		i18n.T("tui.library.rename.chapter_files", map[string]string{"state": onOff(s.opts.Chapters), "key": s.keys.chapters.Help().Key}),
		i18n.T("tui.library.rename.fallback", map[string]string{"state": onOff(s.opts.Fallback), "key": s.keys.fallback.Help().Key}))
	return strings.Join(parts, " · ")
}

func (s *renameState) Status() string {
	if !s.loaded {
		return s.List.Status()
	}
	selected, skipped := 0, 0
	for _, i := range s.items() {
		switch {
		case i.r.Skip != "":
			skipped++
		case i.selected:
			selected++
		}
	}
	status := i18n.T("tui.library.rename.status", map[string]string{"selected": strconv.Itoa(selected), "skipped": strconv.Itoa(skipped)})
	if n := len(s.notes()); n != 0 {
		status += " · " + i18n.N("tui.library.rename.notes", n, map[string]string{"key": s.keys.info.Help().Key})
	}
	return status
}

func (s *renameState) Init(ctx context.Context) tea.Cmd {
	return s.replan(ctx, false)
}

// replan plans again, with fresh AniList metadata with refresh.
func (s *renameState) replan(ctx context.Context, refresh bool) tea.Cmd {
	req := s.opts
	req.Refresh, req.Paths = refresh, s.paths
	label := i18n.T("tui.library.rename.planning", nil)
	if refresh {
		label = i18n.T("tui.library.rename.planning_fresh", nil)
	}
	return base.LoadWithStatus(ctx, label, func(ctx context.Context, status func(string)) (renamePlannedMsg, error) {
		changes, err := base.Changes()
		if err != nil {
			return renamePlannedMsg{}, err
		}
		p, err := changes.Plan(base.WithStatus(ctx, status), req)
		if err != nil {
			return renamePlannedMsg{}, err
		}
		return renamePlannedMsg{plan: p.Detail.(core.RenamePlan), base: p}, nil
	}, func(msg renamePlannedMsg) tea.Msg { return msg })
}

func (s *renameState) items() []*renameItem {
	items := make([]*renameItem, 0, len(s.List.Items()))
	for _, i := range s.List.Items() {
		if i, ok := i.(*renameItem); ok {
			items = append(items, i)
		}
	}
	return items
}

// selected are the renames to do, in the plan's order (chapter files first).
func (s *renameState) selected() []library.Rename {
	var renames []library.Rename
	for _, i := range s.items() {
		if i.selected {
			renames = append(renames, i.r)
		}
	}
	return renames
}

func (s *renameState) onPlanned(msg renamePlannedMsg) tea.Cmd {
	s.plan, s.base, s.loaded = msg.plan, msg.base, true
	items := make([]_list.Item, len(msg.plan.Renames))
	for i, r := range msg.plan.Renames {
		items[i] = &renameItem{s: s, r: r, selected: r.Skip == "" && !s.unselected[r.From]}
	}
	return s.List.SetItemsKeep(items)
}

func (s *renameState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case renamePlannedMsg:
		return s.onPlanned(msg)
	case base.RestoredMsg:
		return s.replan(ctx, false)
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return withNotify(s.replan(ctx, false), msg.notify)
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

func (s *renameState) updateKey(ctx context.Context, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	k := s.keys
	switch {
	case key.Matches(msg, k.chapters), key.Matches(msg, k.fallback), key.Matches(msg, k.refresh):
		if base.Busy(ctx) {
			return base.Notify(busyNotice), true
		}
		switch {
		case key.Matches(msg, k.chapters):
			s.opts.Chapters = !s.opts.Chapters
		case key.Matches(msg, k.fallback):
			s.opts.Fallback = !s.opts.Fallback
		}
		return s.replan(ctx, key.Matches(msg, k.refresh)), true
	case key.Matches(msg, k.all), key.Matches(msg, k.none):
		all := key.Matches(msg, k.all)
		for _, i := range s.items() {
			if i.r.Skip == "" {
				i.selected = all
				s.unselected[i.r.From] = !all
			}
		}
		return nil, true
	case key.Matches(msg, k.info):
		if !s.loaded {
			return nil, true
		}
		return base.Viewport(i18n.T("health.fix.rename", nil), s.info(), color.Accent), true
	case key.Matches(msg, k.rename):
		return s.ask(ctx), true
	}
	i, ok := s.List.SelectedItem().(*renameItem)
	if !ok || !key.Matches(msg, k.toggle) {
		return nil, false
	}
	if i.r.Skip != "" {
		return base.Notify(i18n.T("tui.library.rename.cant", map[string]string{"reason": i.r.Skip})), true
	}
	i.selected = !i.selected
	s.unselected[i.r.From] = !i.selected
	return nil, true
}

// notes are what the plan says besides the renames, as library rename prints them.
func (s *renameState) notes() []string {
	p := s.plan
	var notes []string
	if len(p.Disagree) != 0 {
		notes = append(notes, i18n.T("tui.library.rename.disagree", nil))
		for _, line := range p.Disagree {
			notes = append(notes, "  "+line)
		}
	}
	if p.Unmarked != 0 {
		notes = append(notes, i18n.N("tui.library.rename.unmarked", p.Unmarked, map[string]string{"file": libmangal.FilenameMangaDirInfo, "key": base.KeyScanIDs.Help().Key}))
	}
	if p.Untitled != 0 {
		notes = append(notes, i18n.N("tui.library.rename.untitled", p.Untitled, nil))
	}
	if n := len(p.NoMetadata()); n != 0 {
		notes = append(notes, i18n.N("tui.library.rename.no_metadata", n, map[string]string{"key": s.keys.fallback.Help().Key}))
	}
	return notes
}

// info is the notes, then the plan as library rename lists it.
func (s *renameState) info() string {
	lines := s.notes()
	if len(lines) != 0 {
		lines = append(lines, "")
	}
	if len(s.plan.Renames) == 0 {
		return strings.Join(append(lines, i18n.T("tui.library.rename.nothing", nil)), "\n")
	}
	for _, i := range s.items() {
		line := s.plan.Line(i.r)
		if i.r.Skip == "" && !i.selected {
			line += " " + i18n.T("tui.library.rename.unselected", nil)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// ask asks to rename the selected ones.
func (s *renameState) ask(ctx context.Context) tea.Cmd {
	if base.Busy(ctx) {
		return base.Notify(busyNotice)
	}
	renames := s.selected()
	folders, files := core.RenameCounts(renames)
	if folders == 0 && files == 0 {
		if !s.loaded {
			return nil
		}
		return base.Notify(i18n.T("tui.library.rename.nothing_selected", nil))
	}
	plan, shown := s.plan, s.base
	req, ok := shown.Change.(core.RenameReq)
	if !ok {
		req = s.opts
		req.Paths = s.paths
	}
	req.Only = []string{}
	for _, r := range renames {
		req.Only = append(req.Only, r.From)
	}
	var lines []string
	for _, r := range renames {
		lines = append(lines, plan.Line(r))
	}
	var what []string
	if folders != 0 {
		what = append(what, i18n.N("tui.library.folders", folders, nil))
	}
	if files != 0 {
		what = append(what, i18n.N("tui.library.chapter_files", files, nil))
	}
	question := i18n.T("tui.library.rename.ask", map[string]string{"what": strings.Join(what, " "+i18n.T("tui.library.and", nil)+" "), "key": base.KeyUndo.Help().Key})
	s.Confirm.Ask(i18n.T("health.fix.rename", nil), strings.Join(append(lines, "", question), "\n"), s.View(), func() tea.Msg {
		return actionMsg{label: i18n.T("tui.library.rename.renaming", nil), do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			// only the selected ones, of the plan shown
			res, err := applyVariant(ctx, shown, req, status)
			if err != nil {
				return reloadMsg{}, err
			}
			var failed []string
			for _, l := range res.Lines {
				if l.Warn {
					failed = append(failed, strings.TrimPrefix(l.Text, "skipped "))
				}
			}
			done, _ := res.Detail.(core.RenameResult)
			return reloadMsg{notify: renamedNotice(done, failed)}, nil
		}}
	})
	return nil
}

// renamedNotice says what the rename did.
func renamedNotice(res core.RenameResult, failed []string) string {
	notify := i18n.T("tui.library.rename.done", map[string]string{"folders": i18n.N("tui.library.folders", res.Folders, nil)})
	if res.Files != 0 {
		notify += ", " + i18n.N("tui.library.chapter_files", res.Files, nil)
	}
	if res.Kept != 0 {
		notify += ", " + i18n.T("tui.library.rename.kept", map[string]string{"count": strconv.Itoa(res.Kept)})
	}
	if len(failed) != 0 {
		notify += ", " + i18n.T("tui.library.rename.failed", map[string]string{"count": strconv.Itoa(len(failed)), "error": failed[0]})
	}
	return undoNotice(notify)
}

func (s *renameState) View() string {
	if s.Asking() {
		return s.Confirm.View()
	}
	if s.loaded && len(s.List.Items()) == 0 && s.List.Unfiltered() {
		return lipgloss.NewStyle().Foreground(color.Secondary).Render(i18n.T("tui.library.rename.nothing_shown", nil))
	}
	return s.List.View()
}
