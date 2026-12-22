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
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// VersionFetchReq gets a library manga's chapters from another provider (From, its
// Provider needed; the search defaults to the manga's title) as versions of the ones it
// has (MANGA-102), matched by number, and by volume where the number isn't enough. Chapters
// are paths, file names, numbers or v<volume>:<number> (v0: without a volume), none for
// every one.
// Format is what they're downloaded as (download.format without it); Processing, when
// given, repacks each one once downloaded (the unprocessed one kept as a version too
// when the manga keeps originals).
type VersionFetchReq struct {
	Manga      int64
	Chapters   []string
	From       RetitleFrom
	Format     string
	Processing *Processing
	// Preview, for one chapter with processing, holds the processed chapter in memory as a
	// preview (PreviewID, reserved by whoever starts the job) instead of keeping it:
	// KeepPreviewReq keeps it (and the unprocessed one when the manga keeps originals).
	Preview   bool
	PreviewID string
	// Cached, Fresh: as a FillReq's.
	Cached bool
	Fresh  []string
}

// VersionFetchPlan is what a VersionFetchReq gets: Found from From's manga, NotFound
// (From's manga doesn't have them). Provider and Manga are the library manga's current
// source, whose titles and series metadata the files get (From's when it can't be
// had). Job gets Found.
type VersionFetchPlan struct {
	FillPlan
	Warnings []string
	// WarningCodes are Warnings as messages of the dictionary, in their order.
	WarningCodes []i18n.Msg
	// Processing is the repack of each one, resolved (ProcessingProfile its profile's
	// name); nil for none. NoPages is a PDF version (the format's or the processing's):
	// only read, never repacked again or compared.
	Processing        *Processing
	ProcessingProfile string
	NoPages           bool
	// Memory is how the biggest chapter's processing uses memory (estimated from the
	// library's chapter: the other provider's is about the same), nil without processing.
	Memory *Memory
	// Blocked are why it can't be done (the memory, a preview that can't be one).
	Blocked []string
	// BlockedCodes are Blocked as messages, in their order.
	BlockedCodes []i18n.Msg
	// Preview: the processed chapter is held to compare, kept only when asked.
	Preview   bool
	PreviewID string

	core      *Core
	library   storage.Manga
	downloads map[selector.Position]storage.Download
}

// Title names the job: "Berserk: chapter 3 from Mangapill, as versions".
func (p VersionFetchPlan) Title() string { return p.FillPlan.Title() + ", as versions" }

// Lines are the plan in lines.
func (p VersionFetchPlan) Lines() []string { return i18n.Strings(p.Texts()) }

// Texts are Lines as messages of the dictionary.
func (p VersionFetchPlan) Texts() []i18n.Msg {
	out := append([]i18n.Msg{}, p.WarningCodes...)
	switch {
	case p.Processing == nil:
		out = append(out, tx("plan.line.version_fetch.as", "format", p.Format))
	case p.ProcessingProfile != "":
		out = append(out, tx("plan.line.version_fetch.as_repacked_profile", "format", p.Format, "steps", strings.Join(p.Processing.Steps(), ", "), "profile", p.ProcessingProfile))
	default:
		out = append(out, tx("plan.line.version_fetch.as_repacked", "format", p.Format, "steps", strings.Join(p.Processing.Steps(), ", ")))
	}
	if p.NoPages {
		out = append(out, tx("plan.line.version_fetch.no_pages"))
	}
	if p.Memory != nil {
		out = append(out, p.Memory.Text())
	}
	if p.Preview {
		out = append(out, tx("plan.line.version_fetch.preview"))
	}
	return append(out, p.fillLines("plan.line.version_fetch.get")...)
}

// warn adds a warning, block a blocked reason.
func (p *VersionFetchPlan) warn(m i18n.Msg) {
	p.Warnings, p.WarningCodes = append(p.Warnings, m.String()), append(p.WarningCodes, m)
}

func (p *VersionFetchPlan) block(m i18n.Msg) {
	p.Blocked, p.BlockedCodes = append(p.Blocked, m.String()), append(p.BlockedCodes, m)
}

