package core

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// manga is the library manga with the id, a *NotFoundError when there's none.
func (c *Core) manga(id int64) (storage.Manga, error) {
	m, ok, err := c.env.Storage.Library().MangaByID(id)
	if err != nil {
		return m, err
	}
	if !ok {
		return m, &NotFoundError{What: fmt.Sprintf("no manga %d in the library", id)}
	}
	c.statVersions(&m)
	return m, nil
}

// statVersions adds the sizes of m's versions with none recorded from their files.
func (c *Core) statVersions(m *storage.Manga) {
	for _, f := range m.UnsizedVersions {
		if info, err := c.env.FS.Stat(filepath.Join(m.Path(), library.VersionsDir, f)); err == nil {
			m.SizeWithVersions += info.Size()
		}
	}
	m.UnsizedVersions = nil
}

// rel is p relative to the download directory when it's inside it.
func (c *Core) rel(p string) string {
	root := c.env.Root()
	if r, err := filepath.Rel(root, p); err == nil && isInsideRel(r) {
		return r
	}
	return p
}

// isInsideRel is true for a relative path that doesn't leave its directory.
func isInsideRel(rel string) bool {
	return rel != ".." && !filepath.IsAbs(rel) && (len(rel) < 3 || rel[:3] != ".."+string(filepath.Separator))
}

// MergeReq merges the library manga Other into Keep: Other's chapters Keep doesn't have
// move into Keep's folder, the ones both have go to the trash with what's left of Other's
// folder.
type MergeReq struct {
	Keep  int64 `json:"keep"`
	Other int64 `json:"other"`
}

func (MergeReq) Kind() Kind { return KindMerge }

func (r MergeReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	keep, err := c.manga(r.Keep)
	if err != nil {
		return nil, err
	}
	other, err := c.manga(r.Other)
	if err != nil {
		return nil, err
	}
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	mp, err := files.PlanMerge(keep, other)
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("keep %q (%s), merge %q (%s) into it:", mp.Keep.Title, mp.Keep.Path(), mp.Other.Title, mp.Other.Path())}
	for _, m := range mp.Moves {
		lines = append(lines, fmt.Sprintf("  move   %s", filepath.Base(m.From)))
	}
	for _, p := range mp.Trashed {
		lines = append(lines, fmt.Sprintf("  trash  %s (already in %q)", filepath.Base(p), mp.Keep.Title))
	}
	sum := Text{"plan.summary.merge", map[string]string{"other": strconv.FormatInt(mp.Other.ID, 10), "other_title": mp.Other.Title, "keep": strconv.FormatInt(mp.Keep.ID, 10), "keep_title": mp.Keep.Title}}
	summary := sum.String()
	if c.marked(mp.Keep) != nil {
		lines = append(lines, markerLine(mp.Keep))
	}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Detail: mp},
		tables: libraryTables,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "merge", summary, res, func(j library.Journal) error {
				files.Journal = j
				if err := files.ApplyMergeContext(ctx, mp); err != nil {
					return err
				}
				// other's sources and ids are keep's now
				kept, err := c.manga(mp.Keep.ID)
				if err != nil {
					return err
				}
				return c.syncMarker(j, c.marked(kept))
			})
		},
	}, nil
}

// ForgetReq forgets library mangas (their folders are gone, or they've no chapters), their
// files aren't touched. The journal calls it "remove".
type ForgetReq struct {
	Mangas []int64 `json:"mangas"`
}

func (ForgetReq) Kind() Kind { return KindForget }

