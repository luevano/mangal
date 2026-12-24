package client

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
)

// ByVolume marks a chapter whose number restarts each volume: its download is a chapter of
// its own in the library, not another volume's with the number. One without a volume stays
// as it is.
func ByVolume(chapter mangadata.Chapter) mangadata.Chapter {
	if chapter.Volume().Info().Number == 0 {
		return chapter
	}
	if c, ok := chapter.(fillChapter); ok {
		c.byVolume = true
		return c
	}
	return volumeChapter{chapter}
}

// IsByVolume is true for a chapter ByVolume marked.
func IsByVolume(chapter mangadata.Chapter) bool {
	switch c := chapter.(type) {
	case volumeChapter:
		return true
	case fillChapter:
		return c.byVolume
	}
	return false
}

type volumeChapter struct{ mangadata.Chapter }

func (c volumeChapter) Unwrap() mangadata.Chapter { return c.Chapter }

// keptApart sets the download's ByVolume: a chapter marked ByVolume, or one the library
// keeps apart by its volume already (a re-download mustn't go over the other volume's file).
func keptApart(ctx context.Context, c *libmangal.Client, chapter mangadata.Chapter, options *libmangal.DownloadOptions) error {
	options.ByVolume = IsByVolume(chapter)
	volume := chapter.Volume().Info().Number
	if options.ByVolume || volume == 0 || options.Directory == path.Temp() {
		return nil
	}
	dir, err := c.ChapterDirContext(ctx, chapter, *options)
	if err != nil {
		return fmt.Errorf("folder of %q: %w", chapter, err)
	}
	if options.CreateVolumeDir {
		dir = filepath.Dir(dir)
	}
	library, err := libraryStore()
	if err != nil {
		return err
	}
	options.ByVolume, err = library.KeptApart(dir, chapter.Info().Number, volume)
	return err
}

// libraryVolume is the volume the library has the named chapter in (its tags), else its
// site's: many have every chapter in volume 1.
func libraryVolume(library storage.Library, in libmangal.NameInput) float32 {
	own := in.Volume.Number
	if !strings.Contains(config.Download.Chapter.NameTemplate.Get(), "Volume") {
		return own
	}
	m, ok, err := library.MangaBySource(in.Provider.ID, in.Manga.ID)
	if err == nil && ok {
		var tags storage.VolumeTags
		if tags, err = library.VolumeTags(m.ID, nil); err == nil {
			return tags.In(in.Chapter.Number, own)
		}
	}
	if err != nil {
		log.Warn("volume of chapter %g of %q: %s", in.Chapter.Number, in.Manga.Title, err)
	}
	return own
}
