package core

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/volfile"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/template"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// KindLayout is laying mangas' files out by volume (MANGA-149).
const KindLayout Kind = "layout"

// LayoutReq lays the mangas' files out by volume, from whatever they are now: chapters moved
// into volume folders or out of them, volume files written, written again or taken apart.
// Undoable.
type LayoutReq struct {
	Mangas []int64 `json:"mangas"`
	// Layout is the one to apply, nil for each manga's own (else the default). Save keeps it
	// as theirs.
	Layout *Layout `json:"layout,omitempty"`
	Save   bool    `json:"save,omitempty"`
	// Volumes are the ones to lay out, the others staying as they are; none for all.
	Volumes []float32 `json:"volumes,omitempty"`
	// Incomplete writes the files of volumes that aren't complete too, and lays out a manga
	// with a single volume.
	Incomplete bool `json:"incomplete,omitempty"`
	// Make makes the one volume's file by hand, as it says and not by the layout. It's kept with
	// the file: the layout leaves it alone, and making it again does the same.
	Make *VolumeMake `json:"make,omitempty"`
}

// VolumeMake is how a volume's file is made by hand.
type VolumeMake struct {
	// Format, Pack and CoverFile are as the Layout's.
	Format    string `json:"format,omitempty"`
	Pack      bool   `json:"pack,omitempty"`
	CoverFile bool   `json:"cover_file,omitempty"`
	// Covers are the manga's covers in front inside it, in order.
	Covers []int64 `json:"covers"`
	// Chapters are the pages left out and added, for the chapters that have any. The chapters'
	// own files stay as they are.
	Chapters []RepackChapter `json:"chapters,omitempty"`
	// Process is done to every chapter's pages, ProcessCovers to the covers too.
	Process       *Processing `json:"process,omitempty"`
	ProcessCovers bool        `json:"process_covers,omitempty"`
}

func (v VolumeMake) layout(from VolumeFrom) Layout {
	return Layout{Kind: config.LayoutFiles, Format: v.Format, Pack: v.Pack, Covers: config.CoversAll, CoverFile: v.CoverFile, Process: v.Process, ProcessCovers: v.ProcessCovers, From: from}
}

// volumeMade is storage.VolumeFile.Made: Make for one made by hand, and what was done to the
// pages, not to do it twice to the chapters that are only inside it.
type volumeMade struct {
	Make    *VolumeMake `json:"make,omitempty"`
	Process *Processing `json:"process,omitempty"`
}

func madeOf(f storage.VolumeFile) volumeMade {
	var m volumeMade
	if f.Made != "" {
		if err := json.Unmarshal([]byte(f.Made), &m); err != nil {
			log.Warn("volume file %q: %s", f.File, err)
		}
	}
	return m
}

func (LayoutReq) Kind() Kind { return KindLayout }

// What a layout does to a volume (LayoutVolume.Action).
const (
	// VolumeStays is one with nothing to do.
	VolumeStays = "stays"
	// VolumeBuilds is a new volume file, VolumeRebuilds one written again.
	VolumeBuilds   = "builds"
	VolumeRebuilds = "rebuilds"
	// VolumeOpens is a volume file taken apart.
	VolumeOpens = "opens"
	// VolumeMoves is only chapters moving.
	VolumeMoves = "moves"
	// VolumeWaits is a volume that isn't complete (Missing, or no later volume yet).
	VolumeWaits = "waits"
	// VolumeCant is one with a chapter whose pages can't be read (Why).
	VolumeCant = "cant"
)

// How a chapter gets to its new place (LayoutMove.How).
const (
	MoveFile    = "move"
	MoveKeep    = "keep"
	MovePack    = "pack"
	MoveTakeOut = "take_out"
)

// LayoutDetail is a LayoutReq's plan.
type LayoutDetail struct {
	Mangas []LayoutManga `json:"mangas"`
	// Adds are the bytes the new volume files take, Trash those that go to the trash (freed
	// once it's emptied).
	Adds  int64 `json:"adds"`
	Trash int64 `json:"trash"`
}

// LayoutManga is a manga's part of a LayoutDetail.
type LayoutManga struct {
	Manga   int64          `json:"manga"`
	Title   string         `json:"title"`
	Layout  Layout         `json:"layout"`
	Volumes []LayoutVolume `json:"volumes"`
	Moves   []LayoutMove   `json:"moves"`
	// OneVolume is a manga left flat for not having a second volume yet.
	OneVolume bool `json:"one_volume,omitempty"`

	plan *layoutPlan
}

// LayoutVolume is what happens to a volume.
type LayoutVolume struct {
	Number   float32   `json:"number"`
	Title    string    `json:"title,omitempty"`
	Action   string    `json:"action"`
	Why      string    `json:"why,omitempty"`
	Chapters []float32 `json:"chapters"`
	Missing  []float32 `json:"missing,omitempty"`
	// File is the volume file, relative to the manga's folder; Cover the image next to it
	// or in its folder.
	File   string `json:"file,omitempty"`
	Cover  string `json:"cover,omitempty"`
	Covers int    `json:"covers,omitempty"`
	Size   int64  `json:"size"`
	// Manual is one made by hand, that the layout leaves alone.
	Manual bool `json:"manual,omitempty"`
	// Removed and Added are the pages left out and put in, Steps what's done to the others.
	Removed int      `json:"removed,omitempty"`
	Added   int      `json:"added,omitempty"`
	Steps   []string `json:"steps,omitempty"`
	// Book is what its file will have in it, for a file per volume.
	Book *VolumeBook `json:"book,omitempty"`
}

