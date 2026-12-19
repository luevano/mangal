package core

import (
	"cmp"
	"context"
	"fmt"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// MarkReq writes the .libmangal.json of library mangas from what the library knows: of
// Mangas, replacing one that's broken or disagrees with the library ("library mark");
// without Mangas, of every folder that has none ("library scan --mark").
type MarkReq struct {
	Mangas []int64 `json:"mangas,omitempty"`
}

func (MarkReq) Kind() Kind { return KindMark }

// MarkDetail is what a mark would write.
type MarkDetail struct {
	// Marked are the folders to mark.
	Marked []library.Marked
	// Result is the dry run of every folder without a marker (no Mangas).
	Result library.MarkResult
	// Unchanged are the Mangas with nothing to do.
	Unchanged []storage.Manga
}

// MarkedLine is "<verb> <folder> as <provider> <manga id> (<evidence>)".
// markedText is MarkedLine as the message code ("would mark", "marked").
func markedText(code string, m library.Marked) i18n.Msg {
	as := cmp.Or(m.Info.Provider, i18n.T("plan.line.part.no_provider", nil))
	if m.Info.Manga.ID != "" {
		as += " " + m.Info.Manga.ID
	}
	if c := m.Evidence.Code(); c != "" {
		return tx(code, "path", m.Manga.Path(), "as", as, "evidence", string(m.Evidence), "evidence_code", c)
	}
	return tx(code, "path", m.Manga.Path(), "as", as, "evidence", string(m.Evidence))
}

func MarkedLine(verb string, m library.Marked) string {
	as := cmp.Or(m.Info.Provider, "no provider")
	if m.Info.Manga.ID != "" {
		as += " " + m.Info.Manga.ID
	}
	return fmt.Sprintf("%s %s as %s (%s)", verb, m.Manga.Path(), as, m.Evidence)
}

func (c *Core) markOptions(dryRun bool) (library.MarkOptions, error) {
	loaders, err := c.env.Loaders()
	if err != nil {
		return library.MarkOptions{}, err
	}
	return library.MarkOptions{Loaders: loaders, ProviderDirs: c.env.ProviderDirs(), ProviderName: c.env.ProviderName, DryRun: dryRun}, nil
}

func (r MarkReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	opts, err := c.markOptions(true)
	if err != nil {
		return nil, err
	}
	var d MarkDetail
	var mangas []storage.Manga
	var lines planTexts
	if len(r.Mangas) == 0 {
		if d.Result, err = files.MarkContext(ctx, opts); err != nil {
			return nil, err
		}
		d.Marked = d.Result.Marked
		for _, m := range d.Marked {
			lines.msgs(markedText("plan.line.mark.would", m))
		}
	} else {
		for _, id := range r.Mangas {
			m, err := c.manga(id)
			if err != nil {
				return nil, err
			}
			marked, do, err := files.MarkManga(m, opts)
			if err != nil {
				return nil, err
			}
			if !do {
				d.Unchanged = append(d.Unchanged, m)
				lines.msgs(tx("plan.line.mark.nothing", "manga", strconv.FormatInt(m.ID, 10), "title", m.Title, "file", libmangal.FilenameMangaDirInfo))
				continue
			}
			mangas = append(mangas, m)
			d.Marked = append(d.Marked, marked)
			lines.msgs(markedText("plan.line.mark.would", marked))
		}
	}
	sum := Text{"plan.summary.mark", map[string]string{"n": strconv.Itoa(len(d.Marked))}}
	if len(mangas) == 1 && len(d.Marked) == 1 {
		sum = Text{"plan.summary.mark_one", map[string]string{"manga": strconv.FormatInt(mangas[0].ID, 10), "title": mangas[0].Title}}
	}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Nothing: len(d.Marked) == 0, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			mark, err := c.markOptions(false)
			if err != nil {
				return err
			}
			mark.OnMarked = func(m library.Marked) { opts.lineMsg(res, markedText("plan.line.mark.done", m), false) }
			return c.journaled(ctx, "mark", summary, res, func(j library.Journal) error {
				files.Journal = j
				if len(r.Mangas) == 0 {
					result, err := files.MarkContext(ctx, mark)
					res.Detail = result
					return err
				}
				var result library.MarkResult
				defer func() { res.Detail = result }()
				for i, m := range mangas {
					if err := ctx.Err(); err != nil {
						return err
					}
					report(ctx, library.Progress{Message: "marking", Done: i + 1, Total: len(mangas), Item: m.Title})
					marked, done, err := files.MarkManga(m, mark)
					if err != nil {
						return err
					}
					if done {
						result.Marked = append(result.Marked, marked)
						mark.OnMarked(marked)
					}
				}
				return nil
			})
		},
	}, nil
}
