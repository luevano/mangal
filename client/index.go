package client

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// libraryIndex is the library as libmangal's indexes, except for the temp directory: chapters
// read without downloading them go there, they aren't part of the library.
type libraryIndex struct {
	library storage.Library
	temp    string
	// fs, when set, gets the planned folder of an added manga made (FindMangaDir)
	fs      afero.Fs
	dirMode fs.FileMode
}

func (i libraryIndex) inTemp(dir string) bool {
	rel, err := filepath.Rel(i.temp, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (i libraryIndex) FindMangaDir(parent string, provider libmangal.ProviderInfo, info libmangal.MangaDirInfo) (string, bool, error) {
	if i.inTemp(parent) {
		return "", false, nil
	}
	name, found, err := i.library.FindMangaDir(parent, provider, info)
	if err != nil || !found || i.fs == nil {
		return name, found, err
	}
	// the planned folder of the manga added (storage.StateAdded) is made now: libmangal
	// would scan the disk for a missing one and reuse the folder of the same manga from
	// another provider (a shared metadata id) instead (MANGA-123)
	m, ok, err := i.library.MangaBySource(info.Provider, info.Manga.ID)
	if err != nil || !ok || m.State != storage.StateAdded || m.Parent != parent || m.Dir != name {
		return name, found, err
	}
	return name, found, i.fs.MkdirAll(filepath.Join(parent, name), i.dirMode)
}

func (i libraryIndex) RememberMangaDir(parent, name string, info libmangal.MangaDirInfo) error {
	if i.inTemp(parent) {
		return nil
	}
	return i.library.RememberMangaDir(parent, name, info)
}

// MangaDirInfoContext implements libmangal.MangaDirInfoIndex: a download's .libmangal.json
// gets every metadata id the library knows of the manga (library.LinkInfo.MarkerIDs: the
// bindings, the folder's library manga's ids) and the ones its provider reported.
func (i libraryIndex) MangaDirInfoContext(_ context.Context, parent, name string, info libmangal.MangaDirInfo) (libmangal.MangaDirInfo, error) {
	if i.inTemp(parent) {
		return info, nil
	}
	info.AddMetadataIDs(reportedIDs(info.Provider, info.Manga.ID)...)
	m, _, err := i.library.MangaByFolder(parent, name)
	if err != nil {
		return info, err
	}
	bindings := storage.Bindings{DB: i.library.DB}
	// the downloaded provider manga's first, it may not be a source yet
	bound, err := bindings.Get(info.Provider, info.Manga.ID)
	if err != nil {
		return info, err
	}
	for _, src := range m.Sources {
		more, err := bindings.Get(src.Provider, src.MangaID)
		if err != nil {
			return info, err
		}
		bound = append(bound, more...)
	}
	info.MetadataIDs = library.LinkInfoOf(m, bound, &info).MarkerIDs()
	return info, nil
}

func (i libraryIndex) FindChapter(mangaDir string, chapter mangadata.Chapter, format libmangal.Format) (string, string, bool, error) {
	if i.inTemp(mangaDir) {
		return "", "", false, nil
	}
	return i.library.FindChapter(mangaDir, chapter, format)
}

// FindVolumeChapter implements libmangal.VolumeChapterIndex.
func (i libraryIndex) FindVolumeChapter(mangaDir string, chapter mangadata.Chapter, format libmangal.Format) (string, string, bool, error) {
	if i.inTemp(mangaDir) {
		return "", "", false, nil
	}
	return i.library.FindVolumeChapter(mangaDir, chapter, format)
}
