package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/template"
)

// Volumes are which volume the chapters of the library mangas are in, the volumes' covers
// and how a manga's files are laid out by them (MANGA-149, docs/volumes.md). LayoutReq is
// what moves files.
type Volumes interface {
	// List is the manga's volumes with their chapters, those missing too.
	List(ctx context.Context, manga int64) (VolumeList, error)
	// Tag sets the volume of chapters by hand (0 for in none), nil forgets it: a lookup's
	// counts again.
	Tag(ctx context.Context, manga int64, chapters []VolumeChapterRef, volume *float32) (VolumeList, error)
	// PlanTag is what Tag would change, and what else belongs with it by the last lookup.
	PlanTag(ctx context.Context, manga int64, chapters []VolumeChapterRef, volume *float32) (VolumeTagPlan, error)
	// Source is what a site says of the manga's volumes, to compare before using it (Lookup).
	Source(ctx context.Context, manga int64, from VolumeFrom) (VolumeSource, error)
	// Lookup asks a site which volume each chapter is in (its one list), keeping what was
	// set by hand, and the covers of the volumes that have none. With an empty from: the source
	// it used before, else the manga's own.
	Lookup(ctx context.Context, manga int64, from VolumeFrom) (VolumeLookup, error)
	// ChapterSources are the providers the manga's missing chapters can come from, and which
	// each has: by the chapter lists mangal keeps, or with check asking the sites not listed
	// yet (one list each).
	// Languages are the languages the site the volumes were looked up on has chapters in
	// (one request).
	Languages(ctx context.Context, manga int64, numbers []float32) ([]libmangal.ChapterLanguages, error)
	ChapterSources(ctx context.Context, manga int64, chapters []VolumeChapterRef, check bool) (ChapterSources, error)
	// Set sets a volume's title and main cover.
	Set(ctx context.Context, manga int64, v storage.VolumeInfo) (VolumeList, error)
	// SetCover sets the volume a cover is of, its language and its type.
	SetCover(ctx context.Context, manga, cover int64, tags CoverTags) (VolumeList, error)
	// SetCovers is SetCover of several covers at once, all or none.
	SetCovers(ctx context.Context, manga int64, covers []int64, tags CoverTags) (VolumeList, error)
	// FetchCovers keeps the covers of the volumes that have none (of the given ones, else of
	// every one the site has a cover for), from the first of the manga's providers that lists
	// them; in one edition's language (the manga's picked one, VolumeFrom.Locale, else the one
	// with the most). With a picked one, a volume that only has other languages' covers gets
	// its own too.
	FetchCovers(ctx context.Context, manga int64, volumes []float32) (CoverFetch, error)
	// SetLayout sets the manga's own layout, nil for the default. Nothing moves until it's
	// applied (LayoutReq) or, when automatic, the next download.
	SetLayout(ctx context.Context, manga int64, l *Layout) (VolumeList, error)
}

// CoverTags are what's set of a cover, nil leaves one as it is. Volume 0 is the whole
// manga's, "" no language or type.
type CoverTags struct {
	Volume *float32
	Locale *string
	Kind   *string
}

// VolumeChapterRef is a chapter by its number, and the volume its site has it in when the
// numbers restart each volume.
type VolumeChapterRef struct {
	Number float32 `json:"number"`
	Apart  float32 `json:"apart,omitempty"`
}

// VolumeFrom is the site's manga the volumes are looked up on.
type VolumeFrom struct {
	Provider string `json:"provider,omitempty"`
	ID       string `json:"id,omitempty"`
	// Locale is the language to get the volume covers in ("ja"), "" for the site's default.
	Locale string `json:"locale,omitempty"`
}

// Layout is how a manga's files are laid out by volume.
type Layout struct {
	// Kind is config.LayoutNone, LayoutFlat, LayoutFolders or LayoutFiles.
	Kind string `json:"kind"`
	// Format is a volume file's, CBZ for "".
	Format string `json:"format,omitempty"`
	// Pack leaves the chapters only inside the volume file, else they're kept in .chapters/.
	Pack bool `json:"pack,omitempty"`
	// Covers is what goes in front inside it (config.CoversNone, CoversMain, CoversAll).
	Covers string `json:"covers,omitempty"`
	// CoverFile writes the main cover next to it, or in the volume's folder.
	CoverFile bool `json:"cover_file,omitempty"`
	// Auto applies it after each download.
	Auto bool `json:"auto,omitempty"`
	// Process is done to the pages of a volume file's chapters on their way in, nil for
	// nothing; ProcessCovers does it to the covers in front too.
	Process       *Processing `json:"process,omitempty"`
	ProcessCovers bool        `json:"process_covers,omitempty"`
	// From is where the volumes are looked up.
	From VolumeFrom `json:"from,omitzero"`
}

func (l Layout) format() libmangal.Format {
	if f, err := libmangal.FormatString(l.Format); err == nil {
		return f
	}
	return libmangal.FormatCBZ
}

// Validate checks the layout, with its defaults filled in.
func (l *Layout) Validate() error {
	if !slices.Contains([]string{config.LayoutNone, config.LayoutFlat, config.LayoutFolders, config.LayoutFiles}, l.Kind) {
		return invalid("layout %q: none, flat, folders or files", l.Kind)
	}
	l.Covers = cmp.Or(l.Covers, config.CoversMain)
	if !slices.Contains([]string{config.CoversNone, config.CoversMain, config.CoversAll}, l.Covers) {
		return invalid("covers %q: none, main or all", l.Covers)
	}
	l.Format = cmp.Or(l.Format, libmangal.FormatCBZ.String())
	f, err := libmangal.FormatString(l.Format)
	if err != nil || !slices.Contains(library.VolumeFormats, f) {
		return invalid("a volume file can't be a %s", l.Format)
	}
	l.Format = f.String()
	if l.Process != nil {
		if err := l.Process.Validate(); err != nil {
			return err
		}
		// the volume's is
		l.Process.Format = ""
	}
	if l.Kind == config.LayoutFiles && l.Pack && !slices.Contains(library.PackFormats, f) {
		return invalid("chapters can only be packed in a CBZ or ZIP: they couldn't be taken out of a %s", l.Format)
	}
	return nil
}

