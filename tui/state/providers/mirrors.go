package providers

import (
	"context"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*mirrorsState)(nil)

// mirrorsState picks the provider's preferred website (providers.mirrors).
type mirrorsState struct {
	list.Screen
	info   libmangal.ProviderInfo
	choose key.Binding
}

type mirrorItem struct {
	url, kind string
	preferred bool
}

func (i mirrorItem) FilterValue() string { return i.url }
func (i mirrorItem) Title() string       { return i.url }
func (i mirrorItem) Description() string {
	if i.preferred {
		return i18n.T("tui.providers.preferred", map[string]string{"kind": i.kind})
	}
	return i.kind
}

func newMirrors(loader libmangal.ProviderLoader) *mirrorsState {
	info := loader.Info()
	preferred := config.Providers.Mirrors.Get()[info.ID]
	if l, ok := loader.(interface{ Preferred() string }); ok {
		// a server's
		preferred = l.Preferred()
	}
	if preferred == "" {
		preferred = info.Website
	}
	sites := append([]string{info.Website}, info.Mirrors...)
	s := &mirrorsState{
		info:   info,
		choose: util.Bind(i18n.T("tui.providers.key_prefer", nil), "enter"),
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.providers.websites", 1, nil), i18n.N("tui.providers.websites", 2, nil), sites, func(site string) _list.DefaultItem {
		kind := i18n.T("tui.providers.mirror", nil)
		if site == info.Website {
			kind = i18n.N("tui.providers.websites", 1, nil)
		}
		return mirrorItem{url: site, kind: kind, preferred: site == preferred}
	}), s.keyMap)
	return s
}

func (s *mirrorsState) Key() string { return "mirrors/" + s.info.ID }

func (s *mirrorsState) keyMap() help.KeyMap { return util.KeyMap{Short: []key.Binding{s.choose}} }
func (s *mirrorsState) Title() base.Title {
	return base.Title{Text: i18n.T("tui.providers.mirrors_title", map[string]string{"provider": s.info.Name})}
}
func (s *mirrorsState) Subtitle() string { return i18n.T("tui.providers.mirrors_subtitle", nil) }

func (s *mirrorsState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(tea.KeyPressMsg); ok && !s.List.Filtering() && key.Matches(msg, s.choose) {
		i, ok := s.List.SelectedItem().(mirrorItem)
		if !ok {
			return nil
		}
		mirror := i.url
		if mirror == s.info.Website {
			// the default, no need to keep it in the config
			mirror = ""
		}
		id, name, where := s.info.ID, s.info.Name, ""
		if r := base.CurrentRemote; r != nil {
			where = i18n.T("tui.providers.on_host", map[string]string{"host": r.Host()})
		}
		return base.Load(ctx, "", func(ctx context.Context) (struct{}, error) {
			svc, err := base.Services()
			if err != nil {
				return struct{}{}, err
			}
			return struct{}{}, svc.Providers.SetMirror(ctx, id, mirror)
		}, func(struct{}) tea.Msg {
			// the loaded providers keep the options they were loaded with
			base.ReloadProviders()
			return tea.Sequence(base.Back, base.Notify(i18n.T("tui.providers.prefers", map[string]string{"provider": name, "url": i.url, "where": where})))()
		})
	}
	return s.List.Update(msg)
}
