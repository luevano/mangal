package library

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/model/metadata"
	"github.com/luevano/mangal/v5/tui/state/anilist"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*linksState)(nil)

// linkItem is a metadata source with the library manga's link to it.
type linkItem struct {
	src  client.MetadataSource
	link library.LinkSource
	// meta is the linked manga's metadata, nil if not linked, not loaded (err) or not
	// checked (MyAnimeList without an API client)
	meta lmmeta.Metadata
	err  error
	// pick are the ids to pick from (the backups found two), nil if none
	pick *storage.LinkPick
}

func (i *linkItem) FilterValue() string { return i.src.Name }

func (i *linkItem) Title() string {
	switch {
	case !i.link.Linked():
		return i.src.Name + " · not linked"
	case i.meta != nil:
		return fmt.Sprintf("%s %s · %s", i.src.Name, i.link.Current(), i.meta)
	}
	return fmt.Sprintf("%s %s", i.src.Name, i.link.Current())
}

func (i *linkItem) Description() string {
	var parts []string
	if i.link.Linked() {
		parts = append(parts, i.link.Where())
	}
	if i.pick != nil {
		var ids []string
		for _, c := range i.pick.Candidates {
			ids = append(ids, fmt.Sprintf("%s (%s)", c.ID, c.FromName()))
		}
		parts = append(parts, "pick "+strings.Join(ids, " or ")+" (enter)")
	}
	if sug := i.link.Suggested(); sug != "" {
		parts = append(parts, fmt.Sprintf("the folder says %s (enter searches it)", sug))
	}
	if i.err != nil {
		parts = append(parts, i.err.Error())
	}
	if len(parts) == 0 {
		return "enter searches it"
	}
	return strings.Join(parts, " · ")
}

// linksState is a library manga's metadata links (AniList, Kitsu, MyAnimeList), shared by
// its sources' bindings, its own ids and its .libmangal.json.
type linksState struct {
	list.Screen
	manga storage.Manga
	// autoLinks are planned, the pick of autoPick asked, once the links load (NewLinks,
	// NewLinksPick)
	autoLinks library.Links
	autoPick  lmmeta.IDCode

	search, remove, backups, metadata key.Binding
}

type linksLoadedMsg struct {
	manga storage.Manga
	items []*linkItem
}

// linkPickedMsg is a source's manga picked in its search.
type linkPickedMsg struct {
	code lmmeta.IDCode
	id   string
}

// pickLoadedMsg is a pick with the metadata of its candidates (nil when it didn't load).
type pickLoadedMsg struct {
	pick  storage.LinkPick
	metas []lmmeta.Metadata
}

// linkPlannedMsg is a planned link change (a core.LinkReq), to ask about.
type linkPlannedMsg struct {
	plan core.Plan
}

// backupsFoundMsg are the backups found (a core.BackupsReq planned), to ask about.
type backupsFoundMsg struct {
	plan core.Plan
}

// linksCmd opens the links screen of the manga.
func linksCmd(m storage.Manga) tea.Cmd {
	return func() tea.Msg { return newLinksState(m) }
}

