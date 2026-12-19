package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// KindRepack repacks chapters into new versions (MANGA-102).
const KindRepack Kind = "repack"

// Repack directions: the manga's (its ComicInfo.xml's, right to left when it doesn't
// say), or one.
const (
	DirectionAuto = ""
	DirectionRTL  = "rtl"
	DirectionLTR  = "ltr"
)

// RepackChapter is a chapter to repack (its path, file name or number) and the pages
// (from 1) to leave out.
type RepackChapter struct {
	Path   string `json:"path"`
	Remove []int  `json:"remove,omitempty"`
	// Version is the chapter's version to repack, 0 for the active one.
	Version int64 `json:"version,omitempty"`
}

// RepackReq repacks a library manga's chapters: pages removed, upscaled (an upscaler set
// up in tools.*), spreads split (in the reading direction), encoded as WebP. Each result is a new
// version (a CBZ, or the Format given): made the active one unless Inactive, the one it replaces kept in
// .versions/ or, when the manga doesn't keep originals (its setting, else
// download.keep_original), sent to the trash. Undoable.
type RepackReq struct {
	Manga    int64           `json:"manga"`
	Chapters []RepackChapter `json:"chapters"`
	Processing
	Inactive bool `json:"inactive,omitempty"`
	// skipBlocked makes the chapters that can't be repacked warnings (a download's
	// processing: the others go ahead)
	skipBlocked bool
}

func (RepackReq) Kind() Kind { return KindRepack }

type repackItem struct {
	dl   storage.Download
	opts library.RepackOptions
	// src is the file repacked (the chapter's, or a version's in .versions/), from its
	// version's id (0: the active one)
	src  string
	from int64
}

// RepackDetail is a RepackReq's plan: the options and each chapter's repack.
type RepackDetail struct {
	Manga int64  `json:"manga"`
	Title string `json:"title"`
	Processing
	// Inactive keeps the new versions in .versions/; else each becomes the chapter's file
	// and the one it replaces is kept in .versions/ (KeepOriginal) or goes to the trash.
	Inactive     bool                `json:"inactive,omitempty"`
	KeepOriginal bool                `json:"keep_original,omitempty"`
	Chapters     []RepackChapterPlan `json:"chapters"`
}

// RepackChapterPlan is what a repack does to a chapter (paths relative to the download
// directory). Nothing is a chapter the options don't change.
type RepackChapterPlan struct {
	Chapter float32 `json:"chapter"`
	Path    string  `json:"path"`
	Target  string  `json:"target,omitempty"`
	// Version is the version repacked (not the active one), else 0.
	Version int64 `json:"version,omitempty"`
	// Format is the chapter's now, To the new version's.
	Format      string `json:"format"`
	To          string `json:"to"`
	Pages       int    `json:"pages"`
	PagesAfter  int    `json:"pages_after"`
	Removed     []int  `json:"removed,omitempty"`
	Upscale     bool   `json:"upscale,omitempty"`
	Spreads     int    `json:"spreads,omitempty"`
	RightToLeft bool   `json:"right_to_left,omitempty"`
	// DirectionUnknown is a split chapter that doesn't say its direction (right to left
	// then).
	DirectionUnknown bool `json:"direction_unknown,omitempty"`
	WebP             bool `json:"webp,omitempty"`
	// NoComicInfo is a format without a ComicInfo.xml: the chapter's metadata is dropped.
	NoComicInfo bool `json:"no_comic_info,omitempty"`
	// NoPages is a format whose pages mangal can't read back (a PDF): the version is only
	// read, never repacked again or compared.
	NoPages bool `json:"no_pages,omitempty"`
	Nothing bool `json:"nothing,omitempty"`
}