func (r ForgetReq) plan(_ context.Context, c *Core) (*prepared, error) {
	if len(r.Mangas) == 0 {
		return nil, invalid("no mangas to forget")
	}
	var mangas []storage.Manga
	var lines []string
	for _, id := range r.Mangas {
		m, err := c.manga(id)
		if err != nil {
			return nil, err
		}
		mangas = append(mangas, m)
		lines = append(lines, fmt.Sprintf("forget library manga %s %s (%s), its files aren't touched", m.Ref(), m.Title, m.Path()))
	}
	return &prepared{
		plan:   Plan{Summary: forgetSummary(mangas).String(), SummaryCode: forgetSummary(mangas).Code, SummaryArgs: forgetSummary(mangas).Args, Lines: lines, Detail: mangas},
		tables: libraryTables,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.forget(ctx, mangas, res)
		},
	}, nil
}

func forgetSummary(mangas []storage.Manga) Text {
	if len(mangas) == 1 {
		return Text{"plan.summary.forget_one", map[string]string{"manga": strconv.FormatInt(mangas[0].ID, 10), "title": mangas[0].Title}}
	}
	return Text{"plan.summary.forget", map[string]string{"n": strconv.Itoa(len(mangas))}}
}

func (c *Core) forget(ctx context.Context, mangas []storage.Manga, res *OpResult) error {
	ids := make([]int64, len(mangas))
	for i, m := range mangas {
		ids[i] = m.ID
	}
	return c.journaled(ctx, "remove", forgetSummary(mangas).String(), res, func(library.Journal) error {
		return c.env.Storage.Library().RemoveMangas(ids...)
	})
}

// DeleteReq deletes a library manga, or only one of its chapters (Chapter: the download's
// path, file name or chapter number): the files go to the trash, the rows go. A manga
// whose folder is gone is only forgotten. A chapter with other versions keeps its row:
// one of them takes its file's place (Version, else the most recently made), unless
// AllVersions deletes them too.
type DeleteReq struct {
	Manga       int64  `json:"manga"`
	Chapter     string `json:"chapter,omitempty"`
	Version     int64  `json:"version,omitempty"`
	AllVersions bool   `json:"all_versions,omitempty"`
}

func (DeleteReq) Kind() Kind { return KindDelete }

// DeletePlan is what a delete does.
type DeletePlan struct {
	Manga storage.Manga
	// Download is the chapter deleted, nil for the whole manga.
	Download *storage.Download
	// Missing is a manga whose folder is gone: it's only forgotten.
	Missing bool
	// Chapters are the manga's.
	Chapters int
	// Versions are the chapter's other versions (not in use), every chapter's for a whole
	// manga (deleted with it). TakesOver is the one that becomes the chapter's file, nil
	// for none (AllVersions: they're deleted too); Picked when the request named it.
	Versions    []storage.Version
	TakesOver   *storage.Version
	Picked      bool
	AllVersions bool
}

// ChapterTitle is the chapter's "number - title".
func ChapterTitle(dl storage.Download) string {
	title := stringutil.FormatFloat32(dl.Chapter)
	if dl.ChapterTitle != "" {
		title += " - " + dl.ChapterTitle
	}
	return title
}

