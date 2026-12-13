package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// KindAdd is adding a provider's manga to the library before downloading (MANGA-123).
const KindAdd Kind = "add"

// Watch choices of an AddReq.
const (
	AddWatchPaused  = "paused"
	AddWatchStarted = "started"
)

// AddReq adds a provider's manga to the library before any download, *arr-style: a
// library manga whose folder is planned (storage.StateAdded, named by the name template
// from its bindings, made by its first download), its bindings, optionally a watch. One
// undoable operation.
type AddReq struct {
	Provider string `json:"provider"`
	MangaID  string `json:"manga_id"`
	// Bindings are set as given (picked when without an origin; Primary makes one the
	// default, Approved approves an automatic one). nil keeps the ones it has, or without
	// any binds what a download would (client.MatchBinding): the plan's AddDetail says
	// which, to send back changed.
	Bindings []Binding `json:"bindings,omitempty"`
	// Watch is "", AddWatchPaused or AddWatchStarted, with the watch's options.
	Watch         string   `json:"watch,omitempty"`
	WatchFrom     *float32 `json:"watch_from,omitempty"`
	WatchSchedule string   `json:"watch_schedule,omitempty"`
	WatchGaps     *bool    `json:"watch_gaps,omitempty"`
	// Download is a chapter selector (all, 12-) to download once it's added, "" none: the
	// jobs' owner queues it (AddDownload), the change itself downloads nothing.
	Download string `json:"download,omitempty"`
	// Processing is its own processing of new chapter downloads, nil for the server's
	// default (Versions.SetProcessing).
	Processing *Processing `json:"processing,omitempty"`
}

func (AddReq) Kind() Kind { return KindAdd }

// AddDetail is an add's plan.
type AddDetail struct {
	Title string
	// Path is the planned folder, Folder it relative to the download directory.
	Path, Folder string
	// Bindings are the ones it gets (the plan's choice when the request had none).
	Bindings []Binding
	// Watched is true when the manga has a watch already: the request's is left out.
	Watched bool
	// Exists is true when the folder is on disk already (a scan adopts its chapters).
	Exists bool
}

// AddResult is what an add did.
type AddResult struct {
	Manga int64
	// Watch is the watch added, 0 for none; Job the download queued (AddDownload).
	Watch int64
	Job   int64
}

// lookupAddManga is the default Env.AddManga.
func lookupAddManga(ctx context.Context, provider, id string, match bool) (libmangal.ProviderInfo, mangadata.MangaInfo, *storage.Binding, error) {
	cl, _, release, err := client.HoldByID(ctx, provider)
	if err != nil {
		return libmangal.ProviderInfo{}, mangadata.MangaInfo{}, nil, err
	}
	defer release()
	m, found, err := selector.ByID(ctx, client.Searcher(cl), id, "")
	switch {
	case err != nil:
		return cl.Info(), mangadata.MangaInfo{}, nil, err
	case !found:
		return cl.Info(), mangadata.MangaInfo{}, nil, &NotFoundError{What: fmt.Sprintf("%s has no manga %q", provider, id)}
	case !match:
		return cl.Info(), m.Info(), nil, nil
	}
	b, found, err := client.MatchBinding(ctx, cl, m)
	if err != nil || !found {
		return cl.Info(), m.Info(), nil, err
	}
	return cl.Info(), m.Info(), &b, nil
}

