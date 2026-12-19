package volumes

import (
	"context"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/model/metadata"
	"github.com/luevano/mangal/v5/tui/state/anilist"
	"github.com/luevano/mangal/v5/tui/state/chapters"
	"github.com/luevano/mangal/v5/tui/util"
)

var _ base.State = (*state)(nil)

type state struct {
	list.Screen
	manga  mangadata.Manga
	client *libmangal.Client
	// fullMeta shows the metadata's source and id in the status
	fullMeta bool

	confirm,
	anilist,
	metadata,
	info key.Binding
}

func New(client *libmangal.Client, manga mangadata.Manga, volumes []mangadata.Volume) base.State {
	s := &state{
		manga:    manga,
		client:   client,
		confirm:  util.Bind(i18n.T("tui.volumes.key_confirm", nil), "enter"),
		anilist:  base.KeyBindings,
		metadata: base.KeyMetadata,
		info:     base.KeyInfo,
	}
	s.Screen = list.NewScreen(list.New(1, 1, i18n.N("tui.volumes.items", 1, nil), i18n.N("tui.volumes.items", 2, nil), volumes, func(volume mangadata.Volume) _list.DefaultItem {
		return &item{volume}
	}), s.keyMap)
	return s
}

func (s *state) keyMap() help.KeyMap {
	return util.KeyMap{Short: []key.Binding{s.confirm, s.anilist, s.metadata, s.info}}
}

func (s *state) Key() string {
	return "volumes/" + s.client.Info().ID + "/" + s.manga.Info().ID
}

func (s *state) Title() base.Title {
	return base.Title{Text: s.manga.String()}
}

func (s *state) Status() string {
	return metadata.Status(s.manga.Metadata(), s.fullMeta) + s.List.Status()
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(tea.KeyPressMsg); ok && !s.List.Filtering() {
		i, ok := s.List.SelectedItem().(*item)
		if !ok {
			return s.List.Update(msg)
		}
		switch {
		case key.Matches(msg, s.confirm):
			if base.Busy(ctx) {
				return nil
			}
			return s.chaptersCmd(ctx, i.volume)
		case key.Matches(msg, s.anilist):
			return anilist.Open(s.client, s.manga)
		case key.Matches(msg, s.metadata):
			return metadata.ShowManga(s.manga)
		case key.Matches(msg, s.info):
			s.fullMeta = !s.fullMeta
			return nil
		}
	}
	return s.List.Update(msg)
}

func (s *state) chaptersCmd(ctx context.Context, volume mangadata.Volume) tea.Cmd {
	return base.LoadWithStatus(ctx, i18n.T("tui.volumes.searching", map[string]string{"volume": volume.String()}), func(ctx context.Context, _ func(string)) ([]mangadata.Chapter, error) {
		list, err := s.client.VolumeChaptersContext(ctx, volume)
		return list, base.MangaError(err, s.client.Info().Name, s.manga)
	}, func(list []mangadata.Chapter) tea.Msg {
		return chapters.New(s.client, s.manga, volume, list)
	})
}
