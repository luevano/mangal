package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// KindVersion is making one of a chapter's versions the active one, or deleting one.
const KindVersion Kind = "version"

// Versions are the versions of the library mangas' chapters: the active one is the
// chapter at its path, the others are kept in the manga folder's .versions/
// (library.VersionsDir, MANGA-102).
type Versions interface {
	// List is the versions of the manga's chapters and its "keep the unprocessed original".
	List(ctx context.Context, manga int64) (VersionList, error)
	// SetKeepOriginal sets the manga's own "keep the unprocessed original": "" for
	// download.keep_original, storage.KeepOriginalOn or storage.KeepOriginalOff.
	SetKeepOriginal(ctx context.Context, manga int64, keep string) (VersionList, error)
	// SetProcessing sets the manga's own processing of new chapter downloads, nil for the
	// server's default (download.process.*). The chapters there stay as they are.
	SetProcessing(ctx context.Context, manga int64, p *Processing) (VersionList, error)
	// ProcessingInfo is the server's default processing and the upscalers set up on it.
	ProcessingInfo(ctx context.Context) (ProcessingInfo, error)
	// Profiles are the processing profiles ctx's user may use: the global ones, then
	// their own.
	Profiles(ctx context.Context) ([]ProcessingProfile, error)
	// AddProfile adds a profile (Global, Name, Processing): a global one, else ctx's
	// user's own.
	AddProfile(ctx context.Context, p ProcessingProfile) (ProcessingProfile, error)
	// SetProfile renames the profile and sets its steps: whoever uses it gets them. owner
	// gives it to that user ("" makes it global; nil keeps it): a manager's.
	SetProfile(ctx context.Context, id int64, name string, p Processing, owner *string) (ProcessingProfile, error)
	// RemoveProfile removes the profile; refused while a manga or the server's default
	// uses it.
	RemoveProfile(ctx context.Context, id int64) error
	// Info is what the manga's chapter (its path, file name or number) is: its download, what its
	// file is made of (read when it wasn't, or the file changed since) and its versions.
	Info(ctx context.Context, manga int64, path string) (ChapterDetails, error)
}

// VersionList is the versions of a library manga's chapters.
type VersionList struct {
	Manga int64 `json:"manga"`
	// Versions are by chapter (Download), the active one first. A chapter without a
	// version recorded has none.
	Versions []storage.Version `json:"versions"`
	// KeepOriginal is the manga's own, "" when it follows KeepOriginalDefault (the setting).
	KeepOriginal        string `json:"keep_original,omitempty"`
	KeepOriginalDefault bool   `json:"keep_original_default"`
	// Upscalers are the upscalers a repack may use and whether each is set up here.
	Upscalers []UpscalerInfo `json:"upscalers,omitempty"`
	// Processing is the manga's own processing of new chapters, nil for the default.
	Processing *Processing `json:"processing,omitempty"`
	// Effective is what new chapters get: its own or the default, resolved (Profile its
	// profile's name when it's one).
	Effective Processing `json:"effective"`
	Profile   string     `json:"profile,omitempty"`
	// ProfileOwnerless: the processing's profile has no owner (its user removed);
	// ProfileDeleted: it refers to a profile that isn't there (its downloads fail).
	ProfileOwnerless bool `json:"profile_ownerless,omitempty"`
	ProfileDeleted   bool `json:"profile_deleted,omitempty"`
}

type localVersions struct{ core *Core }