// VolumeList is a library manga's volumes.
type VolumeList struct {
	Manga int64 `json:"manga"`
	// Layout is the manga's own, nil when it follows Default.
	Layout  *Layout `json:"layout,omitempty"`
	Default Layout  `json:"default"`
	// From is the site's manga picked to look the volumes up on, empty for its own sources.
	From VolumeFrom `json:"from,omitzero"`
	// Sources are the manga's own providers' mangas, asked without a From.
	Sources []VolumeFrom `json:"sources"`
	// Checked is when the volumes were last looked up.
	Checked time.Time `json:"checked,omitzero"`
	// Site is the provider that lookup used, Language the one chapters count in on it
	// (providers.filter.language).
	Site     string        `json:"site,omitempty"`
	Language string        `json:"language,omitempty"`
	Volumes  []VolumeEntry `json:"volumes"`
	// Loose are the downloaded chapters in no volume.
	Loose []VolumeChapter `json:"loose"`
}

// VolumeEntry is a volume of a library manga.
type VolumeEntry struct {
	Number float32 `json:"number"`
	Title  string  `json:"title,omitempty"`
	// Cover is its main cover's id, 0 for none; Covers every one it has.
	Cover  int64   `json:"cover,omitempty"`
	Covers []int64 `json:"covers,omitempty"`
	// Chapters are those downloaded, Missing those a lookup knows and the library lacks.
	Chapters []VolumeChapter    `json:"chapters"`
	Missing  []VolumeChapterRef `json:"missing,omitempty"`
	// Extras are the chapters its site only has in other languages, not downloaded: they
	// aren't missing, nor keep it from being complete.
	Extras []VolumeChapterRef `json:"extras,omitempty"`
	// Complete is when none is missing and a later volume exists.
	Complete bool  `json:"complete"`
	Size     int64 `json:"size"`
	// File is the volume's file, Stale when it isn't what applying the layout would make.
	File  *storage.VolumeFile `json:"file,omitempty"`
	Stale bool                `json:"stale,omitempty"`
	// OnDisk is how its chapters are on disk now (VolumeInFile, …), "" with none downloaded.
	OnDisk string `json:"on_disk,omitempty"`
	// FileName and FolderName are what the name templates give it (download.volume.file_template,
	// without the extension, and name_template).
	FileName   string `json:"file_name"`
	FolderName string `json:"folder_name"`
	// Make is how a file made by hand is made, nil for one that follows the layout.
	Make *VolumeMake `json:"make,omitempty"`
	// Book is what its file has in it, or would.
	Book *VolumeBook `json:"book,omitempty"`
	// Misplaced are the chapters the site also lists in it that don't fit, left out of it.
	Misplaced []MisplacedChapter `json:"misplaced,omitempty"`
}

// VolumeEntry.OnDisk: in its file, the chapters' own kept or not; in its folder; or in files of
// their own, the volume only known here: its layout can be applied now (ready), once it's
// complete (waits), or it has none (separate).
const (
	VolumeInFile   = "file"
	VolumePacked   = "packed"
	VolumeInFolder = "folder"
	VolumeReady    = "ready"
	VolumeWaiting  = "waits"
	VolumeSeparate = "separate"
)

// MisplacedChapter is a chapter a site lists in a volume it doesn't fit, not dismissed.
type MisplacedChapter struct {
	storage.Misplaced
	// Key dismisses it, as a health finding (L17).
	Key string `json:"key"`
}

// VolumeBook is a volume's file from front to back: the covers' ids, then its chapters.
type VolumeBook struct {
	Covers   []int64         `json:"covers,omitempty"`
	Chapters []VolumeChapter `json:"chapters"`
}

// VolumeChapter is a downloaded chapter in its volume.
type VolumeChapter struct {
	VolumeChapterRef
	Title string `json:"title,omitempty"`
	Path  string `json:"path"`
	// Source is who says its volume: storage.VolumeManual, a provider, "" for its download.
	Source string `json:"source,omitempty"`
	Packed bool   `json:"packed,omitempty"`
	// InFile is when its volume's file has it.
	InFile bool  `json:"in_file,omitempty"`
	Size   int64 `json:"size"`

	dl storage.Download
}

// VolumeLookup is what a lookup found.
type VolumeLookup struct {
	VolumeList
	Used VolumeFrom `json:"used,omitzero"`
	// Found is how many chapters got a volume, 0 when the site has none.
	Found int `json:"found"`
	// Covers is how many volume covers it added; CoversError why it couldn't.
	Covers      int    `json:"covers"`
	CoversError string `json:"covers_error,omitempty"`
	// CoversOther is how many of them aren't in the picked language, the site lacking it.
	CoversOther int `json:"covers_other,omitempty"`
	// FilesDue is when the manga's files follow its layout on their own and the lookup left some
	// to update: mangal serve queues that as the job Job, elsewhere the caller applies it.
	FilesDue bool  `json:"files_due,omitempty"`
	Job      int64 `json:"job,omitempty"`
}