func (r RepackReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	var err error
	if r.Processing, err = c.requestProcessing(ctx, r.Processing); err != nil {
		return nil, err
	}
	if len(r.Chapters) == 0 {
		return nil, invalid("give the chapters to repack")
	}
	var up *library.Upscaler
	if r.Upscale != nil {
		var err error
		if up, err = readyUpscaler(*r.Upscale); err != nil {
			return nil, err
		}
	}
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return nil, err
	}
	keep, err := c.keepOriginal(m.ID)
	if err != nil {
		return nil, err
	}
	var items []repackItem
	var lines, blocked []string
	d := RepackDetail{Manga: m.ID, Title: m.Title, Processing: r.Processing, Inactive: r.Inactive, KeepOriginal: keep, Chapters: []RepackChapterPlan{}}
	seen := map[string]bool{}
	for i, rc := range r.Chapters {
		dl, err := findDownload(downloads, rc.Path, m.Path(), c.env.Root())
		if err != nil {
			return nil, err
		}
		if seen[dl.Path] {
			continue
		}
		seen[dl.Path] = true
		report(ctx, library.Progress{Message: "reading the pages", Done: i, Total: len(r.Chapters)})
		number := stringutil.FormatFloat32(dl.Chapter)
		src, srcFormat, from, err := c.repackSource(m, dl, rc.Version)
		if err != nil {
			return nil, err
		}
		o, directed, unknown := c.repackOptions(r.Processing, up, src, srcFormat)
		o.Remove = rc.Remove
		var dir string
		if unknown {
			dir = " (the chapter doesn't say its direction)"
		}
		p, err := library.PlanRepack(c.env.FS, src, o)
		if err != nil {
			blocked = append(blocked, fmt.Sprintf("chapter %s: %s", number, err))
			continue
		}
		if len(p.Bad) != 0 {
			blocked = append(blocked, fmt.Sprintf("chapter %s has %d pages, no page %v", number, p.Pages, p.Bad))
			continue
		}
		steps := o.Steps(p.Spreads, p.Format)
		pages := p.Pages - p.Removed + p.Spreads
		cp := RepackChapterPlan{Chapter: dl.Chapter, Path: c.rel(dl.Path), Format: p.Format.String(), To: o.Format.String(), Pages: p.Pages, PagesAfter: pages,
			Removed: rc.Remove, Upscale: up != nil, WebP: o.WebP, Nothing: len(steps) == 0, Version: from,
			NoComicInfo: noComicInfo(o.Format), NoPages: o.Format == libmangal.FormatPDF}
		if directed {
			cp.Spreads, cp.RightToLeft, cp.DirectionUnknown = p.Spreads, o.RightToLeft, dir != ""
		}
		if !r.Inactive {
			cp.Target = c.rel(library.VersionTarget(dl.Path, o.Format.Extension()))
		}
		d.Chapters = append(d.Chapters, cp)
		if len(steps) == 0 {
			lines = append(lines, fmt.Sprintf("chapter %s: nothing to do", number))
			continue
		}
		lines = append(lines, fmt.Sprintf("chapter %s: %s%s, %d pages → %d, a new %s version", number, strings.Join(steps, ", "), dir, p.Pages, pages, o.Format))
		switch {
		case r.Inactive:
			lines = append(lines, fmt.Sprintf("  kept in %s/, the chapter keeps the one it has", library.VersionsDir))
		case keep:
			lines = append(lines, fmt.Sprintf("  becomes %s, the one it has goes to %s/", c.rel(library.VersionTarget(dl.Path, o.Format.Extension())), library.VersionsDir))
		default:
			lines = append(lines, fmt.Sprintf("  becomes %s, the one it has goes to the trash (originals aren't kept: undo or the trash bring it back)", c.rel(library.VersionTarget(dl.Path, o.Format.Extension()))))
		}
		if noComicInfo(o.Format) {
			lines = append(lines, fmt.Sprintf("  a %s holds no ComicInfo.xml: the chapter's metadata isn't carried over", o.Format))
		}
		if cp.NoPages {
			lines = append(lines, fmt.Sprintf("  a %s's pages can't be read back: it's only read, never repacked again or compared", o.Format))
		}
		items = append(items, repackItem{dl: dl, opts: o, src: src, from: from})
	}
	summary := fmt.Sprintf("repack %s of %d %q", stringutil.Quantify(len(items), "chapter", "chapters"), m.ID, m.Title)
	var warnings []string
	if r.skipBlocked {
		warnings, blocked = blocked, nil
	}
	return &prepared{
		plan:   Plan{Summary: summary, Lines: lines, Warnings: warnings, Blocked: blocked, Nothing: len(items) == 0 && len(blocked) == 0, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, string(KindRepack), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				batch := library.NewTrashBatch()
				for i, it := range items {
					number := stringutil.FormatFloat32(it.dl.Chapter)
					onPage := func(step string, done, total int) {
						report(ctx, progress.Status{Message: fmt.Sprintf("chapter %s (%d/%d): %s", number, i+1, len(items), step), Done: done, Total: total})
					}
					v, err := c.repackChapter(ctx, files, batch, m, it, !r.Inactive, keep, onPage)
					if errors.Is(err, library.ErrUpscalerMissing) {
						c.upscalerGone(r.Upscale.Tool)
					}
					if err != nil {
						return fmt.Errorf("chapter %s: %w", number, err)
					}
					opts.line(res, fmt.Sprintf("chapter %s: %s", number, VersionLabel(v)), false)
				}
				return nil
			})
		},
	}, nil
}

// repackOptions are p's options for repacking the chapter file at path (in format): its
// direction the chapter's when p doesn't say. directed is when the direction matters (a
// split, an EPUB's page progression), unknown when neither says it (right to left then).
func (c *Core) repackOptions(p Processing, up *library.Upscaler, path, format string) (o library.RepackOptions, directed, unknown bool) {
	o = library.RepackOptions{Upscale: up, TempDir: upscaleTemp(), Split: p.Split, Fold: p.SplitMode == SplitFold,
		WebP: p.WebP, Quality: p.Quality, RightToLeft: p.Direction != DirectionLTR, Format: p.format()}
	directed = p.Split || o.Format == libmangal.FormatEPUB
	if directed && p.Direction == DirectionAuto {
		rtl, known := library.RightToLeft(c.env.FS, path, format)
		o.RightToLeft, unknown = rtl || !known, !known
	}
	return o, directed, unknown
}

