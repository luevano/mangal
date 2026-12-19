package providers

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/provider/install"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/state/mangas"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*state)(nil)

type state struct {
	list.Screen
	// the items point to it
	extraInfo bool

	confirm,
	info,
	closeAll,
	byID,
	toggle,
	mirrors,
	update key.Binding
}

// loadedMsg is a provider's client, created now if isNew, held until release.
type loadedMsg struct {
	item    *item
	client  *libmangal.Client
	release func()
	isNew   bool
	// byID opens the search by manga id
	byID bool
}

type closedMsg struct{}

// updatedMsg is what a providers update did with each directory, problems the providers
// that can't be loaded after (a server's).
type updatedMsg struct {
	results  []install.UpdateResult
	problems []string
	// loaders are the providers loaded again, nil when none was updated
	loaders []libmangal.ProviderLoader
}

// updateProviders is mangal providers up, the server's on a remote TUI (an admin's, as the
// API). Swapped in tests.
var updateProviders = func(ctx context.Context, status func(string)) (updatedMsg, error) {
	if r := base.CurrentRemote; r != nil {
		res, err := r.Client.UpdateProviders(ctx)
		if err != nil {
			return updatedMsg{}, err
		}
		var msg updatedMsg
		for _, p := range res.Providers {
			u := install.UpdateResult{Dir: p.Dir, Status: p.Status}
			if p.Error != nil {
				u.Err = errors.New(*p.Error)
			}
			msg.results = append(msg.results, u)
		}
		if res.Problems != nil {
			msg.problems = *res.Problems
		}
		return msg, nil
	}
	dir, err := path.Ensure(path.Providers())
	if err != nil {
		return updatedMsg{}, err
	}
	results, err := install.UpdateEach(ctx, dir, statusWriter(status))
	return updatedMsg{results: results}, err
}

// statusWriter shows git's progress, its last line, as the status.
type statusWriter func(string)

func (w statusWriter) Write(p []byte) (int, error) {
	lines := strings.FieldsFunc(string(p), func(r rune) bool { return r == '\r' || r == '\n' })
	if len(lines) != 0 {
		w(lines[len(lines)-1])
	}
	return len(p), nil
}

// reloadedMsg are the providers loaded again, nil if they weren't.
type reloadedMsg struct {
	loaders []libmangal.ProviderLoader
}

func New(loaders []libmangal.ProviderLoader) base.State {
	s := &state{
		confirm:  util.Bind(i18n.T("tui.providers.key_confirm", nil), "enter"),
		info:     base.KeyInfo,
		closeAll: base.KeyCloseAll,
		mirrors:  base.KeyMirrors,
		byID:     base.KeyByID,
		toggle:   base.KeyToggle,
		update:   base.KeyUpdateProviders,
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.providers.items", 1, nil), i18n.N("tui.providers.items", 2, nil), loaders, s.newItem), s.keyMap)
	return s
}

func (s *state) newItem(loader libmangal.ProviderLoader) _list.DefaultItem {
	return &item{loader: loader, extraInfo: &s.extraInfo}
}

func (s *state) keyMap() help.KeyMap {
	return util.KeyMap{
		Short: []key.Binding{s.confirm, s.toggle, s.info},
		Full:  [][]key.Binding{{s.confirm, s.toggle, s.byID, s.info, s.mirrors, s.update, s.closeAll}},
	}
}

func (s *state) Key() string { return "providers" }

func (s *state) Title() base.Title {
	return base.Title{Text: i18n.T("tui.providers.title", nil)}
}

// Init closes the clients left from the last time (back home and in again).
func (s *state) Init(ctx context.Context) tea.Cmd {
	return s.refresh(ctx, base.TakeReloadProviders())
}

// refresh closes the clients, and loads the providers again if reload (the config
// changed their options, see base.ReloadProviders).
func (s *state) refresh(ctx context.Context, reload bool) tea.Cmd {
	label := ""
	if reload {
		label = i18n.T("tui.providers.reloading", nil)
	}
	return base.Load(ctx, label, func(ctx context.Context) (reloadedMsg, error) {
		if err := client.CloseAll(); err != nil {
			return reloadedMsg{}, err
		}
		if !reload {
			return reloadedMsg{}, nil
		}
		loaders, _, err := base.ProviderLoaders(ctx)
		return reloadedMsg{loaders: loaders}, err
	}, func(msg reloadedMsg) tea.Msg { return msg })
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case loadedMsg:
		if msg.isNew {
			msg.item.loadTime = time.Now()
		}
		if msg.byID {
			return func() tea.Msg { return mangas.NewByID(msg.client, msg.release) }
		}
		return func() tea.Msg { return mangas.New(msg.client, msg.release) }
	case closedMsg:
		return base.Notify(i18n.T("tui.providers.closed_all", nil))
	case base.RestoredMsg:
		if base.TakeReloadProviders() {
			return s.refresh(ctx, true)
		}
	case reloadedMsg:
		if msg.loaders == nil {
			return nil
		}
		return tea.Sequence(s.List.SetItemsKeep(s.items(msg.loaders)), base.Notify(i18n.T("tui.providers.reloaded", nil)))
	case updatedMsg:
		return s.updated(msg)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		if key.Matches(msg, s.update) {
			if !base.Can(core.ScopeAdmin) {
				return base.NotifyWarning(i18n.T("tui.providers.update_needs_admin", map[string]string{"server": base.CurrentRemote.Name()}))
			}
			if base.Busy(ctx) {
				return nil
			}
			return base.LoadWithStatus(ctx, i18n.T("tui.providers.updating", nil), func(ctx context.Context, status func(string)) (updatedMsg, error) {
				msg, err := updateProviders(ctx, status)
				if err != nil || !slices.ContainsFunc(msg.results, func(r install.UpdateResult) bool { return r.Status == install.StatusUpdated }) {
					return msg, err
				}
				// the new code: the clients open now have the old one
				if err := client.CloseAll(); err != nil {
					return msg, err
				}
				msg.loaders, _, err = base.ProviderLoaders(ctx)
				return msg, err
			}, func(m updatedMsg) tea.Msg { return m })
		}
		i, ok := s.List.SelectedItem().(*item)
		if !ok {
			break
		}
		switch {
		case key.Matches(msg, s.toggle):
			i.checked = !i.checked
			return nil
		case key.Matches(msg, s.confirm) && len(s.checked()) != 0:
			providers := s.checked()
			return func() tea.Msg { return mangas.NewMulti(providers) }
		case key.Matches(msg, s.confirm), key.Matches(msg, s.byID):
			if base.Busy(ctx) {
				return nil
			}
			return s.loadCmd(ctx, i, key.Matches(msg, s.byID))
		case key.Matches(msg, s.info):
			s.extraInfo = !s.extraInfo
			if s.extraInfo {
				s.List.SetItemHeight(3)
			} else {
				s.List.SetItemHeight(2)
			}
			return nil
		case key.Matches(msg, s.closeAll):
			return base.Load(ctx, "", func(context.Context) (struct{}, error) {
				return struct{}{}, client.CloseAll()
			}, func(struct{}) tea.Msg { return closedMsg{} })
		case key.Matches(msg, s.mirrors):
			info := i.loader.Info()
			if len(info.Mirrors) == 0 {
				return base.Notify(i18n.T("tui.providers.no_mirrors", map[string]string{"provider": info.Name}))
			}
			loader := i.loader
			return func() tea.Msg { return newMirrors(loader) }
		}
	}
	return s.List.Update(msg)
}

