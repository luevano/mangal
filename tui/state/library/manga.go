package library

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/display"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/tui/base"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/state/tracking"
	"github.com/luevano/mangal/v5/tui/state/watches"
	"github.com/luevano/mangal/v5/tui/util"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/skratchdot/open-golang/open"
)

var _ base.State = (*mangaState)(nil)

type downloadItem struct {
	download storage.Download
	// selected is toggled on, for setting the site manga of several chapters
	selected bool
}

func (i *downloadItem) FilterValue() string { return i.download.ChapterTitle }
func (i *downloadItem) ItemKey() string     { return i.download.Path }

func (i *downloadItem) Title() string {
	title := stringutil.FormatFloat32(i.download.Chapter)
	if i.download.ChapterTitle != "" {
		title += " - " + i.download.ChapterTitle
	}
	if !i.download.Gone.IsZero() {
		title += " " + i18n.T("tui.library.manga.file_gone", map[string]string{"key": "d"})
	}
	if i.selected {
		title += " " + icon.Mark.Colored()
	}
	return title
}

func (i *downloadItem) Description() string {
	desc := i.download.Format
	if i.download.PageFormat != "" {
		desc += " (" + i.download.PageFormat + ")"
	}
	desc += " · " + i.download.Provider
	if i.download.Pages != 0 {
		desc += " · " + i18n.N("tui.library.manga.pages", i.download.Pages, nil)
	}
	if i.download.Size > 0 {
		desc += " · " + stringutil.HumanSize(i.download.Size)
	}
	return desc + " · " + i.download.Path
}

type mangaState struct {
	list.Screen
	manga storage.Manga
	// watches and bindings are the manga's, for the header
	watches  []watch.Watch
	bindings []storage.Binding
	// tracking is the user's tracking of it, nil until loaded
	tracking []core.Track
	// next is the chapter to continue reading with, nil when every one is read; start
	// when it's the first one
	next  *downloadItem
	start bool
	size  base.Size

	open, openURL, scan, delete, watch, itsWatch, links, hold, retitle, track, continueReading, toggle, origin key.Binding
}

// downloadsMsg are the manga's chapters and the one to continue with, nil if none.
type downloadsMsg struct {
	items []_list.Item
	next  *downloadItem
	start bool
}

type mangaWatchesMsg []watch.Watch

type mangaBindingsMsg []storage.Binding

// mangaScannedMsg is the result of a scan, and the manga after it.
type mangaScannedMsg struct {
	result library.ScanResult
	manga  storage.Manga
}

func newMangaState(manga storage.Manga) *mangaState {
	s := &mangaState{
		manga:    manga,
		open:     util.Bind(i18n.T("tui.library.manga.key.open", nil), "enter"),
		openURL:  base.KeyOpenURL,
		scan:     base.KeyScan,
		delete:   base.KeyDelete,
		watch:    base.KeyWatch,
		itsWatch: base.KeyItsWatch,
		links:    base.KeyBindings,
		hold:     base.KeyHold,
		retitle:  base.KeyRetitle,
		track:    base.KeyTracking,
		toggle:   base.KeyToggle,
		origin:   base.KeySetOrigin,
		// continueReading opens it and marks it read
		continueReading: base.KeyContinue,
	}
	s.Screen = list.NewScreen(list.New(2, 1, i18n.N("tui.library.item_chapter", 1, nil), i18n.N("tui.library.item_chapter", 2, nil), []*downloadItem{}, func(i *downloadItem) _list.DefaultItem { return i }), s.keyMap)
	s.Confirm = newDialog()
	return s
}

// key is the manga's tracking key.
func (s *mangaState) key() storage.TrackKey { return storage.TrackKey{Manga: s.manga.ID} }

func (s *mangaState) keyMap() help.KeyMap {
	return util.KeyMap{Short: []key.Binding{s.open, s.continueReading, s.openURL, s.scan, s.delete, s.watch, s.itsWatch, s.links, s.hold, s.retitle, s.track, s.toggle, s.origin}}
}

// watchesCmd loads the manga's watches.
func (s *mangaState) watchesCmd(ctx context.Context) tea.Cmd {
	manga := s.manga
	return base.Load(ctx, "", watches.Watched, func(set watches.Set) tea.Msg { return mangaWatchesMsg(set.ForLibrary(manga)) })
}

