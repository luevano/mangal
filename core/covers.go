package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// The cover sources that aren't a provider or a metadata site.
const (
	// CoverCustom is an uploaded cover.
	CoverCustom = "custom"
	// CoverFile is a cover.jpg found in the folder that no source gave.
	CoverFile = "file"
)

// MaxCoverUpload is the largest cover uploaded, as the largest a download takes.
const MaxCoverUpload = 20 << 20

// KindCover is making one of a library manga's covers its cover.jpg.
const KindCover Kind = "cover"

// Covers are the covers of the library mangas: every one they had is kept in their
// folder's .covers/ (library.CoversDir), cover.jpg is a copy of the active one (MANGA-124).
type Covers interface {
	// List is the manga's covers, newest first, and its precedence.
	List(ctx context.Context, manga int64) (CoverList, error)
	// Image is a cover's bytes.
	Image(ctx context.Context, manga, cover int64) ([]byte, error)
	// Fetch gets the cover of each of the manga's sources (its providers, its metadata
	// sites) and keeps the new ones; one becomes active by the manga's precedence.
	Fetch(ctx context.Context, manga int64) (CoverFetch, error)
	// Add keeps an uploaded cover (custom), not made active. The same bytes again are the
	// cover they already are.
	Add(ctx context.Context, manga int64, data []byte) (storage.Cover, error)
	// SetPrecedence sets the manga's own precedence (config.ParseCoverPrecedence, "" for
	// download.manga.cover_precedence).
	SetPrecedence(ctx context.Context, manga int64, precedence string) (CoverList, error)
}

// CoverList is a library manga's covers.
type CoverList struct {
	Manga  int64           `json:"manga"`
	Covers []storage.Cover `json:"covers"`
	// Precedence is the manga's own, "" when it follows Default (the setting).
	Precedence string `json:"precedence,omitempty"`
	Default    string `json:"default"`
}

