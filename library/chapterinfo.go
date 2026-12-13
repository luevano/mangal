package library

import (
	"path"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// ReadChapterInfo reads what the chapter file at p is made of: its pages' headers only
// (image.DecodeConfig), never a whole image. A PDF has no pages to read.
func ReadChapterInfo(fsys afero.Fs, p string) (storage.ChapterInfo, error) {
	h, _, err := StatFile(fsys, p)
	if err != nil {
		return storage.ChapterInfo{}, err
	}
	ch, err := pages.Open(fsys, p)
	if err != nil {
		return storage.ChapterInfo{}, err
	}
	ch.ReadDimensions()
	return ChapterInfoOf(ch, h.Size, h.MTime), nil
}

// ChapterInfoOf is the info of an opened chapter whose dimensions were read
// (Chapter.ReadDimensions), its file of size and mtime.
func ChapterInfoOf(ch *pages.Chapter, size, mtime int64) storage.ChapterInfo {
	info := storage.ChapterInfo{Size: size, MTime: mtime, Pages: len(ch.Pages), Read: time.Now().UTC()}
	sizes := map[[2]int]int{}
	for _, p := range ch.Pages {
		info.ImageBytes += p.Size
		format := p.Format
		if format == "" {
			format = strings.TrimPrefix(strings.ToLower(path.Ext(p.Name)), ".")
			if format == "jpg" {
				format = "jpeg"
			}
		}
		if info.ImageFormats == nil {
			info.ImageFormats = map[string]int{}
		}
		info.ImageFormats[format]++
		if p.Width == 0 || p.Height == 0 {
			continue
		}
		if info.MinWidth == 0 || p.Width < info.MinWidth {
			info.MinWidth = p.Width
		}
		if info.MinHeight == 0 || p.Height < info.MinHeight {
			info.MinHeight = p.Height
		}
		info.MaxWidth, info.MaxHeight = max(info.MaxWidth, p.Width), max(info.MaxHeight, p.Height)
		if p.Width > p.Height {
			info.Spreads++
		}
		sizes[[2]int{p.Width, p.Height}]++
	}
	most := 0
	for wh, n := range sizes {
		if n > most || n == most && wh[1] > info.Height {
			most, info.Width, info.Height = n, wh[0], wh[1]
		}
	}
	return info
}

// InfoCurrent is true when info was read from the file as it is now (its size and time).
func InfoCurrent(fsys afero.Fs, p string, info storage.ChapterInfo) bool {
	h, _, err := StatFile(fsys, p)
	return err == nil && h.Size == info.Size && h.MTime == info.MTime
}