// LayoutMove is a chapter going somewhere else, paths relative to the manga's folder.
type LayoutMove struct {
	Chapter float32 `json:"chapter"`
	Volume  float32 `json:"volume,omitempty"`
	How     string  `json:"how"`
	From    string  `json:"from"`
	To      string  `json:"to"`
}

// volumeBuild is a volume file as a layout makes it. key is what it's made of, to tell when
// another one would be made.
type volumeBuild struct {
	library.VolumeBuild
	name   string
	cover  *storage.Cover
	chosen []storage.Download
	extra  []storage.Download
	pack   bool
	key    string
	why    string
	book   VolumeBook
	// made is how, process its steps (its profile's)
	made    volumeMade
	process *Processing
}

type layoutPlan struct {
	m      storage.Manga
	layout Layout
	builds []volumeBuild
	// opened are the volume files that go: taken apart, or written again
	opened []storage.VolumeFile
	moves  []chapterMove
	covers []coverCopy
}

type chapterMove struct {
	// volume is the one it goes with, 0 for none
	volume float32
	dl     storage.Download
	to     string
	how    string
	from   string
}

type coverCopy struct {
	cover storage.Cover
	to    string
}

func (c *Core) volumeInput(m storage.Manga, volume float32) libmangal.NameInput {
	return libmangal.NameInput{Manga: mangadata.MangaInfo{Title: m.Title}, Volume: mangadata.VolumeInfo{Number: volume}}
}

// volumeBuild is the volume's file by the layout, or by hand when mk isn't nil.
func (c *Core) volumeBuild(mv mangaVolumes, l Layout, e VolumeEntry, mk *VolumeMake) volumeBuild {
	if mk != nil {
		l = mk.layout(l.From)
	}
	f := l.format()
	b := volumeBuild{name: template.VolumeFile(c.volumeInput(mv.m, e.Number)) + f.Extension(), pack: l.Pack,
		Volume: e.Number, Title: e.Title, Format: f, WriteVolume: config.Download.Metadata.ComicInfoXMLVolume.Get()}
	// a chapter with several files: one is read, a zip when there's one
	rank := func(d storage.Download) int {
		switch d.Format {
		case libmangal.FormatCBZ.String(), libmangal.FormatZIP.String():
			return 0
		case libmangal.FormatPDF.String():
			return 2
		}
		return 1
	}
	for i := 0; i < len(e.Chapters); {
		j := i + 1
		for j < len(e.Chapters) && e.Chapters[j].dl.ChapterID == e.Chapters[i].dl.ChapterID {
			j++
		}
		same := slices.Clone(e.Chapters[i:j])
		slices.SortStableFunc(same, func(a, b VolumeChapter) int { return cmp.Compare(rank(a.dl), rank(b.dl)) })
		if rank(same[0].dl) == 2 {
			b.why = fmt.Sprintf("chapter %s is a PDF: its pages can't be read", stringutil.FormatFloat32(same[0].Number))
		}
		b.chosen = append(b.chosen, same[0].dl)
		b.book.Chapters = append(b.book.Chapters, same[0])
		for _, x := range same[1:] {
			b.extra = append(b.extra, x.dl)
		}
		i = j
	}
	if b.pack && len(b.extra) != 0 {
		b.why = fmt.Sprintf("chapter %s has several files: only one could be packed", stringutil.FormatFloat32(b.extra[0].Chapter))
	}
	b.Chapters = b.chosen
	byID := map[int64]storage.Cover{}
	for _, cv := range mv.covers {
		byID[cv.ID] = cv
	}
	inside := e.Covers
	if main, ok := byID[e.Cover]; ok {
		if l.CoverFile {
			b.cover = &main
		}
		// the main one first
		inside = append([]int64{main.ID}, slices.DeleteFunc(slices.Clone(e.Covers), func(id int64) bool { return id == main.ID })...)
	}
	switch {
	case mk != nil:
		inside = slices.DeleteFunc(slices.Clone(mk.Covers), func(id int64) bool { _, ok := byID[id]; return !ok })
	case l.Covers == config.CoversNone:
		inside = nil
	case l.Covers == config.CoversMain:
		inside = inside[:min(1, len(inside))]
	}
	b.made.Make = mk
	if l.Process != nil {
		p, err := resolveProcessing(c.env.Storage.Library().DB, *l.Process)
		if err != nil {
			b.why = err.Error()
		}
		p.Profile, p.Format = 0, ""
		if p.Any() {
			b.process, b.made.Process = &p, &p
		}
	}
	key := struct {
		Name, Title string
		Pack, Mark  bool
		Cover       string
		Covers      []string
		Chapters    [][2]string
		// Made is absent for what an older mangal made
		Made string `json:",omitempty"`
	}{Name: b.name, Title: b.Title, Pack: b.pack, Mark: b.WriteVolume}
	for _, id := range inside {
		if path, err := c.coverPath(mv.m, byID[id]); err == nil {
			b.Covers = append(b.Covers, path)
			b.book.Covers = append(b.book.Covers, id)
			key.Covers = append(key.Covers, byID[id].Hash)
		}
	}
	if b.cover != nil {
		key.Cover = b.cover.Hash
	}
	for _, d := range b.chosen {
		key.Chapters = append(key.Chapters, [2]string{library.ChapterName(d.Path), d.Hash})
	}
	if b.made != (volumeMade{}) {
		key.Made = storage.BuiltJSON(b.made) + strconv.FormatBool(l.ProcessCovers)
	}
	b.key = storage.BuiltJSON(key)
	return b
}