type mangaMsg storage.Manga

// mangaCmd loads the manga again (its title or folder may have changed).
func (s *mangaState) mangaCmd(ctx context.Context) tea.Cmd {
	id := s.manga.ID
	return base.Load(ctx, "", func(ctx context.Context) (mangaMsg, error) {
		lib, err := base.Library()
		if err != nil {
			return mangaMsg{}, err
		}
		m, err := lib.Manga(ctx, id)
		if errors.Is(err, core.ErrNotFound) {
			return mangaMsg{}, nil
		}
		return mangaMsg(m), err
	}, func(m mangaMsg) tea.Msg {
		if m.ID == 0 {
			return nil
		}
		return m
	})
}

// bindingsCmd loads the manga's metadata bindings.
func (s *mangaState) bindingsCmd(ctx context.Context) tea.Cmd {
	id := s.manga.ID
	return base.Load(ctx, "", func(ctx context.Context) (mangaBindingsMsg, error) {
		c, err := base.Services()
		if err != nil {
			return nil, err
		}
		return c.Bindings.OfManga(ctx, id)
	}, func(b mangaBindingsMsg) tea.Msg { return b })
}

// header is the manga's sources, watch state and metadata bindings, empty when it has
// none.
func (s *mangaState) header() string {
	lines := display.SourceLines(s.manga.Sources)
	if s.manga.Hold != "" {
		lines = append(lines, library.HoldLabel(s.manga.Hold)+" "+i18n.T("tui.library.manga.hold_change", map[string]string{"key": s.hold.Help().Key}))
	}
	if s.manga.NewProvider != "" {
		lines = append(lines, i18n.T("tui.library.manga.needs_provider", map[string]string{"reason": s.manga.NewProvider}))
	}
	for _, w := range s.watches {
		lines = append(lines, watches.Describe(w))
	}
	b := formatBindings(s.bindings)
	if tag := statusTag(s.manga.Status); tag != "" {
		b = strings.TrimPrefix(b+" · "+tag, " · ")
	}
	if b != "" {
		lines = append(lines, i18n.T("tui.library.manga.metadata", map[string]string{"bindings": b}))
	}
	if t := tracking.Line(s.tracking, s.track.Help().Key); t != "" {
		lines = append(lines, t)
	}
	if s.next != nil {
		next := i18n.T("tui.library.manga.continue", map[string]string{"chapter": s.next.Title(), "key": s.continueReading.Help().Key})
		if s.start {
			next = i18n.T("tui.library.manga.start", map[string]string{"chapter": s.next.Title(), "key": s.continueReading.Help().Key})
		}
		lines = append(lines, next)
	}
	return strings.Join(lines, "\n")
}

// formatBindings are the bindings of a library manga's sources as "al 132029 (default),
// mal 30230", each source's prefixed by its provider when there are several, and the
// library manga's own ids (its links) none has.
func formatBindings(bindings []storage.Binding) string {
	type group struct {
		name string
		list []string
	}
	var groups []*group
	byName := map[string]*group{}
	for _, b := range bindings {
		name := b.Provider
		if name == "" {
			name = "library"
		}
		g, ok := byName[name]
		if !ok {
			g = &group{name: name}
			byName[name] = g
			groups = append(groups, g)
		}
		entry := fmt.Sprintf("%s %s", b.Source, b.ID)
		if b.Default {
			entry += " " + i18n.T("tui.library.manga.default", nil)
		}
		g.list = append(g.list, entry)
	}
	if len(groups) == 1 && groups[0].name != "library" {
		return strings.Join(groups[0].list, ", ")
	}
	parts := make([]string, len(groups))
	for i, g := range groups {
		parts[i] = g.name + ": " + strings.Join(g.list, ", ")
	}
	return strings.Join(parts, "; ")
}

func (s *mangaState) reload(ctx context.Context) tea.Cmd {
	id := s.manga.ID
	return base.Load(ctx, "", func(ctx context.Context) (downloadsMsg, error) {
		svc, err := base.Services()
		if err != nil {
			return downloadsMsg{}, err
		}
		chapters, _, err := core.LibraryChapters(ctx, svc, id)
		if err != nil {
			return downloadsMsg{}, err
		}
		var msg downloadsMsg
		for _, c := range chapters {
			item := &downloadItem{download: c.Download}
			msg.items = append(msg.items, item)
			if c.Next {
				msg.next, msg.start = item, c.Start
			}
		}
		return msg, nil
	}, func(msg downloadsMsg) tea.Msg { return msg })
}

