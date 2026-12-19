package mangas

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	clientanilist "github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/model/metadata"
	"github.com/luevano/mangal/v5/tui/model/search"
	"github.com/luevano/mangal/v5/tui/model/searchlist"
	"github.com/luevano/mangal/v5/tui/state/anilist"
	"github.com/luevano/mangal/v5/tui/state/chapters"
	"github.com/luevano/mangal/v5/tui/state/volumes"
	"github.com/luevano/mangal/v5/tui/state/watches"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/util/cache"
)

var _ base.State = (*state)(nil)

type state struct {
	searchlist.Screen
	client *libmangal.Client
	// release lets go of the client, once the screen is left
	release func()

	// the items point to these
	extraInfo     bool
	fullExtraInfo bool
	// watched are the watched mangas, for the marks
	watched watches.Set

	keys keyMap
}

type keyMap struct {
	confirm,
	search,
	anilist,
	metadata,
	info,
	watch,
	jump,
	byID,
	toggleFullMeta key.Binding
}

// resultsMsg are the results of a search, numbered by NewSearch.
type resultsMsg struct {
	search int
	items  []_list.Item
	// byID: a search by id, its manga opens right away
	byID bool
	// note about the query, shown again with the opened manga's notice that replaces it
	note string
}

// openedMsg is a manga ready to be shown: its volumes.
type openedMsg struct {
	client  *libmangal.Client
	item    *item
	notice  string
	volumes []mangadata.Volume
	// chapters of every volume, when they're shown right away
	chapters []mangadata.Chapter
	expanded string
	// volume is the single volume shown right away
	volume mangadata.Volume
}

// NewByID is New searching by manga id.
func NewByID(client *libmangal.Client, release func()) base.State {
	s := New(client, release).(*state)
	s.SetByID(true)
	return s
}

// New is the search of the client's provider, release (may be nil) lets go of the client
// when the screen is left.
func New(client *libmangal.Client, release func()) base.State {
	s := &state{
		client:  client,
		release: release,
		keys: keyMap{
			confirm:        util.Bind(i18n.T("tui.mangas.key_confirm", nil), "enter"),
			search:         base.KeySearch,
			anilist:        base.KeyBindings,
			metadata:       base.KeyMetadata,
			info:           base.KeyInfo,
			watch:          base.KeyWatch,
			jump:           base.KeyItsWatch,
			byID:           base.KeyByID,
			toggleFullMeta: base.KeyFullMetadata,
		},
	}
	l := list.New(2, 1, i18n.N("tui.mangas.items", 1, nil), i18n.N("tui.mangas.items", 2, nil), []mangadata.Manga{}, func(manga mangadata.Manga) _list.DefaultItem {
		return newItem(client.Info().ID, manga, &s.extraInfo, &s.fullExtraInfo)
	})
	s.Screen = searchlist.New(search.New(i18n.T("tui.mangas.search_placeholder", nil), "", 64, 5), l, searchlist.History{
		Get: func(r *cache.Records) (bool, error) { return base.Searches().Mangas(r) },
		Set: func(r cache.Records) error { return base.Searches().SetMangas(r) },
	})
	s.updateKeys()
	return s
}

func (s *state) KeyMap() help.KeyMap {
	k := s.keys
	return base.CombinedKeyMap(util.KeyMap{
		Short: []key.Binding{k.confirm, k.search, k.anilist, k.metadata, k.watch},
		Full:  [][]key.Binding{{k.confirm, k.search, k.byID, k.info, k.watch, k.jump}, {k.anilist, k.metadata, k.toggleFullMeta}},
	}, s.ListKeyMap())
}

func (s *state) Key() string { return "mangas/" + s.client.Info().ID }

// Destroy releases the client: the screens over this one (volumes, chapters, a download)
// are gone already.
func (s *state) Destroy() {
	if s.release != nil {
		s.release()
	}
}

func (s *state) Title() base.Title {
	return base.Title{Text: s.client.Info().Name}
}

func (s *state) Subtitle() string {
	if !s.Searched() {
		return i18n.T("tui.mangas.search_on", map[string]string{"provider": s.client.Info().Name})
	}
	return s.Screen.Subtitle()
}

func (s *state) Init(ctx context.Context) tea.Cmd {
	return tea.Batch(s.Screen.Init(ctx), s.Search.Focus(), loginCmd(ctx), watchedCmd(ctx))
}

type watchedMsg watches.Set

func watchedCmd(ctx context.Context) tea.Cmd {
	return base.Load(ctx, "", watches.Watched, func(set watches.Set) tea.Msg { return watchedMsg(set) })
}

// markWatched marks the watched items.
func (s *state) markWatched() {
	id := s.client.Info().ID
	for _, i := range s.List.Items() {
		i := i.(*item)
		i.watched = s.watched.Has(id, i.manga.Info().ID)
	}
}