func (r DeleteReq) plan(_ context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	files, err := c.existingFiles()
	if err != nil {
		return nil, err
	}
	lib := c.env.Storage.Library()
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		return nil, err
	}
	dp := DeletePlan{Manga: m, Chapters: len(downloads)}
	if r.Chapter != "" {
		dl, err := findDownload(downloads, r.Chapter, m.Path(), files.Root)
		if err != nil {
			return nil, err
		}
		dp.Download = &dl
		list, err := lib.DownloadVersions(dl.Path)
		if err != nil {
			return nil, err
		}
		dp.Versions = slices.DeleteFunc(slices.Clone(list), func(v storage.Version) bool { return v.Active })
		dp.AllVersions = r.AllVersions
		switch {
		case r.Version != 0 && r.AllVersions:
			return nil, invalid("pick the version that takes over, or delete them all, not both")
		case len(dp.Versions) != 0 && !r.AllVersions:
			return c.planTakeover(r, m, dl, activeVersion(dl, list), dp)
		case r.Version != 0:
			return nil, &NotFoundError{What: fmt.Sprintf("chapter %s has no other version %d", stringutil.FormatFloat32(dl.Chapter), r.Version)}
		}
		title := ChapterTitle(dl)
		sum := Text{"plan.summary.delete_chapter", map[string]string{"chapter": title, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
		summary := sum.String()
		lines := []string{trashLine(c, dl)}
		if n := len(dp.Versions); n != 0 {
			lines = append(lines, fmt.Sprintf("trash its %s in %s/", stringutil.Quantify(n, "other version", "other versions"), library.VersionsDir))
		}
		lines = append(lines, fmt.Sprintf("forget chapter %s of %d %q", title, m.ID, m.Title))
		return &prepared{
			plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Detail: dp},
			tables: libraryTables,
			apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
				return c.journaled(ctx, "delete", summary, res, func(j library.Journal) error {
					files.Journal = j
					return files.DeleteDownloadContext(ctx, m, dl)
				})
			},
		}, nil
	}
	exists, err := afero.DirExists(c.env.FS, m.Path())
	if err != nil {
		return nil, err
	}
	if !exists {
		dp.Missing = true
		lines := []string{fmt.Sprintf("its folder %s is gone: forget library manga %s %s", m.Path(), m.Ref(), m.Title)}
		return &prepared{
			plan:   Plan{Summary: forgetSummary([]storage.Manga{m}).String(), SummaryCode: forgetSummary([]storage.Manga{m}).Code, SummaryArgs: forgetSummary([]storage.Manga{m}).Args, Lines: lines, Detail: dp},
			tables: libraryTables,
			apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
				return c.forget(ctx, []storage.Manga{m}, res)
			},
		}, nil
	}
	var lines []string
	if m.Dir == "" {
		for _, dl := range downloads {
			lines = append(lines, "trash "+c.rel(dl.Path))
		}
	} else {
		lines = append(lines, fmt.Sprintf("trash %s (%s)", c.rel(m.Path()), stringutil.Quantify(len(downloads), "chapter", "chapters")))
	}
	all, err := lib.Versions(m.ID)
	if err != nil {
		return nil, err
	}
	dp.Versions = slices.DeleteFunc(all, func(v storage.Version) bool { return v.Active })
	if n := len(dp.Versions); n != 0 {
		lines = append(lines, fmt.Sprintf("trash the chapters' %s in %s/", stringutil.Quantify(n, "other version", "other versions"), library.VersionsDir))
	}
	lines = append(lines, fmt.Sprintf("forget library manga %s %q", m.Ref(), m.Title))
	sum := Text{"plan.summary.delete", map[string]string{"manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Detail: dp},
		tables: libraryTables,
		apply: func(ctx context.Context, _ ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "delete", summary, res, func(j library.Journal) error {
				files.Journal = j
				return files.DeleteMangaContext(ctx, m)
			})
		},
	}, nil
}