// Job is the download job of From's provider, its chapters kept as versions once
// downloaded (one journaled operation: undo takes them back out).
func (p VersionFetchPlan) Job(origin string) jobs.Spec {
	spec := jobs.FillSpec(p.fill, p.FromManga.ID, p.chapters, p.options, p.Title(), origin)
	run := spec.Run
	spec.Run = func(ctx context.Context, pr *jobs.Progress) error {
		err := run(ctx, pr)
		kept, keepErr := p.core.keepFetched(ctx, p, pr.Results())
		if kept > 0 {
			pr.Message(fmt.Sprintf("%s kept as versions", stringutil.Quantify(kept, "chapter", "chapters")))
		}
		return errors.Join(err, keepErr)
	}
	return spec
}

// PlanVersionFetch plans getting the manga's chapters from another provider as versions.
func (c *Core) PlanVersionFetch(ctx context.Context, req VersionFetchReq) (VersionFetchPlan, error) {
	if req.From.Provider == "" {
		return VersionFetchPlan{}, invalid("give the provider to get the chapters from")
	}
	m, err := c.manga(req.Manga)
	if err != nil {
		return VersionFetchPlan{}, err
	}
	if err := c.mangaFolder(m); err != nil {
		return VersionFetchPlan{}, err
	}
	all, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return VersionFetchPlan{}, err
	}
	var downloads []storage.Download
	if len(req.Chapters) == 0 {
		downloads = all
	}
	for _, ch := range req.Chapters {
		if p, volume, err := selector.ParsePosition(ch); err == nil && volume {
			n := len(downloads)
			for _, dl := range all {
				if downloadPosition(dl) == p {
					downloads = append(downloads, dl)
				}
			}
			if len(downloads) == n {
				return VersionFetchPlan{}, &NotFoundError{What: fmt.Sprintf("no chapter %q downloaded", ch)}
			}
			continue
		}
		dl, err := findDownload(all, ch, m.Path(), c.env.Root())
		if err != nil {
			return VersionFetchPlan{}, err
		}
		downloads = append(downloads, dl)
	}
	if len(downloads) == 0 {
		return VersionFetchPlan{}, invalid("%q has no chapters", m.Title)
	}
	plan := VersionFetchPlan{core: c, library: m, downloads: map[selector.Position]storage.Download{}}
	plan.Folder = m.Path()

	from := req.From
	from.Query = cmp.Or(from.Query, m.Title)
	report(ctx, library.Progress{Message: "finding the manga on " + from.Provider})
	ctx, lists := withLists(ctx, req.Cached, req.Fresh)
	fc, fromManga, fromChapters, release, err := c.env.ProviderChapters(ctx, from.Provider, from.MangaID, from.Query, from.Selector)
	if err != nil {
		return VersionFetchPlan{}, err
	}
	// the job holds the provider's client while it runs
	release()
	plan.From, plan.FromManga, plan.Listed = fc.Info(), fromManga.Info(), lists.got

	// the files get the library manga's titles and series metadata: its current source's
	home, homeManga := fc.Info(), mangadata.Manga(fromManga)
	if src, ok := currentSource(m); ok && src.Provider != from.Provider {
		if hc, hm, err := c.sourceManga(ctx, src); err != nil {
			plan.warn(tx("plan.line.version_fetch.series_metadata", "site", fc.Info().Name, "provider", src.Provider, "error", err.Error()))
		} else {
			home, homeManga = hc, hm
		}
	}
	plan.Provider, plan.Manga = home, homeManga.Info()
	plan.options = DownloadOptions(false)
	if req.Format != "" {
		f, err := libmangal.FormatString(req.Format)
		if err != nil || !slices.Contains(library.RepackFormats, f) {
			return VersionFetchPlan{}, invalid("format %q: %s", req.Format, strings.Join(RepackFormats(), ", "))
		}
		plan.options.Format = f
	}
	plan.Format = plan.options.Format.String()
	if err := c.planFetchProcessing(ctx, &plan, req.Processing); err != nil {
		return VersionFetchPlan{}, err
	}
	plan.fill = client.Fill{Provider: home, Manga: homeManga, From: fc.Info(), Folder: m.Path(), MangaDir: true, Staging: library.VersionStaging(c.env.Root())}

	slices.SortStableFunc(downloads, func(a, b storage.Download) int {
		return cmp.Or(cmp.Compare(a.Volume, b.Volume), cmp.Compare(a.Chapter, b.Chapter))
	})
	for _, dl := range downloads {
		p := downloadPosition(dl)
		if _, dup := plan.downloads[p]; dup {
			continue
		}
		plan.downloads[p] = dl
		src := chapterAt(fromChapters, p, slices.ContainsFunc(all, func(o storage.Download) bool {
			return o.Chapter == dl.Chapter && o.Volume != dl.Volume
		}))
		if src == nil {
			plan.NotFound = append(plan.NotFound, FillChapter{Number: dl.Chapter, Title: dl.ChapterTitle, Volume: dl.Volume})
			continue
		}
		info := src.Info()
		plan.Found = append(plan.Found, FillChapter{Number: dl.Chapter, Title: dl.ChapterTitle, FromTitle: info.Title, URL: info.URL, Volume: dl.Volume})
		plan.chapters = append(plan.chapters, plan.fill.Chapter(src, dl.ChapterTitle, mangadata.VolumeInfo{Number: dl.Volume}))
	}
	c.planFetchMemory(&plan, req)
	return plan, nil
}