// loginCmd logs into Anilist while the user types, for the metadata search. A cancelled
// login is tried again by the next Anilist request.
func loginCmd(ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		release, ok := base.Track(ctx)
		if !ok {
			return nil
		}
		defer release()
		if err := clientanilist.EnsureLogin(ctx); err != nil {
			log.Debug("anilist login: %s", err)
		}
		return nil
	}
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case resultsMsg:
		if !s.Latest(msg.search) {
			return nil
		}
		cmd := s.SetResults(msg.items)
		s.markWatched()
		s.updateKeys()
		if i, ok := s.List.SelectedItem().(*item); ok && msg.byID && len(msg.items) == 1 && !base.Busy(ctx) {
			return tea.Batch(cmd, s.openCmd(ctx, i, msg.note))
		}
		return cmd
	case watchedMsg:
		s.watched = watches.Set(msg)
		s.markWatched()
		return nil
	case openedMsg:
		return onOpened(msg)
	case search.SearchMsg:
		return tea.Batch(s.Screen.Update(msg), s.searchCmd(ctx, string(msg)))
	case search.SearchCancelMsg:
		if s.Search.Query() == "" {
			return base.Back
		}
		return nil
	case base.RestoredMsg:
		// the metadata may have changed (Anilist screen)
		for _, i := range s.List.Items() {
			i.(*item).renderMetadata()
		}
		// e.g. watched with w
		return watchedCmd(ctx)
	case tea.KeyPressMsg:
		// while typing too
		if key.Matches(msg, s.keys.byID) && !s.List.Filtering() {
			return s.ToggleByID()
		}
		if s.Inputting() {
			break
		}
		if cmd, ok := s.updateKey(ctx, msg); ok {
			return cmd
		}
	}
	return s.Screen.Update(msg)
}

func (s *state) updateKey(ctx context.Context, msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case key.Matches(msg, s.keys.search):
		s.List.ResetFilter()
		return s.Search.Focus(), true
	case key.Matches(msg, s.keys.info):
		s.extraInfo = !s.extraInfo
		s.updateKeys()
		return nil, true
	case key.Matches(msg, s.keys.toggleFullMeta):
		s.fullExtraInfo = !s.fullExtraInfo
		return nil, true
	}

	i, ok := s.List.SelectedItem().(*item)
	if !ok {
		return nil, false
	}
	switch {
	case key.Matches(msg, s.keys.confirm):
		if base.Busy(ctx) {
			return nil, true
		}
		return s.openCmd(ctx, i, ""), true
	case key.Matches(msg, s.keys.anilist):
		return anilist.Open(s.client, i.manga), true
	case key.Matches(msg, s.keys.metadata):
		return metadata.ShowManga(i.manga), true
	case key.Matches(msg, s.keys.watch):
		return func() tea.Msg { return watches.NewAdd(s.client, i.manga, nil) }, true
	case key.Matches(msg, s.keys.jump):
		w, ok := s.watched.Find(s.client.Info().ID, i.manga.Info().ID)
		if !ok {
			return watches.JumpCmd(nil, i18n.T("tui.mangas.key_watches_it", map[string]string{"key": s.keys.watch.Help().Key})), true
		}
		return watches.JumpCmd([]watch.Watch{w}, ""), true
	}
	return nil, false
}

func (s *state) searchCmd(ctx context.Context, query string) tea.Cmd {
	n := s.NewSearch()
	id, title, note := s.MangaQuery(query)
	label := i18n.T("tui.mangas.searching", map[string]string{"query": strconv.Quote(title)})
	if id != "" {
		label = i18n.T("tui.mangas.getting", map[string]string{"id": strconv.Quote(id)})
	}
	var noteCmd tea.Cmd
	if note != "" {
		noteCmd = base.Notify(note)
	}
	return tea.Batch(noteCmd, base.LoadWithStatus(ctx, label, func(ctx context.Context, _ func(string)) ([]_list.Item, error) {
		mangas, err := selector.Search(ctx, client.Searcher(s.client), id, title)
		if err != nil {
			return nil, err
		}
		items := make([]_list.Item, len(mangas))
		for i, m := range mangas {
			items[i] = newItem(s.client.Info().ID, m, &s.extraInfo, &s.fullExtraInfo)
		}
		return items, nil
	}, func(items []_list.Item) tea.Msg {
		return resultsMsg{search: n, items: items, byID: id != "", note: note}
	}))
}

// openCmd opens the manga (openCmd).
func (s *state) openCmd(ctx context.Context, i *item, note string) tea.Cmd {
	return openCmd(ctx, s.client, i, note)
}