// planTakeover deletes the chapter's file in use, one of its other versions taking its
// place as "use this version" does; the chapter stays.
func (c *Core) planTakeover(r DeleteReq, m storage.Manga, dl storage.Download, active storage.Version, dp DeletePlan) (*prepared, error) {
	number := stringutil.FormatFloat32(dl.Chapter)
	v, why := newestVersion(c.env.FS, m, dp.Versions), "the most recently made of its versions"
	if r.Version != 0 {
		i := slices.IndexFunc(dp.Versions, func(v storage.Version) bool { return v.ID == r.Version })
		if i < 0 {
			return nil, &NotFoundError{What: fmt.Sprintf("chapter %s has no other version %d", number, r.Version)}
		}
		v, why, dp.Picked = dp.Versions[i], "picked", true
	}
	dp.TakesOver = &v
	from := library.VersionPath(m.Path(), v)
	target := library.VersionTarget(dl.Path, v.File)
	var blocked planTexts
	if exists, err := afero.Exists(c.env.FS, from); err != nil {
		return nil, err
	} else if !exists {
		blocked.add("plan.blocked.version_gone_pick", map[string]string{"file": library.VersionsDir + "/" + v.File})
	}
	if target != dl.Path {
		if exists, err := afero.Exists(c.env.FS, target); err != nil {
			return nil, err
		} else if exists {
			blocked.add("plan.blocked.file_exists", map[string]string{"path": c.rel(target)})
		}
	}
	sum := Text{"plan.summary.delete_chapter_version", map[string]string{"chapter": ChapterTitle(dl), "manga": strconv.FormatInt(m.ID, 10), "title": m.Title, "version": strconv.FormatInt(v.ID, 10)}}
	if !dl.Gone.IsZero() {
		sum.Code = "plan.summary.gone_version_takes_over"
	}
	summary := sum.String()
	lines := []string{
		trashLine(c, dl) + fmt.Sprintf(" (%s)", VersionLabel(active)),
		fmt.Sprintf("chapter %s: %s/%s (%s) takes its place as %s: %s", number, library.VersionsDir, v.File, VersionLabel(v), c.rel(target), why),
	}
	if n := len(dp.Versions) - 1; n != 0 {
		lines = append(lines, fmt.Sprintf("  its %s stay", stringutil.Quantify(n, "other version", "other versions")))
	}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Blocked: blocked.en, BlockedCodes: blocked.codes, Detail: dp},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, "delete", summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if err := files.ReplaceWithVersion(ctx, dl.Path, from, target); err != nil {
					return err
				}
				if err := c.env.Storage.Library().SwitchVersion(library.VersionSwitchOf(c.env.FS, active, v, "", target)); err != nil {
					return err
				}
				opts.line(res, fmt.Sprintf("chapter %s is its %s now", number, VersionLabel(v)), false)
				return nil
			})
		},
	}, nil
}

// trashLine is the plan's line of the chapter's file: to the trash, or gone already.
func trashLine(c *Core, dl storage.Download) string {
	if !dl.Gone.IsZero() {
		return fmt.Sprintf("its file %s is gone", c.rel(dl.Path))
	}
	return "trash " + c.rel(dl.Path)
}

// newestVersion is the most recently made of versions (not empty) whose file is there,
// else the most recently made.
func newestVersion(fsys afero.Fs, m storage.Manga, versions []storage.Version) storage.Version {
	sorted := slices.SortedStableFunc(slices.Values(versions), func(a, b storage.Version) int { return b.Created.Compare(a.Created) })
	for _, v := range sorted {
		if ok, _ := afero.Exists(fsys, library.VersionPath(m.Path(), v)); ok {
			return v
		}
	}
	return sorted[0]
}

// findDownload is the download whose path (absolute, or relative to the manga's folder
// or the download directory), file name or chapter number is chapter.
func findDownload(downloads []storage.Download, chapter, dir, root string) (storage.Download, error) {
	var found []storage.Download
	for _, dl := range downloads {
		if dl.Path == chapter || filepath.Join(dir, chapter) == dl.Path || filepath.Join(root, chapter) == dl.Path {
			return dl, nil
		}
		if filepath.Base(dl.Path) == chapter || stringutil.FormatFloat32(dl.Chapter) == chapter {
			found = append(found, dl)
		}
	}
	switch len(found) {
	case 0:
		return storage.Download{}, &NotFoundError{What: fmt.Sprintf("no chapter %q downloaded", chapter)}
	case 1:
		return found[0], nil
	}
	return storage.Download{}, invalid("chapter %s is %d files, give its path in the manga's folder", chapter, len(found))
}

// EmptyTrashReq deletes what's in the trash for good: it can't be undone, nor can the
// operations that put files there after it.
type EmptyTrashReq struct{}

func (EmptyTrashReq) Kind() Kind { return KindEmptyTrash }