func newLinksState(m storage.Manga) *linksState {
	s := &linksState{
		manga:    m,
		search:   util.Bind("search", "enter", "s"),
		remove:   base.KeyRemove,
		backups:  base.KeyBackups,
		metadata: base.KeyMetadata,
	}
	s.Screen = list.NewScreen(list.New(2, 1, "source", "sources", []*linkItem{}, func(i *linkItem) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = newDialog()
	return s
}

func (s *linksState) keyMap() help.KeyMap {
	return util.KeyMap{Short: []key.Binding{s.search, s.remove, s.backups, s.metadata}}
}

func (s *linksState) Key() string { return fmt.Sprintf("library-links/%d", s.manga.ID) }

func (s *linksState) Title() base.Title {
	return base.Title{Text: "Links", Background: color.Anilist, Foreground: color.Bright}
}

func (s *linksState) Subtitle() string {
	return fmt.Sprintf("%s · %s", s.manga.Title, s.manga.Path())
}

func (s *linksState) Init(ctx context.Context) tea.Cmd {
	return s.load(ctx)
}

func (s *linksState) load(ctx context.Context) tea.Cmd {
	id := s.manga.ID
	return base.Load(ctx, "Loading the links", func(ctx context.Context) (linksLoadedMsg, error) {
		lib, err := base.Library()
		if err != nil {
			return linksLoadedMsg{}, err
		}
		info, err := lib.Links(ctx, id)
		if errors.Is(err, core.ErrNotFound) {
			return linksLoadedMsg{}, fmt.Errorf("library manga %d is gone", id)
		}
		if err != nil {
			return linksLoadedMsg{}, err
		}
		manga := info.Manga
		var items []*linkItem
		for _, src := range client.MetadataSources {
			_, err := base.MetadataSearcher(src)
			link := info.Source(src.Code)
			// a source not enabled or configured shows only when linked
			if err != nil && !link.Linked() {
				continue
			}
			i := &linkItem{src: src, link: link}
			if r := base.CurrentRemote; r != nil && link.Linked() {
				i.meta, i.err = r.RemoteMetadata(ctx, src, link.Current())
			} else if link.Linked() {
				i.meta, i.err = client.LinkMetadata(ctx, src.Code, link.Current())
			}
			if pick, ok, err := lib.LinkPick(ctx, manga.ID, src.Code); err != nil {
				return linksLoadedMsg{}, err
			} else if ok && !pick.Dismissed {
				i.pick = &pick
			}
			items = append(items, i)
		}
		return linksLoadedMsg{manga: manga, items: items}, nil
	}, func(msg linksLoadedMsg) tea.Msg { return msg })
}

func (s *linksState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case linksLoadedMsg:
		s.manga = msg.manga
		items := make([]_list.Item, len(msg.items))
		for i, it := range msg.items {
			items[i] = it
		}
		cmd := s.List.SetItemsKeep(items)
		if links := s.autoLinks; len(links) != 0 {
			s.autoLinks = nil
			return tea.Batch(cmd, planLinks(ctx, s.manga, links))
		}
		if source := s.autoPick; source != "" {
			s.autoPick = ""
			for _, it := range msg.items {
				if it.src.Code == source && it.pick != nil {
					s.List.SelectFunc(func(i _list.Item) bool { return i == _list.Item(it) })
					return tea.Batch(cmd, loadPick(ctx, *it.pick))
				}
			}
			return tea.Batch(cmd, base.Notify("Nothing to pick any more"))
		}
		return cmd
	case base.RestoredMsg:
		// links to plan or a pick to ask (health)
		if r, ok := msg.Request.(*linksState); ok {
			s.autoLinks, s.autoPick = r.autoLinks, r.autoPick
		}
		return s.load(ctx)
	case linkPickedMsg:
		links := library.Links{msg.code: msg.id}
		if base.Busy(ctx) {
			// back from the search the links reload: planned once they're there
			s.autoLinks = links
			return nil
		}
		return planLinks(ctx, s.manga, links)
	case pickLoadedMsg:
		s.askPick(msg)
		return nil
	case linkPlannedMsg:
		return askLinks(s.Confirm, s.View(), msg)
	case backupsFoundMsg:
		return askBackups(s.Confirm, s.View(), msg)
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return withNotify(s.load(ctx), msg.notify)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		if key.Matches(msg, s.backups) {
			return findBackups(ctx, []storage.Manga{s.manga})
		}
		i, ok := s.List.SelectedItem().(*linkItem)
		if !ok {
			break
		}
		switch {
		case msg.String() == "enter" && i.pick != nil:
			return loadPick(ctx, *i.pick)
		case key.Matches(msg, s.search):
			p, err := base.MetadataSearcher(i.src)
			if err != nil {
				return func() tea.Msg { return err }
			}
			query := i.link.Suggested()
			if query == "" {
				query = i.link.Current()
			}
			if query == "" {
				query = s.manga.Title
			}
			code := i.src.Code
			return func() tea.Msg {
				return anilist.NewPick(i.src, p, query, func(meta lmmeta.Metadata) tea.Cmd {
					return func() tea.Msg { return linkPickedMsg{code: code, id: meta.ID().Raw} }
				})
			}
		case key.Matches(msg, s.remove) && i.link.Linked():
			return planLinks(ctx, s.manga, library.Links{i.src.Code: ""})
		case key.Matches(msg, s.metadata) && i.meta != nil:
			return metadata.ShowCmd(i.meta)
		}
	}
	return s.List.Update(msg)
}

// loadPick looks the pick's candidates up (pickLoadedMsg), to ask which to link.
func loadPick(ctx context.Context, pick storage.LinkPick) tea.Cmd {
	if base.Busy(ctx) {
		return nil
	}
	return base.Load(ctx, "Looking the ids up", func(ctx context.Context) (pickLoadedMsg, error) {
		msg := pickLoadedMsg{pick: pick, metas: make([]lmmeta.Metadata, len(pick.Candidates))}
		for i, c := range pick.Candidates {
			// one that doesn't load is still a choice
			var err error
			if r := base.CurrentRemote; r != nil {
				src, _ := client.MetadataSourceOf(pick.Source)
				msg.metas[i], err = r.RemoteMetadata(ctx, src, c.ID)
			} else {
				msg.metas[i], err = client.LinkMetadata(ctx, pick.Source, c.ID)
			}
			if err != nil {
				log.Warn("look up %s %s: %s", pick.Source, c.ID, err)
			}
		}
		return msg, nil
	}, func(msg pickLoadedMsg) tea.Msg { return msg })
}

// askPick asks which of the pick's ids to link (then the link's plan and confirm), or to
// dismiss it.
func (s *linksState) askPick(msg pickLoadedMsg) {
	src, _ := client.MetadataSourceOf(msg.pick.Source)
	lines := []string{fmt.Sprintf("Linked to AniList %s, its sources give two %s ids:", msg.pick.AniList, src.Name)}
	var choices []confirm.Choice
	for i, c := range msg.pick.Candidates {
		line := fmt.Sprintf("%d. %s %s (%s)", i+1, src.Name, c.ID, c.FromName())
		if meta := msg.metas[i]; meta != nil {
			line += ": " + meta.String()
		}
		lines = append(lines, line)
		code, id := msg.pick.Source, c.ID
		choices = append(choices, confirm.Choice{Key: fmt.Sprint(i + 1), Label: "link " + c.ID, Cmd: func() tea.Msg { return linkPickedMsg{code: code, id: id} }})
	}
	req := core.DismissPickReq{Manga: s.manga.ID, Source: msg.pick.Source}
	choices = append(choices, confirm.Choice{Key: "d", Label: "neither (dismiss)", Cmd: func() tea.Msg {
		return actionMsg{label: "Dismissing", do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
			if _, err := applyChange(ctx, req, status); err != nil && !errors.Is(err, core.ErrNothingToDo) {
				return reloadMsg{}, err
			}
			return reloadMsg{notify: "dismissed, nothing linked"}, nil
		}}
	}})
	s.Confirm.Choose("Pick "+src.Name, strings.Join(lines, "\n"), s.View(), choices...)
}