// CoverFetch is what a Fetch did.
type CoverFetch struct {
	// Added are the new covers.
	Added []storage.Cover `json:"added,omitempty"`
	// Active is the cover made active, 0 when it stayed.
	Active   int64    `json:"active,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

type localCovers struct{ core *Core }

func (l localCovers) List(_ context.Context, manga int64) (CoverList, error) {
	c := l.core
	if _, err := c.manga(manga); err != nil {
		return CoverList{}, err
	}
	lib := c.env.Storage.Library()
	list, err := lib.Covers(manga)
	if err != nil {
		return CoverList{}, err
	}
	own, err := lib.CoverPrecedence(manga)
	if err != nil {
		return CoverList{}, err
	}
	return CoverList{Manga: manga, Covers: list, Precedence: own, Default: config.Download.Manga.CoverPrecedence.Get()}, nil
}

func (l localCovers) Image(_ context.Context, manga, cover int64) ([]byte, error) {
	m, cv, err := l.core.cover(manga, cover)
	if err != nil {
		return nil, err
	}
	data, err := afero.ReadFile(l.core.env.FS, coverPath(m, cv))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &NotFoundError{What: fmt.Sprintf("cover %s of %q is gone from its folder", cv.File, m.Title)}
	}
	return data, err
}

func (l localCovers) Fetch(ctx context.Context, manga int64) (CoverFetch, error) {
	m, err := l.core.manga(manga)
	if err != nil {
		return CoverFetch{}, err
	}
	return l.core.markedCollect(ctx, m)
}

func (l localCovers) Add(ctx context.Context, manga int64, data []byte) (storage.Cover, error) {
	c := l.core
	m, err := c.manga(manga)
	if err != nil {
		return storage.Cover{}, err
	}
	if len(data) > MaxCoverUpload {
		return storage.Cover{}, invalid("the cover is bigger than %d MB", MaxCoverUpload>>20)
	}
	img, err := library.ReadCoverImage(data)
	if err == nil && img.Width == 0 {
		err = errors.New("not a JPEG, PNG, GIF or WebP image")
	}
	if err != nil {
		return storage.Cover{}, invalid("the cover: %s", err)
	}
	if err := c.mangaFolder(m); err != nil {
		return storage.Cover{}, err
	}
	done, err := c.markCovers(ctx)
	if err != nil {
		return storage.Cover{}, err
	}
	defer done()
	if _, err := c.collectCovers(ctx, m, false); err != nil {
		return storage.Cover{}, err
	}
	list, err := c.env.Storage.Library().Covers(m.ID)
	if err != nil {
		return storage.Cover{}, err
	}
	if i := slices.IndexFunc(list, func(cv storage.Cover) bool { return cv.Hash == img.Hash }); i >= 0 {
		return list[i], nil
	}
	return c.keepCover(m, CoverCustom, data, img, time.Now())
}

func (l localCovers) SetPrecedence(ctx context.Context, manga int64, precedence string) (CoverList, error) {
	p, err := config.ParseCoverPrecedence(precedence)
	if err != nil {
		return CoverList{}, invalid("%s", err)
	}
	if _, err := l.core.manga(manga); err != nil {
		return CoverList{}, err
	}
	if err := l.core.env.Storage.Library().SetCoverPrecedence(manga, p); err != nil {
		return CoverList{}, err
	}
	return l.List(ctx, manga)
}

// cover is the library manga and its cover with the id.
func (c *Core) cover(manga, id int64) (storage.Manga, storage.Cover, error) {
	m, err := c.manga(manga)
	if err != nil {
		return m, storage.Cover{}, err
	}
	list, err := c.env.Storage.Library().Covers(manga)
	if err != nil {
		return m, storage.Cover{}, err
	}
	i := slices.IndexFunc(list, func(cv storage.Cover) bool { return cv.ID == id })
	if i < 0 {
		return m, storage.Cover{}, &NotFoundError{What: fmt.Sprintf("%q has no cover %d", m.Title, id)}
	}
	return m, list[i], nil
}

func coverPath(m storage.Manga, cv storage.Cover) string {
	return filepath.Join(m.Path(), library.CoversDir, cv.File)
}

// mangaFolder is nil when the manga has a folder that exists.
func (c *Core) mangaFolder(m storage.Manga) error {
	if m.Dir == "" {
		return invalid("%q has no folder", m.Title)
	}
	if err := existingDir(c.env.FS, m.Path()); err != nil {
		return invalid("%q: %s", m.Title, err)
	}
	return nil
}

// markCovers marks covers being written as a download marks a chapter: it waits while a
// library operation runs (unless ctx holds the library), which waits for it in turn.
func (c *Core) markCovers(ctx context.Context) (func(), error) {
	done, err := client.LockChapter(ctx, c.env.Storage.Watches(), "covers", nil)
	if err != nil {
		return nil, fmt.Errorf("wait for the library: %w", err)
	}
	return done, nil
}

// keepCover writes a cover into the manga's .covers/ and records it.
func (c *Core) keepCover(m storage.Manga, source string, data []byte, img library.CoverImage, added time.Time) (storage.Cover, error) {
	name := library.CoverName(source, img.Hash)
	if err := c.files().AddCover(m.Path(), name, data); err != nil {
		return storage.Cover{}, err
	}
	return c.env.Storage.Library().AddCover(storage.Cover{Manga: m.ID, Source: source, File: name, Hash: img.Hash, PHash: img.PHash,
		Size: img.Size, Width: img.Width, Height: img.Height, Added: added})
}

// collectCovers records the manga's covers: the files of its .covers/ and its cover.jpg
// not recorded yet and, with fetch, each source's cover the manga doesn't have (the same
// art re-encoded is the one it has, library.SameCover). When fetched ones are new, one
// becomes active by the manga's precedence. Nothing is ever removed. The caller marks
// the covers being written (markCovers) or holds the library.
func (c *Core) collectCovers(ctx context.Context, m storage.Manga, fetch bool) (CoverFetch, error) {
	var res CoverFetch
	if err := c.mangaFolder(m); err != nil {
		return res, err
	}
	lib := c.env.Storage.Library()
	list, err := lib.Covers(m.ID)
	if err != nil {
		return res, err
	}
	had := len(list)
	// files in .covers/ the database doesn't have (an undo restored an older one)
	dir := filepath.Join(m.Path(), library.CoversDir)
	entries, err := afero.ReadDir(c.env.FS, dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	for _, e := range entries {
		name := e.Name()
		if !e.Mode().IsRegular() || strings.HasPrefix(name, ".") || slices.ContainsFunc(list, func(cv storage.Cover) bool { return cv.File == name }) {
			continue
		}
		data, err := afero.ReadFile(c.env.FS, filepath.Join(dir, name))
		if err != nil {
			return res, err
		}
		img, err := library.ReadCoverImage(data)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %s", name, err))
			continue
		}
		source := cmp.Or(library.CoverSource(name), CoverFile)
		cv, err := lib.AddCover(storage.Cover{Manga: m.ID, Source: source, File: name, Hash: img.Hash, PHash: img.PHash,
			Size: img.Size, Width: img.Width, Height: img.Height, Added: e.ModTime()})
		if err != nil {
			return res, err
		}
		list = append(list, cv)
	}
	var fetched []storage.Cover
	if fetch {
		for _, f := range c.sourceCovers(ctx, m, &res) {
			img, err := library.ReadCoverImage(f.data)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s cover: %s", f.source, err))
				continue
			}
			if slices.ContainsFunc(list, func(cv storage.Cover) bool { return cv.Hash == img.Hash || library.SameCover(cv.PHash, img.PHash) }) {
				continue
			}
			cv, err := c.keepCover(m, f.source, f.data, img, time.Now())
			if err != nil {
				return res, err
			}
			list = append([]storage.Cover{cv}, list...)
			fetched = append(fetched, cv)
		}
		res.Added = fetched
	}
	active, err := c.activeCover(m, &list)
	if err != nil {
		return res, err
	}
	if len(fetched) == 0 {
		return res, nil
	}
	own, err := lib.CoverPrecedence(m.ID)
	if err != nil {
		return res, err
	}
	target, ok := pickCover(list, fetched, cmp.Or(own, config.Download.Manga.CoverPrecedence.Get()), had > 0, m)
	if !ok || target.ID == active {
		return res, nil
	}
	data, err := afero.ReadFile(c.env.FS, coverPath(m, target))
	if err != nil {
		return res, err
	}
	if err := c.files().SetCover(ctx, m.Path(), data); err != nil {
		return res, err
	}
	if err := lib.SetActiveCover(m.ID, target.ID); err != nil {
		return res, err
	}
	res.Active = target.ID
	log.Info("cover of %q is now its %s cover %s", m.Title, target.Source, target.File)
	return res, nil
}

// markedCollect is collectCovers with fetch, the covers marked as being written.
func (c *Core) markedCollect(ctx context.Context, m storage.Manga) (CoverFetch, error) {
	if err := c.mangaFolder(m); err != nil {
		return CoverFetch{}, err
	}
	done, err := c.markCovers(ctx)
	if err != nil {
		return CoverFetch{}, err
	}
	defer done()
	return c.collectCovers(ctx, m, true)
}

// activeCover finds which cover cover.jpg is (keeping a cover.jpg no cover is) and records
// it as the active one; 0 without a cover.jpg.
func (c *Core) activeCover(m storage.Manga, list *[]storage.Cover) (int64, error) {
	lib := c.env.Storage.Library()
	var active int64
	data, err := afero.ReadFile(c.env.FS, filepath.Join(m.Path(), lmmeta.FilenameCoverJPG))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return 0, err
	default:
		img, err := library.ReadCoverImage(data)
		if err != nil {
			log.Warn("cover.jpg of %q: %s", m.Title, err)
			break
		}
		if i := slices.IndexFunc(*list, func(cv storage.Cover) bool { return cv.Hash == img.Hash }); i >= 0 {
			active = (*list)[i].ID
			break
		}
		cv, err := c.keepCover(m, CoverFile, data, img, time.Now())
		if err != nil {
			return 0, err
		}
		*list = append([]storage.Cover{cv}, *list...)
		active = cv.ID
	}
	was := slices.IndexFunc(*list, func(cv storage.Cover) bool { return cv.Active })
	if (was < 0 && active == 0) || (was >= 0 && (*list)[was].ID == active) {
		return active, nil
	}
	for i := range *list {
		(*list)[i].Active = (*list)[i].ID == active
	}
	return active, lib.SetActiveCover(m.ID, active)
}

// pickCover is the cover the precedence makes active after a fetch added some: pinned
// none, newest the first fetched (not on the manga's first fetch: everything is new
// then), a source order the newest of the first source that has one.
func pickCover(list, fetched []storage.Cover, precedence string, had bool, m storage.Manga) (storage.Cover, bool) {
	switch precedence {
	case config.CoverPinned, "":
		return storage.Cover{}, false
	case config.CoverNewest:
		if !had {
			return storage.Cover{}, false
		}
		return fetched[0], true
	}
	for item := range strings.SplitSeq(precedence, ",") {
		item = strings.TrimSpace(item)
		// list is newest first
		for _, cv := range list {
			if coverFrom(cv.Source, item, m) {
				return cv, true
			}
		}
	}
	return storage.Cover{}, false
}

// coverFrom is true when the cover source is the source order's item: a provider id, a
// metadata site's code or name, custom, file, or "provider" for any of the manga's.
func coverFrom(source, item string, m storage.Manga) bool {
	if strings.EqualFold(source, item) || strings.EqualFold(library.SourceName(lmmeta.IDCode(source)), item) {
		return true
	}
	return item == config.CoverAnyProvider && slices.ContainsFunc(m.Sources, func(s storage.Source) bool { return s.Provider == source })
}

type fetchedCover struct {
	source string
	data   []byte
}

// sourceCovers are the covers of the manga's sources: each provider's own (not its
// metadata's), then each metadata site it's linked to. What fails is a warning.
func (c *Core) sourceCovers(ctx context.Context, m storage.Manga, res *CoverFetch) []fetchedCover {
	var out []fetchedCover
	warn := func(format string, a ...any) { res.Warnings = append(res.Warnings, fmt.Sprintf(format, a...)) }
	for _, src := range m.Sources {
		if ctx.Err() != nil {
			return out
		}
		if !src.Gone.IsZero() {
			continue
		}
		data, err := c.providerCover(ctx, src)
		switch {
		case err != nil:
			warn("%s cover: %s", src.Provider, err)
		case data != nil:
			out = append(out, fetchedCover{src.Provider, data})
		}
	}
	linker, err := c.linker(ctx)
	if err != nil {
		warn("metadata covers: %s", err)
		return out
	}
	info, err := linker.LinkInfo(m)
	if err != nil {
		warn("metadata covers: %s", err)
		return out
	}
	links := info.Current()
	for _, code := range library.LinkSources {
		id := links[code]
		if id == "" || ctx.Err() != nil {
			continue
		}
		meta, err := c.env.Metadata(ctx, []lmmeta.ID{MetadataIDOf(string(code), id)})
		if err != nil {
			warn("%s cover: %s", library.SourceName(code), err)
			continue
		}
		if meta == nil || meta.Cover() == "" {
			continue
		}
		data, err := c.env.Cover(ctx, meta.Cover())
		if err != nil {
			warn("%s cover: %s", library.SourceName(code), err)
			continue
		}
		out = append(out, fetchedCover{string(code), data})
	}
	return out
}

// providerCover is the provider's own cover of its manga, nil when it has none (or the
// provider isn't installed).
func (c *Core) providerCover(ctx context.Context, src storage.Source) ([]byte, error) {
	cl, release, err := c.Providers.Hold(ctx, src.Provider)
	if errors.Is(err, client.ErrProviderNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer release()
	pm, found, err := client.Searcher(cl).MangaByID(ctx, src.MangaID)
	switch {
	case errors.Is(err, libmangal.ErrMangaByIDUnsupported) || err == nil && !found:
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("get manga %q: %w", src.MangaID, err)
	case pm.Info().Cover == "":
		return nil, nil
	}
	// with a cover of its own the download's cover is it, never the metadata's
	return cl.MangaCoverContext(ctx, pm)
}

// CollectCovers is a Fetch after a download, a refresh or a rewrite: only with
// download.manga.cover on, the problems logged.
func (c *Core) CollectCovers(ctx context.Context, manga int64) {
	if !config.Download.Manga.Cover.Get() || ctx.Err() != nil {
		return
	}
	m, err := c.manga(manga)
	if err != nil {
		log.Warn("covers: %s", err)
		return
	}
	res, err := c.markedCollect(ctx, m)
	if err != nil {
		log.Warn("covers of %q: %s", m.Title, err)
		return
	}
	for _, w := range res.Warnings {
		log.Warn("covers of %q: %s", m.Title, w)
	}
}

// collectAfterDownload is client.App.Downloaded: the covers of the library manga a
// provider's manga was downloaded into.
func collectAfterDownload(ctx context.Context, provider, mangaID string) {
	if !config.Download.Manga.Cover.Get() {
		return
	}
	c, err := Default()
	if err != nil {
		log.Warn("covers: %s", err)
		return
	}
	m, ok, err := c.Library.MangaBySource(ctx, provider, mangaID)
	if err != nil || !ok {
		return
	}
	c.CollectCovers(ctx, m.ID)
}

// UseCoverReq makes one of a library manga's covers its cover.jpg: the one it had stays in
// .covers/ (kept there first if no cover is it), the old cover.jpg goes to the trash.
type UseCoverReq struct {
	Manga int64 `json:"manga"`
	Cover int64 `json:"cover"`
}

func (UseCoverReq) Kind() Kind { return KindCover }

func (r UseCoverReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, cv, err := c.cover(r.Manga, r.Cover)
	if err != nil {
		return nil, err
	}
	if err := c.mangaFolder(m); err != nil {
		return nil, err
	}
	data, err := afero.ReadFile(c.env.FS, coverPath(m, cv))
	if err != nil {
		return nil, fmt.Errorf("cover %s: %w", cv.File, err)
	}
	img, err := library.ReadCoverImage(data)
	if err != nil {
		return nil, fmt.Errorf("cover %s: %w", cv.File, err)
	}
	summary := fmt.Sprintf("use the %s cover of %d %q", cv.Source, m.ID, m.Title)
	cur, err := afero.ReadFile(c.env.FS, filepath.Join(m.Path(), lmmeta.FilenameCoverJPG))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var curImg library.CoverImage
	if cur != nil {
		if curImg, err = library.ReadCoverImage(cur); err != nil {
			curImg = library.CoverImage{}
		}
	}
	if curImg.Hash == img.Hash {
		return &prepared{plan: Plan{Summary: summary, Lines: []string{fmt.Sprintf("%s is already the cover of %q", cv.File, m.Title)}, Nothing: true}, tables: libraryTables}, nil
	}
	lines := []string{fmt.Sprintf("%s: %s/%s (%s, added %s) becomes its %s", m.Title, library.CoversDir, cv.File, cv.Source, cv.Added.Format(time.DateOnly), lmmeta.FilenameCoverJPG)}
	if cur != nil {
		lines = append(lines, fmt.Sprintf("  the %s it has now goes to the trash, a copy stays in %s/", lmmeta.FilenameCoverJPG, library.CoversDir))
	}
	return &prepared{
		plan:   Plan{Summary: summary, Lines: lines},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			// a cover.jpg no cover is yet is kept first
			if _, err := c.collectCovers(ctx, m, false); err != nil {
				return err
			}
			return c.journaled(ctx, string(KindCover), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if err := files.SetCover(ctx, m.Path(), data); err != nil {
					return err
				}
				if err := c.env.Storage.Library().SetActiveCover(m.ID, cv.ID); err != nil {
					return err
				}
				opts.line(res, fmt.Sprintf("%s is the cover of %s", cv.File, c.rel(m.Path())), false)
				return nil
			})
		},
	}, nil
}
