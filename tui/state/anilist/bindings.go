package anilist

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/model/metadata"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*bindingsState)(nil)

// bindingsState lists the metadata sources of the client with the manga's binding to each.
type bindingsState struct {
	list.Screen
	client *libmangal.Client
	manga  mangadata.Manga

	search,
	remove,
	metadata key.Binding
}

// loadedMsg are the sources with their bindings and bound metadata.
type loadedMsg []*sourceItem

// changedMsg is a binding changed (removed), the screen reloads.
type changedMsg struct{ notice string }

// removeMsg is the removal of the source's binding, confirmed.
type removeMsg struct{ src client.MetadataSource }

// Open shows the metadata bindings of the manga.
func Open(c *libmangal.Client, manga mangadata.Manga) tea.Cmd {
	return func() tea.Msg { return newBindings(c, manga) }
}

func newBindings(c *libmangal.Client, manga mangadata.Manga) base.State {
	s := &bindingsState{
		client:   c,
		manga:    manga,
		search:   util.Bind(i18n.T("tui.anilist.key.search", nil), "enter", "s"),
		remove:   base.KeyRemove,
		metadata: base.KeyMetadata,
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.anilist.item_source", 1, nil), i18n.N("tui.anilist.item_source", 2, nil), []*sourceItem{}, func(i *sourceItem) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = confirm.NewDialog(40, color.Warning)
	return s
}

func (s *bindingsState) keyMap() help.KeyMap {
	return util.KeyMap{
		Short: []key.Binding{s.search, s.remove, s.metadata},
		Full:  [][]key.Binding{{s.search, s.remove, s.metadata}},
	}
}

func (s *bindingsState) Key() string {
	return "bindings/" + s.client.Info().ID + "/" + s.manga.Info().ID
}

func (s *bindingsState) Title() base.Title {
	return base.Title{Text: i18n.T("tui.anilist.bindings_title", nil), Background: color.Anilist, Foreground: color.Bright}
}

func (s *bindingsState) Subtitle() string {
	return fmt.Sprintf("%s · %s", s.manga.Info().Title, s.client.Info().ID)
}

func (s *bindingsState) Init(ctx context.Context) tea.Cmd {
	return s.load(ctx)
}

func (s *bindingsState) load(ctx context.Context) tea.Cmd {
	c, manga := s.client, s.manga
	return base.Load(ctx, i18n.T("tui.anilist.loading_bindings", nil), func(ctx context.Context) (loadedMsg, error) {
		app, err := base.Services()
		if err != nil {
			return nil, err
		}
		bound, err := app.Bindings.List(ctx, c.Info().ID, manga.Info().ID)
		if err != nil {
			return nil, err
		}
		var items []*sourceItem
		for _, src := range client.MetadataSources {
			// a source the client doesn't have isn't enabled or configured
			if r := base.CurrentRemote; r != nil {
				if _, err := base.MetadataSearcher(src); err != nil {
					continue
				}
			} else if _, err := c.GetMetadataProvider(src.Source); err != nil {
				continue
			}
			i := &sourceItem{src: src}
			for _, b := range bound {
				if b.Source == src.Code {
					i.binding = &b
				}
			}
			if r := base.CurrentRemote; r != nil && i.binding != nil {
				i.meta, i.err = r.RemoteMetadata(ctx, src, i.binding.ID)
			} else if i.binding != nil {
				i.meta, i.err = client.BoundMetadata(ctx, c, src.Code, i.binding.ID)
			} else if meta := manga.Metadata(); meta != nil && meta.ID().Code == src.Code {
				i.matched = meta
			}
			items = append(items, i)
		}
		return items, nil
	}, func(items loadedMsg) tea.Msg { return items })
}

func (s *bindingsState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case removeMsg:
		src := msg.src
		req := core.UnbindReq{Provider: s.client.Info().ID, MangaID: s.manga.Info().ID, Code: src.Code}
		return base.Load(ctx, "", func(ctx context.Context) (changedMsg, error) {
			_, err := base.ApplyChange(ctx, req, func(string) {})
			if errors.Is(err, core.ErrNothingToDo) {
				err = nil
			}
			return changedMsg{notice: i18n.T("tui.anilist.unbound", map[string]string{"site": src.Name})}, err
		}, func(msg changedMsg) tea.Msg { return msg })
	case loadedMsg:
		items := make([]_list.Item, len(msg))
		for i, it := range msg {
			items[i] = it
		}
		cmd := s.List.SetItemsKeep(items)
		s.applyDefault(msg)
		return cmd
	case changedMsg:
		return tea.Batch(s.load(ctx), base.Notify(msg.notice))
	case base.RestoredMsg:
		return s.load(ctx)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		i, ok := s.List.SelectedItem().(*sourceItem)
		if !ok {
			break
		}
		switch {
		case key.Matches(msg, s.search):
			return func() tea.Msg { return newSearch(s.client, s.manga) }
		case key.Matches(msg, s.remove) && i.binding != nil:
			src := i.src
			message := i18n.T("tui.anilist.unbind_ask", map[string]string{"site": src.Name, "title": s.manga.Info().Title, "site_id": i.binding.ID})
			s.Confirm.AskDelete(i18n.T("plan.verb.unbind", nil), message, s.View(), func() tea.Msg { return removeMsg{src: src} })
			return nil
		case key.Matches(msg, s.metadata):
			switch {
			case i.meta != nil:
				return metadata.ShowCmd(i.meta)
			case i.matched != nil:
				return metadata.ShowCmd(i.matched)
			}
		}
	}
	return s.List.Update(msg)
}

// applyDefault sets the default binding's metadata on the manga (the first bound source
// whose metadata loaded, as downloads fall back), so the screens and their downloads use it.
func (s *bindingsState) applyDefault(items []*sourceItem) {
	for _, i := range items {
		if i.binding == nil || i.meta == nil {
			continue
		}
		if cur := s.manga.Metadata(); cur != nil && cur.ID().Code == i.src.Code && cur.ID().Raw == i.binding.ID {
			return
		}
		if err := lmmeta.Validate(i.meta); err != nil {
			log.Info("bound metadata %q of %q: %s", i.meta, s.manga, err)
		}
		s.manga.SetMetadata(i.meta)
		log.Info("set the %s metadata %q to manga %q", i.src.Name, i.meta, s.manga)
		return
	}
}