// scanCmd reconciles this manga with its folder, the list then shows what's really there.
func (s *mangaState) scanCmd(ctx context.Context) tea.Cmd {
	id := s.manga.ID
	return base.LoadWithStatus(ctx, "", func(ctx context.Context, status func(string)) (mangaScannedMsg, error) {
		lib, err := base.Library()
		if err != nil {
			return mangaScannedMsg{}, err
		}
		scan, err := lib.ScanManga(base.WithStatus(ctx, status), id)
		if err != nil {
			return mangaScannedMsg{}, err
		}
		return mangaScannedMsg{result: scan.Result, manga: scan.Manga}, nil
	}, func(msg mangaScannedMsg) tea.Msg { return msg })
}

func (s *mangaState) onScanned(ctx context.Context, msg mangaScannedMsg) tea.Cmd {
	s.manga = msg.manga
	res := msg.result
	resize := s.Resize(s.size)
	switch {
	case len(res.Missing) != 0:
		return tea.Batch(resize, withNotify(s.reload(ctx), i18n.T("tui.library.manga.folder_missing", nil)))
	case res.Added+res.Moved+res.Removed+res.Relocated != 0:
		return tea.Batch(resize, withNotify(s.reload(ctx), i18n.T("tui.library.manga.updated", map[string]string{"added": strconv.Itoa(res.Added), "moved": strconv.Itoa(res.Moved), "removed": strconv.Itoa(res.Removed)})))
	}
	return tea.Batch(resize, s.reload(ctx))
}

func (s *mangaState) Key() string       { return fmt.Sprintf("library/%d", s.manga.ID) }
func (s *mangaState) Title() base.Title { return base.Title{Text: s.manga.Title} }
func (s *mangaState) Subtitle() string {
	if s.manga.Size > 0 {
		return s.manga.Path() + " · " + stringutil.HumanSize(s.manga.Size)
	}
	return s.manga.Path()
}
func (s *mangaState) Resize(size base.Size) tea.Cmd {
	s.size = size
	s.Confirm.Resize(size)
	if h := s.header(); h != "" {
		size.Height = max(1, size.Height-lipgloss.Height(h)-1)
	}
	return s.List.Resize(size)
}

func (s *mangaState) Init(ctx context.Context) tea.Cmd {
	return tea.Batch(s.scanCmd(ctx), s.watchesCmd(ctx), s.bindingsCmd(ctx), tracking.Load(ctx, s.key()))
}