// updated sets the providers loaded again after an update, and says what it did.
func (s *state) updated(msg updatedMsg) tea.Cmd {
	var updated, failed []string
	for _, r := range msg.results {
		switch {
		case r.Err != nil:
			failed = append(failed, fmt.Sprintf("%s: %s", r.Dir, r.Err))
		case r.Status == install.StatusUpdated:
			updated = append(updated, r.Dir)
		}
	}
	var cmds []tea.Cmd
	if msg.loaders != nil {
		cmds = append(cmds, s.List.SetItemsKeep(s.items(msg.loaders)))
	}
	text := i18n.T("tui.providers.up_to_date", nil)
	if len(updated) != 0 {
		text = i18n.T("tui.providers.updated", map[string]string{"providers": strings.Join(updated, ", ")})
	}
	if problems := append(failed, msg.problems...); len(problems) != 0 {
		if len(updated) == 0 {
			text = i18n.T("tui.providers.update", nil)
		}
		return tea.Sequence(append(cmds, base.NotifyWarning(text+"; "+strings.Join(problems, "; ")))...)
	}
	return tea.Sequence(append(cmds, base.Notify(text))...)
}

func (s *state) items(loaders []libmangal.ProviderLoader) []_list.Item {
	items := make([]_list.Item, len(loaders))
	for n, loader := range loaders {
		items[n] = s.newItem(loader)
	}
	return items
}

// checked are the providers ticked to search them at once.
func (s *state) checked() []libmangal.ProviderInfo {
	var infos []libmangal.ProviderInfo
	for _, i := range s.List.Items() {
		if i := i.(*item); i.checked {
			infos = append(infos, i.loader.Info())
		}
	}
	return infos
}

// loadCmd opens the provider: its client is held while its screens are shown (the mangas
// screen releases it), a close all then leaves it to them.
func (s *state) loadCmd(ctx context.Context, i *item, byID bool) tea.Cmd {
	return base.Load(ctx, i18n.T("tui.providers.loading", map[string]string{"provider": strconv.Quote(i.loader.String())}), func(ctx context.Context) (loadedMsg, error) {
		svc, err := base.Services()
		if err != nil {
			return loadedMsg{}, err
		}
		isNew := client.Get(i.loader) == nil
		c, release, err := svc.Providers.Hold(ctx, i.loader.Info().ID)
		if err != nil {
			return loadedMsg{}, err
		}
		log.Debug("using the client of provider %q (new: %t)", i.loader, isNew)
		return loadedMsg{item: i, client: c, release: release, isNew: isNew, byID: byID}, nil
	}, func(msg loadedMsg) tea.Msg {
		// left meanwhile: nobody gets it
		if ctx.Err() != nil {
			msg.release()
			return nil
		}
		return msg
	})
}