func (l localVersions) List(_ context.Context, manga int64) (VersionList, error) {
	m, err := l.core.manga(manga)
	if err != nil {
		return VersionList{}, err
	}
	lib := l.core.env.Storage.Library()
	list, err := lib.Versions(manga)
	if err != nil {
		return VersionList{}, err
	}
	downloads, err := lib.Downloads(manga)
	if err != nil {
		return VersionList{}, err
	}
	pageFormats := make(map[string]string, len(downloads))
	for _, d := range downloads {
		pageFormats[d.Path] = d.PageFormat
	}
	keep, err := lib.KeepOriginal(manga)
	if err != nil {
		return VersionList{}, err
	}
	// the active ones' info is their chapter's (when known), for comparing
	for i, v := range list {
		if v.Active && v.Info == nil {
			if info, ok, _ := lib.ChapterInfo(v.Download); ok {
				list[i].Info = &info
			}
		}
		list[i].PageFormat = l.core.versionPageFormat(m, list[i], pageFormats)
		if v.Size == 0 && v.File != "" {
			if info, err := l.core.env.FS.Stat(filepath.Join(m.Path(), library.VersionsDir, v.File)); err == nil {
				list[i].Size = info.Size()
			}
		}
	}
	v, err := lib.Processing(manga)
	if err != nil {
		return VersionList{}, err
	}
	own, err := processingOf(v)
	if err != nil {
		return VersionList{}, err
	}
	out := VersionList{Manga: manga, Versions: list, KeepOriginal: keep, KeepOriginalDefault: config.Download.KeepOriginal.Get(), Upscalers: Upscalers(), Processing: own}
	if out.Effective, err = mangaProcessing(lib, manga); err != nil && !errors.Is(err, ErrNotFound) {
		return out, err
	}
	id := out.Effective.Profile
	if own != nil {
		id = own.Profile
	}
	if id != 0 {
		p, err := l.core.env.Storage.Profiles().Get(id)
		out.Profile, out.ProfileOwnerless, out.ProfileDeleted = p.Name, p.Ownerless, errors.Is(err, storage.ErrProfileNotFound)
	}
	return out, nil
}

// profileName is the profile's name, "" for none (or one that's gone).
func (c *Core) profileName(id int64) string {
	if id == 0 {
		return ""
	}
	p, _ := c.env.Storage.Profiles().Get(id)
	return p.Name
}

func (l localVersions) SetProcessing(ctx context.Context, manga int64, p *Processing) (VersionList, error) {
	if _, err := l.core.manga(manga); err != nil {
		return VersionList{}, err
	}
	if err := l.core.setProcessing(ctx, manga, p); err != nil {
		return VersionList{}, err
	}
	return l.List(ctx, manga)
}

func (l localVersions) ProcessingInfo(context.Context) (ProcessingInfo, error) {
	def, err := defaultProcessingOf(l.core.env.Storage.Data)
	if err != nil {
		return ProcessingInfo{}, err
	}
	return ProcessingInfo{Default: def, DefaultProfile: l.core.profileName(def.Profile), Upscalers: Upscalers()}, nil
}

func (l localVersions) SetKeepOriginal(ctx context.Context, manga int64, keep string) (VersionList, error) {
	if keep != "" && keep != storage.KeepOriginalOn && keep != storage.KeepOriginalOff {
		return VersionList{}, invalid("keep original %q: on, off, or empty for the default", keep)
	}
	if _, err := l.core.manga(manga); err != nil {
		return VersionList{}, err
	}
	if err := l.core.env.Storage.Library().SetKeepOriginal(manga, keep); err != nil {
		return VersionList{}, err
	}
	return l.List(ctx, manga)
}

// keepOriginal is whether a repack made active keeps the version it replaces: the
// manga's own setting, else download.keep_original.
func (c *Core) keepOriginal(manga int64) (bool, error) {
	own, err := c.env.Storage.Library().KeepOriginal(manga)
	if err != nil {
		return false, err
	}
	if own == "" {
		return config.Download.KeepOriginal.Get(), nil
	}
	return own == storage.KeepOriginalOn, nil
}

// mangaDownload is the library manga's download at path.
func (c *Core) mangaDownload(m storage.Manga, path string) (storage.Download, error) {
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return storage.Download{}, err
	}
	i := slices.IndexFunc(downloads, func(d storage.Download) bool { return d.Path == path })
	if i < 0 {
		return storage.Download{}, &NotFoundError{What: fmt.Sprintf("%q has no chapter %s", m.Title, path)}
	}
	return downloads[i], nil
}

// activeVersion is the download's active version: its row, else the download as its
// original (ID 0: not recorded yet).
func activeVersion(dl storage.Download, list []storage.Version) storage.Version {
	if i := slices.IndexFunc(list, func(v storage.Version) bool { return v.Active }); i >= 0 {
		return list[i]
	}
	return storage.Version{Download: dl.Path, Kind: storage.VersionOriginal, Provider: dl.Provider, ChapterURL: dl.ChapterURL,
		MangaID: dl.MangaID, MangaTitle: dl.MangaTitle, ChapterTitle: dl.ChapterTitle, Chapter: new(dl.Chapter),
		Format: dl.Format, Size: dl.Size, Pages: dl.Pages, Created: dl.Downloaded, Active: true}
}