// downloadPosition is the download's volume and number.
func downloadPosition(dl storage.Download) selector.Position {
	return selector.Position{Volume: dl.Volume, Number: dl.Chapter}
}

// chapterAt is the available chapter at the volume and number, else the first with the
// number (many sites have no volumes, or others) unless sameVolume: the number alone could be
// another volume's chapter. Nil for none.
func chapterAt(chapters []mangadata.Chapter, p selector.Position, sameVolume bool) mangadata.Chapter {
	var byNumber mangadata.Chapter
	for _, ch := range chapters {
		if ch.Info().Number != p.Number || ch.Info().Unavailable != "" {
			continue
		}
		if selector.PositionOf(ch) == p {
			return ch
		}
		if byNumber == nil && !sameVolume {
			byNumber = ch
		}
	}
	return byNumber
}

// planFetchMemory estimates the processing's memory from the library's chapters (the
// biggest), blocking what can't fit and a preview that can't be one.
func (c *Core) planFetchMemory(plan *VersionFetchPlan, req VersionFetchReq) {
	plan.Preview, plan.PreviewID = req.Preview, req.PreviewID
	if plan.Processing == nil {
		if req.Preview {
			plan.block(tx("plan.line.version_fetch.preview_needs_processing"))
		}
		return
	}
	var most Memory
	for _, ch := range plan.Found {
		dl := plan.downloads[selector.Position{Volume: ch.Volume, Number: ch.Number}]
		info, _ := c.chapterInfo(dl.Path)
		o, _, _ := c.repackOptions(*plan.Processing, nil, dl.Path, dl.Format)
		o.Upscale = upscalerOf(plan.Processing.Upscale)
		mem := estimateMemory(info, o, 0).decide(o.Format)
		most = most.most(mem)
		if mem.Blocked != "" {
			if mem.BlockedCode != "" {
				plan.block(nestTx("plan.line.version_fetch.chapter_memory", "why", i18n.Msg{Code: mem.BlockedCode, Args: mem.BlockedArgs}, "chapter", stringutil.FormatFloat32(ch.Number)))
			} else {
				plan.block(tx("plan.line.version_fetch.chapter_memory", "chapter", stringutil.FormatFloat32(ch.Number), "why", mem.Blocked))
			}
		}
	}
	if most.Bytes > 0 {
		plan.Memory = &most
	}
	if req.Preview {
		switch {
		case len(plan.Found) != 1:
			plan.block(tx("plan.line.version_fetch.preview_one"))
		case most.Stream:
			plan.block(tx("plan.line.version_fetch.preview_too_big", "key", "download.process.memory_limit"))
		}
	}
}

// upscalerOf is u's upscaler for an estimate (its scale), nil for none.
func upscalerOf(u *Upscale) *library.Upscaler {
	if u == nil {
		return nil
	}
	up := upscaler(*u)
	return &up
}

