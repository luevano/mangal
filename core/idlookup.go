package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// IDLookupReq gives the chapters without a provider manga id whose library manga (0:
// every one) has no source on their provider the id of the manga their site says each
// chapter belongs to (asked by its URL), only the Providers' chapters when set. Only the
// database changes, so undoing it restores the snapshot.
type IDLookupReq struct {
	Manga     int64    `json:"manga,omitempty"`
	Providers []string `json:"providers,omitempty"`
}

func (IDLookupReq) Kind() Kind { return KindIDLookup }

func (c *Core) planIDLookup(manga int64, providers []string) (library.IDLookupPlan, error) {
	var mangas []storage.Manga
	if manga != 0 {
		m, err := c.manga(manga)
		if err != nil {
			return library.IDLookupPlan{}, err
		}
		mangas = []storage.Manga{m}
	} else {
		var err error
		if mangas, err = c.env.Storage.Library().Mangas(); err != nil {
			return library.IDLookupPlan{}, err
		}
	}
	return library.PlanIDLookup(c.env.Storage.Library(), mangas, providers)
}

// idFound is a chapter's manga id its site gave.
type idFound struct{ path, provider, id string }

func (r IDLookupReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	plan, err := c.planIDLookup(r.Manga, r.Providers)
	if err != nil {
		return nil, err
	}
	p := Plan{Detail: plan.Summary()}
	for _, pr := range plan.Providers {
		p.Lines = append(p.Lines, fmt.Sprintf("%s: %s in %s", pr.Provider, stringutil.Quantify(pr.Chapters, "chapter", "chapters"), stringutil.Quantify(pr.Mangas, "manga", "mangas")))
	}
	if plan.Chapters == 0 {
		p.Nothing = true
		p.Lines = append(p.Lines, "no chapters to look up")
		return &prepared{plan: p, tables: libraryTables}, nil
	}
	p.Summary = fmt.Sprintf("look up the manga id of %s", stringutil.Quantify(plan.Chapters, "chapter", "chapters"))
	return &prepared{
		plan:   p,
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			// the sites first, outside the operation: it only holds the library while writing
			var found []idFound
			for _, pr := range plan.Providers {
				ids, line, warn := c.lookupIDs(ctx, pr)
				found = append(found, ids...)
				opts.line(res, line, warn)
				if ctx.Err() != nil {
					break
				}
			}
			res.Detail = len(found)
			if len(found) == 0 {
				return ctx.Err()
			}
			summary := fmt.Sprintf("gave %s their manga id", stringutil.Quantify(len(found), "chapter", "chapters"))
			return c.journaled(ctx, string(KindIDLookup), summary, res, func(library.Journal) error {
				lib := c.env.Storage.Library()
				for _, f := range found {
					if err := lib.SetOrigin(f.path, f.provider, f.id); err != nil {
						return err
					}
				}
				return nil
			})
		},
	}, nil
}

// lookupIDs asks the provider's site the manga of each of its chapters, stopping at the
// first error (a rate limit, the site down): what it found by then is kept.
func (c *Core) lookupIDs(ctx context.Context, pr library.ProviderIDs) ([]idFound, string, bool) {
	cl, release, err := c.Providers.Hold(ctx, pr.Provider)
	if err != nil {
		return nil, fmt.Sprintf("%s: skipped, %s", pr.Provider, err), true
	}
	defer release()
	var found []idFound
	missing := 0
	ids := map[string]string{}
	for i, ch := range pr.Items {
		report(ctx, library.Progress{Phase: "looking up " + pr.Provider, Done: i + 1, Total: len(pr.Items), Item: ch.Title})
		id, ok := ids[ch.ChapterURL]
		if _, asked := ids[ch.ChapterURL]; !asked {
			id, ok, err = cl.ChapterMangaIDContext(ctx, ch.ChapterURL)
			if errors.Is(err, libmangal.ErrChapterMangaIDUnsupported) {
				return nil, fmt.Sprintf("%s: skipped, the site can't tell a chapter's manga", pr.Provider), false
			}
			if err != nil {
				return found, fmt.Sprintf("%s: stopped after %d of %d chapters (%d found): %s", pr.Provider, i, len(pr.Items), len(found), err), true
			}
			ids[ch.ChapterURL] = id
		}
		if !ok || id == "" {
			missing++
			continue
		}
		found = append(found, idFound{ch.Path, pr.Provider, id})
	}
	line := fmt.Sprintf("%s: %s of %d got their manga id", pr.Provider, stringutil.Quantify(len(found), "chapter", "chapters"), len(pr.Items))
	if missing != 0 {
		line += fmt.Sprintf(" (%d not on the site any more)", missing)
	}
	return found, line, false
}