// VolumeTagPlan is what setting the volume of chapters would do.
type VolumeTagPlan struct {
	// Changes are the chapters whose volume changes, Same how many have it already.
	Changes []VolumeTagChange `json:"changes"`
	Same    int               `json:"same"`
	// Unknown are the chapters no lookup nor download says a volume of (automatic).
	Unknown []VolumeChapterRef `json:"unknown"`
	// Together are the chapters the last lookup has in the same volume that would stay out of
	// it, Missing those of the volume (or that would join it) not downloaded.
	Together []VolumeChapterRef `json:"together"`
	Missing  []VolumeChapterRef `json:"missing"`
	// Files are the volumes whose file would be out of date.
	Files []float32 `json:"files"`
	// Checked is when the volumes were last looked up, zero for never: then nobody knows what
	// else belongs together.
	Checked time.Time `json:"checked,omitzero"`
}

// VolumeTagChange is a chapter's volume before and after, 0 for none.
type VolumeTagChange struct {
	VolumeChapterRef
	Title string  `json:"title,omitempty"`
	From  float32 `json:"from"`
	To    float32 `json:"to"`
	// Source is who says To: storage.VolumeManual, a provider, "" for the download's.
	Source string `json:"source,omitempty"`
}

// VolumeSource is what a site says of a manga's volumes.
type VolumeSource struct {
	From    VolumeFrom     `json:"from"`
	Volumes []SourceVolume `json:"volumes"`
	// Chapters is how many chapters it gives a volume; Matched how many of the manga's
	// Downloaded ones.
	Chapters   int `json:"chapters"`
	Matched    int `json:"matched"`
	Downloaded int `json:"downloaded"`
	// Covers is how many volumes it has a cover of, Locales the languages of its covers.
	Covers  int      `json:"covers"`
	Locales []string `json:"locales,omitempty"`
}

// SourceVolume is a volume as a site has it.
type SourceVolume struct {
	Number   float32   `json:"number"`
	Chapters []float32 `json:"chapters"`
	// Downloaded is how many of them the library has.
	Downloaded int `json:"downloaded"`
	// Cover is its image's url, a small one when the site has it; ByLocale the one of each
	// language.
	Cover    string            `json:"cover,omitempty"`
	ByLocale map[string]string `json:"by_locale,omitempty"`
}

type localVolumes struct{ core *Core }

// mangaVolumes is what the volumes of a manga are worked out from.
type mangaVolumes struct {
	m         storage.Manga
	list      VolumeList
	downloads []storage.Download
	covers    []storage.Cover
	files     []storage.VolumeFile
	// layout is the one that applies
	layout Layout
}

// layoutOf is the manga's own layout, nil for the default.
func (c *Core) layoutOf(manga int64) (*Layout, error) {
	v, err := c.env.Storage.Library().Layout(manga)
	if err != nil || v == "" {
		return nil, err
	}
	var l Layout
	if err := json.Unmarshal([]byte(v), &l); err != nil {
		return nil, fmt.Errorf("layout of library manga %d: %w", manga, err)
	}
	return &l, nil
}

func defaultLayout() Layout {
	v := config.Download.Volume
	l := Layout{Kind: v.Layout.Get(), Format: v.Format.Get().String(), Pack: v.Chapters.Get() == config.ChaptersPack && v.Layout.Get() == config.LayoutFiles,
		Covers: v.Covers.Get(), CoverFile: v.CoverFile.Get(), Auto: v.Auto.Get()}
	if id := v.ProcessProfile.Get(); id != 0 {
		l.Process, l.ProcessCovers = &Processing{Profile: int64(id)}, v.ProcessCovers.Get()
	}
	return l
}

// resolveLayout is the layout that applies: the manga's own, else the default (with where
// the manga's volumes are looked up).
func resolveLayout(own *Layout) Layout {
	if own == nil {
		return defaultLayout()
	}
	if own.Kind == "" {
		l := defaultLayout()
		l.From = own.From
		return l
	}
	return *own
}