// planFetchProcessing checks the fetch's processing (resolved into the plan; none when it
// does nothing): its upscaler ready, the download format one it can repack.
func (c *Core) planFetchProcessing(ctx context.Context, plan *VersionFetchPlan, req *Processing) error {
	plan.NoPages = plan.options.Format == libmangal.FormatPDF
	if req == nil {
		return nil
	}
	p, err := c.requestProcessing(ctx, *req)
	if err != nil || !p.Any() {
		return err
	}
	if p.Upscale != nil {
		if _, err := readyUpscaler(*p.Upscale); err != nil {
			return err
		}
	}
	if plan.NoPages {
		return invalid("a PDF's pages can't be read back to be processed: get them as another format, or without processing")
	}
	plan.Processing, plan.ProcessingProfile, plan.NoPages = &p, c.profileName(p.Profile), p.format() == libmangal.FormatPDF
	return nil
}

// currentSource is the manga's current source, false without one.
func currentSource(m storage.Manga) (storage.Source, bool) {
	if i := slices.IndexFunc(m.Sources, func(s storage.Source) bool { return s.Current }); i >= 0 {
		return m.Sources[i], true
	}
	if len(m.Sources) != 0 {
		return m.Sources[0], true
	}
	return storage.Source{}, false
}

// sourceManga is the source's provider and manga (one request).
func (c *Core) sourceManga(ctx context.Context, src storage.Source) (libmangal.ProviderInfo, mangadata.Manga, error) {
	cl, release, err := c.Providers.Hold(ctx, src.Provider)
	if err != nil {
		return libmangal.ProviderInfo{}, nil, err
	}
	defer release()
	pm, found, err := client.Searcher(cl).MangaByID(ctx, src.MangaID)
	switch {
	case err != nil:
		return libmangal.ProviderInfo{}, nil, err
	case !found:
		return libmangal.ProviderInfo{}, nil, fmt.Errorf("no manga %q", src.MangaID)
	}
	return cl.Info(), pm, nil
}

// dropStaging removes the staging folder and the results' volume folders in it (Fill.Staging),
// those left empty: what isn't kept stays there, a trash batch.
func (c *Core) dropStaging(staging string, results ...*client.Result) {
	for _, r := range results {
		if dir := filepath.Dir(r.Down.Path()); dir != staging {
			_ = c.env.FS.Remove(dir)
		}
	}
	_ = c.env.FS.Remove(staging)
}

// keepFetched keeps the downloaded chapters of the plan as versions, in one journaled
// operation; how many.
func (c *Core) keepFetched(ctx context.Context, p VersionFetchPlan, results client.Results) (int, error) {
	var done []*client.Result
	for _, r := range results {
		if r.Succeed() && r.Down.Skipped == "" {
			done = append(done, r)
		}
	}
	if p.Preview && len(done) == 1 {
		if dl, ok := p.downloads[selector.PositionOf(done[0].Chapter)]; ok {
			return 0, c.previewFetched(ctx, p, dl, done[0])
		}
	}
	if p.PreviewID != "" {
		c.FailPreview(p.PreviewID, errors.New("nothing was downloaded"))
	}
	defer c.dropStaging(p.fill.Staging, done...)
	if len(done) == 0 {
		return 0, nil
	}
	sum := Text{"journal.summary.version_fetch", map[string]string{"n": strconv.Itoa(len(done)), "provider": p.From.ID, "manga": strconv.FormatInt(p.library.ID, 10), "title": p.library.Title}}
	// the unprocessed ones are kept as the manga keeps originals
	keep := true
	if p.Processing != nil {
		var err error
		if keep, err = c.keepOriginal(p.library.ID); err != nil {
			return 0, err
		}
		sum.Code = "journal.summary.version_fetch_processed"
	}
	var res OpResult
	kept := 0
	err := c.journaledText(ctx, string(KindVersion), sum.String(), sum, &res, func(j library.Journal) error {
		files := c.files()
		files.Journal = j
		batch := library.NewTrashBatch()
		for i, r := range done {
			dl, ok := p.downloads[selector.PositionOf(r.Chapter)]
			if !ok {
				continue
			}
			v := fetchedVersion(p, r.Chapter)
			if p.Processing != nil {
				number := stringutil.FormatFloat32(dl.Chapter)
				onPage := func(step string, n, total int) {
					report(ctx, progress.Status{Message: fmt.Sprintf("chapter %s (%d/%d): %s", number, i+1, len(done), step), Done: n, Total: total})
				}
				if err := c.processFetched(ctx, files, batch, p, dl, r.Down.Path(), v, onPage, nil); err != nil {
					return fmt.Errorf("chapter %s: %w", number, err)
				}
			}
			if keep {
				if _, err := c.keepAsVersion(ctx, files, p.library, dl, r.Down.Path(), v); err != nil {
					return err
				}
			}
			kept++
		}
		return nil
	})
	if err == nil && kept < len(done) {
		err = fmt.Errorf("%d of %d downloaded chapters matched no library chapter", len(done)-kept, len(done))
	}
	return kept, err
}

