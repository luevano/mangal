package library

import (
	"context"
	"errors"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// ChapterTitles are the titles of the chapters by number: of several with a number (one
// per scanlation group), the first with a title that says more than its number
// ("Chapter 1"), else the first with one.
func ChapterTitles(chapters []mangadata.Chapter) map[float32]string {
	titles := map[float32]string{}
	for _, c := range chapters {
		info := c.Info()
		if t, ok := titles[info.Number]; info.Title != "" && (!ok || OnlyNumber(t, info.Number) && !OnlyNumber(info.Title, info.Number)) {
			titles[info.Number] = info.Title
		}
	}
	return titles
}

// "Chapter 1", "Ch.1", "# 1", "Capítulo 1", "Глава 1", "第1話", "1화", "1"
var numberTitle = regexp.MustCompile(`(?i)^(?:(?:chapter|chap|ch|episode|ep|capítulo|capitulo|capitolo|cap|chapitre|kapitel|kap|rozdział|bölüm|chương|глава|розділ|第)\.?)?\s*#?\s*([0-9]+(?:\.[0-9]+)?)\s*(?:話|话|章|화|회)?\s*[:.\-–—]?$`)

// OnlyNumber is true for a title that's only the chapter's number ("Chapter 1", "Ch. 1").
func OnlyNumber(title string, number float32) bool {
	m := numberTitle.FindStringSubmatch(strings.TrimSpace(title))
	if m == nil {
		return false
	}
	n, err := strconv.ParseFloat(m[1], 32)
	return err == nil && float32(n) == number
}

// retitles is true when title replaces current, the chapter's title: a title that's only
// the number never replaces one that says more.
func retitles(current, title string, number float32) bool {
	if title == "" || title == current {
		return false
	}
	return current == "" || OnlyNumber(current, number) || !OnlyNumber(title, number)
}

// Retitler gives the downloaded chapters of a library manga the titles another source has
// for their numbers: the files get the names the chapter name template gives them and,
// zips with a ComicInfo.xml, its Title.
type Retitler struct {
	Files
	Loaders []libmangal.ProviderLoader
	// ChapterName is the chapter name template.
	ChapterName func(libmangal.NameInput) string
	// Only are the downloads to retitle (paths), with a title that's only the number too;
	// nil: every one a title says more for.
	Only []string
	// VolumeTitles are the titles of the chapters whose numbers the source has under two
	// volumes, by {volume, number} (VolumeTitles): for the ones the library keeps apart.
	VolumeTitles map[[2]float32]string
}

// VolumeTitles are ChapterTitles by volume of the numbers the chapters have under two.
func VolumeTitles(chapters []mangadata.Chapter) map[[2]float32]string {
	byVolume := map[float32]map[float32][]mangadata.Chapter{}
	for _, c := range chapters {
		n, v := c.Info().Number, c.Volume().Info().Number
		if v == 0 {
			continue
		}
		if byVolume[n] == nil {
			byVolume[n] = map[float32][]mangadata.Chapter{}
		}
		byVolume[n][v] = append(byVolume[n][v], c)
	}
	out := map[[2]float32]string{}
	for n, volumes := range byVolume {
		if len(volumes) < 2 {
			continue
		}
		for v, list := range volumes {
			out[[2]float32{v, n}] = ChapterTitles(list)[n]
		}
	}
	return out
}

// Retitle is a downloaded chapter's new title.
type Retitle struct {
	Download storage.Download
	Title    string
	// To is the file's new path, Download.Path when its name stays.
	To string
	// ComicInfo is set when the file's ComicInfo.xml gets the title too.
	ComicInfo bool
	// Skip is why it isn't retitled.
	Skip string
}

// KeptTitle is a downloaded chapter that keeps its title.
type KeptTitle struct {
	Download storage.Download
	// Title is what the other source has, Number set when it's only the number.
	Title  string
	Number bool
}

// RetitlePlan is what retitling a library manga's chapters does.
type RetitlePlan struct {
	Manga storage.Manga
	// From is the provider's manga the titles are from.
	From     storage.Source
	Retitles []Retitle
	// Kept are the downloads whose title stays, though From has one for their number.
	Kept []KeptTitle
	// Unmatched are the downloads without a title for their number.
	Unmatched []storage.Download
}

// PlanRetitle plans giving the manga's downloads the titles (by chapter number) of the
// provider's manga from: those whose title is another one.
func (r Retitler) PlanRetitle(m storage.Manga, from storage.Source, titles map[float32]string) (RetitlePlan, error) {
	if r.ChapterName == nil {
		return RetitlePlan{}, errors.New("no chapter name template")
	}
	plan := RetitlePlan{Manga: m, From: from}
	downloads, err := r.Library.Downloads(m.ID)
	if err != nil {
		return plan, err
	}
	tags, err := r.Library.VolumeTags(m.ID, downloads)
	if err != nil {
		return plan, err
	}
	taken := map[string]bool{}
	apart := storage.ApartNumbers(downloads)
	lowestFirst(downloads, apart)
	for _, dl := range downloads {
		title := titles[dl.Chapter]
		// a number that restarts there too: only its volume's title will do
		if apart[dl.Chapter] {
			for k := range r.VolumeTitles {
				if k[1] == dl.Chapter {
					title = r.VolumeTitles[[2]float32{dl.Volume, dl.Chapter}]
					break
				}
			}
		}
		if title == "" {
			plan.Unmatched = append(plan.Unmatched, dl)
			continue
		}
		retitle := retitles(dl.ChapterTitle, title, dl.Chapter)
		if r.Only != nil {
			retitle = title != dl.ChapterTitle && slices.Contains(r.Only, dl.Path)
		}
		if !retitle {
			plan.Kept = append(plan.Kept, KeptTitle{Download: dl, Title: title, Number: OnlyNumber(title, dl.Chapter)})
			continue
		}
		rt := Retitle{Download: dl, Title: title, To: dl.Path}
		renamed := dl
		renamed.ChapterTitle = title
		renamed.Volume = tags.In(dl.Chapter, dl.Volume)
		if name := chapterFileName(r.ChapterName, r.Loaders, renamed); name != "" {
			rt.To = filepath.Join(filepath.Dir(dl.Path), name)
			if apart[dl.Chapter] {
				if rt.To, err = volumeName(r.FS, renamed, rt.To, taken); err != nil {
					return plan, err
				}
			}
		}
		if exists, err := afero.Exists(r.FS, dl.Path); err != nil {
			return plan, err
		} else if !exists {
			rt.Skip = "the file is missing (a library scan finds it)"
			plan.Retitles = append(plan.Retitles, rt)
			continue
		}
		if IsPacked(dl.Path) {
			rt.Skip = SkipPacked
			plan.Retitles = append(plan.Retitles, rt)
			continue
		}
		if rt.To != dl.Path {
			switch exists, err := afero.Exists(r.FS, rt.To); {
			case err != nil:
				return plan, err
			case exists && !sameFile(r.FS, dl.Path, rt.To):
				rt.Skip = "a file of that name exists"
			case taken[rt.To]:
				rt.Skip = "another chapter gets that name"
			}
			taken[rt.To] = true
		}
		if rt.ComicInfo, err = hasComicInfo(r.FS, dl); err != nil {
			return plan, err
		}
		plan.Retitles = append(plan.Retitles, rt)
	}
	return plan, nil
}

// ToDo are the retitles not skipped.
func (p RetitlePlan) ToDo() []Retitle {
	return slices.DeleteFunc(slices.Clone(p.Retitles), func(r Retitle) bool { return r.Skip != "" })
}

// Lines describe the plan.
func (p RetitlePlan) Lines() []string { return i18n.Strings(p.Texts()) }

// Texts are Lines as messages of the dictionary.
func (p RetitlePlan) Texts() []i18n.Msg {
	var out []i18n.Msg
	for _, r := range p.Retitles {
		out = append(out, r.Text())
		if r.To != r.Download.Path {
			out = append(out, msg("plan.line.retitle.file", "from", filepath.Base(r.Download.Path), "to", filepath.Base(r.To)))
		}
	}
	if len(p.Unmatched) != 0 {
		var numbers []string
		for _, dl := range p.Unmatched {
			n := stringutil.FormatFloat32(dl.Chapter)
			if !slices.Contains(numbers, n) {
				numbers = append(numbers, n)
			}
		}
		out = append(out, msg("plan.line.retitle.no_title", "chapters", strings.Join(numbers, ", ")))
	}
	return out
}

// Line describes the retitle.
func (r Retitle) Line() string { return r.Text().String() }

// Text is Line as a message of the dictionary.
func (r Retitle) Text() i18n.Msg {
	code := "plan.line.retitle.chapter"
	switch {
	case r.Skip != "":
		code = "plan.line.retitle.chapter_skipped"
	case r.ComicInfo:
		code = "plan.line.retitle.chapter_comicinfo"
	}
	return msg(code, "chapter", stringutil.FormatFloat32(r.Download.Chapter), "format", string(r.Download.Format), "from", r.Download.ChapterTitle, "to", r.Title, "skip", r.Skip)
}

// ApplyRetitleContext retitles the planned chapters, each one whole or not at all: a zip
// with a ComicInfo.xml is written anew, the original goes to the trash. onDone (may be
// nil) is told each retitle's index in plan.ToDo() and its error; it stops when ctx is
// done.
func (r Retitler) ApplyRetitleContext(ctx context.Context, plan RetitlePlan, onDone func(i int, err error)) error {
	todo := plan.ToDo()
	batch := newTrashBatch()
	for i, rt := range todo {
		if err := ctx.Err(); err != nil {
			return err
		}
		report(ctx, Progress{Message: "retitling", Done: i + 1, Total: len(todo), Item: rt.Title})
		err := r.retitle(ctx, batch, rt, plan.From)
		if onDone != nil {
			onDone(i, err)
		}
	}
	return nil
}

// retitle retitles one chapter, moving back what it moved when it fails.
func (r Retitler) retitle(ctx context.Context, batch string, rt Retitle, src storage.Source) error {
	from := rt.Download.Path
	m := &mover{ctx: ctx, files: r.Files}
	if rt.ComicInfo {
		dl := rt.Download
		origin := Origin{Provider: dl.Provider, MangaID: dl.MangaID, ChapterURL: dl.ChapterURL, TitleProvider: src.Provider, TitleMangaID: src.MangaID}
		fields := []ComicInfoField{
			{Name: "Title", Set: func(string) string { return rt.Title }},
			{Name: "Notes", Set: func(notes string) string {
				o := origin
				// the download record doesn't have it
				if old, ok := ParseNotes(notes); ok && old.Provider == o.Provider && old.MangaID == o.MangaID {
					o.MangaURL = old.MangaURL
				}
				return SetNotesLine(notes, o)
			}},
		}
		// written in the trash: undoing the retitle moves it back there
		write := func(staged string) error { return writeComicInfoZip(r.FS, from, staged, fields, r.Modes.File) }
		if err := r.replaceFile(batch, "retitled", from, rt.To, write, m.move); err != nil {
			return m.fail(err)
		}
	} else if rt.To != from {
		if err := m.move(from, rt.To); err != nil {
			return err
		}
	}
	var h FileHash
	if rt.ComicInfo {
		var err error
		if h, err = HashFile(r.FS, rt.To); err != nil {
			return m.fail(err)
		}
	}
	if err := r.Library.Retitle(from, rt.To, rt.Title, src); err != nil {
		return m.fail(err)
	}
	if rt.ComicInfo {
		return r.Library.SetHash(rt.To, h.Hash, h.Size, h.MTime, time.Time{})
	}
	return nil
}
