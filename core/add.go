package core

import (
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"slices"
	"strconv"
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
	// AsSourceOf, a library manga's id, adds it as another source of that manga instead
	// of in its own folder: its downloads go to that manga's folder (AddDetail.Other).
	AsSourceOf int64 `json:"as_source_of,omitempty"`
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
	// Other is the library manga that has it from another provider (a shared metadata id)
	// and can take it as another source (AddReq.AsSourceOf), nil for none.
	Other *AddOther
	// Provider and MangaID are the manga's; SourceOf the library manga it's added to as
	// another source (AddReq.AsSourceOf), nil for a folder of its own.
	Provider, MangaID string
	SourceOf          *AddOther
	// Watch is the request's (AddWatchPaused, AddWatchStarted, "" none), WatchID the watch
	// it has when Watched.
	Watch   string
	WatchID int64
	// Processing is its own processing of new chapters, nil for the server's default;
	// Download the chapters downloaded once it's added ("" none).
	Processing *Processing
	Download   string
	// Outcome is where it lands and why (the same as a move's): its own folder, or
	// library.ReasonExtraSource as another source.
	Outcome library.Outcome
}

// AddOther is the library manga an add can add the manga to as another source.
type AddOther struct {
	ID    int64
	Title string
	// Provider is its current source's, "" for none; Folder relative to the download directory.
	Provider, Folder string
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
	outcome, err := c.plannedFolder(ctx, info, manga, want)
	if err != nil {
		return nil, err
	}
	planned := outcome.Dir
	m, err := lib.Match(info, manga.ID, storage.BindingIDs(want), c.env.ProviderDirs())
	if err != nil {
		return nil, err
	}
	thisOne := func(s storage.Source) bool { return info.Matches(s.Provider) && s.MangaID == manga.ID }
	added := m.Linked && slices.ContainsFunc(m.Manga.Sources, thisOne)
	var other *storage.Manga
	if (m.Linked || m.Elsewhere) && !added {
		other = &m.Manga
	}
	path := planned
	var target *storage.Manga
	if r.AsSourceOf != 0 {
		t, ok, err := lib.MangaByID(r.AsSourceOf)
		switch {
		case err != nil:
			return nil, err
		case !ok:
			return nil, &NotFoundError{What: fmt.Sprintf("no library manga %d", r.AsSourceOf)}
		}
		target, path = &t, t.Path()
		outcome = library.ExtraSource(path, t.Title)
	}
	d := AddDetail{Title: manga.Title, Path: path, Folder: c.rel(path), Bindings: BindingsOf(want), Provider: info.ID, MangaID: manga.ID, Watch: r.Watch, Processing: r.Processing, Download: r.Download, Outcome: outcome}
	d.Outcome.Dir = c.rel(d.Outcome.Dir)
	if target != nil {
		d.SourceOf = &AddOther{ID: target.ID, Title: target.Title, Provider: sourceProvider(*target), Folder: c.rel(target.Path())}
	}
	if d.Exists, err = afero.DirExists(c.env.FS, path); err != nil {
		return nil, err
	}
	// only a manga in the folder this provider's downloads go to can take them
	if other != nil && other.Dir != "" && other.Parent == filepath.Dir(planned) {
		d.Other = &AddOther{ID: other.ID, Title: other.Title, Provider: sourceProvider(*other), Folder: c.rel(other.Path())}
	}
	w, watched, err := c.env.Storage.Watches().Find(info.ID, manga.ID)
	if err != nil {
		return nil, err
	}
	d.Watched = watched && r.Watch != ""
	if d.Watched {
		d.WatchID = w.ID
	}

	sum := Text{"plan.summary.add", map[string]string{"title": manga.Title, "id": info.ID}}
	var lines planTexts
	if target != nil {
		sum = Text{"plan.summary.add_to", map[string]string{"title": manga.Title, "id": info.ID, "target": target.Title}}
		lines.msgs(tx("plan.line.add.source_of", "target", target.Title, "folder", d.Folder))
	} else {
		lines.msgs(tx("plan.line.add.folder", "folder", d.Folder))
	}
	summary := sum.String()
	for _, b := range want {
		lines.msgs(bindingLine(b))
	}
	if len(want) == 0 {
		lines.msgs(tx("plan.line.add.no_bindings"))
	}
	switch {
	case d.Watched:
		lines.msgs(tx("plan.line.add.watched", "watch", strconv.FormatInt(w.ID, 10)))
	case r.Watch == AddWatchPaused:
		lines.msgs(tx("plan.line.add.watch_paused"))
	case r.Watch == AddWatchStarted:
		lines.msgs(tx("plan.line.add.watch_started"))
	case r.Watch != "":
		lines.msgs(tx("plan.line.add.watch", "watch", r.Watch))
	}
	if r.Processing != nil {
		p, err := c.requestProcessing(ctx, *r.Processing)
		if err != nil {
			return nil, err
		}
		d.Processing = &p
		steps := strings.Join(p.Steps(), ", ")
		code := map[[2]bool]string{{false, false}: "plan.line.add.processing_none", {false, true}: "plan.line.add.processing",
			{true, false}: "plan.line.add.processing_profile_none", {true, true}: "plan.line.add.processing_profile"}[[2]bool{p.Profile != 0, steps != ""}]
		profile := ""
		if p.Profile != 0 {
			profile = c.profileName(p.Profile)
		}
		lines.msgs(tx(code, "steps", steps, "profile", profile))
	}
	if r.Download != "" {
		lines.msgs(tx("plan.line.add.then_download", "download", r.Download))
	}
	var warnings, blocked planTexts
	if added {
		blocked.add("plan.blocked.in_library", map[string]string{"title": m.Manga.Title, "path": c.rel(m.Manga.Path())})
	}
	switch {
	case target != nil:
		switch {
		case target.Dir == "":
			blocked.add("plan.blocked.no_folder", map[string]string{"title": target.Title})
		case target.Parent != filepath.Dir(planned):
			blocked.add("plan.blocked.folder_elsewhere", map[string]string{"provider": info.ID, "dir": c.rel(filepath.Dir(planned)), "title": target.Title, "folder": d.Folder})
		}
		if !added && slices.ContainsFunc(target.Sources, func(s storage.Source) bool { return info.Matches(s.Provider) }) {
			blocked.add("plan.blocked.provider_already", map[string]string{"title": target.Title, "provider": info.ID})
		}
	case d.Exists:
		warnings.add("plan.warning.folder_exists", nil)
	}
	if target == nil {
		taken, ok, err := lib.MangaByFolder(filepath.Dir(path), filepath.Base(path))
		switch {
		case err != nil:
			return nil, err
		case !ok || added && taken.ID == m.Manga.ID:
		case d.Other != nil && taken.ID == d.Other.ID:
			if d.Other.Provider == "" {
				blocked.add("plan.blocked.folder_of", map[string]string{"folder": d.Folder, "title": taken.Title})
			} else {
				blocked.add("plan.blocked.folder_of_from", map[string]string{"folder": d.Folder, "title": taken.Title, "provider": d.Other.Provider})
			}
		default:
			blocked.add("plan.blocked.folder_taken", map[string]string{"folder": d.Folder, "title": taken.Title})
		}
		if other != nil && (!ok || taken.ID != other.ID) {
			code := "plan.line.add.other_folder"
			if sourceProvider(*other) != "" {
				code = "plan.line.add.other_folder_from"
			}
			lines.msgs(tx(code, "title", other.Title, "provider", sourceProvider(*other), "path", c.rel(other.Path()), "folder", d.Folder))
		}
	}

	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Warnings: warnings.en, WarningCodes: warnings.codes, Blocked: blocked.en, BlockedCodes: blocked.codes, Detail: d},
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
				src := storage.Source{Provider: info.ID, MangaID: manga.ID, Title: manga.Title, URL: manga.URL}
				id := r.AsSourceOf
				if target != nil {
					if ok, err := lib.AddAsSource(id, src, w); err != nil {
						return err
					} else if !ok {
						return fmt.Errorf("%s has a source from %s already, or another manga has this one", target.Title, info.ID)
					}
				} else if id, err = lib.AddPlanned(filepath.Dir(path), filepath.Base(path), src, w); err != nil {
					return err
				}
				result.Manga = id
				if r.Processing != nil {
					if err := c.setProcessing(ctx, id, r.Processing); err != nil {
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

// sourceProvider is the provider of the library manga's current source, "" for none.
func sourceProvider(m storage.Manga) string {
	if len(m.Sources) == 0 {
		return ""
	}
	return m.Sources[0].Provider
}

// fromProvider is " from <provider>", "" for none.
func fromProvider(provider string) string {
	if provider == "" {
		return ""
	}
	return " from " + provider
}

// bindingLine is a binding as a plan line: "AniList 30002 (automatic, match 87%)".
func bindingLine(b storage.Binding) i18n.Msg {
	var codes [2]string
	switch {
	case b.Origin == storage.OriginAutomatic && b.Approved:
		codes = [2]string{"plan.line.add.binding_automatic_approved", "plan.line.add.binding_automatic_approved_primary"}
	case b.Origin == storage.OriginAutomatic:
		codes = [2]string{"plan.line.add.binding_automatic", "plan.line.add.binding_automatic_primary"}
	case b.Origin == storage.OriginPicked:
		codes = [2]string{"plan.line.add.binding_picked", "plan.line.add.binding_picked_primary"}
	case b.Origin == storage.OriginProvided:
		codes = [2]string{"plan.line.add.binding_provided", "plan.line.add.binding_provided_primary"}
	default:
		codes = [2]string{"plan.line.add.binding", "plan.line.add.binding_primary"}
	}
	code := codes[0]
	if b.Primary {
		code = codes[1]
	}
	return tx(code, "site", client.SourceName(b.Source), "site_id", b.ID, "origin", string(b.Origin), "score", fmt.Sprintf("%.0f", b.Score*100))
}

// plannedFolder is the folder a download of the manga would make (library.Outcome): the
// name template's name from the metadata of the first of the bindings (by priority) that
// can be had, like a download's (client.ApplyBinding), in its provider's directory if
// they're made.
func (c *Core) plannedFolder(ctx context.Context, provider libmangal.ProviderInfo, manga mangadata.MangaInfo, bindings []storage.Binding) (library.Outcome, error) {
	var meta lmmeta.Metadata
	for _, b := range bindings {
		m, err := c.env.BindMetadata(ctx, b.Source, b.ID)
		if err == nil {
			meta = m
			break
		}
		if ctx.Err() != nil {
			return library.Outcome{}, ctx.Err()
		}
		log.Warn("planned folder of %q: %s %s: %s", manga.Title, client.SourceName(b.Source), b.ID, err)
	}
	return c.namer().Outcome(provider, manga, meta, c.env.Root())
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
	i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return s.Provider == provider && s.MangaID == mangaID })
	if i > 0 {
		// another source added to it (AddReq.AsSourceOf): the folder follows the current one
		return nil
	}
	if i == 0 {
		manga.Title, manga.URL = m.Sources[i].Title, m.Sources[i].URL
	}
	list, err := c.env.Storage.Bindings().Get(provider, mangaID)
	if err != nil {
		return err
	}
	// shortcut: the name template gets the source's id, title and url, not the provider's
	// whole manga info; enough for the default templates, ask the provider if one needs more
	o, err := c.plannedFolder(ctx, info, manga, list)
	if err != nil {
		return err
	}
	_, err = lib.SetPlanned(m.ID, filepath.Dir(o.Dir), filepath.Base(o.Dir))
	return err
}
