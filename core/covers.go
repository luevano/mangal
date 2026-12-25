package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// The cover sources that aren't a provider or a metadata site.
const (
	// CoverCustom is an uploaded cover.
	CoverCustom = "custom"
	// CoverFile is a cover file found in the folder that no source gave.
	CoverFile = "file"
	// CoverPage is an image uploaded to be a page (RepackInsert), never made the cover on
	// its own.
	CoverPage = "page"
)

// MaxCoverUpload is the largest cover uploaded, as the largest a download takes.
const MaxCoverUpload = 20 << 20

// KindCover is making one of a library manga's covers its cover file.
const KindCover Kind = "cover"

// KindCoverDelete is moving some of a library manga's covers to the trash.
const KindCoverDelete Kind = "cover-delete"

// Covers are the covers of the library mangas: the active one is their folder's cover file
// (library.CoverFiles), every other one they had is kept in its .covers/ (library.CoversDir).
// A cover moves between them, never copied (MANGA-124).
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
	Add(ctx context.Context, manga int64, data []byte, as CoverUpload) (storage.Cover, error)
	// AddFrom keeps the cover (or the picked covers) of another manga, a metadata site's or a
	// provider's, not made active. The manga isn't linked to it. The covers that failed are
	// the warnings, an error when all did.
	AddFrom(ctx context.Context, manga int64, from CoverFrom) (CoverFetch, error)
	// SetPrecedence sets the manga's own precedence (config.ParseCoverPrecedence, "" for
	// download.manga.cover_precedence).
	SetPrecedence(ctx context.Context, manga int64, precedence string) (CoverList, error)
}

// CoverUpload is what an uploaded image is: the cover of a volume (0 for the whole manga's),
// or a page.
type CoverUpload struct {
	Volume float32
	Page   bool
}

// CoverFrom is the manga a cover is taken from.
type CoverFrom struct {
	// Source is a metadata site (its key, code or name) or a provider id.
	Source string `json:"source"`
	// ID is the source's id of the manga.
	ID string `json:"id"`
	// Query finds it on a provider that can't get a manga by its id.
	Query string `json:"query,omitempty"`
	// Covers are the urls of the ones to keep, of those the provider lists for the manga
	// (libmangal.MangaCoversProvider); none for the manga's cover.
	Covers []string `json:"covers,omitempty"`
}

// CoverList is a library manga's covers.
type CoverList struct {
	Manga  int64           `json:"manga"`
	Covers []storage.Cover `json:"covers"`
	// Precedence is the manga's own, "" when it follows Default (the setting).
	Precedence string `json:"precedence,omitempty"`
	Default    string `json:"default"`
	// Locales and Kinds are the languages and types any library manga's covers have, to
	// suggest.
	Locales []string `json:"locales,omitempty"`
	Kinds   []string `json:"kinds,omitempty"`
}

