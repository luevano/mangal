// Package chapters is the chapters of a manga (or a volume): download, read, toggle.
package chapters

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	_list "charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/theme/color"
	"github.com/luevano/mangal/v5/theme/icon"
	"github.com/luevano/mangal/v5/tui/base"
	tuijobs "github.com/luevano/mangal/v5/tui/jobs"
	"github.com/luevano/mangal/v5/tui/model/confirm"
	"github.com/luevano/mangal/v5/tui/model/format"
	"github.com/luevano/mangal/v5/tui/model/list"
	"github.com/luevano/mangal/v5/tui/model/metadata"
	"github.com/luevano/mangal/v5/tui/state/anilist"
	"github.com/luevano/mangal/v5/tui/state/tracking"
	"github.com/luevano/mangal/v5/tui/state/watches"
	"github.com/luevano/mangal/v5/tui/util"
	"github.com/luevano/mangal/v5/util/afs"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

var _ base.State = (*state)(nil)

type state struct {
	list.Screen
	formats *format.Model
	// inFormats shows the format picker over formatsBehind
	inFormats     bool
	formatsBehind string

	volume mangadata.Volume // nil when the chapters are the manga's
	manga  mangadata.Manga
	// libraryManga is the manga's library manga, 0 if none (yet)
	libraryManga int64
	client       *libmangal.Client

	selected map[*item]struct{}
	// show is what the items show, they point to it
	show show
	// fullMeta shows the metadata's source and id in the status
	fullMeta bool
	// watched is the manga's watch, empty when it isn't
	watched []watch.Watch
	// reading is the job downloading readChapter to read, 0 if none
	reading     int64
	readChapter mangadata.Chapter
	// next is the chapter to continue reading with, nil when every one is read; start
	// when it's the first one
	next  *item
	start bool

	renderedSep,
	renderedSubtitleFormats string

	size   base.Size
	styles styles
	keys   keyMap
}

type keyMap struct {
	toggle,
	read,
	download,
	info,
	anilist,
	metadata,
	changeFormat,
	openURL,
	watch,
	jump,
	selectAll,
	unselectAll,
	toggleVolumeNumber,
	toggleChapterNumber,
	toggleGroup,
	toggleDate,
	fill,
	track,
	markRead,
	markUnread,
	markReadUpTo,
	continueReading key.Binding
}

// filesMsg is where the chapters are downloaded: in the library by number and format,
// and in the temp dir (aligned with items); and which were read, by number.
type filesMsg struct {
	// manga is the library manga, 0 if none
	manga     int64
	downloads map[float32]map[libmangal.Format]string
	sizes     map[float32]int64
	files     core.ChapterFiles
	items     []*item
	temp      []map[libmangal.Format]string
}

// New is the chapters of the volume, nil for chapters of the whole manga.
func New(client *libmangal.Client, manga mangadata.Manga, volume mangadata.Volume, chapters []mangadata.Chapter) base.State {
	_styles := defaultStyles()
	s := &state{
		formats: format.New(color.Viewport),
		volume:  volume,
		manga:   manga,
		client:  client,
		show: show{
			volumeNumber:  config.TUI.Chapter.ShowVolumeNumber.Get(),
			chapterNumber: config.TUI.Chapter.ShowNumber.Get(),
			group:         config.TUI.Chapter.ShowGroup.Get(),
			date:          config.TUI.Chapter.ShowDate.Get(),
		},
		selected:    map[*item]struct{}{},
		renderedSep: _styles.sep.Render(icon.Separator.Raw()),
		styles:      _styles,
		keys: keyMap{
			toggle:              base.KeyToggle,
			read:                base.KeyRead,
			download:            base.KeyDownload,
			info:                base.KeyInfo,
			anilist:             base.KeyBindings,
			metadata:            base.KeyMetadata,
			changeFormat:        base.KeyFormat,
			openURL:             base.KeyOpenURL,
			watch:               base.KeyWatch,
			jump:                base.KeyItsWatch,
			selectAll:           base.KeySelectAll,
			unselectAll:         base.KeyUnselectAll,
			toggleVolumeNumber:  base.KeyVolumeNumber,
			toggleChapterNumber: base.KeyChapterNumber,
			toggleGroup:         base.KeyGroup,
			toggleDate:          base.KeyDate,
			fill:                base.KeyFill,
			track:               base.KeyTracking,
			markRead:            base.KeyMarkRead,
			markUnread:          base.KeyMarkUnread,
			markReadUpTo:        base.KeyMarkReadUpTo,
			continueReading:     base.KeyContinue,
		},
	}

	volumeFormat, numberFormat := config.TUI.Chapter.VolumeNumberFormat.Get(), config.TUI.Chapter.NumberFormat.Get()
	jobMark := func(c mangadata.Chapter) string {
		if client == nil {
			return ""
		}
		return tuijobs.ChapterMark(client.Info().ID, manga.Info().ID, c)
	}
	s.Screen = list.NewScreen(list.New(3, 1, i18n.N("tui.chapters.items", 1, nil), i18n.N("tui.chapters.items", 2, nil), chapters, func(chapter mangadata.Chapter) _list.DefaultItem {
		return &item{
			chapter:               chapter,
			renderedSep:           s.renderedSep,
			renderedVolumeNumber:  fmt.Sprintf(volumeFormat, chapter.Volume()),
			renderedChapterNumber: fmt.Sprintf(numberFormat, chapter.Info().Number),
			show:                  &s.show,
			styles:                _styles,
			jobMark:               jobMark,
		}
	}), s.keyMap)
	s.Confirm = confirm.NewDialog(30, color.Success)
	s.updateItemHeight()
	s.updateKeys()
	return s
}