// volumeEdits works out what's done to the volume's pages on their way in, for v's plan: the
// file's to be made. asked is the make of the request, its pages counted as they are now; the
// file's own was done already to the chapters that are only inside it.
func (c *Core) volumeEdits(m storage.Manga, b *volumeBuild, e VolumeEntry, processCovers, asked bool, v *LayoutVolume) error {
	var up *library.Upscaler
	var p Processing
	if b.process != nil {
		p = *b.process
		if p.Upscale != nil {
			var err error
			if up, err = readyUpscaler(*p.Upscale); err != nil {
				b.why = err.Error()
				return nil
			}
		}
		v.Steps = p.Steps()
	}
	done := false
	if e.File != nil {
		was := madeOf(*e.File).Process
		done = was != nil && b.process != nil && storage.BuiltJSON(was) == storage.BuiltJSON(b.process)
	}
	pages := map[string]RepackChapter{}
	if b.made.Make != nil {
		for _, rc := range b.made.Make.Chapters {
			pages[library.ChapterName(rc.Path)] = rc
		}
	}
	b.Edits = map[int]library.RepackOptions{}
	for i, d := range b.chosen {
		inside := library.IsPacked(d.Path)
		var o library.RepackOptions
		if b.process == nil || inside && done {
			o, _, _ = c.repackOptions(Processing{}, nil, d.Path, d.Format)
		} else {
			o, _, _ = c.repackOptions(p, up, d.Path, d.Format)
		}
		if rc := pages[library.ChapterName(d.Path)]; asked || !inside {
			o.Remove = rc.Remove
			for _, in := range rc.Insert {
				_, cv, err := c.cover(m.ID, in.Cover)
				if err != nil {
					return err
				}
				path, err := c.coverPath(m, cv)
				if err != nil {
					return err
				}
				o.Insert = append(o.Insert, library.PageInsert{After: in.After, File: path})
			}
		}
		if len(o.Remove)+len(o.Insert) == 0 && (b.process == nil || inside && done) {
			continue
		}
		number := stringutil.FormatFloat32(d.Chapter)
		plan, err := library.PlanRepack(c.env.FS, d.Path, o)
		switch {
		case err != nil:
			b.why = fmt.Sprintf("chapter %s: %s", number, err)
			return nil
		case len(plan.Bad) != 0:
			b.why = fmt.Sprintf("chapter %s has %d pages, no page %v", number, plan.Pages, plan.Bad)
			return nil
		case plan.Pages-plan.Removed+len(o.Insert) == 0:
			b.why = fmt.Sprintf("chapter %s would have no pages left", number)
			return nil
		}
		if up != nil || o.WebP || o.Split {
			info, _ := c.chapterInfo(d.Path)
			if mem := estimateMemory(info, o, plan.Removed).decide(o.Format); mem.Blocked != "" {
				b.why = fmt.Sprintf("chapter %s %s", number, mem.Blocked)
				return nil
			}
		}
		o.Stream = true
		v.Removed, v.Added = v.Removed+plan.Removed, v.Added+len(o.Insert)
		b.Edits[i] = o
	}
	if b.process != nil && processCovers && len(b.Covers) != 0 {
		o, _, _ := c.repackOptions(p, up, b.chosen[0].Path, b.chosen[0].Format)
		o.Stream = true
		b.CoverEdit = &o
	}
	return nil
}

