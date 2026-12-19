package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// KindRewriteMetadata is rewriting the metadata in library mangas' files.
const KindRewriteMetadata Kind = "rewrite-metadata"

// RewriteMetadataReq rewrites what the files of the library mangas say of their metadata
// from their primary link's (library.MetadataRewriter): their chapters' ComicInfo.xml
// series fields, series.json, a missing cover.jpg, .libmangal.json. Keep are the series
// fields (library.SeriesFields) the metadata lacks that stay as the files have them.
type RewriteMetadataReq struct {
	Mangas []int64  `json:"mangas"`
	Keep   []string `json:"keep,omitempty"`
}

func (RewriteMetadataReq) Kind() Kind { return KindRewriteMetadata }

// RewriteMetadataDetail is a metadata rewrite's plan. Removable are the series fields some
// manga's files have and its metadata lacks (removed unless kept).
type RewriteMetadataDetail struct {
	Rewrites  []library.MetadataRewrite
	Removable []string
}

func (r RewriteMetadataReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if len(r.Mangas) == 0 {
		return nil, invalid("no library manga to rewrite")
	}
	var keep []string
	for _, k := range r.Keep {
		i := slices.IndexFunc(library.SeriesFields, func(f string) bool { return strings.EqualFold(f, strings.TrimSpace(k)) })
		if i < 0 {
			return nil, invalid("%q isn't a series field (%s)", k, strings.Join(library.SeriesFields, ", "))
		}
		keep = append(keep, library.SeriesFields[i])
	}
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	opts := DownloadOptions(false)
	rw := library.MetadataRewriter{Files: files, Metadata: c.env.Metadata, Cover: c.mangaCover,
		SeriesJSON: opts.WriteSeriesJSON, SkipOngoing: opts.SkipSeriesJSONIfOngoing, CoverJPG: opts.DownloadMangaCover, Keep: keep}
	var d RewriteMetadataDetail
	var lines planTexts
	todo := 0
	for i, id := range r.Mangas {
		m, err := c.manga(id)
		if err != nil {
			return nil, err
		}
		report(ctx, library.Progress{Message: "planning", Done: i + 1, Total: len(r.Mangas), Item: m.Title})
		p, err := rw.PlanRewrite(ctx, m)
		if err != nil {
			return nil, err
		}
		d.Rewrites = append(d.Rewrites, p)
		for _, f := range p.Removable() {
			if !slices.Contains(d.Removable, f) {
				d.Removable = append(d.Removable, f)
			}
		}
		lines.msgs(p.Texts()...)
		if !p.Nothing() {
			todo++
		}
	}
	sum := Text{"plan.summary.rewrite", map[string]string{"n": strconv.Itoa(todo)}}
	if len(r.Mangas) == 1 {
		sum = Text{"plan.summary.rewrite_one", map[string]string{"manga": strconv.FormatInt(d.Rewrites[0].Manga.ID, 10), "title": d.Rewrites[0].Manga.Title}}
	}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Nothing: todo == 0, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			done := 0
			defer func() { res.Detail = done }()
			err := c.journaled(ctx, string(KindRewriteMetadata), summary, res, func(j library.Journal) error {
				rw.Journal = j
				return rw.ApplyRewriteContext(ctx, d.Rewrites, func(path string, err error) {
					if err != nil {
						opts.lineMsg(res, tx("plan.line.skipped_path", "path", c.rel(path), "error", err.Error()), true)
						return
					}
					done++
					opts.lineMsg(res, tx("plan.line.rewrite.rewrote", "path", c.rel(path)), false)
				})
			})
			// the sources' covers, outside the operation: keeping them changes nothing an
			// undo puts back, and nothing is removed
			for _, p := range d.Rewrites {
				c.CollectCovers(ctx, p.Manga.ID)
			}
			return err
		},
	}, nil
}

// mangaCover is the cover a download of the manga writes: its current source's provider's
// (libmangal's MangaCover), else the metadata's when the provider can't tell.
func (c *Core) mangaCover(ctx context.Context, m storage.Manga, meta metadata.Metadata) ([]byte, error) {
	if len(m.Sources) != 0 {
		src := m.Sources[0]
		cl, release, err := c.Providers.Hold(ctx, src.Provider)
		switch {
		case errors.Is(err, client.ErrProviderNotFound):
		case err != nil:
			return nil, err
		default:
			defer release()
			pm, found, err := client.Searcher(cl).MangaByID(ctx, src.MangaID)
			switch {
			case errors.Is(err, libmangal.ErrMangaByIDUnsupported) || err == nil && !found:
			case err != nil:
				return nil, fmt.Errorf("get manga %q: %w", src.MangaID, err)
			default:
				pm.SetMetadata(meta)
				return cl.MangaCoverContext(ctx, pm)
			}
		}
	}
	if meta.Cover() == "" {
		return nil, errors.New("no cover image url")
	}
	return c.env.Cover(ctx, meta.Cover())
}