func (s *state) keyMap() help.KeyMap {
	k := s.keys
	short := []key.Binding{k.toggle, k.read, k.download, k.info}
	return util.KeyMap{Short: short, Full: [][]key.Binding{
		short,
		{k.anilist, k.metadata, k.changeFormat, k.openURL, k.watch, k.jump, k.fill, k.track},
		{k.continueReading, k.markRead, k.markUnread, k.markReadUpTo},
		{k.selectAll, k.unselectAll},
		{k.toggleVolumeNumber, k.toggleChapterNumber, k.toggleGroup, k.toggleDate},
	}}
}

func (s *state) Backable() bool {
	return s.Screen.Backable() && !s.inFormats
}

func (s *state) Inputting() bool {
	return s.Screen.Inputting() || s.inFormats
}

// Key is the manga's chapters, or its volume's.
func (s *state) Key() string {
	key := "chapters/" + s.client.Info().ID + "/" + s.manga.Info().ID
	if s.volume != nil {
		key += fmt.Sprintf("/%g", s.volume.Info().Number)
	}
	return key
}

func (s *state) Title() base.Title {
	if s.volume != nil {
		return base.Title{Text: i18n.T("tui.volumes.volume", map[string]string{"volume": s.volume.String()})}
	}
	return base.Title{Text: s.manga.String()}
}

func (s *state) Subtitle() string {
	var subtitle strings.Builder
	subtitle.Grow(100)
	subtitle.WriteString(s.List.Subtitle())
	if len(s.selected) > 0 {
		subtitle.WriteString(s.renderedSep)
		subtitle.WriteString(s.styles.subtitle.Render(i18n.T("tui.chapters.selected", map[string]string{"n": strconv.Itoa(len(s.selected))})))
	}
	if s.next != nil {
		subtitle.WriteString(s.renderedSep)
		args := map[string]string{"chapter": stringutil.FormatFloat32(s.next.chapter.Info().Number)}
		next := i18n.T("tui.chapters.continue", args)
		if s.start {
			next = i18n.T("tui.chapters.start", args)
		}
		subtitle.WriteString(s.styles.subtitle.Render(next))
	}
	subtitle.WriteString(s.renderedSubtitleFormats)
	if len(s.watched) != 0 {
		subtitle.WriteString(s.renderedSep)
		subtitle.WriteString(watches.Mark())
	}
	return subtitle.String()
}

func (s *state) Status() string {
	return metadata.Status(s.manga.Metadata(), s.fullMeta) + s.List.Status()
}

func (s *state) Resize(size base.Size) tea.Cmd {
	s.size = size
	return s.Screen.Resize(size)
}

func (s *state) Init(ctx context.Context) tea.Cmd {
	s.updateSubtitleFormats()
	var empty tea.Cmd
	if reason := client.NoChaptersReason(); len(s.List.Items()) == 0 && reason != "" {
		empty = base.Notify(i18n.T("tui.chapters.none", map[string]string{"reason": reason}))
	}
	return tea.Batch(s.formats.Init(), s.refresh(ctx, true), s.watchedCmd(ctx), empty)
}

type watchedMsg []watch.Watch

func (s *state) watchedCmd(ctx context.Context) tea.Cmd {
	provider, id := s.client.Info().ID, s.manga.Info().ID
	return base.Load(ctx, "", watches.Watched, func(set watches.Set) tea.Msg {
		if w, ok := set.Find(provider, id); ok {
			return watchedMsg{w}
		}
		return watchedMsg(nil)
	})
}

