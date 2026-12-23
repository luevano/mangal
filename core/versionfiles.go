package core

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// VersionFilesReq brings files of a library manga's .versions/ that no version points to
// back as versions of their chapter (by the number in their name), or trashes them
// (Delete). A chapter the library no longer has gets its newest one as its file (named
// by download.chapter.name_template), recorded by a scan of the manga. Journaled (kind
// version), undoable.
type VersionFilesReq struct {
	Manga  int64    `json:"manga"`
	Files  []string `json:"files"`
	Delete bool     `json:"delete,omitempty"`
}

func (VersionFilesReq) Kind() Kind { return KindVersion }

// VersionFile is a file of .versions/ in a VersionFilesReq's plan: Download is the
// chapter it becomes a version of (relative), Becomes the chapter's file it becomes
// instead (one the library doesn't have), Skip why it's left as it is.
type VersionFile struct {
	File     string   `json:"file"`
	Chapter  *float32 `json:"chapter,omitempty"`
	Format   string   `json:"format,omitempty"`
	Size     int64    `json:"size"`
	Download string   `json:"download,omitempty"`
	Becomes  string   `json:"becomes,omitempty"`
	Skip     string   `json:"skip,omitempty"`
}

// VersionFilesDetail is a VersionFilesReq's plan.
type VersionFilesDetail struct {
	Manga  int64         `json:"manga"`
	Title  string        `json:"title"`
	Delete bool          `json:"delete,omitempty"`
	Files  []VersionFile `json:"files"`
}

// versionFile is a file planned, with what applying it needs.
type versionFile struct {
	VersionFile
	path    string
	mtime   time.Time
	dl      *storage.Download
	becomes string
}

func (r VersionFilesReq) plan(_ context.Context, c *Core) (*prepared, error) {
	m, err := c.manga(r.Manga)
	if err != nil {
		return nil, err
	}
	if len(r.Files) == 0 {
		return nil, invalid("no .versions/ files")
	}
	lib := c.env.Storage.Library()
	versions, err := lib.Versions(m.ID)
	if err != nil {
		return nil, err
	}
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		return nil, err
	}
	d := VersionFilesDetail{Manga: m.ID, Title: m.Title, Delete: r.Delete}
	var todo []versionFile
	for _, name := range r.Files {
		f := versionFile{VersionFile: VersionFile{File: name}, path: filepath.Join(m.Path(), library.VersionsDir, filepath.Base(name))}
		info, err := c.env.FS.Stat(f.path)
		switch {
		case filepath.Base(name) != name:
			f.Skip = "not a file name"
		case err != nil:
			f.Skip = "isn't there any more"
		case slices.ContainsFunc(versions, func(v storage.Version) bool { return v.File == name }):
			f.Skip = "a version points to it already"
		}
		if f.Skip == "" {
			f.Size, f.mtime = info.Size(), info.ModTime()
			if format, ok := libmangal.FormatOf(name); ok {
				f.Format = format.String()
			} else if info.IsDir() {
				f.Format = libmangal.FormatImages.String()
			}
			if n, ok := library.VersionFileNumber(name); ok {
				f.Chapter = &n
			}
		}
		if f.Skip == "" && !r.Delete {
			var of []storage.Download
			if f.Chapter != nil {
				of = slices.DeleteFunc(slices.Clone(downloads), func(dl storage.Download) bool { return dl.Chapter != *f.Chapter })
			}
			switch {
			case f.Chapter == nil || f.Format == "":
				f.Skip = "its name doesn't say its chapter and format: delete it"
			case len(of) > 1:
				f.Skip = fmt.Sprintf("chapter %s is %d files", stringutil.FormatFloat32(*f.Chapter), len(of))
			case len(of) == 1:
				f.dl, f.Download = &of[0], c.rel(of[0].Path)
			}
		}
		todo = append(todo, f)
	}
	tags, err := c.env.Storage.Library().VolumeTags(m.ID, nil)
	if err != nil {
		return nil, err
	}
	// a chapter the library doesn't have: its newest file becomes it, the others its versions
	for i := range todo {
		f := &todo[i]
		if r.Delete || f.Skip != "" || f.dl != nil || f.becomes != "" {
			continue
		}
		newest := f
		for j := range todo {
			g := &todo[j]
			if g.Skip == "" && g.dl == nil && *g.Chapter == *f.Chapter && g.mtime.After(newest.mtime) {
				newest = g
			}
		}
		name := c.env.ChapterName(libmangal.NameInput{Manga: mangadata.MangaInfo{Title: m.Title}, Volume: mangadata.VolumeInfo{Number: tags.In(*f.Chapter, 0)}, Chapter: mangadata.ChapterInfo{Number: *f.Chapter}})
		target := filepath.Join(m.Path(), name+library.VersionTarget("", newest.File))
		if exists, err := afero.Exists(c.env.FS, target); err != nil {
			return nil, err
		} else if exists {
			target = filepath.Join(m.Path(), stringutil.FormatFloat32(*f.Chapter)+library.VersionTarget("", newest.File))
		}
		newest.becomes, newest.Becomes = target, c.rel(target)
		for j := range todo {
			g := &todo[j]
			if g != newest && g.Skip == "" && g.dl == nil && *g.Chapter == *f.Chapter {
				g.becomes, g.Download = target, c.rel(target)
			}
		}
	}
	var lines planTexts
	n := 0
	for _, f := range todo {
		d.Files = append(d.Files, f.VersionFile)
		rel := library.VersionsDir + "/" + f.File
		switch {
		case f.Skip != "":
			lines.msgs(tx("plan.line.version_files.skip", "file", rel, "skip", f.Skip))
			continue
		case r.Delete:
			lines.msgs(tx("plan.line.version_files.trash", "file", rel))
		case f.Becomes != "":
			lines.msgs(tx("plan.line.version_files.becomes", "file", rel, "chapter", stringutil.FormatFloat32(*f.Chapter), "target", f.Becomes))
		default:
			lines.msgs(tx("plan.line.version_files.version", "file", rel, "chapter", stringutil.FormatFloat32(*f.Chapter), "target", f.Download))
		}
		n++
	}
	code := "plan.summary.version_files_restore"
	if r.Delete {
		code = "plan.summary.version_files_trash"
	}
	p := &prepared{plan: Plan{Lines: lines.en, LineCodes: lines.codes, Nothing: n == 0, Detail: d}, tables: libraryTables}
	p.plan.say(Text{code, map[string]string{"n": strconv.Itoa(n), "manga": strconv.FormatInt(m.ID, 10), "title": m.Title}})
	if n == 0 {
		return p, nil
	}
	p.apply = func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
		return c.journaled(ctx, string(KindVersion), p.plan.Summary, res, func(j library.Journal) error {
			files := c.files()
			files.Journal = j
			if r.Delete {
				batch := library.NewTrashBatch()
				for _, f := range todo {
					if f.Skip == "" {
						if err := files.TrashVersion(ctx, batch, m.Path(), storage.Version{File: f.File}); err != nil {
							return err
						}
					}
				}
				opts.lineMsg(res, tx("plan.line.version_files.trashed", "n", strconv.Itoa(n)), false)
				return nil
			}
			return c.restoreVersionFiles(ctx, files, m, todo, opts, res)
		})
	}
	return p, nil
}