// CoverFetch is what a Fetch or an AddFrom did.
type CoverFetch struct {
	// Added are the new covers (AddFrom: with those the manga already had).
	Added []storage.Cover `json:"added,omitempty"`
	// Active is the cover made active, 0 when it stayed.
	Active   int64    `json:"active,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// Failed are the ones asked for (CoverFrom.Covers) that Warnings are about.
	Failed []string `json:"failed,omitempty"`
	// Other is how many of Added aren't in the manga's picked cover language.
	Other int `json:"other,omitempty"`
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
	locales, kinds, err := lib.CoverTagValues()
	if err != nil {
		return CoverList{}, err
	}
	return CoverList{Manga: manga, Covers: list, Precedence: own, Default: config.Download.Manga.CoverPrecedence.Get(), Locales: locales, Kinds: kinds}, nil
}

func (l localCovers) Image(_ context.Context, manga, cover int64) ([]byte, error) {
	m, cv, err := l.core.cover(manga, cover)
	if err != nil {
		return nil, err
	}
	path, err := l.core.coverPath(m, cv)
	if err != nil {
		return nil, err
	}
	data, err := afero.ReadFile(l.core.env.FS, path)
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

func (l localCovers) Add(ctx context.Context, manga int64, data []byte, as CoverUpload) (storage.Cover, error) {
	c := l.core
	if as.Volume < 0 {
		return storage.Cover{}, invalid("volume %g: 0 for the whole manga, or its number", as.Volume)
	}
	m, err := c.manga(manga)
	if err != nil {
		return storage.Cover{}, err
	}
	source := CoverCustom
	if as.Page {
		source = CoverPage
	}
	return c.addCover(ctx, m, source, as.Volume, data)
}

func (l localCovers) AddFrom(ctx context.Context, manga int64, from CoverFrom) (CoverFetch, error) {
	c := l.core
	var res CoverFetch
	m, err := c.manga(manga)
	if err != nil {
		return res, err
	}
	if from.Source == "" || from.ID == "" {
		return res, invalid("the source and its manga's id are needed")
	}
	if err := c.mangaFolder(m); err != nil {
		return res, err
	}
	if site, serr := client.ParseMetadataSource(from.Source); serr == nil {
		if len(from.Covers) != 0 {
			return res, invalid("%s has one cover per manga", site.Name)
		}
		meta, err := c.env.BindMetadata(ctx, site.Code, from.ID)
		if err != nil {
			return res, err
		}
		if meta.Cover() == "" {
			return res, &NotFoundError{What: fmt.Sprintf("%s manga %s has no cover", site.Name, from.ID)}
		}
		data, err := c.env.Cover(ctx, meta.Cover())
		if err != nil {
			return res, err
		}
		cv, err := c.addCover(ctx, m, string(site.Code), 0, data)
		if err != nil {
			return res, err
		}
		res.Added = append(res.Added, cv)
		return res, nil
	}
	cl, release, err := c.Providers.Hold(ctx, from.Source)
	if errors.Is(err, client.ErrProviderNotFound) {
		return res, &NotFoundError{What: err.Error()}
	}
	if err != nil {
		return res, err
	}
	defer release()
	source := cl.Info().ID
	pm, err := selector.Find(ctx, client.Searcher(cl), from.ID, from.Query, "")
	if err != nil {
		return res, err
	}
	if len(from.Covers) == 0 {
		if pm.Info().Cover == "" {
			return res, &NotFoundError{What: fmt.Sprintf("%q has no cover on %s", pm.Info().Title, source)}
		}
		data, err := cl.MangaCoverContext(ctx, pm)
		if err != nil {
			return res, err
		}
		cv, err := c.addCover(ctx, m, source, 0, data)
		if err != nil {
			return res, err
		}
		res.Added = append(res.Added, cv)
		return res, nil
	}
	// only what the provider lists is downloaded, never a url as given
	list, err := cl.MangaCoversContext(ctx, from.ID)
	if errors.Is(err, libmangal.ErrMangaCoversUnsupported) {
		return res, invalid("%s", err)
	}
	if err != nil {
		return res, err
	}
	var errs []error
	for _, url := range from.Covers {
		cv, err := func() (storage.Cover, error) {
			i := slices.IndexFunc(list, func(mc libmangal.MangaCover) bool { return mc.URL == url })
			if i < 0 {
				return storage.Cover{}, &NotFoundError{What: fmt.Sprintf("%q has no cover %s on %s", pm.Info().Title, url, source)}
			}
			data, err := cl.MangaCoverImageContext(ctx, pm, list[i])
			if err != nil {
				return storage.Cover{}, err
			}
			cv, err := c.addCover(ctx, m, source, coverVolume(list[i].Volume), data)
			// one had already keeps what it has
			if locale := list[i].Locale; err == nil && locale != "" && cv.Locale == "" {
				cv.Locale = locale
				err = c.env.Storage.Library().SetCoverTags(m.ID, cv.ID, &locale, nil)
			}
			return cv, err
		}()
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if err != nil {
			errs = append(errs, err)
			res.Warnings, res.Failed = append(res.Warnings, err.Error()), append(res.Failed, url)
			continue
		}
		res.Added = append(res.Added, cv)
	}
	if len(res.Added) == 0 {
		return CoverFetch{}, errors.Join(errs...)
	}
	return res, nil
}

// addCover keeps the image as a cover of the manga; the same bytes again are the cover they
// already are.
func (c *Core) addCover(ctx context.Context, m storage.Manga, source string, volume float32, data []byte) (storage.Cover, error) {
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
		// a page's image is a cover too once it's added as one
		if list[i].Source == CoverPage && source != CoverPage {
			list[i].Source = source
			if err := c.env.Storage.Library().SetCoverSource(m.ID, list[i].ID, source); err != nil {
				return storage.Cover{}, err
			}
		}
		if volume == 0 || list[i].Volume != 0 || list[i].VolumeManual {
			return list[i], nil
		}
		list[i].Volume = volume
		return list[i], c.env.Storage.Library().SetCoverVolume(m.ID, list[i].ID, volume, false)
	}
	return c.keepCover(m, source, volume, data, img, time.Now())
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

// coverPath is where the cover is: the folder's cover file for the active one, else in
// .covers/.
func (c *Core) coverPath(m storage.Manga, cv storage.Cover) (string, error) {
	if !cv.Active {
		return filepath.Join(m.Path(), library.CoversDir, cv.File), nil
	}
	found, err := library.FindCovers(c.env.FS, m.Path())
	if err != nil || len(found) == 0 {
		return filepath.Join(m.Path(), lmmeta.FilenameCoverJPG), err
	}
	return filepath.Join(m.Path(), found[0]), nil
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
func (c *Core) keepCover(m storage.Manga, source string, volume float32, data []byte, img library.CoverImage, added time.Time) (storage.Cover, error) {
	cv := newCover(m, source, img, added)
	cv.Volume = volume
	if err := c.files().AddCover(m.Path(), cv.File, data); err != nil {
		return storage.Cover{}, err
	}
	return c.env.Storage.Library().AddCover(cv)
}

// newCover is a cover of the manga, named as it is in .covers/.
func newCover(m storage.Manga, source string, img library.CoverImage, added time.Time) storage.Cover {
	return storage.Cover{Manga: m.ID, Source: source, File: library.CoverName(source, img.Hash, img.Ext), Hash: img.Hash, PHash: img.PHash,
		Size: img.Size, Width: img.Width, Height: img.Height, Added: added}
}

// useCover makes the cover in .covers/ the manga's cover file, the active one (list)
// moving into .covers/ (library.Files.SetCover), and records it.
func (c *Core) useCover(ctx context.Context, files library.Files, m storage.Manga, list []storage.Cover, cv storage.Cover) error {
	found, err := library.FindCovers(c.env.FS, m.Path())
	if err != nil {
		return err
	}
	var cur, keep string
	if len(found) > 0 {
		i := slices.IndexFunc(list, func(cv storage.Cover) bool { return cv.Active })
		if i < 0 {
			return fmt.Errorf("%s of %q isn't a cover image", found[0], m.Title)
		}
		cur, keep = found[0], list[i].File
	}
	if err := files.SetCover(ctx, m.Path(), cur, keep, cv.File); err != nil {
		return err
	}
	return c.env.Storage.Library().SetActiveCover(m.ID, cv.ID)
}

// collectCovers records the manga's covers: the files of its .covers/ and its cover file
// not recorded yet and, with fetch, each source's cover the manga doesn't have (the same
// art re-encoded is the one it has, library.SameCover). When fetched ones are new, one
// becomes active by the manga's precedence. Nothing is lost: a file is only removed when it's
// a copy of a cover kept. The caller marks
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
			cv, err := c.keepCover(m, f.source, 0, f.data, img, time.Now())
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
	if err := c.useCover(ctx, c.files(), m, list, target); err != nil {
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

// activeCover finds which cover the folder's cover file is and records it as the active
// one (a cover file no cover is becomes one, a "file" cover), 0 without a cover file. The
// active cover isn't kept in .covers/ too: a copy there is removed. A cover.jpg a download
// wrote next to the cover file moves into .covers/ (removed when a cover is it already).
func (c *Core) activeCover(m storage.Manga, list *[]storage.Cover) (int64, error) {
	lib := c.env.Storage.Library()
	found, err := library.FindCovers(c.env.FS, m.Path())
	if err != nil {
		return 0, err
	}
	type coverFile struct {
		name string
		img  library.CoverImage
		at   int // its cover in list, -1 for none
	}
	var files []coverFile
	for _, name := range found {
		path := filepath.Join(m.Path(), name)
		data, err := afero.ReadFile(c.env.FS, path)
		if err != nil {
			return 0, err
		}
		img, err := library.ReadCoverImage(data)
		if err != nil {
			log.Warn("%s of %q: %s", name, m.Title, err)
			continue
		}
		files = append(files, coverFile{name, img, slices.IndexFunc(*list, func(cv storage.Cover) bool { return cv.Hash == img.Hash })})
	}
	// the cover file stays the active cover's, else the first
	keep := slices.IndexFunc(files, func(f coverFile) bool { return f.at >= 0 && (*list)[f.at].Active })
	if keep < 0 && len(files) > 0 {
		keep = 0
	}
	var active int64
	if keep >= 0 {
		f := files[keep]
		if f.at < 0 {
			cv, err := c.recordCoverFile(m, f.name, f.img)
			if err != nil {
				return 0, err
			}
			*list = append([]storage.Cover{cv}, *list...)
			active = cv.ID
		} else {
			active = (*list)[f.at].ID
			if err := removeIfThere(c.env.FS, filepath.Join(m.Path(), library.CoversDir, (*list)[f.at].File)); err != nil {
				return 0, err
			}
		}
	}
	for i, f := range files {
		if i == keep {
			continue
		}
		path := filepath.Join(m.Path(), f.name)
		at := slices.IndexFunc(*list, func(cv storage.Cover) bool { return cv.Hash == f.img.Hash })
		if at >= 0 && (*list)[at].ID == active {
			if err := c.env.FS.Remove(path); err != nil {
				return 0, err
			}
			continue
		}
		name := library.CoverName(CoverFile, f.img.Hash, f.img.Ext)
		if at >= 0 {
			name = (*list)[at].File
		}
		to := filepath.Join(m.Path(), library.CoversDir, name)
		if exists, err := afero.Exists(c.env.FS, to); err != nil {
			return 0, err
		} else if exists {
			err = c.env.FS.Remove(path)
		} else if err = c.env.FS.MkdirAll(filepath.Dir(to), c.env.Modes().Dir); err == nil {
			err = c.env.FS.Rename(path, to)
		}
		if err != nil {
			return 0, err
		}
		if at < 0 {
			cv, err := c.recordCoverFile(m, name, f.img)
			if err != nil {
				return 0, err
			}
			*list = append([]storage.Cover{cv}, *list...)
		}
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

// recordCoverFile records a cover file found in the folder (a "file" cover).
func (c *Core) recordCoverFile(m storage.Manga, name string, img library.CoverImage) (storage.Cover, error) {
	added := time.Now()
	if info, err := c.env.FS.Stat(filepath.Join(m.Path(), name)); err == nil {
		added = info.ModTime()
	} else if info, err := c.env.FS.Stat(filepath.Join(m.Path(), library.CoversDir, name)); err == nil {
		added = info.ModTime()
	}
	return c.env.Storage.Library().AddCover(newCover(m, CoverFile, img, added))
}

func removeIfThere(fsys afero.Fs, path string) error {
	if err := fsys.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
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
			// a volume's isn't the manga's
			if cv.Volume == 0 && coverFrom(cv.Source, item, m) {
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

// UseCoverReq makes one of a library manga's covers its cover file: it moves out of
// .covers/ as cover and its extension, the cover file it had moves into .covers/.
type UseCoverReq struct {
	Manga int64 `json:"manga"`
	Cover int64 `json:"cover"`
}

func (UseCoverReq) Kind() Kind { return KindCover }

// CoverDetail is a UseCoverReq's plan.
type CoverDetail struct {
	Manga int64  `json:"manga"`
	Title string `json:"title"`
	// Cover becomes the cover file File, out of .covers/.
	Cover storage.Cover `json:"cover"`
	File  string        `json:"file"`
	// Old is the cover it has now, the folder's OldFile, moving into .covers/ as Old.File;
	// nil without one. Old.ID is 0 for a cover file no cover is yet (a "file" cover then).
	Old     *storage.Cover `json:"old,omitempty"`
	OldFile string         `json:"old_file,omitempty"`
}

func (r UseCoverReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, cv, err := c.cover(r.Manga, r.Cover)
	if err != nil {
		return nil, err
	}
	if err := c.mangaFolder(m); err != nil {
		return nil, err
	}
	path, err := c.coverPath(m, cv)
	if err != nil {
		return nil, err
	}
	if _, err := c.env.FS.Stat(path); err != nil {
		return nil, fmt.Errorf("cover %s: %w", cv.File, err)
	}
	sum := Text{"plan.summary.cover", map[string]string{"source": cv.Source, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	d := CoverDetail{Manga: m.ID, Title: m.Title, Cover: cv, File: "cover" + filepath.Ext(cv.File)}
	found, err := library.FindCovers(c.env.FS, m.Path())
	if err != nil {
		return nil, err
	}
	if len(found) > 0 {
		data, err := afero.ReadFile(c.env.FS, filepath.Join(m.Path(), found[0]))
		if err != nil {
			return nil, err
		}
		if img, err := library.ReadCoverImage(data); err == nil {
			list, err := c.env.Storage.Library().Covers(m.ID)
			if err != nil {
				return nil, err
			}
			old := newCover(m, CoverFile, img, time.Time{})
			if i := slices.IndexFunc(list, func(o storage.Cover) bool { return o.Hash == img.Hash }); i >= 0 {
				old = list[i]
			}
			d.Old, d.OldFile = &old, found[0]
		}
	}
	if cv.Active || d.Old != nil && d.Old.Hash == cv.Hash {
		var lines planTexts
		lines.msgs(tx("plan.line.cover.already", "file", cv.File, "title", m.Title))
		return &prepared{plan: Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Nothing: true, Detail: d}, tables: libraryTables}, nil
	}
	var lines planTexts
	lines.msgs(tx("plan.line.cover.becomes", "title", m.Title, "file", library.CoversDir+"/"+cv.File, "source", cv.Source, "added", cv.Added.Format(time.DateOnly), "as", d.File))
	if d.Old != nil {
		lines.msgs(tx("plan.line.cover.old_moves", "file", d.OldFile, "dir", library.CoversDir, "as", d.Old.File))
	}
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			// a cover file no cover is yet is recorded first
			if _, err := c.collectCovers(ctx, m, false); err != nil {
				return err
			}
			list, err := c.env.Storage.Library().Covers(m.ID)
			if err != nil {
				return err
			}
			return c.journaled(ctx, string(KindCover), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if err := c.useCover(ctx, files, m, list, cv); err != nil {
					return err
				}
				opts.lineMsg(res, tx("plan.line.cover.done", "file", cv.File, "path", c.rel(m.Path())), false)
				return nil
			})
		},
	}, nil
}

// DeleteCoversReq moves some of a library manga's covers from .covers/ to the trash. The one
// in use (the folder's cover file) stays.
type DeleteCoversReq struct {
	Manga  int64   `json:"manga"`
	Covers []int64 `json:"covers"`
}

func (DeleteCoversReq) Kind() Kind { return KindCoverDelete }

// CoverDeleteDetail is a DeleteCoversReq's plan.
type CoverDeleteDetail struct {
	Manga  int64          `json:"manga"`
	Title  string         `json:"title"`
	Covers []DeletedCover `json:"covers"`
	// Kept is the one asked for that stays, being the cover in use.
	Kept *storage.Cover `json:"kept,omitempty"`
}

// DeletedCover is a cover to delete: the volumes it's the main cover of, and those whose
// volume file was made with it (their copy stays).
type DeletedCover struct {
	Cover  storage.Cover `json:"cover"`
	MainOf []float32     `json:"main_of,omitempty"`
	UsedBy []float32     `json:"used_by,omitempty"`
}

func (r DeleteCoversReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	if len(r.Covers) == 0 {
		return nil, invalid("the covers to delete are needed")
	}
	if err := c.mangaFolder(m); err != nil {
		return nil, err
	}
	mv, err := c.mangaVolumes(m)
	if err != nil {
		return nil, err
	}
	// the cover file's, whatever the database says is in use
	inUse := map[string]bool{}
	found, err := library.FindCovers(c.env.FS, m.Path())
	if err != nil {
		return nil, err
	}
	for _, name := range found {
		data, err := afero.ReadFile(c.env.FS, filepath.Join(m.Path(), name))
		if err != nil {
			return nil, err
		}
		if img, err := library.ReadCoverImage(data); err == nil {
			inUse[img.Hash] = true
		}
	}
	d := CoverDeleteDetail{Manga: m.ID, Title: m.Title, Covers: []DeletedCover{}}
	var lines, warnings, blocked planTexts
	var losing []float32
	var mayReturn bool
	ids := slices.Compact(slices.Sorted(slices.Values(r.Covers)))
	for _, id := range ids {
		i := slices.IndexFunc(mv.covers, func(cv storage.Cover) bool { return cv.ID == id })
		if i < 0 {
			return nil, &NotFoundError{What: fmt.Sprintf("%q has no cover %d", m.Title, id)}
		}
		cv := mv.covers[i]
		if cv.Active || inUse[cv.Hash] {
			d.Kept = &cv
			warnings.msgs(tx("plan.warning.cover_in_use", "file", cv.File))
			continue
		}
		dc := DeletedCover{Cover: cv}
		for _, e := range mv.list.Volumes {
			if e.Cover == cv.ID {
				dc.MainOf = append(dc.MainOf, e.Number)
				losing = append(losing, e.Number)
			}
			if e.File != nil && strings.Contains(e.File.Built, cv.Hash) {
				dc.UsedBy = append(dc.UsedBy, e.Number)
			}
		}
		lines.msgs(tx("plan.line.cover.delete", "file", library.CoversDir+"/"+cv.File, "source", cv.Source))
		for _, n := range dc.UsedBy {
			lines.msgs(library.Indent(tx("plan.line.cover.used_by", "volume", stringutil.FormatFloat32(n))))
		}
		mayReturn = mayReturn || cv.Source != CoverCustom && cv.Source != CoverFile && cv.Source != CoverPage
		d.Covers = append(d.Covers, dc)
	}
	if len(losing) != 0 {
		slices.Sort(losing)
		names := make([]string, len(losing))
		for i, n := range losing {
			names[i] = stringutil.FormatFloat32(n)
		}
		warnings.msgs(tx("plan.warning.cover_main", "volumes", strings.Join(names, ", "), "n", strconv.Itoa(len(losing))))
	}
	if mayReturn {
		lines.msgs(tx("plan.line.cover.may_return"))
	}
	if len(d.Covers) == 0 {
		blocked.msgs(tx("plan.blocked.cover_in_use"))
	}
	sum := Text{"plan.summary.cover_delete", map[string]string{"n": strconv.Itoa(len(d.Covers)), "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	return &prepared{
		plan: Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes,
			Warnings: warnings.en, WarningCodes: warnings.codes, Blocked: blocked.en, BlockedCodes: blocked.codes, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			// what's on disk is recorded first (a copy of the cover in use goes)
			if _, err := c.collectCovers(ctx, m, false); err != nil {
				return err
			}
			list, err := c.env.Storage.Library().Covers(m.ID)
			if err != nil {
				return err
			}
			var gone []int64
			var names []string
			for _, cv := range list {
				if !cv.Active && slices.ContainsFunc(d.Covers, func(dc DeletedCover) bool { return dc.Cover.ID == cv.ID }) {
					gone, names = append(gone, cv.ID), append(names, cv.File)
				}
			}
			return c.journaled(ctx, string(KindCoverDelete), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if err := files.DeleteCovers(ctx, m.Path(), names); err != nil {
					return err
				}
				if err := c.env.Storage.Library().RemoveCovers(m.ID, gone); err != nil {
					return err
				}
				opts.lineMsg(res, tx("plan.line.cover.deleted", "n", strconv.Itoa(len(gone))), false)
				return nil
			})
		},
	}, nil
}