func (s *state) Update(ctx context.Context, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return s.updateKey(ctx, msg)
	case filesMsg:
		s.setFiles(msg)
		return nil
	case watchedMsg:
		s.watched = msg
		return nil
	case downloadMsg:
		return s.download(ctx, msg)
	case queuedMsg:
		return s.onQueued(msg)
	case readFileMsg:
		return s.readCmd(ctx, msg.path, msg.chapter)
	case base.LookupDoneMsg:
		// the library match goes by the metadata's ids too
		if msg.Manga == s.manga {
			return s.refresh(ctx, false)
		}
		return nil
	case tuijobs.ChangedMsg:
		return s.onJobs(ctx, msg)
	case markedMsg:
		return s.onMarked(ctx, msg)
	case readMsg:
		refresh := s.refresh(ctx, false)
		if msg.err != nil {
			return tea.Batch(refresh, func() tea.Msg { return msg.err })
		}
		return refresh
	case format.AskServerMsg:
		r := base.CurrentRemote
		s.Confirm.Ask(i18n.T("tui.chapters.format_title", nil), i18n.T("tui.chapters.ask_server_format", map[string]string{"format": msg.Format.String(), "server": r.Name()}), s.View(),
			func() tea.Msg { return format.SetServerMsg(msg) })
		return nil
	case format.SetServerMsg:
		return s.setServerFormat(ctx, msg)
	case serverFormatMsg:
		s.updateSubtitleFormats()
		return base.Notify(i18n.T("tui.chapters.server_format_set", map[string]string{"format": msg.format.String(), "server": base.CurrentRemote.Name()}))
	case format.BackMsg:
		s.inFormats = false
		s.updateSubtitleFormats()
		readFormat := config.Read.Format.Get()
		for _, i := range s.items() {
			i.setReadFormat(readFormat)
		}
		return nil
	case base.DBChangedMsg:
		if msg.Has(storage.RevSettings) {
			s.updateSubtitleFormats()
		}
		// another process downloaded, deleted, renamed or read: the marks
		if msg.Has(storage.RevLibrary, storage.RevJournal, storage.RevHistory) {
			return s.refresh(ctx, false)
		}
		return nil
	case base.RestoredMsg:
		// e.g. after the download screen
		s.updateSubtitleFormats()
		if j, err := tuijobs.Service().Get(ctx, s.reading); err != nil || !j.Status.Active() {
			// over while away: not opened, the marks say it's there
			s.reading = 0
		}
		return tea.Batch(s.refresh(ctx, false), s.watchedCmd(ctx))
	}
	return s.updateChild(msg)
}

// serverFormatMsg is the server's download format, changed.
type serverFormatMsg struct{ format libmangal.Format }

// setServerFormat sets the server's download format, then config answers it (with Both also
// this machine's read format).
func (s *state) setServerFormat(ctx context.Context, msg format.SetServerMsg) tea.Cmd {
	if msg.Both {
		if err := config.CreateFile(); err != nil {
			return func() tea.Msg { return err }
		}
		if err := config.Read.Format.Write(msg.Format); err != nil {
			return func() tea.Msg { return err }
		}
	}
	r := base.CurrentRemote
	return base.Load(ctx, i18n.T("tui.chapters.setting_server_format", map[string]string{"server": r.Name()}), func(ctx context.Context) (serverFormatMsg, error) {
		if _, err := r.Services.Config.Set(ctx, config.Download.Format.Key, msg.Format.String()); err != nil {
			return serverFormatMsg{}, fmt.Errorf("set the download format on %s: %w", r.Name(), err)
		}
		r.RefreshConfig(ctx)
		return serverFormatMsg{format: msg.Format}, nil
	}, func(m serverFormatMsg) tea.Msg { return m })
}

// updateChild sends the msg to what's shown: the format picker or the list.
func (s *state) updateChild(msg tea.Msg) tea.Cmd {
	if s.inFormats {
		return s.formats.Update(msg)
	}
	return s.List.Update(msg)
}