func (c *Core) mangaVolumes(m storage.Manga) (mangaVolumes, error) {
	out := mangaVolumes{m: m}
	lib := c.env.Storage.Library()
	downloads, err := lib.Downloads(m.ID)
	if err != nil {
		return out, err
	}
	out.downloads = downloads
	tags, err := lib.ChapterVolumes(m.ID)
	if err != nil {
		return out, err
	}
	infos, err := lib.Volumes(m.ID)
	if err != nil {
		return out, err
	}
	if out.files, err = lib.VolumeFiles(m.ID); err != nil {
		return out, err
	}
	if out.covers, err = lib.Covers(m.ID); err != nil {
		return out, err
	}
	own, err := c.layoutOf(m.ID)
	if err != nil {
		return out, err
	}
	out.layout = resolveLayout(own)
	if own != nil && own.Kind == "" {
		own = nil
	}
	l := VolumeList{Manga: m.ID, Layout: own, From: out.layout.From, Default: defaultLayout(), Volumes: []VolumeEntry{}, Loose: []VolumeChapter{}, Sources: ownSources(m)}
	if l.Checked, err = lib.VolumesChecked(m.ID); err != nil {
		return out, err
	}

	l.Language = config.Providers.Filter.Language.Get()
	for _, t := range tags {
		l.Site = cmp.Or(l.Site, t.Site)
	}
	byNumber := map[float32]*VolumeEntry{}
	entry := func(n float32) *VolumeEntry {
		if byNumber[n] == nil {
			byNumber[n] = &VolumeEntry{Number: n, Chapters: []VolumeChapter{}}
		}
		return byNumber[n]
	}
	volumeTags := storage.NewVolumeTags(tags, downloads)
	have := map[VolumeChapterRef]bool{}
	for _, d := range downloads {
		if !d.Gone.IsZero() {
			continue
		}
		ch := VolumeChapter{Number: d.Chapter, Title: d.ChapterTitle, Path: c.rel(d.Path), Packed: library.IsPacked(d.Path), InFile: library.InVolumeFile(d.Path), Size: d.Size, dl: d}
		ch.Apart = volumeTags.Apart(d)
		if t, ok := volumeTags.Tag(d.Chapter, d.Volume); ok {
			ch.Source = t.Source
		}
		have[ch.VolumeChapterRef] = true
		if v := volumeTags.Of(d); v != 0 {
			e := entry(v)
			e.Chapters = append(e.Chapters, ch)
			e.Size += d.Size
		} else {
			l.Loose = append(l.Loose, ch)
		}
	}
	for _, t := range tags {
		if ref := (VolumeChapterRef{t.Number, t.Apart}); t.Volume != 0 && !have[ref] {
			e := entry(t.Volume)
			if t.OtherLanguage {
				e.Extras = append(e.Extras, ref)
			} else {
				e.Missing = append(e.Missing, ref)
			}
		}
	}
	for _, cv := range slices.Backward(out.covers) {
		if cv.Volume != 0 {
			e := entry(cv.Volume)
			e.Covers = append(e.Covers, cv.ID)
			if e.Cover == 0 {
				e.Cover = cv.ID
			}
		}
	}
	for _, i := range infos {
		e := entry(i.Number)
		e.Title = i.Title
		if slices.ContainsFunc(out.covers, func(cv storage.Cover) bool { return cv.ID == i.Cover }) {
			e.Cover = i.Cover
			if !slices.Contains(e.Covers, i.Cover) {
				e.Covers = append([]int64{i.Cover}, e.Covers...)
			}
		}
	}
	for i, f := range out.files {
		e := entry(f.Volume)
		e.File = &out.files[i]
		e.Make = madeOf(f).Make
	}
	strays, err := c.misplaced(m.ID)
	if err != nil {
		return out, err
	}
	for _, s := range strays {
		e := entry(s.Volume)
		e.Misplaced = append(e.Misplaced, s)
	}
	order := func(a, b VolumeChapter) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Apart, b.Apart), cmp.Compare(a.Path, b.Path))
	}
	last := float32(0)
	for n, e := range byNumber {
		if len(e.Chapters)+len(e.Missing)+len(e.Extras) != 0 {
			last = max(last, n)
		}
	}
	for _, e := range byNumber {
		slices.SortFunc(e.Chapters, order)
		e.Complete = len(e.Chapters) != 0 && len(e.Missing) == 0 && e.Number < last
		l.Volumes = append(l.Volumes, *e)
	}
	slices.SortFunc(l.Volumes, func(a, b VolumeEntry) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(l.Loose, order)
	out.list = l
	return out, nil
}

func (v localVolumes) List(_ context.Context, manga int64) (VolumeList, error) {
	m, err := v.core.manga(manga)
	if err != nil {
		return VolumeList{}, err
	}
	mv, err := v.core.mangaVolumes(m)
	if err != nil {
		return VolumeList{}, err
	}
	layout := mv.layout
	// what a file per volume would have, whatever the layout is now
	layout.Covers = cmp.Or(layout.Covers, config.CoversMain)
	for i, e := range mv.list.Volumes {
		if len(e.Chapters) == 0 {
			continue
		}
		b := v.core.volumeBuild(mv, layout, e, e.Make)
		mv.list.Volumes[i].Book = &b.book
		if e.Make != nil {
			// for another go at it: the chapters as they are now, and nothing done twice
			mk := *e.Make
			mk.Chapters = nil
			for _, rc := range e.Make.Chapters {
				for _, ch := range b.book.Chapters {
					if !ch.Packed && library.ChapterName(ch.Path) == library.ChapterName(rc.Path) {
						rc.Path = ch.Path
						mk.Chapters = append(mk.Chapters, rc)
					}
				}
			}
			mv.list.Volumes[i].Make = &mk
		}
		if e.File != nil {
			mv.list.Volumes[i].Stale = layout.Kind != config.LayoutFiles && e.Make == nil || e.File.Built != "" && b.key != e.File.Built
		}
		mv.list.Volumes[i].OnDisk = v.core.volumeOnDisk(mv, e)
		in := v.core.volumeInput(mv.m, e.Number)
		mv.list.Volumes[i].FileName, mv.list.Volumes[i].FolderName = template.VolumeFile(in), template.Volume(in)
	}
	return mv.list, nil
}

// known is how many volumes have chapters, here or on the site: a manga with one stays flat.
func (mv mangaVolumes) known() int {
	n := 0
	for _, e := range mv.list.Volumes {
		if len(e.Chapters)+len(e.Missing)+len(e.Extras) != 0 {
			n++
		}
	}
	return n
}

func (c *Core) volumeOnDisk(mv mangaVolumes, e VolumeEntry) string {
	if e.File != nil {
		if e.File.Packed {
			return VolumePacked
		}
		return VolumeInFile
	}
	folder := filepath.Join(mv.m.Path(), template.Volume(c.volumeInput(mv.m, e.Number)))
	inFolder := !slices.ContainsFunc(e.Chapters, func(ch VolumeChapter) bool { return filepath.Dir(ch.dl.Path) != folder })
	switch mv.layout.Kind {
	case config.LayoutFiles:
		if e.Complete {
			return VolumeReady
		}
		if !inFolder {
			return VolumeWaiting
		}
	case config.LayoutFolders:
		if !inFolder && mv.known() > 1 {
			return VolumeReady
		}
	}
	if inFolder {
		return VolumeInFolder
	}
	return VolumeSeparate
}

func (v localVolumes) Tag(ctx context.Context, manga int64, chapters []VolumeChapterRef, volume *float32) (VolumeList, error) {
	if len(chapters) == 0 {
		return VolumeList{}, invalid("give the chapters")
	}
	if volume != nil && *volume < 0 {
		return VolumeList{}, invalid("volume %g: 0 for none, or its number", *volume)
	}
	if _, err := v.core.manga(manga); err != nil {
		return VolumeList{}, err
	}
	set := make([]storage.ChapterVolume, len(chapters))
	for i, ch := range chapters {
		set[i] = storage.ChapterVolume{Number: ch.Number, Apart: ch.Apart}
		if volume != nil {
			set[i].Volume = *volume
		}
	}
	lib := v.core.env.Storage.Library()
	do := lib.SetChapterVolumes
	if volume == nil {
		do = lib.ClearChapterVolumes
	}
	if err := do(manga, set); err != nil {
		return VolumeList{}, err
	}
	return v.List(ctx, manga)
}