// planLayout works out where every file of the manga goes by the layout.
func (c *Core) planLayout(m storage.Manga, r LayoutReq) (LayoutManga, error) {
	mv, err := c.mangaVolumes(m)
	if err != nil {
		return LayoutManga{}, err
	}
	l := mv.layout
	if r.Layout != nil {
		from := l.From
		l = *r.Layout
		if l.From == (VolumeFrom{}) {
			l.From = from
		}
	}
	p := &layoutPlan{m: m, layout: l}
	out := LayoutManga{Manga: m.ID, Title: m.Title, Layout: l, Volumes: []LayoutVolume{}, Moves: []LayoutMove{}, plan: p}
	if (l.Kind == config.LayoutNone || l.Kind == "") && r.Make == nil && !byHand(mv, r) {
		return out, nil
	}
	known := mv.known()
	single := known < 2 && !r.Incomplete
	out.OneVolume = single && known == 1 && l.Kind != config.LayoutFlat

	dir := m.Path()
	taken := map[string]bool{}
	// what doesn't move keeps its name
	place := func(d storage.Download, folder, how string) {
		to := filepath.Join(folder, library.ChapterName(d.Path))
		if to == d.Path {
			taken[to] = true
			return
		}
		p.moves = append(p.moves, chapterMove{dl: d, to: to, how: how, from: d.Path})
	}
	out2how := func(d storage.Download, how string) string {
		if library.IsPacked(d.Path) {
			return MoveTakeOut
		}
		return how
	}
	open := func(e VolumeEntry) bool {
		if e.File == nil {
			return false
		}
		p.opened = append(p.opened, *e.File)
		return true
	}
	for _, e := range mv.list.Volumes {
		first := len(p.moves)
		v := LayoutVolume{Number: e.Number, Title: e.Title, Size: e.Size, Action: VolumeStays, Chapters: []float32{}}
		for _, ch := range e.Chapters {
			v.Chapters = append(v.Chapters, ch.Number)
		}
		for _, ch := range e.Missing {
			v.Missing = append(v.Missing, ch.Number)
		}
		if len(r.Volumes) != 0 && !slices.Contains(r.Volumes, e.Number) {
			continue
		}
		mk := r.Make
		if mk == nil && r.Layout == nil && len(r.Volumes) != 0 {
			mk = e.Make
		}
		v.Manual = mk != nil || e.Make != nil && len(r.Volumes) == 0
		if v.Manual && mk == nil && len(e.Chapters) != 0 {
			for _, ch := range e.Chapters {
				taken[ch.dl.Path] = true
			}
			v.File = e.File.File
			out.Volumes = append(out.Volumes, v)
			continue
		}
		if len(e.Chapters) == 0 {
			// its chapters are in another volume now
			if open(e) {
				v.Action = VolumeOpens
				v.File = e.File.File
				out.Volumes = append(out.Volumes, v)
			}
			continue
		}
		before := len(p.moves)
		loose := func(folder string) {
			for _, ch := range e.Chapters {
				place(ch.dl, folder, out2how(ch.dl, MoveFile))
			}
			switch {
			case open(e):
				v.Action, v.File = VolumeOpens, e.File.File
			case len(p.moves) != before:
				v.Action = VolumeMoves
			}
		}
		switch {
		case mk == nil && (l.Kind == config.LayoutFlat || single && e.File == nil):
			loose(dir)
		case mk == nil && l.Kind == config.LayoutFolders:
			folder := filepath.Join(dir, template.Volume(c.volumeInput(m, e.Number)))
			loose(folder)
			if b := c.volumeBuild(mv, l, e, nil); b.cover != nil {
				to := filepath.Join(folder, "cover"+filepath.Ext(b.cover.File))
				if same, err := c.sameCover(to, *b.cover); err != nil {
					return out, err
				} else if !same {
					p.covers = append(p.covers, coverCopy{*b.cover, to})
					v.Cover = rel(dir, to)
					if v.Action == VolumeStays {
						v.Action = VolumeMoves
					}
				}
			}
		default:
			b := c.volumeBuild(mv, l, e, mk)
			b.RightToLeft = true
			if rtl, known := library.RightToLeft(c.env.FS, b.chosen[0].Path, b.chosen[0].Format); known {
				b.RightToLeft = rtl
			}
			v.File, v.Covers, v.Book = b.name, len(b.Covers), &b.book
			// asked by hand with pages left out or added again: what it's made of changed
			again := r.Make != nil && len(r.Make.Chapters) != 0 && e.File != nil && e.File.Packed
			current := e.File != nil && (e.File.Built == b.key && !again || e.File.Built == "" && e.File.File == b.name && mk == nil)
			waits := !e.Complete && !r.Incomplete && e.File == nil && mk == nil
			if !current && !waits && b.why == "" {
				processCovers := l.ProcessCovers
				if mk != nil {
					processCovers = mk.ProcessCovers
				}
				if err := c.volumeEdits(m, &b, e, processCovers, r.Make != nil, &v); err != nil {
					return out, err
				}
			}
			switch {
			case current:
			case b.why != "":
				v.Action, v.Why = VolumeCant, b.why
			case waits:
				v.Action = VolumeWaits
				for _, ch := range e.Chapters {
					place(ch.dl, dir, out2how(ch.dl, MoveFile))
				}
			default:
				v.Action = VolumeBuilds
				if open(e) {
					v.Action = VolumeRebuilds
				}
				if b.cover != nil {
					v.Cover = strings.TrimSuffix(b.name, b.Format.Extension()) + filepath.Ext(b.cover.File)
				}
				p.builds = append(p.builds, b)
				for _, d := range b.chosen {
					if b.pack {
						p.moves = append(p.moves, chapterMove{dl: d, how: MovePack, from: d.Path, to: filepath.Join(dir, b.name)})
					} else {
						place(d, filepath.Join(dir, library.ChaptersDir), out2how(d, MoveKeep))
					}
				}
				for _, d := range b.extra {
					place(d, filepath.Join(dir, library.ChaptersDir), out2how(d, MoveKeep))
				}
			}
		}
		for i := first; i < len(p.moves); i++ {
			p.moves[i].volume = e.Number
		}
		out.Volumes = append(out.Volumes, v)
	}
	if len(r.Volumes) == 0 {
		for _, ch := range mv.list.Loose {
			place(ch.dl, dir, out2how(ch.dl, MoveFile))
		}
	}
	// a volume file going away still has chapters that are in another volume now, which isn't
	// made here (not asked for, by hand, can't be): they come out of it
	moves := map[string]bool{}
	for _, mv := range p.moves {
		moves[mv.from] = true
	}
	tags, err := c.env.Storage.Library().VolumeTags(m.ID, mv.downloads)
	if err != nil {
		return out, err
	}
	for _, d := range mv.downloads {
		file, _, packed := volfile.Split(d.Path)
		if !packed || moves[d.Path] || !slices.ContainsFunc(p.opened, func(f storage.VolumeFile) bool { return filepath.Join(dir, f.File) == file }) {
			continue
		}
		place(d, dir, MoveTakeOut)
		p.moves[len(p.moves)-1].volume = tags.Of(d)
	}
	// a name taken gets the volume, then a number
	for i := range p.moves {
		mv := &p.moves[i]
		if mv.how != MovePack {
			to, err := c.freeChapter(mv.to, mv.dl, taken, p.moves)
			if err != nil {
				return out, err
			}
			mv.to = to
			taken[to] = true
		}
		out.Moves = append(out.Moves, LayoutMove{Chapter: mv.dl.Chapter, Volume: mv.volume, How: mv.how, From: rel(dir, mv.from), To: rel(dir, mv.to)})
	}
	return out, nil
}

