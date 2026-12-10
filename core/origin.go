package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// KindOrigin is giving chosen chapters of a library manga the site manga they came from.
const KindOrigin Kind = "origin"

// OriginReq gives chapters of the library manga that came from Provider (their
// downloads' provider) that site's manga MangaID: the Paths, else those the chapter
// selector Chapters picks of the provider's, else the provider's chapters without a manga
// id. Nothing else changes: no source is added to the library manga, no file moves, no
// watch changes; undo restores the database snapshot.
//
// Without a MangaID, the manga Selector (exact if empty) picks from a search of Query on
// the provider (the library manga's title if empty). A MangaID without its Title (a manga
// picked from a search has it) is asked of the site, once, so a typo isn't recorded.
type OriginReq struct {
	Manga    int64    `json:"manga"`
	Provider string   `json:"provider"`
	MangaID  string   `json:"manga_id,omitempty"`
	Title    string   `json:"title,omitempty"`
	Query    string   `json:"query,omitempty"`
	Selector string   `json:"selector,omitempty"`
	Chapters string   `json:"chapters,omitempty"`
	Paths    []string `json:"paths,omitempty"`
}

func (OriginReq) Kind() Kind { return KindOrigin }

// OriginDetail is an origin's plan: the site manga and the chapter files given it.
type OriginDetail struct {
	Provider string   `json:"provider"`
	MangaID  string   `json:"manga_id"`
	Title    string   `json:"title,omitempty"`
	Paths    []string `json:"paths"`
}

func (r OriginReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if r.Provider == "" {
		return nil, invalid("which provider the chapters came from")
	}
	if len(r.Paths) != 0 && r.Chapters != "" {
		return nil, invalid("chapters or paths, not both")
	}
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return nil, err
	}
	chosen, err := originChapters(downloads, r)
	if err != nil {
		return nil, err
	}
	if len(chosen) == 0 {
		return &prepared{plan: Plan{Nothing: true, Lines: []string{fmt.Sprintf("no chapters of %s without a manga id", r.Provider)}}, tables: libraryTables}, nil
	}
	id, title, note, err := c.originManga(ctx, r, m.Title)
	if err != nil {
		return nil, err
	}
	site := fmt.Sprintf("%s %q (%s)", r.Provider, title, id)
	if title == "" {
		site = fmt.Sprintf("%s manga %s", r.Provider, id)
	}
	var todo []storage.Download
	var numbers, already []float32
	was := map[string][]float32{}
	for _, d := range chosen {
		if d.MangaID == id {
			already = append(already, d.Chapter)
			continue
		}
		todo = append(todo, d)
		numbers = append(numbers, d.Chapter)
		if d.MangaID != "" {
			was[d.MangaID] = append(was[d.MangaID], d.Chapter)
		}
	}
	p := Plan{Detail: OriginDetail{Provider: r.Provider, MangaID: id, Title: title, Paths: []string{}}}
	if note != "" {
		p.Lines = append(p.Lines, note)
	}
	if len(already) != 0 {
		p.Lines = append(p.Lines, fmt.Sprintf("%s: already %s", library.ChaptersLabel(library.Ranges(already)), site))
	}
	if len(todo) == 0 {
		p.Nothing = true
		return &prepared{plan: p, tables: libraryTables}, nil
	}
	p.Lines = append(p.Lines, fmt.Sprintf("%s → %s", library.ChaptersLabel(library.Ranges(numbers)), site))
	for _, old := range slices.Sorted(maps.Keys(was)) {
		p.Lines = append(p.Lines, fmt.Sprintf("  %s were %s manga %s", library.ChaptersLabel(library.Ranges(was[old])), r.Provider, old))
	}
	detail := p.Detail.(OriginDetail)
	for _, d := range todo {
		detail.Paths = append(detail.Paths, d.Path)
	}
	p.Detail = detail
	p.Summary = fmt.Sprintf("give %s of %d %q the site manga %s", stringutil.Quantify(len(todo), "chapter", "chapters"), m.ID, m.Title, site)
	return &prepared{
		plan:   p,
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			res.Detail = len(todo)
			return c.journaled(ctx, string(KindOrigin), p.Summary, res, func(library.Journal) error {
				lib := c.env.Storage.Library()
				for _, d := range todo {
					if err := lib.SetOrigin(d.Path, d.Provider, id); err != nil {
						return err
					}
				}
				return nil
			})
		},
	}, nil
}

// originChapters are the library manga's downloads of the provider the request chooses.
func originChapters(downloads []storage.Download, r OriginReq) ([]storage.Download, error) {
	of := slices.DeleteFunc(slices.Clone(downloads), func(d storage.Download) bool { return d.Provider != r.Provider })
	switch {
	case len(r.Paths) != 0:
		var chosen []storage.Download
		for _, path := range r.Paths {
			i := slices.IndexFunc(of, func(d storage.Download) bool { return d.Path == path })
			if i < 0 {
				return nil, invalid("%s isn't a chapter of library manga %d from %s", path, r.Manga, r.Provider)
			}
			chosen = append(chosen, of[i])
		}
		return chosen, nil
	case r.Chapters != "":
		if len(of) == 0 {
			return nil, nil
		}
		return PickDownloads(r.Chapters, of, nil)
	}
	return slices.DeleteFunc(of, func(d storage.Download) bool { return d.MangaID != "" }), nil
}

// originManga is the site manga's id and title (empty when it can't be checked, said by
// the note): the request's, the id checked on the site (one request), or the one picked
// from a search (one request).
func (c *Core) originManga(ctx context.Context, r OriginReq, title string) (id, mangaTitle, note string, err error) {
	if r.MangaID != "" && r.Title != "" {
		return r.MangaID, r.Title, "", nil
	}
	cl, release, err := c.Providers.Hold(ctx, r.Provider)
	if errors.Is(err, client.ErrProviderNotFound) {
		if r.MangaID == "" {
			return "", "", "", invalid("%s isn't installed: give the manga id to set", r.Provider)
		}
		return r.MangaID, "", fmt.Sprintf("%s isn't installed: manga %s isn't checked", r.Provider, r.MangaID), nil
	}
	if err != nil {
		return "", "", "", err
	}
	defer release()
	src := client.Searcher(cl)
	if r.MangaID != "" {
		m, found, err := src.MangaByID(ctx, r.MangaID)
		switch {
		case errors.Is(err, libmangal.ErrMangaByIDUnsupported):
			return r.MangaID, "", fmt.Sprintf("%s can't get a manga by its id: %s isn't checked", r.Provider, r.MangaID), nil
		case err != nil:
			return "", "", "", fmt.Errorf("get manga %q: %w", r.MangaID, err)
		case !found:
			return "", "", "", invalid("no manga with id %q on %s", r.MangaID, r.Provider)
		}
		return r.MangaID, m.Info().Title, "", nil
	}
	report(ctx, library.Progress{Message: "searching " + r.Provider})
	m, err := selector.Find(ctx, src, "", cmp.Or(strings.TrimSpace(r.Query), title), r.Selector)
	if err != nil {
		return "", "", "", err
	}
	return m.Info().ID, m.Info().Title, "", nil
}