func (v localVolumes) PlanTag(_ context.Context, manga int64, chapters []VolumeChapterRef, volume *float32) (VolumeTagPlan, error) {
	out := VolumeTagPlan{Changes: []VolumeTagChange{}, Unknown: []VolumeChapterRef{}, Together: []VolumeChapterRef{}, Missing: []VolumeChapterRef{}, Files: []float32{}}
	if len(chapters) == 0 || volume != nil && *volume < 0 {
		return out, invalid("give the chapters, and a volume (0 for none)")
	}
	m, err := v.core.manga(manga)
	if err != nil {
		return out, err
	}
	mv, err := v.core.mangaVolumes(m)
	if err != nil {
		return out, err
	}
	tags, err := v.core.env.Storage.Library().ChapterVolumes(manga)
	if err != nil {
		return out, err
	}
	out.Checked = mv.list.Checked
	byRef := make(map[VolumeChapterRef]storage.ChapterVolume, len(tags))
	for _, t := range tags {
		byRef[VolumeChapterRef{t.Number, t.Apart}] = t
	}
	// each chapter's volume now, the downloaded ones' first
	now, have := map[VolumeChapterRef]float32{}, map[VolumeChapterRef]VolumeChapter{}
	files := map[float32]bool{}
	for _, e := range mv.list.Volumes {
		for _, ch := range e.Chapters {
			now[ch.VolumeChapterRef], have[ch.VolumeChapterRef] = e.Number, ch
		}
		for _, ref := range e.Missing {
			now[ref] = e.Number
		}
		files[e.Number] = e.File != nil
	}
	for _, ch := range mv.list.Loose {
		have[ch.VolumeChapterRef] = ch
	}
	own := storage.NewVolumeTags(nil, mv.downloads)
	picked, targets, stale := map[VolumeChapterRef]bool{}, map[float32]bool{}, map[float32]bool{}
	for _, ref := range chapters {
		if picked[ref] {
			continue
		}
		picked[ref] = true
		ch, t := have[ref], byRef[ref]
		c := VolumeTagChange{VolumeChapterRef: ref, Title: ch.Title, From: now[ref]}
		switch {
		case volume != nil:
			c.To, c.Source = *volume, storage.VolumeManual
		case t.Site != "":
			c.To, c.Source = t.SiteVolume, t.Site
		default:
			if c.To = own.Of(ch.dl); c.To == 0 {
				out.Unknown = append(out.Unknown, ref)
			}
		}
		if c.To != 0 {
			targets[c.To] = true
			if t.SiteVolume != 0 {
				targets[t.SiteVolume] = true
			}
		}
		if c.From == c.To {
			out.Same++
			continue
		}
		out.Changes = append(out.Changes, c)
		stale[c.From], stale[c.To] = true, true
	}
	for _, t := range tags {
		ref := VolumeChapterRef{t.Number, t.Apart}
		_, down := have[ref]
		together := false
		// in none, nothing goes together; one put elsewhere by hand stays there
		if volume != nil && *volume > 0 && !picked[ref] && targets[t.SiteVolume] && now[ref] != *volume && t.Source != storage.VolumeManual {
			together = true
			out.Together = append(out.Together, ref)
		}
		in := now[ref]
		if picked[ref] && volume != nil {
			in = *volume
		} else if picked[ref] {
			in = t.SiteVolume
		}
		if !down && in != 0 && (together || (volume == nil || *volume == in) && targets[in]) {
			out.Missing = append(out.Missing, ref)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(stale)) {
		if files[n] {
			out.Files = append(out.Files, n)
		}
	}
	return out, nil
}

func (v localVolumes) Source(ctx context.Context, manga int64, from VolumeFrom) (VolumeSource, error) {
	c := v.core
	out := VolumeSource{From: from, Volumes: []SourceVolume{}}
	if from.Provider == "" || from.ID == "" {
		return out, invalid("give the provider and its manga's id")
	}
	m, err := c.manga(manga)
	if err != nil {
		return out, err
	}
	list, err := c.siteVolumes(ctx, from, m.Title, true, true)
	if errors.Is(err, libmangal.ErrMangaVolumeListUnsupported) {
		list, err = c.siteVolumes(ctx, from, m.Title, false, true)
	}
	if err != nil {
		return out, err
	}
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return out, err
	}
	found := volumes.Assign(list)
	have := map[float32]bool{}
	for _, d := range downloads {
		have[d.Chapter] = have[d.Chapter] || d.Gone.IsZero()
	}
	tags := storage.NewVolumeTags(found, nil)
	for _, d := range downloads {
		if d.Gone.IsZero() {
			out.Downloaded++
			if tags.Of(d) != 0 {
				out.Matched++
			}
		}
	}
	byNumber := map[float32]*SourceVolume{}
	need := map[float32]bool{}
	for _, f := range found {
		e := byNumber[f.Volume]
		if e == nil {
			e = &SourceVolume{Number: f.Volume}
			byNumber[f.Volume], need[f.Volume] = e, true
		}
		e.Chapters = append(e.Chapters, f.Number)
		if have[f.Number] {
			e.Downloaded++
		}
		out.Chapters++
	}
	all, err := c.siteCovers(ctx, from)
	if err != nil && !errors.Is(err, libmangal.ErrMangaCoversUnsupported) {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		log.Warn("covers of %s %q: %s", from.Provider, from.ID, err)
	}
	covers := pickCovers(all, "", func(n float32) bool { return need[n] })
	for _, mc := range all {
		e := byNumber[coverVolume(mc.Volume)]
		if e == nil || mc.Locale == "" {
			continue
		}
		if e.ByLocale == nil {
			e.ByLocale = map[string]string{}
		}
		if e.ByLocale[mc.Locale] == "" {
			e.ByLocale[mc.Locale] = cmp.Or(mc.Thumbnail, mc.URL)
		}
		if !slices.Contains(out.Locales, mc.Locale) {
			out.Locales = append(out.Locales, mc.Locale)
		}
	}
	slices.Sort(out.Locales)
	for _, n := range slices.Sorted(maps.Keys(byNumber)) {
		if cv, ok := covers[n]; ok {
			byNumber[n].Cover = cmp.Or(cv.Thumbnail, cv.URL)
			out.Covers++
		}
		out.Volumes = append(out.Volumes, *byNumber[n])
	}
	return out, nil
}