// mayProcess is whether ctx's user may use the processing: its profile is one they see.
func (c *Core) mayProcess(ctx context.Context, p *Processing) error {
	if p == nil {
		return nil
	}
	_, err := c.requestProcessing(ctx, *p)
	return err
}

// byHand is whether the request is for a volume made by hand, to make it again.
func byHand(mv mangaVolumes, r LayoutReq) bool {
	return r.Layout == nil && slices.ContainsFunc(mv.list.Volumes, func(e VolumeEntry) bool { return e.Make != nil && slices.Contains(r.Volumes, e.Number) })
}

func rel(dir, p string) string {
	if r, err := filepath.Rel(dir, p); err == nil {
		return r
	}
	return p
}

// freeChapter is a free path for the chapter: to, else with its volume in it, else numbered.
func (c *Core) freeChapter(to string, d storage.Download, taken map[string]bool, moves []chapterMove) (string, error) {
	free := func(p string) (bool, error) {
		if taken[p] {
			return false, nil
		}
		exists, err := afero.Exists(c.env.FS, p)
		if err != nil || !exists {
			return true, err
		}
		// one that moves away leaves it free, but the moves have no order: it's not used
		return false, nil
	}
	if ok, err := free(to); err != nil || ok {
		return to, err
	}
	format, err := libmangal.FormatString(d.Format)
	if err == nil && d.Volume != 0 && !strings.Contains(filepath.Base(to), "(Vol. ") {
		p := libmangal.VolumeFilename(to, format, d.Volume)
		if ok, err := free(p); err != nil || ok {
			return p, err
		}
	}
	ext := filepath.Ext(to)
	if err == nil {
		ext = format.Extension()
	}
	for i := 2; ; i++ {
		p := fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(to, ext), i, ext)
		if ok, err := free(p); err != nil || ok {
			return p, err
		}
	}
}

// sameCover is whether the file at p is the cover.
func (c *Core) sameCover(p string, cv storage.Cover) (bool, error) {
	exists, err := afero.Exists(c.env.FS, p)
	if err != nil || !exists {
		return false, err
	}
	h, err := library.HashFile(c.env.FS, p)
	return h.Hash == cv.Hash, err
}

func (p *layoutPlan) nothing() bool {
	return len(p.builds)+len(p.opened)+len(p.moves)+len(p.covers) == 0
}

