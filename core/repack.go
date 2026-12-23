package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"slices"
	"strconv"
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
	// Insert are the manga's covers put in as pages (an uploaded page is one: CoverPage).
	Insert []RepackInsert `json:"insert,omitempty"`
	// Version is the chapter's version to repack, 0 for the active one.
	Version int64 `json:"version,omitempty"`
}

// RepackInsert is a cover of the manga put in as a page after the chapter's page After (from
// 1, 0 for in front), as it's numbered before any is removed.
type RepackInsert struct {
	After int   `json:"after"`
	Cover int64 `json:"cover"`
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
	// Preview makes the repack of the one chapter in memory and holds it as a preview
	// (Previews) instead of writing it: kept later (KeepPreviewReq) or discarded. Refused
	// when the chapter would be streamed.
	Preview bool `json:"preview,omitempty"`
	// PreviewID is the preview's id, given by whoever queues the run (NewPreviewID).
	PreviewID string `json:"-"`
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
	// memory is the run's estimate
	memory int64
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
	// Memory is how the biggest chapter's run uses memory (one runs at a time).
	Memory *Memory `json:"memory,omitempty"`
	// Preview: made in memory and held to compare, written only when kept.
	Preview bool `json:"preview,omitempty"`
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
	Format      string         `json:"format"`
	To          string         `json:"to"`
	Pages       int            `json:"pages"`
	PagesAfter  int            `json:"pages_after"`
	Removed     []int          `json:"removed,omitempty"`
	Inserted    []RepackInsert `json:"inserted,omitempty"`
	Upscale     bool           `json:"upscale,omitempty"`
	Spreads     int            `json:"spreads,omitempty"`
	RightToLeft bool           `json:"right_to_left,omitempty"`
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
	// Stream: written page by page, too big to hold in memory.
	Stream bool `json:"stream,omitempty"`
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
	var lines planTexts
	var blocked planTexts
	d := RepackDetail{Manga: m.ID, Title: m.Title, Processing: r.Processing, Inactive: r.Inactive, KeepOriginal: keep, Chapters: []RepackChapterPlan{}, Preview: r.Preview}
	var most Memory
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
		if !r.Inactive && library.IsPacked(dl.Path) {
			blocked.add("plan.blocked.packed", map[string]string{"chapter": number})
			continue
		}
		src, srcFormat, from, err := c.repackSource(m, dl, rc.Version)
		if err != nil {
			return nil, err
		}
		o, directed, unknown := c.repackOptions(r.Processing, up, src, srcFormat)
		o.Remove = rc.Remove
		for _, in := range rc.Insert {
			_, cv, err := c.cover(m.ID, in.Cover)
			if err != nil {
				return nil, err
			}
			path, err := c.coverPath(m, cv)
			if err != nil {
				return nil, err
			}
			o.Insert = append(o.Insert, library.PageInsert{After: in.After, File: path})
		}

		p, err := library.PlanRepack(c.env.FS, src, o)
		if err != nil {
			blocked.add("plan.blocked.chapter_error", map[string]string{"chapter": number, "error": err.Error()})
			continue
		}
		if len(p.Bad) != 0 {
			blocked.add("plan.blocked.no_page", map[string]string{"chapter": number, "n": strconv.Itoa(p.Pages), "page": fmt.Sprint(p.Bad)})
			continue
		}
		steps := o.Steps(p.Spreads, p.Format)
		pages := p.Pages - p.Removed + p.Spreads + len(o.Insert)
		if pages == 0 {
			blocked.add("plan.blocked.no_pages_left", map[string]string{"chapter": number})
			continue
		}
		var mem Memory
		if len(steps) != 0 {
			// the info is the pages' headers, read once and kept (a version's isn't: the chapter's stands in)
			info, _ := c.chapterInfo(dl.Path)
			mem = estimateMemory(info, o, p.Removed).decide(o.Format)
			o.Stream = mem.Stream
			most = most.most(mem)
			if mem.Blocked != "" {
				args := map[string]string{"chapter": number, "why": mem.Blocked, "why_code": mem.BlockedCode}
				for k, v := range mem.BlockedArgs {
					args[k] = v
				}
				blocked.add("plan.blocked.chapter_memory", args)
				continue
			}
		}
		cp := RepackChapterPlan{Chapter: dl.Chapter, Path: c.rel(dl.Path), Format: p.Format.String(), To: o.Format.String(), Pages: p.Pages, PagesAfter: pages,
			Removed: rc.Remove, Inserted: rc.Insert, Upscale: up != nil, WebP: o.WebP, Nothing: len(steps) == 0, Version: from,
			NoComicInfo: noComicInfo(o.Format), NoPages: o.Format == libmangal.FormatPDF, Stream: mem.Stream}
		if directed {
			cp.Spreads, cp.RightToLeft, cp.DirectionUnknown = p.Spreads, o.RightToLeft, unknown
		}
		if !r.Inactive {
			cp.Target = c.rel(library.VersionTarget(dl.Path, o.Format.Extension()))
		}
		d.Chapters = append(d.Chapters, cp)
		if len(steps) == 0 {
			lines.msgs(tx("plan.line.repack.nothing", "chapter", number))
			continue
		}
		code := "plan.line.repack.chapter"
		if unknown {
			code = "plan.line.repack.chapter_no_direction"
		}
		lines.msgs(tx(code, "chapter", number, "steps", strings.Join(steps, ", "), "pages", strconv.Itoa(p.Pages), "after", strconv.Itoa(pages), "format", o.Format.String()))
		target := c.rel(library.VersionTarget(dl.Path, o.Format.Extension()))
		switch {
		case r.Inactive:
			lines.msgs(tx("plan.line.repack.kept_inactive", "dir", library.VersionsDir))
		case keep:
			lines.msgs(tx("plan.line.repack.becomes_keep", "target", target, "dir", library.VersionsDir))
		default:
			lines.msgs(tx("plan.line.repack.becomes_trash", "target", target))
		}
		if noComicInfo(o.Format) {
			lines.msgs(tx("plan.line.repack.no_comicinfo", "format", o.Format.String()))
		}
		if cp.NoPages {
			lines.msgs(tx("plan.line.repack.no_pages", "format", o.Format.String()))
		}
		if mem.Bytes != 0 {
			lines.msgs(library.Indent(mem.Text()))
		}
		items = append(items, repackItem{dl: dl, opts: o, src: src, from: from, memory: mem.Bytes})
	}
	sum := Text{"plan.summary.repack", map[string]string{"n": strconv.Itoa(len(items)), "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	if most.Bytes > 0 {
		d.Memory = &most
	}
	if r.Preview {
		switch {
		case len(items) != 1 || len(r.Chapters) != 1:
			blocked.add("plan.blocked.preview_one", nil)
		case items[0].opts.Stream:
			blocked.add("plan.blocked.preview_too_big", nil)
		}
		sum.Code = "plan.summary.repack_preview"
	}
	summary := sum.String()
	var warnings planTexts
	if r.skipBlocked {
		warnings, blocked = blocked, planTexts{}
	}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Warnings: warnings.en, WarningCodes: warnings.codes, Blocked: blocked.en, BlockedCodes: blocked.codes, Nothing: len(items) == 0 && len(blocked.en) == 0, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			if r.Preview {
				return c.makePreview(ctx, r, m, items[0], d, lines, keep, res)
			}
			var biggest int64
			for _, it := range items {
				biggest = max(biggest, it.memory)
			}
			defer freeAfter(biggest)
			return c.journaled(ctx, string(KindRepack), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				batch := library.NewTrashBatch()
				for i, it := range items {
					number := stringutil.FormatFloat32(it.dl.Chapter)
					onPage := func(step string, done, total int) {
						report(ctx, progress.Status{Message: fmt.Sprintf("chapter %s (%d/%d): %s", number, i+1, len(items), step), Done: done, Total: total})
					}
					v, err := c.repackChapter(ctx, files, batch, m, it, !r.Inactive, keep, onPage, nil)
					if errors.Is(err, library.ErrUpscalerMissing) {
						c.upscalerGone(r.Upscale.Tool)
					}
					if err != nil {
						return fmt.Errorf("chapter %s: %w", number, err)
					}
					opts.lineMsg(res, nestTx("plan.line.version.of_chapter", "label", versionLabel(v), "chapter", number), false)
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
// one it replaces kept, or trashed when not keep); made already when made (a preview).
func (c *Core) repackChapter(ctx context.Context, files library.Files, batch string, m storage.Manga, it repackItem, active, keep bool, onPage func(step string, done, total int), made *library.Repacked) (storage.Version, error) {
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
	var res library.RepackResult
	var err error
	if made != nil {
		res, err = made.Result, files.KeepRepacked(ctx, batch, m.Path(), name, *made)
	} else {
		res, err = files.RepackVersion(ctx, batch, cmp.Or(it.src, dl.Path), m.Path(), name, it.opts, onPage)
	}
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

// makePreview repacks the one chapter in memory as the preview r.PreviewID (reserved
// for ctx's login when it isn't), to keep it later as the repack would have.
func (c *Core) makePreview(ctx context.Context, r RepackReq, m storage.Manga, it repackItem, d RepackDetail, lines planTexts, keep bool, res *OpResult) error {
	id := r.PreviewID
	if id == "" {
		id = NewPreviewID()
		c.ReservePreview(ctx, id, m.ID, it.dl.Path)
	}
	number := stringutil.FormatFloat32(it.dl.Chapter)
	made, err := library.RepackPages(ctx, c.env.FS, cmp.Or(it.src, it.dl.Path), it.opts, func(step string, done, total int) {
		report(ctx, progress.Status{Message: fmt.Sprintf("chapter %s, preview: %s", number, step), Done: done, Total: total})
	})
	if errors.Is(err, library.ErrUpscalerMissing) {
		c.upscalerGone(r.Upscale.Tool)
	}
	if err != nil {
		c.FailPreview(id, err)
		freeAfter(it.memory)
		return fmt.Errorf("chapter %s: %w", number, err)
	}
	d.Preview = false
	kp := &previewKeep{kind: KindRepack, summary: Text{"plan.summary.repack_keep", map[string]string{"chapter": number, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}, lines: lines, detail: d, tables: libraryTables,
		check: func() error {
			if ok, err := c.env.Storage.Library().HasDownload(it.dl.Path); err != nil || !ok {
				return fmt.Errorf("chapter %s isn't in the library any more", number)
			}
			return nil
		},
		apply: func(ctx context.Context, files library.Files, batch string, made library.Repacked) ([]i18n.Msg, error) {
			v, err := c.repackChapter(ctx, files, batch, m, it, !r.Inactive, keep, nil, &made)
			if err != nil {
				return nil, fmt.Errorf("chapter %s: %w", number, err)
			}
			return []i18n.Msg{nestTx("plan.line.version.of_chapter", "label", versionLabel(v), "chapter", number)}, nil
		}}
	p := Preview{Manga: m.ID, Title: m.Title, Chapter: it.dl.Chapter, Path: it.dl.Path, memory: it.memory}
	if err := c.readyPreview(id, p, made, kp, nil); err != nil {
		return err
	}
	res.Summary = fmt.Sprintf("preview of chapter %s of %q ready to compare (kept %s)", number, m.Title, PreviewTTL)
	return nil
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
	if req.Preview {
		title = "preview: " + title
	}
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
			if req.PreviewID != "" {
				c.FailPreview(req.PreviewID, err)
			}
			return err
		}
		p.Message(res.Summary)
		return nil
	}}
}