// misplaced are the manga's misplaced chapters, without the dismissed ones.
func (c *Core) misplaced(manga int64) ([]MisplacedChapter, error) {
	list, err := c.env.Storage.Library().Misplaced(manga)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	ignored, err := storage.HealthIgnores{DB: c.env.Storage.Data}.List()
	if err != nil {
		return nil, err
	}
	var out []MisplacedChapter
	for _, x := range list {
		subject := fmt.Sprintf("manga/%d/%s", manga, health.MisplacedPart(x.Volume, x.Number))
		if !slices.ContainsFunc(ignored, func(i storage.HealthIgnore) bool { return i.Check == "L17" && i.Subject == subject }) {
			out = append(out, MisplacedChapter{Misplaced: x, Key: "L17/" + subject})
		}
	}
	return out, nil
}

// ownSources are the manga's own providers' mangas, still there.
func ownSources(m storage.Manga) []VolumeFrom {
	out := []VolumeFrom{}
	for _, s := range m.Sources {
		if s.Gone.IsZero() {
			out = append(out, VolumeFrom{Provider: s.Provider, ID: s.MangaID})
		}
	}
	return out
}

func (v localVolumes) Set(ctx context.Context, manga int64, info storage.VolumeInfo) (VolumeList, error) {
	if info.Number <= 0 {
		return VolumeList{}, invalid("volume %g: give its number", info.Number)
	}
	if info.Cover != 0 {
		if _, _, err := v.core.cover(manga, info.Cover); err != nil {
			return VolumeList{}, err
		}
	} else if _, err := v.core.manga(manga); err != nil {
		return VolumeList{}, err
	}
	info.Title = strings.TrimSpace(info.Title)
	if err := v.core.env.Storage.Library().SetVolume(manga, info); err != nil {
		return VolumeList{}, err
	}
	return v.List(ctx, manga)
}

func (v localVolumes) SetCover(ctx context.Context, manga, cover int64, tags CoverTags) (VolumeList, error) {
	return v.SetCovers(ctx, manga, []int64{cover}, tags)
}

func (v localVolumes) SetCovers(ctx context.Context, manga int64, covers []int64, tags CoverTags) (VolumeList, error) {
	if tags.Volume != nil && *tags.Volume < 0 {
		return VolumeList{}, invalid("volume %g: 0 for the whole manga, or its number", *tags.Volume)
	}
	if len(covers) == 0 {
		return VolumeList{}, invalid("the covers to set are needed")
	}
	for _, cover := range covers {
		if _, _, err := v.core.cover(manga, cover); err != nil {
			return VolumeList{}, err
		}
	}
	trimmed := func(s *string, f func(string) string) *string {
		if s == nil {
			return nil
		}
		return new(f(strings.TrimSpace(*s)))
	}
	// sites write their languages in lower case
	if err := v.core.env.Storage.Library().TagCovers(manga, covers, tags.Volume, trimmed(tags.Locale, strings.ToLower), trimmed(tags.Kind, func(s string) string { return s })); err != nil {
		return VolumeList{}, err
	}
	return v.List(ctx, manga)
}

func (v localVolumes) FetchCovers(ctx context.Context, manga int64, wanted []float32) (CoverFetch, error) {
	c := v.core
	m, err := c.manga(manga)
	if err != nil {
		return CoverFetch{}, err
	}
	mv, err := c.mangaVolumes(m)
	if err != nil {
		return CoverFetch{}, err
	}
	locale := mv.layout.From.Locale
	had, inLocale := map[float32]bool{}, map[float32]bool{}
	for _, e := range mv.list.Volumes {
		had[e.Number] = len(e.Covers) != 0
	}
	for _, cv := range mv.covers {
		if locale != "" && cv.Locale == locale {
			inLocale[cv.Volume] = true
		}
	}
	// every volume the site has a cover for, those with nothing downloaded too; a "1.2" no
	// chapter is in is another edition's cover, not a volume
	need := func(n float32) bool {
		missing := !had[n] || locale != "" && !inLocale[n]
		if len(wanted) != 0 {
			return n > 0 && missing && slices.Contains(wanted, n)
		}
		_, known := had[n]
		return n > 0 && missing && (known || n == float32(int(n)))
	}
	var tries []VolumeFrom
	if mv.layout.From != (VolumeFrom{}) {
		tries = append(tries, mv.layout.From)
	}
	tries = append(tries, ownSources(m)...)
	var errs []error
	listed := false
	for _, t := range tries {
		all, err := c.siteCovers(ctx, t)
		if ctx.Err() != nil {
			return CoverFetch{}, ctx.Err()
		}
		if errors.Is(err, libmangal.ErrMangaCoversUnsupported) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		// known from now on, even with their covers deleted
		var known []float32
		for _, mc := range all {
			if n := coverVolume(mc.Volume); n > 0 && n == float32(int(n)) && !slices.Contains(known, n) {
				known = append(known, n)
			}
		}
		if len(known) != 0 && !listed {
			if err := c.env.Storage.Library().KnownVolumes(manga, known); err != nil {
				return CoverFetch{}, err
			}
		}
		covers := pickCovers(all, locale, need)
		// a volume that has a cover only wants one in the picked language, never another
		maps.DeleteFunc(covers, func(n float32, mc libmangal.MangaCover) bool { return had[n] && mc.Locale != locale })
		listed = listed || len(pickCovers(all, "", func(n float32) bool { return n > 0 })) != 0
		if len(covers) == 0 {
			continue
		}
		var urls []string
		for _, n := range slices.Sorted(maps.Keys(covers)) {
			urls = append(urls, covers[n].URL)
		}
		res, err := c.Covers.AddFrom(ctx, manga, CoverFrom{Source: t.Provider, ID: t.ID, Query: m.Title, Covers: urls})
		if locale != "" {
			for _, cv := range res.Added {
				if cv.Locale != locale {
					res.Other++
				}
			}
		}
		return res, err
	}
	if len(errs) != 0 {
		return CoverFetch{}, errors.Join(errs...)
	}
	// a site has volume covers, only none that is wanted
	if listed {
		return CoverFetch{}, nil
	}
	return CoverFetch{}, &NotFoundError{What: fmt.Sprintf("no provider of %q has covers for its volumes: add them from another manga", m.Title)}
}