// planLinks plans giving the manga the links, then asks (linkPlannedMsg).
func planLinks(ctx context.Context, manga storage.Manga, links library.Links) tea.Cmd {
	if base.Busy(ctx) {
		return nil
	}
	return base.PlanChange(ctx, "Planning the link", core.LinkReq{Manga: manga.ID, Links: links}, func(p core.Plan) tea.Msg {
		return linkPlannedMsg{plan: p}
	})
}

// askLinks asks to make the planned change, with a choice for each implied one (the
// folder rename, the watches' bindings). Another manga with the id is only told.
func askLinks(d *confirm.Dialog, behind string, msg linkPlannedMsg) tea.Cmd {
	plan := msg.plan.Detail.(core.LinkDetail).Plan
	if len(plan.Changes) == 0 && !plan.Implied() {
		lines := plan.ImpliedLines(library.ImpliedHow{})
		if len(lines) == 0 {
			return base.Notify("It has these links already")
		}
		return base.Viewport("Links", strings.Join(append(plan.Lines(), lines...), "\n"), color.Accent)
	}
	message := strings.Join(append(plan.Lines(), plan.ImpliedLines(library.ImpliedHow{})...), "\n")
	req, _ := msg.plan.Change.(core.LinkReq)
	run := func(opts library.LinkOptions) tea.Cmd {
		m := plan.Manga()
		label := "Linking " + m.Title
		if opts.Rename {
			label = "Linking and renaming " + m.Title
		}
		// with the screen's ctx: a rename across drives reports its progress, esc stops it
		return func() tea.Msg {
			return actionMsg{label: label, do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
				var err error
				if opts == (library.LinkOptions{}) {
					_, err = base.ApplyPlan(ctx, msg.plan, status)
				} else {
					// what the choice adds, from the plan shown
					req.Rename, req.Watches = opts.Rename, opts.Watches
					_, err = applyVariant(ctx, msg.plan, req, status)
				}
				if err != nil {
					return reloadMsg{}, err
				}
				return reloadMsg{notify: undoNotice("linked " + m.Title)}, nil
			}}
		}
	}
	if !plan.Implied() {
		d.Ask("Link", message, behind, run(library.LinkOptions{}))
		return nil
	}
	var choices []confirm.Choice
	if len(plan.Changes) != 0 {
		choices = append(choices, confirm.Choice{Key: "y", Label: "link only", Cmd: run(library.LinkOptions{})})
	}
	rename := plan.Rename != nil && plan.Rename.Skip == ""
	watches := len(plan.Watches) != 0
	if rename {
		choices = append(choices, confirm.Choice{Key: "r", Label: "and rename the folder", Cmd: run(library.LinkOptions{Rename: true})})
	}
	if watches {
		choices = append(choices, confirm.Choice{Key: "w", Label: "and bind the watches", Cmd: run(library.LinkOptions{Watches: true})})
	}
	if rename && watches {
		choices = append(choices, confirm.Choice{Key: "a", Label: "all of it", Cmd: run(library.LinkOptions{Rename: true, Watches: true})})
	}
	d.Choose("Link", message, behind, choices...)
	return nil
}