func (s *state) updateKey(ctx context.Context, msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case s.Asking():
		return s.Confirm.Update(msg)
	case s.inFormats, s.List.Filtering():
		return s.updateChild(msg)
	}

	k := s.keys
	switch {
	case key.Matches(msg, k.info):
		s.fullMeta = !s.fullMeta
	case key.Matches(msg, k.anilist):
		return anilist.Open(s.client, s.manga)
	case key.Matches(msg, k.metadata):
		return metadata.ShowManga(s.manga)
	case key.Matches(msg, k.track):
		// its library manga's when the library has it
		return tracking.Open(ctx, storage.TrackKey{Provider: s.client.Info().ID, MangaID: s.manga.Info().ID}, s.manga.String())
	case key.Matches(msg, k.watch):
		// its add screen starts from the metadata's id
		if cmd, waiting := s.afterLookup(ctx, msg); waiting {
			return cmd
		}
		// a volume's chapters aren't all of them
		var chapters []mangadata.Chapter
		if s.volume == nil {
			for _, i := range s.items() {
				chapters = append(chapters, i.chapter)
			}
		}
		c, manga := s.client, s.manga
		return func() tea.Msg { return watches.NewAdd(c, manga, chapters) }
	case key.Matches(msg, k.jump):
		return watches.JumpCmd(s.watched, i18n.T("tui.mangas.key_watches_it", map[string]string{"key": k.watch.Help().Key}))
	case key.Matches(msg, k.changeFormat):
		s.formatsBehind = s.View()
		s.inFormats = true
	case key.Matches(msg, k.toggleVolumeNumber):
		s.show.volumeNumber = !s.show.volumeNumber
	case key.Matches(msg, k.toggleChapterNumber):
		s.show.chapterNumber = !s.show.chapterNumber
	case key.Matches(msg, k.toggleGroup):
		s.show.group = !s.show.group
		s.updateItemHeight()
	case key.Matches(msg, k.toggleDate):
		s.show.date = !s.show.date
		s.updateItemHeight()
	case key.Matches(msg, k.selectAll):
		return s.selectAll()
	case key.Matches(msg, k.fill):
		return s.fillCmd()
	case key.Matches(msg, k.unselectAll):
		s.unselectAll()
	default:
		return s.updateItemKey(ctx, msg)
	}
	return nil
}

// updateItemKey handles the keys on the hovered (or toggled) chapter.
func (s *state) updateItemKey(ctx context.Context, msg tea.KeyPressMsg) tea.Cmd {
	i, ok := s.List.SelectedItem().(*item)
	if !ok {
		return s.List.Update(msg)
	}
	switch {
	case key.Matches(msg, s.keys.toggle):
		if reason := i.unavailable(); reason != "" {
			return base.Notify(i18n.T("tui.chapters.unavailable", map[string]string{"reason": reason}))
		}
		i.toggle()
		if i.selected {
			s.selected[i] = struct{}{}
		} else {
			delete(s.selected, i)
		}
		return nil
	case key.Matches(msg, s.keys.read):
		return s.askRead(ctx, i)
	case key.Matches(msg, s.keys.continueReading):
		if s.next == nil {
			return base.Notify(i18n.T("tui.chapters.all_read", nil))
		}
		s.selectItem(s.next)
		return s.readItem(ctx, s.next)
	case key.Matches(msg, s.keys.markRead):
		return s.markCmd(ctx, i, false, false)
	case key.Matches(msg, s.keys.markUnread):
		return s.markCmd(ctx, i, true, false)
	case key.Matches(msg, s.keys.markReadUpTo):
		return s.markCmd(ctx, i, false, true)
	case key.Matches(msg, s.keys.download):
		return s.askDownload(i)
	case key.Matches(msg, s.keys.openURL):
		return openURLCmd(i.chapter)
	}
	return s.List.Update(msg)
}

func (s *state) unselectAll() {
	for i := range s.selected {
		i.toggle()
		delete(s.selected, i)
	}
}

// selectAll skips the unavailable chapters, saying how many when there are any.
func (s *state) selectAll() tea.Cmd {
	skipped := 0
	for _, i := range s.items() {
		switch {
		case i.unavailable() != "":
			skipped++
		case !i.selected:
			i.toggle()
			s.selected[i] = struct{}{}
		}
	}
	if skipped == 0 {
		return nil
	}
	return base.Notify(i18n.N("tui.chapters.selected_skipped", len(s.selected), map[string]string{"skipped": strconv.Itoa(skipped)}))
}