func (r LayoutReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	if len(r.Mangas) == 0 {
		return nil, invalid("give the mangas to lay out")
	}
	if r.Make != nil {
		if len(r.Mangas) != 1 || len(r.Volumes) != 1 || r.Layout != nil {
			return nil, invalid("a volume file is made by hand one at a time: give one manga and one volume, without a layout")
		}
		mk := *r.Make
		l := mk.layout(VolumeFrom{})
		if err := l.Validate(); err != nil {
			return nil, err
		}
		if err := c.mayProcess(ctx, l.Process); err != nil {
			return nil, err
		}
		mk.Format, mk.Process = l.Format, l.Process
		mk.Chapters = slices.DeleteFunc(slices.Clone(mk.Chapters), func(rc RepackChapter) bool { return len(rc.Remove)+len(rc.Insert) == 0 })
		r.Make = &mk
	}
	if r.Layout != nil {
		l := *r.Layout
		if err := l.Validate(); err != nil {
			return nil, err
		}
		if err := c.mayProcess(ctx, l.Process); err != nil {
			return nil, err
		}
		r.Layout = &l
	}
	d := LayoutDetail{Mangas: []LayoutManga{}}
	var lines, warnings, blocked planTexts
	todo, saves := 0, false
	var moved, packed, foldered, built, waiting bool
	seen := map[int64]bool{}
	var one storage.Manga
	for i, id := range r.Mangas {
		if seen[id] {
			continue
		}
		seen[id] = true
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m, err := c.manga(id)
		if err != nil {
			return nil, err
		}
		one = m
		report(ctx, library.Progress{Message: "looking at the volumes", Done: i + 1, Total: len(r.Mangas), Item: m.Title})
		if err := c.mangaFolder(m); err != nil {
			blocked.plain(err.Error())
			continue
		}
		lm, err := c.planLayout(m, r)
		if err != nil {
			return nil, err
		}
		d.Mangas = append(d.Mangas, lm)
		if r.Save && r.Layout != nil {
			own, err := c.layoutOf(m.ID)
			if err != nil {
				return nil, err
			}
			saves = saves || own == nil || storage.BuiltJSON(own) != storage.BuiltJSON(lm.Layout)
		}
		if !lm.plan.nothing() {
			todo++
		}
		if len(seen) > 1 || len(r.Mangas) > 1 {
			lines.msgs(tx("plan.line.layout.manga", "title", m.Title))
		}
		if lm.OneVolume {
			lines.msgs(tx("plan.line.layout.one_volume"))
		}
		for _, v := range lm.Volumes {
			n := stringutil.FormatFloat32(v.Number)
			chapters := stringutil.Quantify(len(v.Chapters), "chapter", "chapters")
			switch v.Action {
			case VolumeBuilds, VolumeRebuilds:
				built = true
				lines.msgs(tx(layoutVolumeLine[v.Action], "volume", n, "file", v.File, "chapters", chapters))
				d.Adds += v.Size
				if len(v.Missing) != 0 {
					warnings.msgs(tx("plan.warning.layout.incomplete", "volume", "Vol. "+n, "title", m.Title, "missing", library.Ranges(v.Missing)))
				}
			case VolumeWaits:
				waiting = true
				if len(v.Missing) != 0 {
					lines.msgs(tx("plan.line.layout.waits_missing", "volume", n, "missing", library.Ranges(v.Missing)))
				} else {
					lines.msgs(tx("plan.line.layout.waits_last", "volume", n))
				}
			case VolumeCant:
				warnings.msgs(tx("plan.warning.layout.cant", "volume", "Vol. "+n, "title", m.Title, "why", v.Why))
			case VolumeOpens:
				lines.msgs(tx("plan.line.layout.opens", "volume", n, "file", v.File, "chapters", chapters))
			case VolumeMoves:
				lines.msgs(tx("plan.line.layout.moves", "volume", n, "chapters", chapters))
			}
		}
		for i, mv := range lm.Moves {
			from := lm.plan.moves[i]
			moved = true
			packed = packed || mv.How == MovePack
			foldered = foldered || lm.Layout.Kind == config.LayoutFolders
			if mv.How == MovePack && !library.IsPacked(from.from) {
				d.Trash += from.dl.Size
			}
			lines.msgs(library.Indent(tx(layoutMoveLine[mv.How], "chapter", stringutil.FormatFloat32(mv.Chapter), "from", mv.From, "to", mv.To)))
		}
		for _, f := range lm.plan.opened {
			d.Trash += f.Size
		}
	}
	if built {
		warnings.msgs(tx("plan.warning.layout.volume_books", "komga", "Komga", "kavita", "Kavita"))
		if !packed {
			warnings.msgs(tx("plan.warning.layout.twice", "dir", library.ChaptersDir+"/", "size", stringutil.HumanSize(d.Adds)))
		}
	}
	if packed {
		warnings.msgs(tx("plan.warning.layout.packed"))
	}
	if foldered {
		warnings.msgs(tx("plan.warning.layout.komga_folders", "komga", "Komga", "kavita", "Kavita"))
	}
	if moved {
		warnings.msgs(tx("plan.warning.layout.readers", "komga", "Komga", "kavita", "Kavita"))
	}
	_ = waiting
	sum := Text{"plan.summary.layout_many", map[string]string{"n": strconv.Itoa(len(d.Mangas))}}
	if len(d.Mangas) == 1 {
		sum = Text{"plan.summary.layout", map[string]string{"manga": strconv.FormatInt(one.ID, 10), "title": one.Title}}
		if r.Make != nil {
			sum.Code = "plan.summary.volume_make"
			sum.Args["volume"] = stringutil.FormatFloat32(r.Volumes[0])
		}
	}
	summary := sum.String()
	if saves {
		lines.msgs(tx("plan.line.layout.saves"))
	}
	return &prepared{
		plan: Plan{Summary: summary, SummaryCode: sum.Code, SummaryArgs: sum.Args, Lines: lines.en, LineCodes: lines.codes, Warnings: warnings.en, WarningCodes: warnings.codes,
			Blocked: blocked.en, BlockedCodes: blocked.codes, Nothing: todo == 0 && !saves && len(blocked.en) == 0, Detail: d},
		tables: append(slices.Clone(libraryTables), "volume_files"),
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			return c.journaled(ctx, string(KindLayout), summary, res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				batch := library.NewTrashBatch()
				for _, lm := range d.Mangas {
					if r.Save && r.Layout != nil {
						if err := c.setLayout(lm.Manga, &lm.Layout); err != nil {
							return err
						}
					}
					if err := c.applyLayout(ctx, files, batch, lm); err != nil {
						return fmt.Errorf("%s: %w", lm.Title, err)
					}
				}
				for i, l := range lines.codes {
					opts.lineOf(res, Line{Text: lines.en[i], Code: l.Code, Args: l.Args})
				}
				return nil
			})
		},
	}, nil
}

