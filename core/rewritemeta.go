package core

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/library"
)

// KindRewriteMetadata is rewriting the metadata in library mangas' files.
const KindRewriteMetadata Kind = "rewrite-metadata"

// RewriteMetadataReq rewrites what the files of the library mangas say of their metadata
// from their primary link's (library.MetadataRewriter): their chapters' ComicInfo.xml
// series fields, series.json, cover.jpg, .libmangal.json.
type RewriteMetadataReq struct {
	Mangas []int64 `json:"mangas"`
}

func (RewriteMetadataReq) Kind() Kind { return KindRewriteMetadata }

// RewriteMetadataDetail is a metadata rewrite's plan.
type RewriteMetadataDetail struct {
	Rewrites []library.MetadataRewrite
}

func (r RewriteMetadataReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if len(r.Mangas) == 0 {
		return nil, invalid("no library manga to rewrite")
	}
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	opts := DownloadOptions(false)
	rw := library.MetadataRewriter{Files: files, Metadata: c.env.Metadata, Cover: c.env.Cover,
		SeriesJSON: opts.WriteSeriesJSON, SkipOngoing: opts.SkipSeriesJSONIfOngoing, CoverJPG: opts.DownloadMangaCover}
	var d RewriteMetadataDetail
	var lines []string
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
		lines = append(lines, p.Lines()...)
		if !p.Nothing() {
			todo++
		}
	}
	summary := fmt.Sprintf("rewrite the metadata of %d mangas", todo)
	if len(r.Mangas) == 1 {
		summary = fmt.Sprintf("rewrite the metadata of %d %q", d.Rewrites[0].Manga.ID, d.Rewrites[0].Manga.Title)
	}
	return &prepared{
		plan:   Plan{Summary: summary, Lines: lines, Nothing: todo == 0, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			done := 0
			defer func() { res.Detail = done }()
			return c.journaled(ctx, string(KindRewriteMetadata), summary, res, func(j library.Journal) error {
				rw.Journal = j
				return rw.ApplyRewriteContext(ctx, d.Rewrites, func(path string, err error) {
					if err != nil {
						opts.line(res, fmt.Sprintf("skipped %s: %s", c.rel(path), err), true)
						return
					}
					done++
					opts.line(res, "rewrote "+c.rel(path), false)
				})
			})
		},
	}, nil
}
