package core

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// BindReq binds a provider's manga to a metadata source's id (checked first). A binding
// that replaces another is an undoable operation; a new one isn't (nothing is lost). When
// it's the manga's default binding, its metadata is set on Manga (may be nil). Primary makes
// it the default over the priority (storage.Bindings.SetPrimary).
type BindReq struct {
	Provider string          `json:"provider"`
	MangaID  string          `json:"manga_id"`
	Code     lmmeta.IDCode   `json:"source"`
	ID       string          `json:"id"`
	Primary  bool            `json:"primary,omitempty"`
	Manga    mangadata.Manga `json:"-"`
}

func (BindReq) Kind() Kind { return KindBind }

// BindDetail is a BindReq's or an UnbindReq's plan: the provider manga's binding of Source
// goes from Previous to ID ("" for none: an unbind's ID). Title is what the id is (the
// metadata's title). Primary makes it the primary binding over WasPrimary ("" for none);
// Marker is the library manga's .libmangal.json (relative to the download directory)
// that gets the ids, "" for none.
type BindDetail struct {
	Provider   string        `json:"provider"`
	MangaID    string        `json:"manga_id"`
	Source     lmmeta.IDCode `json:"source"`
	ID         string        `json:"id,omitempty"`
	Title      string        `json:"title,omitempty"`
	Previous   string        `json:"previous,omitempty"`
	Primary    bool          `json:"primary,omitempty"`
	WasPrimary lmmeta.IDCode `json:"was_primary,omitempty"`
	Marker     string        `json:"marker,omitempty"`
}

// markerOf is the manga's .libmangal.json as BindDetail.Marker has it.
func (c *Core) markerOf(m *storage.Manga) string {
	if m == nil {
		return ""
	}
	return c.rel(filepath.Join(m.Path(), libmangal.FilenameMangaDirInfo))
}

func (r BindReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if r.Provider == "" || r.MangaID == "" {
		return nil, invalid("a binding needs the provider and the manga id")
	}
	// as a library manga's link: MyAnimeList without an API client isn't checked (nil)
	meta, err := c.env.CheckLink(ctx, r.Code, r.ID)
	if err != nil {
		return nil, err
	}
	bindings := c.env.Storage.Bindings()
	previous, err := boundID(bindings, r.Provider, r.MangaID, r.Code)
	if err != nil {
		return nil, err
	}
	name := client.SourceName(r.Code)
	sum := Text{"plan.summary.bind", map[string]string{"provider": r.Provider, "id": r.MangaID, "site": name, "site_id": r.ID}}
	if previous != "" && previous != r.ID {
		sum.Code, sum.Args["previous"] = "plan.summary.bind_was", previous
	}
	summary := sum.String()
	list, err := bindings.Get(r.Provider, r.MangaID)
	if err != nil {
		return nil, err
	}
	makePrimary := r.Primary && (len(list) == 0 || list[0].Source != r.Code)
	// picking a search's or the provider's binding makes it a person's: a change to undo
	adopted := slices.ContainsFunc(list, func(b storage.Binding) bool { return b.Source == r.Code && b.Origin != storage.OriginPicked })
	set := func(ctx context.Context) error {
		if err := setBound(bindings, r.Provider, r.MangaID, nil, r.Code, r.ID, meta); err != nil {
			return err
		}
		if makePrimary {
			if err := bindings.SetPrimary(r.Provider, r.MangaID, r.Code); err != nil {
				return err
			}
		}
		if d, found, err := bindings.Default(r.Provider, r.MangaID); err == nil && found && d.Source == r.Code && r.Manga != nil && meta != nil {
			r.Manga.SetMetadata(meta)
		}
		return c.replanAdded(ctx, r.Provider, r.MangaID)
	}
	marked, err := c.markedSource(r.Provider, r.MangaID)
	if err != nil {
		return nil, err
	}
	var lines planTexts
	if meta != nil {
		lines.msgs(nestTx("plan.line.bind.head", "summary", i18n.Msg(sum), "meta", fmt.Sprintf("%s", meta)))
	} else {
		lines.msgs(nestTx("plan.line.bind.unchecked", "summary", i18n.Msg(sum), "site", name))
	}
	d := BindDetail{Provider: r.Provider, MangaID: r.MangaID, Source: r.Code, ID: r.ID, Previous: previous, Primary: makePrimary, Marker: c.markerOf(marked)}
	if meta != nil {
		d.Title = meta.Title()
	}
	if makePrimary {
		if len(list) != 0 {
			d.WasPrimary = list[0].Source
			lines.msgs(tx("plan.line.bind.primary", "was", client.SourceName(list[0].Source), "site", name))
		} else {
			lines.msgs(tx("plan.line.bind.primary_none", "site", name))
		}
	}
	if marked != nil {
		lines.msgs(markerLine(*marked))
	}
	return &prepared{
		// the same binding again still sets the metadata on the manga
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: d},
		tables: []string{"metadata_bindings"},
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			res.Detail = meta
			// a new binding loses nothing, unless it rewrites the .libmangal.json or the primary
			journal := previous != "" && previous != r.ID || marked != nil && previous == "" || makePrimary || adopted
			if previous == r.ID && marked != nil {
				// the same binding again: only the marker may lack its ids
				_, changes, err := c.files().SyncMarker(*marked, true)
				if err != nil {
					return err
				}
				journal = changes || makePrimary || adopted
			}
			if !journal {
				return set(ctx)
			}
			return c.journaled(ctx, "bind", summary, res, func(j library.Journal) error {
				if err := set(ctx); err != nil {
					return err
				}
				return c.syncMarker(j, marked)
			})
		},
	}, nil
}