// EmptyTrashPlan is what's in the trash and the operations whose undo needs it.
type EmptyTrashPlan struct {
	Batches []library.TrashBatch
	Files   int
	Size    int64
	Blocked []storage.Op
}

// BlockedLines are "these operations can't be undone after it:" and the operations, none
// when there are none.
func (p EmptyTrashPlan) BlockedLines() []string {
	if len(p.Blocked) == 0 {
		return nil
	}
	lines := []string{"these operations can't be undone after it:"}
	for _, op := range p.Blocked {
		lines = append(lines, fmt.Sprintf("  %d  %s  %s  %s", op.ID, op.Started.Local().Format(time.DateTime), op.Kind, op.Summary))
	}
	return lines
}

func (EmptyTrashReq) plan(_ context.Context, c *Core) (*prepared, error) {
	root := c.env.Root()
	batches, err := library.Trash(c.env.FS, root)
	if err != nil {
		return nil, err
	}
	tp := EmptyTrashPlan{Batches: batches}
	for _, b := range batches {
		tp.Files += b.Files
		tp.Size += b.Size
	}
	if len(batches) == 0 {
		return &prepared{plan: Plan{Lines: []string{"the trash is empty"}, Nothing: true, Detail: tp}, tables: journalTables}, nil
	}
	if tp.Blocked, err = c.undoer().NeedTrash(root); err != nil {
		return nil, err
	}
	lines := append(tp.BlockedLines(), fmt.Sprintf("delete %s (%s) in the trash for good", stringutil.Quantify(tp.Files, "file", "files"), stringutil.HumanSize(tp.Size)))
	return &prepared{
		plan:   Plan{Summary: i18n.T("plan.summary.empty_trash", nil), SummaryCode: "plan.summary.empty_trash", Lines: lines, Irreversible: true, Detail: tp},
		tables: journalTables,
		apply: func(_ context.Context, _ ApplyOpts, res *OpResult) error {
			snapshot, err := c.ops.Snapshot("empty-trash")
			if err != nil {
				return err
			}
			res.Snapshot = snapshot
			return library.EmptyTrash(c.env.FS, root)
		},
	}, nil
}

// HistoryClearReq forgets the chapters read: all, the provider's or its manga's.
type HistoryClearReq struct {
	Provider string `json:"provider,omitempty"`
	MangaID  string `json:"manga_id,omitempty"`
}

func (HistoryClearReq) Kind() Kind { return KindHistoryClear }

func (r HistoryClearReq) plan(_ context.Context, c *Core) (*prepared, error) {
	if r.MangaID != "" && r.Provider == "" {
		return nil, invalid("a manga id needs its provider")
	}
	// every user's: clearing is the admin's, for the whole server
	history := c.env.Storage.History().Everyone()
	reads, err := history.List(r.Provider, r.MangaID)
	if err != nil {
		return nil, err
	}
	if len(reads) == 0 {
		return &prepared{plan: Plan{Lines: []string{"no history"}, Nothing: true}, tables: readTables}, nil
	}
	sum := Text{"plan.summary.history_clear", nil}
	switch {
	case r.MangaID != "":
		sum = Text{"plan.summary.history_clear_manga", map[string]string{"provider": r.Provider, "id": r.MangaID}}
	case r.Provider != "":
		sum = Text{"plan.summary.history_clear_provider", map[string]string{"provider": r.Provider}}
	}
	summary := sum.String()
	lines := []string{fmt.Sprintf("forget %s", stringutil.Quantify(len(reads), "read chapter", "read chapters"))}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines, Detail: reads},
		tables: readTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			var n int64
			err := c.journaled(ctx, "history-clear", summary, res, func(library.Journal) error {
				var err error
				n, err = history.Clear(r.Provider, r.MangaID)
				return err
			})
			if err == nil {
				res.Detail = n
				opts.line(res, "forgot "+stringutil.Quantify(int(n), "read chapter", "read chapters"), false)
			}
			return err
		},
	}, nil
}