// refresh finds where the chapters are downloaded, scan checks the library against the
// files first. It isn't a Load: it doesn't make the State busy for a download.
func (s *state) refresh(ctx context.Context, scan bool) tea.Cmd {
	items := s.items()
	chapters := make([]mangadata.Chapter, len(items))
	for i, it := range items {
		chapters[i] = it.chapter
	}
	c, manga := s.client, s.manga
	// read here: a metadata search's result is set in Update
	metadataIDs := storage.MangaMetadataIDs(manga)
	temp := path.Temp()
	return func() tea.Msg {
		release, ok := base.Track(ctx)
		if !ok {
			return nil
		}
		defer release()
		msg := filesMsg{items: items, temp: tempFiles(afs.Afero, c, temp, chapters)}
		lib, err := base.Library()
		if err != nil {
			log.Error("library: %s", err)
			return msg
		}
		// the chapters still show without what can't be looked up
		files, err := lib.ChapterFiles(ctx, core.ChapterFilesReq{Provider: c.Info(), MangaID: manga.Info().ID, MetadataIDs: metadataIDs, Scan: scan})
		if err != nil {
			log.Error("library of %q: %s", manga, err)
			return msg
		}
		for _, e := range files.Errors {
			log.Error("%q: %s", manga, e)
		}
		msg.downloads, msg.sizes, msg.files = downloadPaths(files.Downloads), downloadSizes(files.Downloads), files
		if files.Found {
			msg.manga = files.Manga.ID
		}
		return msg
	}
}

func (s *state) setFiles(msg filesMsg) {
	s.libraryManga = msg.manga
	readFormat := config.Read.Format.Get()
	chapters := make([]mangadata.Chapter, len(msg.items))
	for i, it := range msg.items {
		chapters[i] = it.chapter
	}
	states := core.ProviderChapterStates(chapters, msg.files)
	s.next, s.start = nil, false
	for i, it := range msg.items {
		n := it.chapter.Info().Number
		paths, size := msg.downloads[n], msg.sizes[n]
		// a number that restarts each volume: this volume's files only
		own := volumes.Downloads(msg.files.Downloads, selector.PositionOf(it.chapter).Volume, n)
		if slices.ContainsFunc(msg.files.Downloads, func(d storage.Download) bool { return d.Chapter == n && !slices.Contains(own, d) }) {
			paths, size = downloadPaths(own)[n], downloadSizes(own)[n]
		}
		it.setFiles(paths, size, msg.temp[i], readFormat)
		it.read = states[i].Read
		if states[i].Next {
			s.next, s.start = it, states[i].Start
		}
	}
}

// selectItem moves the cursor to the chapter.
func (s *state) selectItem(it *item) {
	for i, li := range s.List.Items() {
		if li == it {
			s.List.Select(i)
			return
		}
	}
}

func (s *state) items() []*item {
	items := make([]*item, 0, len(s.List.Items()))
	for _, i := range s.List.Items() {
		if i, ok := i.(*item); ok {
			items = append(items, i)
		}
	}
	return items
}

func (s *state) updateItemHeight() {
	if s.show.date || s.show.group {
		s.List.SetItemHeight(3)
	} else {
		s.List.SetItemHeight(2)
	}
}

func (s *state) updateSubtitleFormats() {
	formats := map[string]string{"download": config.Download.Format.Get().String(), "read": config.Read.Format.Get().String()}
	// the message's text in the subtitle's style, the formats in theirs
	parts := strings.Split(i18n.T("tui.chapters.formats", map[string]string{"download": "\x00download\x00", "read": "\x00read\x00"}), "\x00")
	var b strings.Builder
	b.WriteString(s.renderedSep)
	for n, part := range parts {
		if n%2 == 1 {
			b.WriteString(s.styles.format.Render(formats[part]))
		} else if part != "" {
			b.WriteString(s.styles.subtitle.Render(part))
		}
	}
	s.renderedSubtitleFormats = b.String()
}

// updateKeys enables the keys that need a chapter.
func (s *state) updateKeys() {
	enable := len(s.List.Items()) != 0
	for _, k := range []*key.Binding{
		&s.keys.toggle, &s.keys.read, &s.keys.download, &s.keys.markRead, &s.keys.markUnread, &s.keys.markReadUpTo, &s.keys.continueReading, &s.keys.openURL, &s.keys.selectAll, &s.keys.unselectAll,
		&s.keys.toggleVolumeNumber, &s.keys.toggleChapterNumber, &s.keys.toggleGroup, &s.keys.toggleDate,
	} {
		k.SetEnabled(enable)
	}
}

func (s *state) View() string {
	switch {
	case s.Asking():
		return s.Confirm.View()
	case s.inFormats:
		return util.PlaceCenter(s.size.Width, s.size.Height, s.styles.formatView.Render(s.formats.View()), s.formatsBehind)
	default:
		return s.List.View()
	}
}