func (r AddReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if r.Provider == "" || r.MangaID == "" {
		return nil, invalid("adding a manga needs the provider and the manga id")
	}
	switch r.Watch {
	case "", AddWatchPaused, AddWatchStarted:
	default:
		return nil, invalid("watch: %q isn't one of %s, %s", r.Watch, AddWatchPaused, AddWatchStarted)
	}
	if _, err := watch.ParseSchedule(r.WatchSchedule); err != nil {
		return nil, invalid("watch schedule: %s", err)
	}
	bindings := c.env.Storage.Bindings()
	have, err := bindings.Get(r.Provider, r.MangaID)
	if err != nil {
		return nil, err
	}
	info, manga, match, err := c.env.AddManga(ctx, r.Provider, r.MangaID, r.Bindings == nil && len(have) == 0)
	if err != nil {
		return nil, err
	}
	want := have
	if r.Bindings != nil {
		want = StorageBindings(r.Bindings)
		for i, b := range want {
			if b.Source == "" || b.ID == "" {
				return nil, invalid("a binding needs its source and id")
			}
			b.Provider, b.MangaID = info.ID, manga.ID
			if b.Origin == "" {
				b.Origin = storage.OriginPicked
			}
			if b.Origin != storage.OriginAutomatic {
				b.Score, b.Approved = 0, false
			}
			want[i] = b
		}
		for i, b := range want {
			if slices.ContainsFunc(want[:i], func(o storage.Binding) bool { return o.Source == b.Source }) {
				return nil, invalid("one binding per metadata source")
			}
		}
	} else if match != nil {
		want = []storage.Binding{*match}
	}
	storage.SortBindings(want)

	lib := c.env.Storage.Library()
	path, err := c.plannedFolder(ctx, info, manga, want)
	if err != nil {
		return nil, err
	}
	d := AddDetail{Title: manga.Title, Path: path, Folder: c.rel(path), Bindings: BindingsOf(want)}
	if d.Exists, err = afero.DirExists(c.env.FS, path); err != nil {
		return nil, err
	}
	w, watched, err := c.env.Storage.Watches().Find(info.ID, manga.ID)
	if err != nil {
		return nil, err
	}
	d.Watched = watched && r.Watch != ""

	summary := fmt.Sprintf("add %s from %s", manga.Title, info.ID)
	lines := []string{"folder (made by its first download): " + d.Folder}
	for _, b := range want {
		lines = append(lines, "binding: "+bindingLine(b))
	}
	if len(want) == 0 {
		lines = append(lines, "no bindings: its name comes from the provider's title")
	}
	switch {
	case d.Watched:
		lines = append(lines, fmt.Sprintf("watch: already watched (watch %d)", w.ID))
	case r.Watch != "":
		lines = append(lines, "watch: "+r.Watch)
	}
	if r.Processing != nil {
		if err := r.Processing.Validate(); err != nil {
			return nil, err
		}
		steps := "none"
		if list := r.Processing.Steps(); len(list) != 0 {
			steps = strings.Join(list, ", ")
		}
		lines = append(lines, "processing of new chapters: "+steps)
	}
	if r.Download != "" {
		lines = append(lines, "then download: "+r.Download)
	}
	var warnings, blocked []string
	if d.Exists {
		warnings = append(warnings, "the folder is there already: its chapter files join the manga on the next scan")
	}
	m, err := lib.Match(info, manga.ID, storage.BindingIDs(want), c.env.ProviderDirs())
	switch {
	case err != nil:
		return nil, err
	case m.Linked && slices.ContainsFunc(m.Manga.Sources, func(s storage.Source) bool { return s.Provider == info.ID && s.MangaID == manga.ID }):
		blocked = append(blocked, fmt.Sprintf("it's in the library already: %s (%s)", m.Manga.Title, c.rel(m.Manga.Path())))
	case m.Linked:
		blocked = append(blocked, fmt.Sprintf("the library has it from another provider: %s (%s), its downloads would go there; move or link that one instead", m.Manga.Title, c.rel(m.Manga.Path())))
	}
	if other, ok, err := lib.MangaByFolder(filepath.Dir(path), filepath.Base(path)); err != nil {
		return nil, err
	} else if ok && !m.Linked {
		blocked = append(blocked, fmt.Sprintf("%s is another library manga's folder (%s): bind it to its own metadata", d.Folder, other.Title))
	}

	return &prepared{
		plan:   Plan{Summary: summary, Lines: lines, Warnings: warnings, Blocked: blocked, Detail: d},
		tables: append(slices.Clone(libraryTables), "watches"),
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			result := AddResult{}
			err := c.journaled(ctx, string(KindAdd), summary, res, func(library.Journal) error {
				for _, b := range want {
					if err := bindings.Set(b); err != nil {
						return err
					}
					if b.Approved {
						if _, err := bindings.Approve(b.Provider, b.MangaID, b.Source, true); err != nil {
							return err
						}
					}
				}
				if i := slices.IndexFunc(want, func(b storage.Binding) bool { return b.Primary }); i >= 0 {
					if err := bindings.SetPrimary(info.ID, manga.ID, want[i].Source); err != nil {
						return err
					}
				}
				// the watch in the same write: a library operation's, not a check's (storage.Mark)
				var w *storage.Watch
				if r.Watch != "" && !d.Watched {
					w = &storage.Watch{Enabled: r.Watch == AddWatchStarted, Schedule: strings.TrimSpace(r.WatchSchedule), Gaps: config.Watch.Gaps.Get(), From: r.WatchFrom, Added: c.env.Now()}
					if r.WatchGaps != nil {
						w.Gaps = *r.WatchGaps
					}
				}
				id, err := lib.AddPlanned(filepath.Dir(path), filepath.Base(path), storage.Source{Provider: info.ID, MangaID: manga.ID, Title: manga.Title, URL: manga.URL}, w)
				if err != nil {
					return err
				}
				result.Manga = id
				if r.Processing != nil {
					if err := c.setProcessing(id, r.Processing); err != nil {
						return err
					}
				}
				if w != nil {
					result.Watch = w.ID
				}
				return nil
			})
			res.Detail = result
			return err
		},
	}, nil
}