var (
	layoutVolumeLine = map[string]string{
		VolumeBuilds:   "plan.line.layout.builds",
		VolumeRebuilds: "plan.line.layout.rebuilds",
	}
	layoutMoveLine = map[string]string{
		MoveFile:    "plan.line.layout.move",
		MoveKeep:    "plan.line.layout.keep",
		MovePack:    "plan.line.layout.pack",
		MoveTakeOut: "plan.line.layout.take_out",
	}
)

// applyLayout does the plan: everything new is written first, then the old volume files go,
// then files move into place. A chapter is always somewhere, and its record says where.
func (c *Core) applyLayout(ctx context.Context, files library.Files, batch string, lm LayoutManga) error {
	p := lm.plan
	lib := c.env.Storage.Library()
	dir := p.m.Path()
	type made struct {
		build    volumeBuild
		staged   string
		manifest volfile.Manifest
	}
	var builds []made
	for _, b := range p.builds {
		number := stringutil.FormatFloat32(b.Volume)
		staged, manifest, err := files.BuildVolume(ctx, batch, dir, b.name, b.VolumeBuild, func(done, total int) {
			if done%10 == 0 || done == total {
				report(ctx, progress.Status{Message: fmt.Sprintf("%s: writing volume %s", p.m.Title, number), Done: done, Total: total})
			}
		})
		if err != nil {
			return fmt.Errorf("volume %s: %w", number, err)
		}
		if staged, err = files.Near(ctx, staged, filepath.Join(dir, b.name)); err != nil {
			return fmt.Errorf("volume %s: %w", number, err)
		}
		builds = append(builds, made{b, staged, manifest})
	}
	repath := func(from, to, format string) error {
		h, err := library.HashFile(c.env.FS, to)
		if err != nil {
			return err
		}
		return lib.RepathDownload(from, to, format, h.Hash, h.Size, h.MTime)
	}
	// out of the volume files before they go
	for _, mv := range p.moves {
		if mv.how != MoveTakeOut {
			continue
		}
		if err := files.TakeOut(ctx, batch, mv.from, mv.to); err != nil {
			return err
		}
		if err := repath(mv.from, mv.to, libmangal.FormatCBZ.String()); err != nil {
			return err
		}
	}
	// a cancel from here on would leave volumes without their file
	ctx = context.WithoutCancel(ctx)
	for _, f := range p.opened {
		for _, name := range []string{f.File, f.Cover} {
			if name == "" {
				continue
			}
			if err := files.TrashFile(ctx, batch, filepath.Join(dir, name)); err != nil {
				return err
			}
		}
		if err := lib.RemoveVolumeFile(p.m.ID, f.Volume); err != nil {
			return err
		}
	}
	left := map[string]bool{}
	for _, mv := range p.moves {
		if mv.how != MoveFile && mv.how != MoveKeep {
			continue
		}
		if err := files.Place(ctx, mv.from, mv.to); err != nil {
			return err
		}
		if err := lib.SetDownloadPath(mv.from, mv.to); err != nil {
			return err
		}
		left[filepath.Dir(mv.from)] = true
	}
	for _, b := range builds {
		to := filepath.Join(dir, b.build.name)
		if err := files.Place(ctx, b.staged, to); err != nil {
			return err
		}
		if b.build.pack {
			for i, d := range b.build.chosen {
				if err := repath(d.Path, filepath.Join(to, b.manifest.Chapters[i].Name()), libmangal.FormatCBZ.String()); err != nil {
					return err
				}
				if library.IsPacked(d.Path) {
					continue
				}
				if err := files.TrashFile(ctx, batch, d.Path); err != nil {
					return err
				}
				left[filepath.Dir(d.Path)] = true
			}
		} else {
			// a hash not known yet would make the file look out of date once it is
			for _, d := range b.build.chosen {
				if d.Hash != "" {
					continue
				}
				at := d.Path
				if i := slices.IndexFunc(p.moves, func(mv chapterMove) bool { return mv.from == d.Path }); i >= 0 {
					at = p.moves[i].to
				}
				if err := repath(at, at, d.Format); err != nil {
					return err
				}
			}
		}
		v := storage.VolumeFile{Manga: p.m.ID, Volume: b.build.Volume, File: b.build.name, Format: b.build.Format.String(), Packed: b.build.pack, Made: storage.BuiltJSON(b.build.made), Created: time.Now()}
		if info, err := c.env.FS.Stat(to); err == nil {
			v.Size = info.Size()
		}
		if b.build.cover != nil {
			v.Cover = strings.TrimSuffix(b.build.name, b.build.Format.Extension()) + filepath.Ext(b.build.cover.File)
			if err := c.placeCover(ctx, files, batch, p.m, *b.build.cover, filepath.Join(dir, v.Cover)); err != nil {
				return err
			}
		}
		if err := lib.SetVolumeFile(v); err != nil {
			return err
		}
	}
	for _, cc := range p.covers {
		if err := c.placeCover(ctx, files, batch, p.m, cc.cover, cc.to); err != nil {
			return err
		}
	}
	// the volume folders left with nothing but their cover
	for _, from := range slices.Sorted(maps.Keys(left)) {
		if from == dir {
			continue
		}
		if err := c.leaveFolder(ctx, files, batch, from); err != nil {
			return err
		}
	}
	if len(builds) == 0 {
		return nil
	}
	// what each was built from, now that its chapters are where they stay
	mv, err := c.mangaVolumes(p.m)
	if err != nil {
		return err
	}
	for _, e := range mv.list.Volumes {
		if e.File == nil || !slices.ContainsFunc(builds, func(b made) bool { return b.build.Volume == e.Number }) {
			continue
		}
		f := *e.File
		f.Built = c.volumeBuild(mv, p.layout, e, e.Make).key
		if err := lib.SetVolumeFile(f); err != nil {
			return err
		}
	}
	return nil
}