// findBackups finds the Kitsu and MyAnimeList links the mangas can get from AniList, then
// asks (backupsFoundMsg).
func findBackups(ctx context.Context, mangas []storage.Manga) tea.Cmd {
	if base.Busy(ctx) {
		return nil
	}
	ids := make([]int64, len(mangas))
	for i, m := range mangas {
		ids[i] = m.ID
	}
	return base.PlanChange(ctx, "Looking for backup links", core.BackupsReq{Mangas: ids}, func(p core.Plan) tea.Msg {
		return backupsFoundMsg{plan: p}
	})
}

// askBackups asks to fill the missing links, and whether to replace the ones that differ.
func askBackups(d *confirm.Dialog, behind string, msg backupsFoundMsg) tea.Cmd {
	found := msg.plan.Detail.(core.BackupsDetail)
	var lines []string
	for _, b := range found.Backups {
		lines = append(lines, b.Lines()...)
	}
	summary := found.Summary + "."
	if found.Fill == 0 && found.Conflicts == 0 {
		return base.Viewport("Backup links", strings.Join(append(lines, "", summary), "\n"), color.Accent)
	}
	message := strings.Join(append(lines, "", summary), "\n")
	run := func(replace bool) tea.Cmd {
		plan := msg.plan
		return func() tea.Msg {
			return actionMsg{label: "Linking", do: func(ctx context.Context, status func(string)) (reloadMsg, error) {
				var res core.OpResult
				var err error
				if req, ok := plan.Change.(core.BackupsReq); ok && replace {
					req.ReplaceAll = true
					res, err = applyVariant(ctx, plan, req, status)
				} else {
					res, err = base.ApplyPlan(ctx, plan, status)
				}
				if err != nil {
					return reloadMsg{}, err
				}
				n := 0
				if d, ok := res.Detail.(int); ok {
					n = d
				}
				return reloadMsg{notify: fmt.Sprintf("%d mangas: %s", n, undoNotice("backup links set"))}, nil
			}}
		}
	}
	if found.Conflicts == 0 {
		d.Ask("Backup links", message, behind, run(false))
		return nil
	}
	choices := []confirm.Choice{{Key: "a", Label: fmt.Sprintf("also replace the %d that differ", found.Conflicts), Cmd: run(true)}}
	if found.Fill != 0 {
		choices = append([]confirm.Choice{{Key: "y", Label: "fill the missing only", Cmd: run(false)}}, choices...)
	}
	d.Choose("Backup links", message, behind, choices...)
	return nil
}