// noComicInfo is a format a repack writes without the chapter's ComicInfo.xml (an EPUB
// has it in its package document).
func noComicInfo(f libmangal.Format) bool {
	return f == libmangal.FormatTAR || f == libmangal.FormatTARGZ || f == libmangal.FormatPDF
}

// repackChapter repacks the download into a new version, made active when active (the
// one it replaces kept, or trashed when not keep).
func (c *Core) repackChapter(ctx context.Context, files library.Files, batch string, m storage.Manga, it repackItem, active, keep bool, onPage func(step string, done, total int)) (storage.Version, error) {
	lib := c.env.Storage.Library()
	dl := it.dl
	if err := c.ensureActiveVersion(dl); err != nil {
		return storage.Version{}, err
	}
	source := it.from
	if source == 0 {
		list, err := lib.DownloadVersions(dl.Path)
		if err != nil {
			return storage.Version{}, err
		}
		source = activeVersion(dl, list).ID
	}
	name := library.VersionName(dl.Chapter, "x"+it.opts.Format.Extension())
	res, err := files.RepackVersion(ctx, batch, cmp.Or(it.src, dl.Path), m.Path(), name, it.opts, onPage)
	if err != nil {
		return storage.Version{}, err
	}
	v := storage.Version{Download: dl.Path, File: name, Kind: storage.VersionRepack, Steps: res.Steps, Format: it.opts.Format.String(), Pages: res.Pages, Created: time.Now(), Source: source}
	kept := filepath.Join(m.Path(), library.VersionsDir, name)
	if info, err := library.ReadChapterInfo(c.env.FS, kept); err == nil {
		v.Size, v.Info = info.Size, &info
	}
	if v, err = lib.AddVersion(v); err != nil || !active {
		return v, err
	}
	list, err := lib.DownloadVersions(dl.Path)
	if err != nil {
		return v, err
	}
	parked, err := c.switchVersion(ctx, files, m, dl, activeVersion(dl, list), v)
	if err != nil || keep {
		return v, err
	}
	// the one it replaced goes to the trash
	list, err = lib.DownloadVersions(library.VersionTarget(dl.Path, name))
	if err != nil {
		return v, err
	}
	if i := slices.IndexFunc(list, func(x storage.Version) bool { return x.File == parked }); i >= 0 {
		if err := files.TrashVersion(ctx, batch, m.Path(), list[i]); err != nil {
			return v, err
		}
		return v, lib.RemoveVersion(list[i].ID)
	}
	return v, nil
}

// repackSource is the file a repack of the download reads: the chapter's (version 0 or
// the active one), else the version's in .versions/ (0 for from when it's the active one).
func (c *Core) repackSource(m storage.Manga, dl storage.Download, version int64) (src, format string, from int64, err error) {
	if version == 0 {
		return dl.Path, dl.Format, 0, nil
	}
	list, err := c.env.Storage.Library().DownloadVersions(dl.Path)
	if err != nil {
		return "", "", 0, err
	}
	i := slices.IndexFunc(list, func(v storage.Version) bool { return v.ID == version })
	if i < 0 {
		return "", "", 0, &NotFoundError{What: fmt.Sprintf("chapter %s has no version %d", stringutil.FormatFloat32(dl.Chapter), version)}
	}
	if list[i].Active {
		return dl.Path, dl.Format, 0, nil
	}
	return library.VersionPath(m.Path(), list[i]), list[i].Format, version, nil
}

// ensureActiveVersion records the download's active version (as its original) when it
// has none, for a new version to be compared with and switched back to.
func (c *Core) ensureActiveVersion(dl storage.Download) error {
	lib := c.env.Storage.Library()
	list, err := lib.DownloadVersions(dl.Path)
	if err != nil || slices.ContainsFunc(list, func(v storage.Version) bool { return v.Active }) {
		return err
	}
	active := activeVersion(dl, list)
	if info, ok, _ := lib.ChapterInfo(dl.Path); ok {
		active.Size, active.Pages = info.Size, info.Pages
	}
	_, err = lib.AddVersion(active)
	return err
}

// RepackJob is the job that applies the repack (its plan's hash expect, "" for any),
// its pages reported as it goes.
func (c *Core) RepackJob(req RepackReq, expect, origin string) jobs.Spec {
	title := fmt.Sprintf("repack %s", stringutil.Quantify(len(req.Chapters), "chapter", "chapters"))
	if m, err := c.manga(req.Manga); err == nil {
		title = m.Title + ": " + title
	}
	return jobs.Spec{Kind: jobs.KindRepack, Title: title, Origin: origin, Run: func(ctx context.Context, p *jobs.Progress) error {
		p.Running("repacking")
		ctx = progress.WithReporter(ctx, func(s progress.Status) {
			p.Message(s.String())
			if s.Total > 0 {
				p.Part(float64(s.Done) / float64(s.Total))
			}
		})
		res, err := c.Changes.Apply(ctx, req, ApplyOpts{Expect: expect})
		lines := make([]string, len(res.Lines))
		for i, l := range res.Lines {
			lines[i] = l.Text
		}
		p.Lines(lines)
		if err != nil {
			return err
		}
		p.Message(res.Summary)
		return nil
	}}
}