// placeCover writes the cover at to, what's there going to the trash.
func (c *Core) placeCover(ctx context.Context, files library.Files, batch string, m storage.Manga, cv storage.Cover, to string) error {
	path, err := c.coverPath(m, cv)
	if err != nil {
		return err
	}
	data, err := afero.ReadFile(c.env.FS, path)
	if err != nil {
		return fmt.Errorf("cover: %w", err)
	}
	if err := files.TrashFile(ctx, batch, to); err != nil {
		return err
	}
	return files.WriteCopy(ctx, batch, data, to)
}

func (c *Core) leaveFolder(ctx context.Context, files library.Files, batch, dir string) error {
	entries, err := afero.ReadDir(c.env.FS, dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if !slices.Contains(library.CoverFiles, e.Name()) {
			return nil
		}
	}
	for _, e := range entries {
		if err := files.TrashFile(ctx, batch, filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return files.RemoveEmptyDir(dir)
}

// autoLayout is whether the manga's files follow its layout on their own.
func (c *Core) autoLayout(manga int64) (bool, error) {
	own, err := c.layoutOf(manga)
	if err != nil {
		return false, err
	}
	l := resolveLayout(own)
	return l.Auto && l.Kind != config.LayoutNone, nil
}

// layoutDue is the plan of the manga's automatic layout and whether there's something to do.
func (c *Core) layoutDue(ctx context.Context, manga int64) (Plan, bool, error) {
	auto, err := c.autoLayout(manga)
	if err != nil || !auto {
		return Plan{}, false, err
	}
	plan, err := c.Changes.Plan(ctx, LayoutReq{Mangas: []int64{manga}})
	return plan, err == nil && !plan.Nothing && len(plan.Blocked) == 0, err
}

// layoutAfterDownload lays out the mangas chapters were downloaded of, when theirs is
// automatic. A failure is logged: the files stay as downloaded.
func (c *Core) layoutAfterDownload(ctx context.Context, mangas []int64) {
	for _, id := range mangas {
		if ctx.Err() != nil {
			return
		}
		m, err := c.manga(id)
		if err != nil {
			continue
		}
		auto, err := c.autoLayout(id)
		if err != nil {
			log.Warn("layout: %s", err)
			continue
		}
		if !auto {
			continue
		}
		c.volumesDue(ctx, m)
		plan, due, err := c.layoutDue(ctx, id)
		if err != nil {
			log.Warn("layout of %q: %s", m.Title, err)
			continue
		}
		if !due {
			continue
		}
		if res, err := c.Changes.ApplyPlan(ctx, plan, ApplyOpts{}); err != nil {
			log.Warn("layout of %q: %s", m.Title, err)
		} else {
			log.Info("%s", res.Summary)
		}
	}
}

// LayoutJob is the job that applies the layout (its plan's hash expect, "" for any).
func (c *Core) LayoutJob(req LayoutReq, expect, origin string) jobs.Spec {
	title := fmt.Sprintf("update the files of %s", stringutil.Quantify(len(req.Mangas), "manga", "mangas"))
	if len(req.Mangas) == 1 {
		if m, err := c.manga(req.Mangas[0]); err == nil {
			title = m.Title + ": update the files by volume"
		}
	}
	return jobs.Spec{Kind: jobs.KindRepack, Title: title, Origin: origin, Run: func(ctx context.Context, p *jobs.Progress) error {
		p.Running("writing the files")
		ctx = progress.WithReporter(ctx, func(s progress.Status) {
			p.Message(s.String())
			if s.Total > 0 {
				p.Part(float64(s.Done) / float64(s.Total))
			}
		})
		res, err := c.Changes.Apply(ctx, req, ApplyOpts{Expect: expect})
		if err != nil {
			return err
		}
		p.Message(res.Summary)
		return nil
	}}
}