// bindingLine is a binding as a plan line: "AniList 30002 (automatic, match 87%)".
func bindingLine(b storage.Binding) string {
	why := string(b.Origin)
	if b.Origin == storage.OriginAutomatic {
		why += fmt.Sprintf(", match %.0f%%", b.Score*100)
		if b.Approved {
			why += ", approved"
		}
	}
	if b.Primary {
		why += ", primary"
	}
	return fmt.Sprintf("%s %s (%s)", client.SourceName(b.Source), b.ID, why)
}

// plannedFolder is the folder a download of the manga would make: the name template's
// name from the metadata of the first of the bindings (by priority) that can be had,
// like a download's (client.ApplyBinding), in its provider's directory if they're made.
func (c *Core) plannedFolder(ctx context.Context, provider libmangal.ProviderInfo, manga mangadata.MangaInfo, bindings []storage.Binding) (string, error) {
	parent := c.env.Root()
	if c.env.ProviderDirs() {
		parent = filepath.Join(parent, c.env.ProviderName(provider))
	}
	var meta lmmeta.Metadata
	for _, b := range bindings {
		m, err := c.env.BindMetadata(ctx, b.Source, b.ID)
		if err == nil {
			meta = m
			break
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		log.Warn("planned folder of %q: %s %s: %s", manga.Title, client.SourceName(b.Source), b.ID, err)
	}
	name := c.env.MangaName(libmangal.NameInput{Provider: provider, Manga: manga, Metadata: meta})
	if strings.TrimSpace(name) == "" {
		return "", errors.New("the manga name template gives an empty name")
	}
	return filepath.Join(parent, name), nil
}

// replanAdded names the planned folder of the added library manga (storage.StateAdded)
// the provider's manga is a source of again, after its bindings changed; nothing for
// another manga.
func (c *Core) replanAdded(ctx context.Context, provider, mangaID string) error {
	lib := c.env.Storage.Library()
	m, ok, err := lib.MangaBySource(provider, mangaID)
	if err != nil || !ok || m.State != storage.StateAdded {
		return err
	}
	info := libmangal.ProviderInfo{ID: provider, Name: provider}
	if loaders, err := c.env.Loaders(); err == nil {
		if loader, _, ok := libmangal.FindLoader(loaders, provider); ok {
			info = loader.Info()
		}
	}
	manga := mangadata.MangaInfo{ID: mangaID, Title: m.Title}
	if i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return s.Provider == provider && s.MangaID == mangaID }); i >= 0 {
		manga.Title, manga.URL = m.Sources[i].Title, m.Sources[i].URL
	}
	list, err := c.env.Storage.Bindings().Get(provider, mangaID)
	if err != nil {
		return err
	}
	// shortcut: the name template gets the source's id, title and url, not the provider's
	// whole manga info; enough for the default templates, ask the provider if one needs more
	path, err := c.plannedFolder(ctx, info, manga, list)
	if err != nil {
		return err
	}
	_, err = lib.SetPlanned(m.ID, filepath.Dir(path), filepath.Base(path))
	return err
}