// openCmd searches the manga's volumes, or right away the chapters (tui.expand_*), with the
// client of its provider; its metadata (download.metadata.search) in the background, a slow
// source doesn't hold up the screen.
func openCmd(ctx context.Context, c *libmangal.Client, i *item, note string) tea.Cmd {
	manga := i.manga
	// the metadata is read here, it's only changed in Update
	// a server's downloads look its metadata up there
	searchMeta := config.Download.Metadata.Search.Get() && !hasMetadata(manga.Metadata()) && base.CurrentRemote == nil
	// the config isn't read from the background (viper isn't safe for it)
	expandAll, expandSingle := config.TUI.ExpandAllVolumes.Get(), config.TUI.ExpandSingleVolume.Get()
	var lookup tea.Cmd
	if searchMeta {
		lookup = lookupCmd(ctx, c, i)
	}
	open := base.LoadWithStatus(ctx, i18n.T("tui.mangas.searching_volumes", map[string]string{"manga": strconv.Quote(manga.String())}), func(ctx context.Context, status func(string)) (openedMsg, error) {
		msg := openedMsg{client: c, item: i, notice: note}
		vols, err := c.MangaVolumesContext(ctx, manga)
		if err != nil {
			return msg, base.MangaError(fmt.Errorf("get the volumes of %q: %w", manga, err), c.Info().Name, manga)
		}
		msg.volumes = vols

		var expand []mangadata.Volume
		switch {
		case expandAll:
			expand, msg.expanded = vols, i18n.T("tui.mangas.skipped_volumes", map[string]string{"key": config.TUI.ExpandAllVolumes.Key})
		case len(vols) == 1 && expandSingle:
			expand, msg.expanded = vols, i18n.T("tui.mangas.skipped_single_volume", map[string]string{"key": config.TUI.ExpandSingleVolume.Key})
			msg.volume = vols[0]
		}
		for n, v := range expand {
			if len(expand) > 1 {
				status(i18n.T("tui.mangas.searching_chapters", map[string]string{"n": strconv.Itoa(n + 1), "total": strconv.Itoa(len(expand))}))
			}
			chapters, err := c.VolumeChaptersContext(ctx, v)
			if err != nil {
				return msg, base.MangaError(fmt.Errorf("get the chapters of volume %s: %w", v, err), c.Info().Name, manga)
			}
			msg.chapters = append(msg.chapters, chapters...)
		}
		return msg, nil
	}, func(msg openedMsg) tea.Msg { return msg })
	return tea.Batch(open, lookup)
}

// lookupCmd searches the item's manga metadata. What was bound meanwhile stays.
func lookupCmd(ctx context.Context, c *libmangal.Client, i *item) tea.Cmd {
	manga := i.manga
	return base.LookupMetadata(ctx, manga, i18n.T("tui.mangas.searching_metadata", map[string]string{"manga": strconv.Quote(manga.String())}), func(ctx context.Context) (func(), string) {
		meta, notice := searchMetadata(ctx, c, manga)
		return func() {
			if meta != nil && !hasMetadata(manga.Metadata()) {
				manga.SetMetadata(meta)
				i.renderMetadata()
			}
		}, notice
	})
}

// searchMetadata is the manga's default metadata binding, else it finds the manga on Anilist,
// or Kitsu. Without a match the manga still opens, a strict download then says what to do.
func searchMetadata(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) (lmmeta.Metadata, string) {
	meta, err := core.SearchMetadata(ctx, c, manga)
	switch {
	case err != nil:
		log.Warn("search metadata for %q: %s", manga, err)
		return nil, i18n.T("tui.mangas.metadata_failed", map[string]string{"error": err.Error()})
	case meta == nil:
		log.Info("no metadata found for %q", manga)
		return nil, i18n.T("tui.mangas.no_metadata", map[string]string{"manga": strconv.Quote(manga.String())})
	}
	if err := lmmeta.Validate(meta); err != nil {
		log.Info("metadata %q for %q: %s", meta, manga, err)
		return nil, i18n.T("tui.mangas.no_usable_metadata", map[string]string{"manga": strconv.Quote(manga.String()), "error": err.Error()})
	}
	log.Info("found metadata for %q: %q", manga, meta)
	return meta, ""
}

func onOpened(msg openedMsg) tea.Cmd {
	manga := msg.item.manga
	var next base.State
	if msg.expanded != "" {
		next = chapters.New(msg.client, manga, msg.volume, msg.chapters)
	} else {
		next = volumes.New(msg.client, manga, msg.volumes)
	}

	cmds := []tea.Cmd{func() tea.Msg { return next }}
	notice := msg.notice
	if msg.expanded != "" {
		notice = joinNotice(notice, msg.expanded)
	}
	if notice != "" {
		cmds = append(cmds, base.NotifyWithDuration(notice, 3*time.Second))
	}
	return tea.Sequence(cmds...)
}

func joinNotice(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + " · " + b
}

// hasMetadata is true when the manga's metadata is from a metadata provider (bound or found
// before), not the provider's.
func hasMetadata(meta lmmeta.Metadata) bool {
	if meta == nil || lmmeta.Validate(meta) != nil {
		return false
	}
	source := meta.ID().Source
	return source == lmmeta.IDSourceAnilist || source == lmmeta.IDSourceKitsu || source == lmmeta.IDSourceMyAnimeList || source == lmmeta.IDSourceMangaUpdates
}

func (s *state) updateKeys() {
	enable := len(s.List.Items()) != 0
	s.keys.confirm.SetEnabled(enable)
	s.keys.anilist.SetEnabled(enable)
	s.keys.metadata.SetEnabled(enable)
	s.keys.watch.SetEnabled(enable)
	s.keys.jump.SetEnabled(enable)
	s.keys.toggleFullMeta.SetEnabled(enable && s.extraInfo)
}
