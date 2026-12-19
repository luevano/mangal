package core

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
)

// ChapterDetails is what a library chapter is: its download (provider, date, ...), what
// its file is made of and its versions.
type ChapterDetails struct {
	Download storage.Download    `json:"download"`
	Info     storage.ChapterInfo `json:"info"`
	// Versions are its versions, the active one first; none recorded: empty.
	Versions []storage.Version `json:"versions,omitempty"`
}

func (l localVersions) Info(_ context.Context, manga int64, path string) (ChapterDetails, error) {
	c := l.core
	m, err := c.manga(manga)
	if err != nil {
		return ChapterDetails{}, err
	}
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return ChapterDetails{}, err
	}
	dl, err := findDownload(downloads, path, m.Path(), c.env.Root())
	if err != nil {
		return ChapterDetails{}, err
	}
	out := ChapterDetails{Download: dl}
	if out.Info, err = c.chapterInfo(dl.Path); err != nil {
		return out, fmt.Errorf("read %s: %w", filepath.Base(dl.Path), err)
	}
	out.Versions, err = c.env.Storage.Library().DownloadVersions(dl.Path)
	return out, err
}

// chapterInfo is the recorded info of the chapter file, read (and recorded) when there's
// none or the file changed since.
func (c *Core) chapterInfo(path string) (storage.ChapterInfo, error) {
	lib := c.env.Storage.Library()
	info, ok, err := lib.ChapterInfo(path)
	if err != nil {
		return info, err
	}
	if ok && library.InfoCurrent(c.env.FS, path, info) {
		return info, nil
	}
	if info, err = library.ReadChapterInfo(c.env.FS, path); err != nil {
		return info, err
	}
	return info, lib.SetChapterInfo(path, info)
}

// NoteChapterInfo records the info of a chapter the reader opened (its dimensions read)
// when it has none or the file changed, in the background: the reader read the headers
// anyway.
func (c *Core) NoteChapterInfo(ch *pages.Chapter) {
	go func() {
		lib := c.env.Storage.Library()
		info, ok, err := lib.ChapterInfo(ch.Path)
		if err != nil || ok && library.InfoCurrent(c.env.FS, ch.Path, info) {
			return
		}
		h, _, err := library.StatFile(c.env.FS, ch.Path)
		if err != nil {
			return
		}
		if err := lib.SetChapterInfo(ch.Path, library.ChapterInfoOf(ch, h.Size, h.MTime)); err != nil {
			log.Warn("%s", err)
		}
	}()
}

// fillChapterInfo reads the info of the chapters that have none (a scan's, with
// jobs.scan.chapter_info or --info), how many it read; a file that can't be read is
// logged.
func (c *Core) fillChapterInfo(ctx context.Context) (int, error) {
	lib := c.env.Storage.Library()
	todo, err := lib.WithoutChapterInfo(0)
	if err != nil {
		return 0, err
	}
	n := 0
	for i, dl := range todo {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		report(ctx, library.Progress{Message: "reading chapter info", Done: i, Total: len(todo), Item: filepath.Base(dl.Path)})
		info, err := library.ReadChapterInfo(c.env.FS, dl.Path)
		if err != nil {
			log.Warn("chapter info of %s: %s", dl.Path, err)
			continue
		}
		if err := lib.SetChapterInfo(dl.Path, info); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ChapterDetailLines are the chapter's details as the CLI prints them.
func ChapterDetailLines(d ChapterDetails) []string {
	dl, i := d.Download, d.Info
	itoa := strconv.Itoa
	line := func(label, code string, args map[string]string) string {
		return fmt.Sprintf("%-12s %s", i18n.Text(label, args)+":", i18n.Text(code, args))
	}
	lines := []string{
		dl.Path,
		line("cli.chapter_detail.label.format", "cli.chapter_detail.format", map[string]string{"format": dl.Format, "size": stringutil.HumanSize(i.Size)}),
		line("cli.chapter_detail.label.pages", "cli.chapter_detail.pages", map[string]string{"pages": itoa(i.Pages), "formats": imageFormats(i.ImageFormats)}),
	}
	if i.Width != 0 {
		lines = append(lines, line("cli.chapter_detail.label.page_size", "cli.chapter_detail.page_size", map[string]string{
			"width": itoa(i.Width), "height": itoa(i.Height), "min_width": itoa(i.MinWidth), "max_width": itoa(i.MaxWidth), "min_height": itoa(i.MinHeight), "max_height": itoa(i.MaxHeight),
		}))
	}
	if i.Spreads != 0 {
		lines = append(lines, line("cli.chapter_detail.label.spreads", "cli.chapter_detail.spreads", map[string]string{"spreads": itoa(i.Spreads)}))
	}
	origin := dl.Provider
	if dl.ChapterURL != "" {
		origin += " " + dl.ChapterURL
	}
	lines = append(lines, line("cli.chapter_detail.label.from", "cli.chapter_detail.from", map[string]string{"origin": origin, "date": dl.Downloaded.Format(time.DateOnly)}))
	if dl.Writer != "" {
		lines = append(lines, line("cli.chapter_detail.label.written_by", "cli.chapter_detail.written_by", map[string]string{"writer": dl.Writer}))
	}
	for _, v := range d.Versions {
		args := map[string]string{"version": strconv.FormatInt(v.ID, 10), "label": VersionLabel(v), "size": stringutil.HumanSize(v.Size), "file": library.VersionsDir + "/" + v.File}
		if v.Active {
			lines = append(lines, line("cli.chapter_detail.label.in_use", "cli.chapter_detail.in_use", args))
			continue
		}
		lines = append(lines, line("cli.chapter_detail.label.version", "cli.chapter_detail.version", args))
	}
	return lines
}

// imageFormats is " (jpeg 20, png 2)", "" for none.
func imageFormats(formats map[string]int) string {
	if len(formats) == 0 {
		return ""
	}
	keys := slices.Sorted(maps.Keys(formats))
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, formats[k])
	}
	return " (" + strings.Join(parts, ", ") + ")"
}