// restoreVersionFiles makes the planned files versions: the ones that become their
// chapter's file first (moved, then the manga scanned), then the rows.
func (c *Core) restoreVersionFiles(ctx context.Context, files library.Files, m storage.Manga, todo []versionFile, opts ApplyOpts, res *OpResult) error {
	lib := files.Library
	scan, n := false, 0
	for _, f := range todo {
		if f.Skip == "" {
			n++
		}
		if f.Skip == "" && f.Becomes != "" {
			if err := files.RestoreVersion(ctx, f.path, f.becomes); err != nil {
				return err
			}
			scan = true
		}
	}
	if scan {
		if _, err := (library.Scanner{FS: files.FS, Library: lib.AsOperation()}).ScanManga(ctx, m, files.Root, c.env.ProviderDirs()); err != nil {
			return err
		}
	}
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		return err
	}
	for _, f := range todo {
		if f.Skip != "" || f.Becomes != "" {
			continue
		}
		path := f.becomes
		if f.dl != nil {
			path = f.dl.Path
		}
		i := slices.IndexFunc(downloads, func(dl storage.Download) bool { return dl.Path == path })
		if i < 0 {
			opts.lineMsg(res, tx("plan.line.version_files.no_chapter", "file", library.VersionsDir+"/"+f.File, "chapter", stringutil.FormatFloat32(*f.Chapter)), true)
			continue
		}
		dl := downloads[i]
		if err := c.ensureActiveVersion(dl); err != nil {
			return err
		}
		v := storage.Version{Download: dl.Path, File: f.File, Kind: storage.VersionOriginal, Format: f.Format, Size: f.Size, Created: f.mtime, Chapter: f.Chapter}
		if info, err := library.ReadChapterInfo(files.FS, f.path); err == nil {
			v.Pages, v.Info = info.Pages, &info
		}
		if _, err := lib.AddVersion(v); err != nil {
			return err
		}
	}
	opts.lineMsg(res, tx("plan.line.version_files.brought_back", "n", strconv.Itoa(n)), false)
	return nil
}