func (s *mangaState) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	if cmd, ok := s.Answer(msg); ok {
		return cmd
	}
	switch msg := msg.(type) {
	case downloadsMsg:
		s.next, s.start = msg.next, msg.start
		return tea.Batch(s.List.SetItemsKeep(msg.items), s.Resize(s.size))
	case mangaWatchesMsg:
		s.watches = msg
		return s.Resize(s.size)
	case mangaBindingsMsg:
		s.bindings = msg
		return s.Resize(s.size)
	case tracking.Msg:
		if msg.Key != s.key() {
			return nil
		}
		s.tracking = msg.Tracks
		return s.Resize(s.size)
	case base.RestoredMsg:
		// e.g. paused or bound on its watch's screen, linked (maybe renamed) on its links',
		// chapters downloaded by a watch meanwhile
		return tea.Batch(s.watchesCmd(ctx), s.bindingsCmd(ctx), s.mangaCmd(ctx), s.reload(ctx), tracking.Load(ctx, s.key()))
	case base.DBChangedMsg:
		// another process downloaded, deleted, renamed, read or watched
		if msg.Has(storage.RevLibrary, storage.RevJournal, storage.RevHistory, storage.RevWatches) {
			return tea.Batch(s.watchesCmd(ctx), s.bindingsCmd(ctx), s.mangaCmd(ctx), s.reload(ctx), tracking.Load(ctx, s.key()))
		}
		return nil
	case mangaMsg:
		// its sources may have changed, the header with them
		s.manga = storage.Manga(msg)
		return s.Resize(s.size)
	case mangaScannedMsg:
		return s.onScanned(ctx, msg)
	case actionMsg:
		return msg.run(ctx)
	case reloadMsg:
		return withNotify(s.reload(ctx), msg.notify)
	case tea.KeyPressMsg:
		if s.List.Filtering() {
			break
		}
		switch {
		case key.Matches(msg, s.openURL):
			return s.openURLCmd(ctx)
		case key.Matches(msg, s.itsWatch):
			return watches.JumpCmd(s.watches, i18n.T("tui.library.manga.watch_hint", map[string]string{"key": s.watch.Help().Key}))
		case key.Matches(msg, s.watch):
			return s.addWatch(ctx)
		case key.Matches(msg, s.links):
			return linksCmd(s.manga)
		case key.Matches(msg, s.retitle):
			return retitleCmd(s.manga)
		case key.Matches(msg, s.toggle):
			if item, ok := s.List.SelectedItem().(*downloadItem); ok {
				item.selected = !item.selected
			}
			return nil
		case key.Matches(msg, s.origin):
			return s.originCmd()
		case key.Matches(msg, s.track):
			return tracking.Open(ctx, s.key(), s.manga.Title)
		case key.Matches(msg, s.hold):
			holdCmd(s.Confirm, s.View(), s.manga, s.watches)
			return nil
		case key.Matches(msg, s.scan):
			if base.Busy(ctx) {
				return nil
			}
			return s.scanCmd(ctx)
		case key.Matches(msg, s.delete):
			item, ok := s.List.SelectedItem().(*downloadItem)
			if !ok {
				break
			}
			if base.Busy(ctx) {
				return base.Notify(busyNotice)
			}
			dl, title := item.download, item.Title()
			message := i18n.T("tui.library.manga.delete_ask", map[string]string{"chapter": title, "format": dl.Format})
			if !dl.Gone.IsZero() {
				message = i18n.T("tui.library.manga.delete_gone_ask", map[string]string{"chapter": title})
			}
			s.Confirm.AskDelete(i18n.T("glossary.delete.name", nil), message, s.View(), change(i18n.T("tui.library.manga.deleting", map[string]string{"chapter": title}), core.DeleteReq{Manga: s.manga.ID, Chapter: dl.Path}, i18n.T("tui.library.manga.deleted", map[string]string{"chapter": title})))
			return nil
		case key.Matches(msg, s.open):
			if item, ok := s.List.SelectedItem().(*downloadItem); ok && !item.download.Gone.IsZero() {
				return base.Notify(i18n.T("tui.library.manga.gone_hint", map[string]string{"key": "d"}))
			} else if ok {
				return s.openCmd(ctx, item)
			}
		case key.Matches(msg, s.continueReading):
			return s.continueCmd(ctx)
		}
	}
	return s.List.Update(msg)
}

// originCmd opens the search for the site manga of the selected chapters (the one under
// the cursor when none is), all from one provider.
func (s *mangaState) originCmd() tea.Cmd {
	var chosen []storage.Download
	for _, it := range s.List.Items() {
		if item, ok := it.(*downloadItem); ok && item.selected {
			chosen = append(chosen, item.download)
		}
	}
	if item, ok := s.List.SelectedItem().(*downloadItem); ok && len(chosen) == 0 {
		chosen = append(chosen, item.download)
	}
	if len(chosen) == 0 {
		return nil
	}
	paths := make([]string, len(chosen))
	for i, d := range chosen {
		if d.Provider != chosen[0].Provider {
			return base.Notify(i18n.T("tui.library.manga.several_providers", nil))
		}
		paths[i] = d.Path
	}
	if chosen[0].Provider == "" {
		return base.Notify(i18n.T("tui.library.manga.no_provider", nil))
	}
	m, provider := s.manga, chosen[0].Provider
	return func() tea.Msg { return NewOrigin(m, provider, paths) }
}

// openCmd opens the chapter's file, the server's fetched first.
func (s *mangaState) openCmd(ctx context.Context, item *downloadItem) tea.Cmd {
	if r := base.CurrentRemote; r != nil {
		return fetchCmd(ctx, r, s.manga.ID, item)
	}
	p := item.download.Path
	return func() tea.Msg {
		if err := openFile(p); err != nil {
			return fmt.Errorf("open %s: %w", p, err)
		}
		return nil
	}
}

