package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// VersionsDir is the folder of a manga folder that keeps its chapters' other versions
// (MANGA-102): the active one is the chapter at its path, as covers keep theirs in
// CoversDir. A scan never takes it for chapters (hidden).
const VersionsDir = ".versions"

// chapterExt is the extension of a chapter file by its format (".tar.gz" whole), "" for
// a folder of images or a name of no format.
func chapterExt(name string) string {
	if f, ok := libmangal.FormatOf(name); ok {
		return name[len(name)-len(f.Extension()):]
	}
	return ""
}

// VersionName is a new name in VersionsDir for a version of the chapter number whose file
// is like: "<number>-<random id><its extension>".
func VersionName(number float32, like string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return stringutil.FormatFloat32(number) + "-" + hex.EncodeToString(b) + chapterExt(like)
}

// VersionPath is where a version is kept: the manga folder's VersionsDir.
func VersionPath(mangaDir string, v storage.Version) string {
	return filepath.Join(mangaDir, VersionsDir, v.File)
}

// VersionTarget is the download's path with the extension of the version file (another
// format has another one).
func VersionTarget(download, file string) string {
	return strings.TrimSuffix(download, chapterExt(download)) + chapterExt(file)
}

// SwitchVersion makes the version at from (in VersionsDir) the chapter at to, the active
// chapter at active moving to parked (in VersionsDir): two journaled moves, moved back
// when the second fails. Nothing is replaced or removed.
func (f Files) SwitchVersion(ctx context.Context, active, parked, from, to string) error {
	m := &mover{ctx: ctx, files: f}
	if err := m.move(active, parked); err != nil {
		return m.fail(err)
	}
	if err := m.move(from, to); err != nil {
		return m.fail(err)
	}
	return nil
}

// ReplaceWithVersion trashes the chapter's file at active and moves the version at from
// (in VersionsDir) to its place to: the chapter in use deleted, another version takes over.
func (f Files) ReplaceWithVersion(ctx context.Context, active, from, to string) error {
	if err := f.trashIfExists(ctx, newTrashBatch(), active); err != nil {
		return err
	}
	return moveFile(ctx, f.FS, f.Journal, from, to, f.Modes)
}

// KeepVersion moves a file (a repack written in the trash batch, a download) into the
// manga folder's VersionsDir as name, journaled.
func (f Files) KeepVersion(ctx context.Context, from, mangaDir, name string) error {
	return moveFile(ctx, f.FS, f.Journal, from, filepath.Join(mangaDir, VersionsDir, name), f.Modes)
}

// trashVersions moves the download's versions kept in VersionsDir to the trash batch.
func (f Files) trashVersions(ctx context.Context, batch, mangaDir, download string) error {
	list, err := f.Library.DownloadVersions(download)
	if err != nil {
		return err
	}
	for _, v := range list {
		if v.File == "" {
			continue
		}
		if err := f.trashIfExists(ctx, batch, VersionPath(mangaDir, v)); err != nil {
			return err
		}
	}
	return nil
}

// moveVersions moves the download's versions from one manga folder's VersionsDir to
// another's (a merge), a name taken there getting a new one.
func (f Files) moveVersions(ctx context.Context, fromDir, toDir, download string) error {
	list, err := f.Library.DownloadVersions(download)
	if err != nil {
		return err
	}
	for _, v := range list {
		if v.File == "" {
			continue
		}
		from := VersionPath(fromDir, v)
		if exists, err := afero.Exists(f.FS, from); err != nil || !exists {
			if err != nil {
				return err
			}
			continue
		}
		to, err := freeName(f.FS, VersionPath(toDir, v), false, nil)
		if err != nil {
			return err
		}
		if err := moveFile(ctx, f.FS, f.Journal, from, to, f.Modes); err != nil {
			return err
		}
		if name := filepath.Base(to); name != v.File {
			if err := f.Library.SetVersionFile(v.ID, name); err != nil {
				return err
			}
		}
	}
	return nil
}

// VersionSwitchOf is the record of v made active at target, active kept as parked: the
// hash and page format of target read now (when that fails a scan reads them).
func VersionSwitchOf(fsys afero.Fs, active, v storage.Version, parked, target string) storage.VersionSwitch {
	sw := storage.VersionSwitch{To: v, From: active, Parked: parked, Path: target}
	if h, err := HashFile(fsys, target); err == nil {
		sw.Hash, sw.Size, sw.MTime = h.Hash, h.Size, h.MTime
		if pf, err := pages.PageFormat(fsys, target); err == nil {
			sw.PageFormat, sw.PageFormatModTime = pf, h.MTime
		}
	}
	return sw
}

// VersionStaging is a new folder in the trash of root where versions are written before
// they're kept (a download of another provider's): one a failure leaves is a trash batch.
func VersionStaging(root string) string {
	return filepath.Join(root, TrashDir, newTrashBatch()+" versions")
}

// RestoreVersion moves a file of VersionsDir (from) out to to: a version brought back as
// its chapter's file, journaled.
func (f Files) RestoreVersion(ctx context.Context, from, to string) error {
	return moveFile(ctx, f.FS, f.Journal, from, to, f.Modes)
}

var versionFileName = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)-[0-9a-f]+(\..+)?$`)

// VersionFileNumber is the chapter number of a VersionsDir file name (VersionName),
// false when it isn't one.
func VersionFileNumber(name string) (float32, bool) {
	m := versionFileName.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(m[1], 32)
	return float32(n), err == nil
}