// VersionLabel says what a version is in a few words: "original from mango-mangadex",
// "repack (split spreads, webp 80)", "from mango-mangapill".
func VersionLabel(v storage.Version) string { return versionLabel(v).String() }

// versionLabel is VersionLabel as a message of the dictionary (its args v_*, to nest it).
func versionLabel(v storage.Version) i18n.Msg {
	var codes [2]string
	switch {
	case v.Kind == storage.VersionRepack && len(v.Steps) != 0:
		codes = [2]string{"plan.line.version.repack_steps", "plan.line.version.repack_steps_pages"}
	case v.Kind == storage.VersionRepack:
		codes = [2]string{"plan.line.version.repack", "plan.line.version.repack_pages"}
	case v.Kind == storage.VersionProvider && v.MangaTitle != "":
		codes = [2]string{"plan.line.version.provider_title", "plan.line.version.provider_title_pages"}
	case v.Kind == storage.VersionProvider:
		codes = [2]string{"plan.line.version.provider", "plan.line.version.provider_pages"}
	case v.Provider != "":
		codes = [2]string{"plan.line.version.original_from", "plan.line.version.original_from_pages"}
	default:
		codes = [2]string{"plan.line.version.original", "plan.line.version.original_pages"}
	}
	code := codes[0]
	if v.Pages != 0 {
		code = codes[1]
	}
	return tx(code, "v_steps", strings.Join(v.Steps, ", "), "v_provider", v.Provider, "v_title", v.MangaTitle, "v_pages", strconv.Itoa(v.Pages))
}

// UseVersionReq makes one of a chapter's versions the active one: it takes the chapter's
// place (its path, with its format's extension), the active one goes to .versions/.
// Nothing is replaced or deleted.
type UseVersionReq struct {
	Manga   int64 `json:"manga"`
	Version int64 `json:"version"`
}

func (UseVersionReq) Kind() Kind { return KindVersion }

// VersionDetail is a UseVersionReq's plan: Version moves out of .versions/ as the chapter's
// file Target, the one it has (Active, the file Path) moves into .versions/. Paths are
// relative to the download directory.
type VersionDetail struct {
	Manga   int64           `json:"manga"`
	Title   string          `json:"title"`
	Chapter float32         `json:"chapter"`
	Path    string          `json:"path"`
	Target  string          `json:"target"`
	Version storage.Version `json:"version"`
	Active  storage.Version `json:"active"`
	// Delete is a DeleteVersionReq's: Version goes to the trash, Target is "".
	Delete bool `json:"delete,omitempty"`
}

func (r UseVersionReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	lib := c.env.Storage.Library()
	v, ok, err := lib.Version(r.Version)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &NotFoundError{What: fmt.Sprintf("no chapter version %d", r.Version)}
	}
	dl, err := c.mangaDownload(m, v.Download)
	if err != nil {
		return nil, &NotFoundError{What: fmt.Sprintf("version %d isn't of a chapter of %q", r.Version, m.Title)}
	}
	number := stringutil.FormatFloat32(dl.Chapter)
	sum := Text{"plan.summary.use_version", map[string]string{"version": strconv.FormatInt(v.ID, 10), "chapter": number, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	list, err := lib.DownloadVersions(dl.Path)
	if err != nil {
		return nil, err
	}
	active := activeVersion(dl, list)
	from := library.VersionPath(m.Path(), v)
	target := library.VersionTarget(dl.Path, v.File)
	d := VersionDetail{Manga: m.ID, Title: m.Title, Chapter: dl.Chapter, Path: c.rel(dl.Path), Target: c.rel(target), Version: v, Active: active}
	if v.Active {
		var lines planTexts
		lines.msgs(tx("plan.line.version.active_already", "chapter", number))
		return &prepared{plan: Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Nothing: true, Detail: d}, tables: libraryTables}, nil
	}
	var blocked planTexts
	if library.IsPacked(dl.Path) {
		blocked.add("plan.blocked.packed", map[string]string{"chapter": number})
	}
	if exists, err := afero.Exists(c.env.FS, from); err != nil {
		return nil, err
	} else if !exists {
		blocked.add("plan.blocked.version_gone", map[string]string{"file": library.VersionsDir + "/" + v.File})
	}
	if target != dl.Path {
		if exists, err := afero.Exists(c.env.FS, target); err != nil {
			return nil, err
		} else if exists {
			blocked.add("plan.blocked.file_exists", map[string]string{"path": c.rel(target)})
		}
	}
	var lines planTexts
	lines.msgs(nestTx("plan.line.version.becomes", "label", versionLabel(v), "chapter", number, "file", library.VersionsDir+"/"+v.File, "target", c.rel(target)),
		nestTx("plan.line.version.old_goes", "label", versionLabel(active), "dir", library.VersionsDir))
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Blocked: blocked.en, BlockedCodes: blocked.codes, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, string(KindVersion), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if _, err := c.switchVersion(ctx, files, m, dl, active, v); err != nil {
					return err
				}
				opts.lineMsg(res, nestTx("plan.line.version.now", "label", versionLabel(v), "chapter", number), false)
				return nil
			})
		},
	}, nil
}