// continueCmd opens the chapter to continue with and marks it read (opening a file
// records no read), not in incognito.
func (s *mangaState) continueCmd(ctx context.Context) tea.Cmd {
	item := s.next
	if item == nil {
		return base.Notify(i18n.T("tui.library.manga.all_read", nil))
	}
	for i, li := range s.List.Items() {
		if li == item {
			s.List.Select(i)
		}
	}
	if config.Incognito {
		return s.openCmd(ctx, item)
	}
	req := core.MarkReadReq{LibraryManga: s.manga.ID, Chapters: stringutil.FormatFloat32(item.download.Chapter)}
	return tea.Batch(s.openCmd(ctx, item), base.Load(ctx, "", func(ctx context.Context) (reloadMsg, error) {
		svc, err := base.Services()
		if err != nil {
			return reloadMsg{}, err
		}
		m, err := svc.History.Mark(ctx, req)
		if err == nil && m.Error != "" {
			return reloadMsg{notify: i18n.T("tui.library.manga.read_error", map[string]string{"error": m.Error})}, nil
		}
		return reloadMsg{}, err
	}, func(m reloadMsg) tea.Msg { return m }))
}

// openFile opens a chapter file with the default app. Swapped in tests.
var openFile = open.Start

// fetchCmd fetches the server's chapter file into the read cache and opens it.
func fetchCmd(ctx context.Context, r *base.Remote, manga int64, item *downloadItem) tea.Cmd {
	cache, file, title := base.ReadCache(), item.download.Path, item.Title()
	return base.Load(ctx, i18n.T("tui.library.manga.fetching", map[string]string{"chapter": title}), func(ctx context.Context) (struct{}, error) {
		p, err := r.Client.ChapterFile(ctx, cache, manga, file)
		if err != nil {
			return struct{}{}, err
		}
		if err := openFile(p); err != nil {
			return struct{}{}, fmt.Errorf("open %s: %w", p, err)
		}
		return struct{}{}, nil
	}, func(struct{}) tea.Msg { return nil })
}

// openURLCmd opens the web page of the manga's current source, looked up (and recorded)
// when it isn't known.
func (s *mangaState) openURLCmd(ctx context.Context) tea.Cmd {
	if len(s.manga.Sources) == 0 {
		return base.Notify(i18n.T("tui.library.manga.no_web_page", nil))
	}
	id, src := s.manga.ID, s.manga.Sources[0]
	label := ""
	if !core.WebURL(src.URL) || !src.Gone.IsZero() {
		label = i18n.T("tui.library.manga.looking_up_url", map[string]string{"provider": src.Provider})
	}
	return base.Load(ctx, label, func(ctx context.Context) (string, error) {
		lib, err := base.Library()
		if err != nil {
			return "", err
		}
		u, err := lib.SourceURL(ctx, id, src.Provider, src.MangaID, false)
		if err != nil {
			return "", err
		}
		if err := openURL(u); err != nil {
			return "", fmt.Errorf("open %s: %w", u, err)
		}
		return u, nil
	}, func(string) tea.Msg { return nil })
}

// openURL opens a web page in the browser. Swapped in tests.
var openURL = open.Start

// addWatch watches the manga on its current source (the one its folder follows), with
// the watch screen's options; it opens its watch when it's watched there already.
func (s *mangaState) addWatch(ctx context.Context) tea.Cmd {
	if len(s.manga.Sources) == 0 {
		return base.Notify(i18n.T("tui.library.manga.nothing_to_watch", nil))
	}
	src := s.manga.Sources[0]
	for _, w := range s.watches {
		if w.Provider == src.Provider && w.MangaID == src.MangaID {
			return func() tea.Msg { return watches.NewDetails(w) }
		}
	}
	if base.Busy(ctx) {
		return nil
	}
	title := src.Title
	if title == "" {
		title = s.manga.Title
	}
	return watches.AddCmd(ctx, src.Provider, src.MangaID, title)
}

func (s *mangaState) View() string {
	if s.Asking() {
		return s.Confirm.View()
	}
	if h := s.header(); h != "" {
		return h + "\n\n" + s.List.View()
	}
	return s.List.View()
}