// fetchedVersion is the version of the fetched chapter ch: its origin is the provider's
// chapter actually downloaded (not the library's it was matched to), so a mismatch shows.
func fetchedVersion(p VersionFetchPlan, ch mangadata.Chapter) storage.Version {
	if u, ok := ch.(interface{ Unwrap() mangadata.Chapter }); ok {
		ch = u.Unwrap()
	}
	info := ch.Info()
	return storage.Version{Kind: storage.VersionProvider, Provider: p.From.ID, ChapterURL: info.URL,
		MangaID: p.FromManga.ID, MangaTitle: p.FromManga.Title, ChapterTitle: info.Title, Chapter: new(info.Number)}
}

// processFetched repacks the fetched file at path with the plan's processing into a new
// version of the download (v says where it's from), through files (its journal); the file
// itself stays where it is.
func (c *Core) processFetched(ctx context.Context, files library.Files, batch string, p VersionFetchPlan, dl storage.Download, path string, v storage.Version, onPage func(step string, done, total int), made *library.Repacked) error {
	var up *library.Upscaler
	if p.Processing.Upscale != nil {
		var err error
		if up, err = readyUpscaler(*p.Processing.Upscale); err != nil {
			return err
		}
	}
	if err := c.ensureActiveVersion(dl); err != nil {
		return err
	}
	o, _, _ := c.repackOptions(*p.Processing, up, path, p.options.Format.String())
	name := library.VersionName(dl.Chapter, "x"+o.Format.Extension())
	var res library.RepackResult
	var err error
	if made != nil {
		res, err = made.Result, files.KeepRepacked(ctx, batch, p.library.Path(), name, *made)
	} else {
		// the downloaded file's own info: page sizes as they came
		mem := Memory{}
		if info, err := library.ReadChapterInfo(c.env.FS, path); err == nil {
			mem = estimateMemory(info, o, 0).decide(o.Format)
		}
		o.Stream = mem.Stream
		defer freeAfter(mem.Bytes)
		res, err = files.RepackVersion(ctx, batch, path, p.library.Path(), name, o, onPage)
	}
	if errors.Is(err, library.ErrUpscalerMissing) {
		c.upscalerGone(p.Processing.Upscale.Tool)
	}
	if err != nil {
		return err
	}
	v.Download, v.File, v.Steps, v.Format, v.Pages, v.Created = dl.Path, name, res.Steps, o.Format.String(), res.Pages, time.Now()
	if info, err := library.ReadChapterInfo(c.env.FS, filepath.Join(p.library.Path(), library.VersionsDir, name)); err == nil {
		v.Size, v.Info = info.Size, &info
	}
	_, err = c.env.Storage.Library().AddVersion(v)
	return err
}

// keepAsVersion moves the file at path into the manga's .versions/ as a version of the
// download (v says what it is), recording the download's active version first when it
// has none; the move through files (its journal).
func (c *Core) keepAsVersion(ctx context.Context, files library.Files, m storage.Manga, dl storage.Download, path string, v storage.Version) (storage.Version, error) {
	lib := c.env.Storage.Library()
	if err := c.ensureActiveVersion(dl); err != nil {
		return v, err
	}
	name := library.VersionName(dl.Chapter, path)
	if err := files.KeepVersion(ctx, path, m.Path(), name); err != nil {
		return v, err
	}
	kept := filepath.Join(m.Path(), library.VersionsDir, name)
	v.Download, v.File, v.Created, v.Active = dl.Path, name, time.Now(), false
	if format, err := pages.FormatOf(c.env.FS, kept); err == nil {
		v.Format = format.String()
	}
	if info, err := library.ReadChapterInfo(c.env.FS, kept); err == nil {
		v.Size, v.Pages, v.Info = info.Size, info.Pages, &info
	}
	return lib.AddVersion(v)
}