// markedSource is the library manga the provider manga is a source of, nil unless its
// folder has a .libmangal.json: a binding change gives it the ids (library.Files.SyncMarker).
func (c *Core) markedSource(provider, mangaID string) (*storage.Manga, error) {
	m, ok, err := c.env.Storage.Library().MangaBySource(provider, mangaID)
	if err != nil || !ok {
		return nil, err
	}
	return c.marked(m), nil
}

// marked is the library manga, nil unless its folder has a .libmangal.json.
func (c *Core) marked(m storage.Manga) *storage.Manga {
	if m.Dir == "" {
		return nil
	}
	if _, err := libmangal.ReadMangaDirInfo(c.env.FS, m.Path()); err != nil {
		return nil
	}
	return &m
}

func markerLine(m storage.Manga) i18n.Msg {
	return tx("plan.line.marker_ids", "path", filepath.Join(m.Path(), libmangal.FilenameMangaDirInfo))
}

// syncMarker gives the manga's .libmangal.json (if any) the ids the library knows now.
func (c *Core) syncMarker(j library.Journal, m *storage.Manga) error {
	if m == nil {
		return nil
	}
	files := c.files()
	files.Journal = j
	_, _, err := files.SyncMarker(*m, false)
	return err
}

// UnbindReq removes a provider manga's binding of a source, as an undoable operation.
type UnbindReq struct {
	Provider string        `json:"provider"`
	MangaID  string        `json:"manga_id"`
	Code     lmmeta.IDCode `json:"source"`
}

func (UnbindReq) Kind() Kind { return KindUnbind }

func (r UnbindReq) plan(_ context.Context, c *Core) (*prepared, error) {
	bindings := c.env.Storage.Bindings()
	previous, err := boundID(bindings, r.Provider, r.MangaID, r.Code)
	if err != nil {
		return nil, err
	}
	name := client.SourceName(r.Code)
	if previous == "" {
		var lines planTexts
		lines.msgs(tx("plan.line.bind.not_bound", "provider", r.Provider, "id", r.MangaID, "site", name))
		return &prepared{plan: Plan{Lines: lines.en, LineCodes: lines.codes, Nothing: true}, tables: []string{"metadata_bindings"}}, nil
	}
	sum := Text{"plan.summary.unbind", map[string]string{"provider": r.Provider, "id": r.MangaID, "site": name, "site_id": previous}}
	summary := sum.String()
	marked, err := c.markedSource(r.Provider, r.MangaID)
	if err != nil {
		return nil, err
	}
	var lines planTexts
	lines.msgs(i18n.Msg(sum))
	if marked != nil {
		lines.msgs(markerLine(*marked))
	}
	d := BindDetail{Provider: r.Provider, MangaID: r.MangaID, Source: r.Code, Previous: previous, Marker: c.markerOf(marked)}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: d},
		tables: []string{"metadata_bindings"},
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "bind", summary, res, func(j library.Journal) error {
				if _, err := bindings.Remove(r.Provider, r.MangaID, r.Code); err != nil {
					return err
				}
				if err := c.replanAdded(ctx, r.Provider, r.MangaID); err != nil {
					return err
				}
				return c.syncMarker(j, marked)
			})
		},
	}, nil
}

// ApproveReq says an automatic binding (storage.OriginAutomatic) is right: a provider
// manga's binding of the source, or with Manga those of the library manga's sources. Its
// score stays, the badge asking for a look goes. An undoable operation.
type ApproveReq struct {
	Provider string        `json:"provider,omitempty"`
	MangaID  string        `json:"manga_id,omitempty"`
	Manga    int64         `json:"manga,omitempty"`
	Code     lmmeta.IDCode `json:"source"`
}

func (ApproveReq) Kind() Kind { return KindApprove }

func (r ApproveReq) plan(_ context.Context, c *Core) (*prepared, error) {
	bindings := c.env.Storage.Bindings()
	var list []storage.Binding
	var err error
	switch {
	case r.Manga != 0:
		list, err = bindings.OfLibraryManga(r.Manga)
	case r.Provider != "" && r.MangaID != "":
		list, err = bindings.Get(r.Provider, r.MangaID)
	default:
		return nil, invalid("an approval needs the provider and the manga id, or the library manga")
	}
	if err != nil {
		return nil, err
	}
	name := client.SourceName(r.Code)
	var unsure []storage.Binding
	for _, b := range list {
		if b.Source == r.Code && b.Provider != "" && b.Unsure() {
			unsure = append(unsure, b)
		}
	}
	if len(unsure) == 0 {
		var lines planTexts
		lines.msgs(tx("plan.line.bind.none_to_approve", "site", name))
		return &prepared{plan: Plan{Lines: lines.en, LineCodes: lines.codes, Nothing: true}, tables: []string{"metadata_bindings"}}, nil
	}
	sum := Text{"plan.summary.approve", map[string]string{"site": name, "site_id": unsure[0].ID}}
	summary := sum.String()
	var lines planTexts
	for _, b := range unsure {
		lines.msgs(tx("plan.line.bind.approve", "provider", b.Provider, "id", b.MangaID, "site", name, "site_id", b.ID, "score", fmt.Sprintf("%.0f", b.Score*100)))
	}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: unsure},
		tables: []string{"metadata_bindings"},
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "approve", summary, res, func(library.Journal) error {
				for _, b := range unsure {
					if _, err := bindings.Approve(b.Provider, b.MangaID, b.Source, true); err != nil {
						return err
					}
				}
				return nil
			})
		},
	}, nil
}