// switchVersion makes v (kept in .versions/) the download's active version, active going
// to .versions/ under a new name (parked); the moves through files (its journal).
func (c *Core) switchVersion(ctx context.Context, files library.Files, m storage.Manga, dl storage.Download, active, v storage.Version) (parked string, err error) {
	parked = library.VersionName(dl.Chapter, dl.Path)
	target := library.VersionTarget(dl.Path, v.File)
	if err := files.SwitchVersion(ctx, dl.Path, filepath.Join(m.Path(), library.VersionsDir, parked), library.VersionPath(m.Path(), v), target); err != nil {
		return "", err
	}
	sw := library.VersionSwitchOf(c.env.FS, active, v, parked, target)
	return parked, c.env.Storage.Library().SwitchVersion(sw)
}

// DeleteVersionReq deletes one of a chapter's versions that isn't the active one: its
// file goes to the trash, its record goes. Undoable.
type DeleteVersionReq struct {
	Manga   int64 `json:"manga"`
	Version int64 `json:"version"`
}

func (DeleteVersionReq) Kind() Kind { return KindVersion }

func (r DeleteVersionReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	lib := c.env.Storage.Library()
	v, ok, err := lib.Version(r.Version)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, &NotFoundError{What: fmt.Sprintf("no chapter version %d", r.Version)}
	}
	dl, err := c.mangaDownload(m, v.Download)
	if err != nil {
		return nil, &NotFoundError{What: fmt.Sprintf("version %d isn't of a chapter of %q", r.Version, m.Title)}
	}
	list, err := lib.DownloadVersions(dl.Path)
	if err != nil {
		return nil, err
	}
	number := stringutil.FormatFloat32(dl.Chapter)
	sum := Text{"plan.summary.delete_version", map[string]string{"version": strconv.FormatInt(v.ID, 10), "chapter": number, "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}}
	summary := sum.String()
	d := VersionDetail{Manga: m.ID, Title: m.Title, Chapter: dl.Chapter, Path: c.rel(dl.Path), Version: v, Active: activeVersion(dl, list), Delete: true}
	if v.Active {
		var blocked planTexts
		blocked.add("plan.blocked.version_in_use", map[string]string{"chapter": number})
		return &prepared{plan: Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Blocked: blocked.en, BlockedCodes: blocked.codes, Detail: d}, tables: libraryTables}, nil
	}
	var lines planTexts
	lines.msgs(nestTx("plan.line.version.to_trash", "label", versionLabel(v), "chapter", number, "file", library.VersionsDir+"/"+v.File))
	return &prepared{
		plan:   Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Detail: d},
		tables: libraryTables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, string(KindVersion), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				if err := files.TrashVersion(ctx, library.NewTrashBatch(), m.Path(), v); err != nil {
					return err
				}
				if err := lib.RemoveVersion(v.ID); err != nil {
					return err
				}
				opts.lineMsg(res, nestTx("plan.line.version.in_trash", "label", versionLabel(v), "chapter", number), false)
				return nil
			})
		},
	}, nil
}

// versionPageFormat is what the version's pages are: the active one's its download's,
// another's from its info, else the names in its file (no image read).
func (c *Core) versionPageFormat(m storage.Manga, v storage.Version, downloads map[string]string) string {
	if v.Active && downloads[v.Download] != "" {
		return downloads[v.Download]
	}
	if v.Info != nil && len(v.Info.ImageFormats) > 0 {
		if len(v.Info.ImageFormats) > 1 {
			return pages.MixedFormat
		}
		for f := range v.Info.ImageFormats {
			return f
		}
	}
	if v.Active {
		return ""
	}
	f, _ := pages.PageFormat(c.env.FS, library.VersionPath(m.Path(), v))
	return f
}