// previewFetched processes the one fetched chapter in memory as the plan's preview: kept
// (KeepPreviewReq), it's the processed version, and the unprocessed one too when the
// manga keeps originals; the downloaded file stays in the staging folder until then.
func (c *Core) previewFetched(ctx context.Context, p VersionFetchPlan, dl storage.Download, r *client.Result) error {
	// as keepFetched: what isn't kept stays in the staging folder, a trash batch
	staging := p.fill.Staging
	release := func() { c.dropStaging(staging, r) }
	fail := func(err error) error {
		release()
		c.FailPreview(p.PreviewID, err)
		return err
	}
	var up *library.Upscaler
	if p.Processing.Upscale != nil {
		var err error
		if up, err = readyUpscaler(*p.Processing.Upscale); err != nil {
			return fail(err)
		}
	}
	path := r.Down.Path()
	number := stringutil.FormatFloat32(dl.Chapter)
	o, _, _ := c.repackOptions(*p.Processing, up, path, p.options.Format.String())
	mem := Memory{}
	if info, err := library.ReadChapterInfo(c.env.FS, path); err == nil {
		mem = estimateMemory(info, o, 0)
	}
	made, err := library.RepackPages(ctx, c.env.FS, path, o, func(step string, done, total int) {
		report(ctx, progress.Status{Message: fmt.Sprintf("chapter %s, preview: %s", number, step), Done: done, Total: total})
	})
	if errors.Is(err, library.ErrUpscalerMissing) {
		c.upscalerGone(p.Processing.Upscale.Tool)
	}
	if err != nil {
		freeAfter(mem.Bytes)
		return fail(fmt.Errorf("chapter %s: %w", number, err))
	}
	keep, err := c.keepOriginal(p.library.ID)
	if err != nil {
		made.Release()
		return fail(err)
	}
	m := p.library
	var lines planTexts
	lines.msgs(tx("plan.line.version_fetch.processed", "chapter", number, "provider", p.From.ID, "steps", strings.Join(made.Result.Steps, ", ")))
	if keep {
		lines.msgs(tx("plan.line.version_fetch.keeps_original"))
	}
	d := RepackDetail{Manga: m.ID, Title: m.Title, Processing: *p.Processing, Inactive: true, KeepOriginal: keep,
		Chapters: []RepackChapterPlan{{Chapter: dl.Chapter, Path: c.rel(dl.Path), Format: p.Format, To: o.Format.String(), Pages: made.Result.Pages,
			PagesAfter: len(made.Pages), Upscale: up != nil, WebP: o.WebP, Spreads: made.Result.Spreads, NoComicInfo: noComicInfo(o.Format), NoPages: o.Format == libmangal.FormatPDF}}}
	if mem.Bytes > 0 {
		d.Memory = &mem
	}
	v := fetchedVersion(p, r.Chapter)
	kp := &previewKeep{kind: KindVersion, summary: Text{"plan.summary.version_keep", map[string]string{"chapter": number, "provider": p.From.ID, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}, lines: lines, detail: d, tables: libraryTables,
		check: func() error {
			if ok, err := c.env.Storage.Library().HasDownload(dl.Path); err != nil || !ok {
				return fmt.Errorf("chapter %s isn't in the library any more", number)
			}
			return nil
		},
		apply: func(ctx context.Context, files library.Files, batch string, made library.Repacked) ([]i18n.Msg, error) {
			if err := c.processFetched(ctx, files, batch, p, dl, path, v, nil, &made); err != nil {
				return nil, fmt.Errorf("chapter %s: %w", number, err)
			}
			if keep {
				if _, err := c.keepAsVersion(ctx, files, m, dl, path, v); err != nil {
					return nil, err
				}
			}
			return []i18n.Msg{tx("plan.line.version_fetch.kept", "chapter", number, "provider", p.From.ID)}, nil
		}}
	return c.readyPreview(p.PreviewID, Preview{Manga: m.ID, Title: m.Title, Chapter: dl.Chapter, Path: dl.Path, memory: mem.Bytes}, made, kp, release)
}