// siteCovers are the covers the site lists for its manga.
func (c *Core) siteCovers(ctx context.Context, from VolumeFrom) ([]libmangal.MangaCover, error) {
	cl, release, err := c.Providers.Hold(ctx, from.Provider)
	if err != nil {
		return nil, err
	}
	defer release()
	return cl.MangaCoversContext(ctx, from.ID)
}

// pickCovers are the covers of the needed volumes, one each: the locale's, else (and for a
// volume it lacks) that of the edition with the most.
func pickCovers(list []libmangal.MangaCover, locale string, need func(float32) bool) map[float32]libmangal.MangaCover {
	byLocale := map[string]map[float32]libmangal.MangaCover{}
	var locales []string
	for _, mc := range list {
		n := coverVolume(mc.Volume)
		if !need(n) {
			continue
		}
		if byLocale[mc.Locale] == nil {
			byLocale[mc.Locale] = map[float32]libmangal.MangaCover{}
			locales = append(locales, mc.Locale)
		}
		if _, ok := byLocale[mc.Locale][n]; !ok {
			byLocale[mc.Locale][n] = mc
		}
	}
	// the wanted one, then the most complete edition, the others for what it lacks
	wanted := func(l string) int {
		if locale != "" && l == locale {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(locales, func(a, b string) int {
		return cmp.Or(cmp.Compare(wanted(b), wanted(a)), cmp.Compare(len(byLocale[b]), len(byLocale[a])))
	})
	picked := map[float32]libmangal.MangaCover{}
	for _, l := range locales {
		for n, mc := range byLocale[l] {
			if _, ok := picked[n]; !ok {
				picked[n] = mc
			}
		}
	}
	return picked
}

func (v localVolumes) SetLayout(ctx context.Context, manga int64, l *Layout) (VolumeList, error) {
	if _, err := v.core.manga(manga); err != nil {
		return VolumeList{}, err
	}
	if l != nil {
		if err := v.core.mayProcess(ctx, l.Process); err != nil {
			return VolumeList{}, err
		}
	}
	if err := v.core.setLayout(manga, l); err != nil {
		return VolumeList{}, err
	}
	return v.List(ctx, manga)
}

// setLayout keeps where the volumes are looked up, unless l has another one.
func (c *Core) setLayout(manga int64, l *Layout) error {
	own, err := c.layoutOf(manga)
	if err != nil {
		return err
	}
	var next Layout
	if l != nil {
		if err := l.Validate(); err != nil {
			return err
		}
		next = *l
	}
	if own != nil && next.From == (VolumeFrom{}) {
		next.From = own.From
	}
	raw := ""
	if l != nil || next.From != (VolumeFrom{}) {
		raw = storage.BuiltJSON(next)
	}
	return c.env.Storage.Library().SetLayout(manga, raw)
}

func (v localVolumes) Lookup(ctx context.Context, manga int64, from VolumeFrom) (VolumeLookup, error) {
	m, err := v.core.manga(manga)
	if err != nil {
		return VolumeLookup{}, err
	}
	used, found, err := v.core.lookupVolumes(ctx, m, from)
	if err != nil {
		return VolumeLookup{}, err
	}
	out := VolumeLookup{Used: used, Found: found}
	if found != 0 {
		var none *NotFoundError
		if added, err := v.FetchCovers(ctx, manga, nil); err == nil {
			out.Covers, out.CoversOther = len(added.Added), added.Other
		} else if !errors.As(err, &none) {
			out.CoversError = err.Error()
		}
		if _, out.FilesDue, err = v.core.layoutDue(ctx, manga); err != nil {
			log.Warn("layout of %q: %s", m.Title, err)
		}
	}
	out.VolumeList, err = v.List(ctx, manga)
	return out, err
}

// lookupVolumes asks the site which volume each chapter is in and records it.
func (c *Core) lookupVolumes(ctx context.Context, m storage.Manga, from VolumeFrom) (VolumeFrom, int, error) {
	own, err := c.layoutOf(m.ID)
	if err != nil {
		return from, 0, err
	}
	given := from != VolumeFrom{}
	var tries []VolumeFrom
	switch {
	case given:
		if from.Provider == "" || from.ID == "" {
			return from, 0, invalid("give the provider and its manga's id")
		}
		tries = []VolumeFrom{from}
	default:
		if own != nil && own.From != (VolumeFrom{}) {
			tries = append(tries, own.From)
		}
		tries = append(tries, ownSources(m)...)
		if len(tries) == 0 {
			return from, 0, invalid("%q isn't linked to a provider: pick a manga to take the volumes from", m.Title)
		}
	}
	// a source with a volume list before the others' chapter lists
	var errs []error
	for _, lists := range []bool{true, false} {
		for _, t := range tries {
			volumeList, err := c.siteVolumes(ctx, t, m.Title, lists, given)
			if ctx.Err() != nil {
				return t, 0, ctx.Err()
			}
			if errors.Is(err, libmangal.ErrMangaVolumeListUnsupported) {
				continue
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			found, misplaced := volumes.AssignAll(volumeList)
			c.elsewhere(ctx, m, t.Provider, found)
			// a list without volumes replaces nothing
			if len(found) == 0 {
				continue
			}
			if err := c.env.Storage.Library().LookedUpVolumes(m.ID, t.Provider, found, misplaced, time.Now()); err != nil {
				return t, 0, err
			}
			if given {
				// without a kind it still follows the default
				var l Layout
				if own != nil {
					l = *own
				}
				l.From = t
				if err := c.env.Storage.Library().SetLayout(m.ID, storage.BuiltJSON(l)); err != nil {
					return t, 0, err
				}
			}
			return t, len(found), nil
		}
	}
	if len(errs) != 0 {
		return from, 0, errors.Join(errs...)
	}
	// none of them has volumes: not asked again at every download
	return from, 0, c.env.Storage.Library().LookedUpVolumes(m.ID, "", nil, nil, time.Now())
}

// elsewhere clears OtherLanguage of the chapters the manga's own provider lists: they're to be
// got there, so they count. Without its list whole numbers count, a volume without one could
// have a hole.
func (c *Core) elsewhere(ctx context.Context, m storage.Manga, site string, found []storage.ChapterVolume) {
	whole := func(n float32) bool { return n == float32(int(n)) }
	// asked for whole numbers only: a list isn't worth a 7.5
	ask := slices.ContainsFunc(found, func(v storage.ChapterVolume) bool { return v.OtherLanguage && whole(v.Number) })
	listed, unknown := map[float32]bool{}, false
	for _, src := range m.Sources {
		if src.Provider == site || !src.Gone.IsZero() || config.ProviderDisabled(src.Provider) {
			continue
		}
		list, _, err := c.sourceList(ctx, src.Provider, src.MangaID, ask)
		if err != nil {
			log.Warn("chapters of %q on %s: %s", m.Title, src.Provider, err)
			unknown = true
		}
		for _, ch := range list {
			listed[ch.Info().Number] = true
		}
	}
	for i, v := range found {
		if listed[v.Number] || unknown && whole(v.Number) {
			found[i].OtherLanguage = false
		}
	}
}

func (v localVolumes) Languages(ctx context.Context, manga int64, numbers []float32) ([]libmangal.ChapterLanguages, error) {
	c := v.core
	if len(numbers) == 0 || len(numbers) > 100 {
		return nil, invalid("give 1 to 100 chapters")
	}
	m, err := c.manga(manga)
	if err != nil {
		return nil, err
	}
	mv, err := c.mangaVolumes(m)
	if err != nil {
		return nil, err
	}
	from := mv.list.From
	if from.Provider != mv.list.Site {
		i := slices.IndexFunc(mv.list.Sources, func(s VolumeFrom) bool { return s.Provider == mv.list.Site })
		if i < 0 {
			return nil, &NotFoundError{What: fmt.Sprintf("%q has no manga on the site its volumes are from", m.Title)}
		}
		from = mv.list.Sources[i]
	}
	cl, release, err := c.Providers.Hold(ctx, from.Provider)
	if err != nil {
		return nil, err
	}
	defer release()
	return cl.ChapterLanguagesContext(ctx, from.ID, numbers)
}

// siteVolumes is the site's volume list (lists), or the one its chapter list gives: the
// kept one, listed again only when asked for this manga.
func (c *Core) siteVolumes(ctx context.Context, from VolumeFrom, title string, lists, list bool) ([]libmangal.MangaVolume, error) {
	cl, release, err := c.Providers.Hold(ctx, from.Provider)
	if err != nil {
		if errors.Is(err, client.ErrProviderNotFound) {
			return nil, &NotFoundError{What: err.Error()}
		}
		return nil, err
	}
	defer release()
	if lists {
		return cl.MangaVolumeListContext(ctx, from.ID)
	}
	chapters, _, ok := client.ListedChapters(cl, from.ID)
	if !ok && list {
		manga, err := selector.Find(ctx, client.Searcher(cl), from.ID, title, "")
		if err != nil {
			return nil, err
		}
		if chapters, err = client.MangaChapters(ctx, cl, manga); err != nil {
			return nil, err
		}
	}
	return volumes.ListOf(chapters), nil
}

// volumesDue looks the manga's volumes up again when its last lookup is a day old: a site
// gives new chapters their volume later. A failure is only logged.
func (c *Core) volumesDue(ctx context.Context, m storage.Manga) {
	at, err := c.env.Storage.Library().VolumesChecked(m.ID)
	if err != nil || time.Since(at) < 24*time.Hour {
		return
	}
	if _, _, err := c.lookupVolumes(ctx, m, VolumeFrom{}); err != nil {
		log.Warn("volumes of %q: %s", m.Title, err)
	}
}

// coverVolume is the volume a site says a cover is of, 0 for none or not a number.
func coverVolume(s string) float32 {
	n, err := strconv.ParseFloat(s, 32)
	if err != nil || n < 0 {
		return 0
	}
	return float32(n)
}
