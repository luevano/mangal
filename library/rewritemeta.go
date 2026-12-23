package library

import (
	"bytes"
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// SeriesFields are the ComicInfo.xml elements libmangal's ToComicInfoXML fills from the
// series' metadata (the rest come from the chapter, or both, like Translator and Notes).
var SeriesFields = []string{"Series", "Count", "Summary", "Writer", "Penciller", "Letterer", "Publisher", "Genre", "Tags",
	"Format", "Manga", "Characters", "AgeRating", "CommunityRating"}

// seriesComicInfo are the texts of the SeriesFields a download with the metadata writes
// ("" for none), libmangal's own mapping.
func seriesComicInfo(meta metadata.Metadata) (map[string]string, error) {
	ci := metadata.ToComicInfoXML(meta, metadata.Chapter{})
	data, err := ci.Marshal(metadata.ComicInfoXMLOptions{})
	if err != nil {
		return nil, err
	}
	texts, err := comicInfoTexts(data)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, name := range SeriesFields {
		out[name] = texts[name]
	}
	return out, nil
}

// MetadataRewriter rewrites what a library manga's files say of its metadata from its
// primary link's (LinkInfo.Primary): the series fields of its chapters' ComicInfo.xml,
// its series.json and cover.jpg, its .libmangal.json's ids.
type MetadataRewriter struct {
	Files
	// Metadata is the metadata of an id.
	Metadata func(context.Context, []metadata.ID) (metadata.Metadata, error)
	// Cover gets the cover a download of the manga writes (libmangal's MangaCover: its
	// provider's, else the metadata's), nil leaves covers alone.
	Cover func(ctx context.Context, m storage.Manga, meta metadata.Metadata) ([]byte, error)
	// SeriesJSON and CoverJPG write them in a folder without one (the download options),
	// SkipOngoing not a series.json of a manga still releasing. An existing cover.jpg is
	// left alone, as a download does.
	SeriesJSON, SkipOngoing, CoverJPG bool
	// Keep are the SeriesFields the metadata lacks that stay as the files have them
	// (dropped otherwise).
	Keep []string
}

// ComicInfoChange is a ComicInfo.xml field a metadata rewrite changes: the texts the files have (each
// different one, "" for none), the new one ("" removes it), and how many files change.
type ComicInfoChange struct {
	Name  string
	Old   []string
	New   string
	Files int
}

// SkippedFile is a chapter file a rewrite leaves alone, and why.
type SkippedFile struct {
	Download storage.Download
	Why      string
}

// MetadataRewrite is what rewriting a library manga's metadata does.
type MetadataRewrite struct {
	Manga storage.Manga
	// ID is the primary link's id, Title its metadata's title.
	ID    metadata.ID
	Title string
	// Binding is the primary link's binding (its origin, an automatic one's score), nil
	// when the id is the library's own.
	Binding *storage.Binding
	// Note is why there's nothing to do (no metadata link, no metadata).
	Note   string
	Fields []ComicInfoChange
	// Chapters are the files whose ComicInfo.xml changes, Unchanged how many others have
	// the fields already.
	Chapters  []storage.Download
	Unchanged int
	// Kept are the SeriesFields some file has, the metadata lacks and Keep keeps.
	Kept    []string
	Skipped []SkippedFile
	// SeriesJSON, Cover and Marker are true when they're written.
	SeriesJSON, Cover, Marker bool
	// Warnings are what couldn't be checked (the cover not downloaded).
	Warnings []string

	seriesJSON, cover []byte
}

// Removable are the SeriesFields the files have and the metadata lacks: removed, or kept.
func (rw MetadataRewrite) Removable() []string {
	var out []string
	for _, name := range SeriesFields {
		if slices.Contains(rw.Kept, name) || slices.ContainsFunc(rw.Fields, func(f ComicInfoChange) bool { return f.Name == name && f.New == "" }) {
			out = append(out, name)
		}
	}
	return out
}

// Nothing is true when the rewrite changes nothing.
func (rw MetadataRewrite) Nothing() bool {
	return len(rw.Chapters) == 0 && !rw.SeriesJSON && !rw.Cover && !rw.Marker
}

// PlanRewrite plans rewriting the manga's files from its primary link's metadata: only
// what changes.
func (r MetadataRewriter) PlanRewrite(ctx context.Context, m storage.Manga) (MetadataRewrite, error) {
	rw := MetadataRewrite{Manga: m}
	info, err := r.LinkInfo(m)
	if err != nil {
		return rw, err
	}
	primary := info.Primary()
	if primary == "" {
		rw.Note = "no metadata link"
		return rw, nil
	}
	rw.ID, _ = storage.Binding{Source: primary, ID: info.Current()[primary]}.MetadataID()
	for _, s := range info.Sources {
		if s.Code == primary && len(s.Bindings) != 0 {
			rw.Binding = &s.Bindings[0]
		}
	}
	report(ctx, Progress{Message: "looking up metadata", Item: m.Title})
	meta, err := r.Metadata(ctx, []metadata.ID{rw.ID})
	if err != nil {
		return rw, fmt.Errorf("metadata of %q: %w", m.Title, err)
	}
	if metadata.Validate(meta) != nil {
		rw.Note = fmt.Sprintf("no %s metadata for %s", sourceName(primary), rw.ID.Raw)
		return rw, nil
	}
	rw.Title = meta.Title()
	if err := r.planChapters(&rw, meta); err != nil {
		return rw, err
	}
	if m.Dir == "" {
		return rw, nil
	}
	if err := r.planSeriesJSON(&rw, meta); err != nil {
		return rw, err
	}
	if err := r.planCover(ctx, &rw, meta); err != nil {
		return rw, err
	}
	if _, rw.Marker, err = r.SyncMarker(m, true); err != nil {
		return rw, err
	}
	return rw, nil
}

func (r MetadataRewriter) planChapters(rw *MetadataRewrite, meta metadata.Metadata) error {
	series, err := seriesComicInfo(meta)
	if err != nil {
		return err
	}
	downloads, err := r.Library.Downloads(rw.Manga.ID)
	if err != nil {
		return err
	}
	changes := map[string]*ComicInfoChange{}
	for _, dl := range downloads {
		skip := func(why string) { rw.Skipped = append(rw.Skipped, SkippedFile{Download: dl, Why: why}) }
		if exists, err := afero.Exists(r.FS, dl.Path); err != nil {
			return err
		} else if !exists {
			skip("the file is missing (a library scan finds it)")
			continue
		}
		if IsPacked(dl.Path) {
			skip(SkipPacked)
			continue
		}
		data, ok, err := comicInfoData(r.FS, dl)
		if err != nil {
			return err
		}
		if !ok {
			skip("no " + metadata.FilenameComicInfoXML)
			continue
		}
		texts, err := comicInfoTexts(data)
		if err != nil {
			skip(err.Error())
			continue
		}
		changed := false
		for _, name := range SeriesFields {
			old, now := strings.TrimSpace(texts[name]), series[name]
			if old == now {
				continue
			}
			if now == "" && slices.Contains(r.Keep, name) {
				if !slices.Contains(rw.Kept, name) {
					rw.Kept = append(rw.Kept, name)
				}
				continue
			}
			changed = true
			fc := changes[name]
			if fc == nil {
				fc = &ComicInfoChange{Name: name, New: now}
				changes[name] = fc
			}
			fc.Files++
			if !slices.Contains(fc.Old, old) {
				fc.Old = append(fc.Old, old)
			}
		}
		if changed {
			rw.Chapters = append(rw.Chapters, dl)
		} else {
			rw.Unchanged++
		}
	}
	for _, name := range SeriesFields {
		if fc := changes[name]; fc != nil {
			rw.Fields = append(rw.Fields, *fc)
		}
	}
	return nil
}

func (r MetadataRewriter) planSeriesJSON(rw *MetadataRewrite, meta metadata.Metadata) error {
	data, err := metadata.ToSeriesJSON(meta).Marshal()
	if err != nil {
		return err
	}
	old, err := readIfExists(r.FS, filepath.Join(rw.Manga.Path(), metadata.FilenameSeriesJSON))
	if err != nil {
		return err
	}
	if old == nil {
		rw.SeriesJSON = r.SeriesJSON && !(r.SkipOngoing && meta.Status() == metadata.StatusReleasing)
	} else {
		rw.SeriesJSON = !bytes.Equal(old, data)
	}
	if rw.SeriesJSON {
		rw.seriesJSON = data
	}
	return nil
}

// planCover writes a missing cover.jpg as a download would, an existing cover file stays.
func (r MetadataRewriter) planCover(ctx context.Context, rw *MetadataRewrite, meta metadata.Metadata) error {
	if r.Cover == nil || !r.CoverJPG {
		return nil
	}
	if found, err := FindCovers(r.FS, rw.Manga.Path()); err != nil || len(found) > 0 {
		return err
	}
	data, err := r.Cover(ctx, rw.Manga, meta)
	if err != nil {
		rw.Warnings = append(rw.Warnings, fmt.Sprintf("%s not written: %s", metadata.FilenameCoverJPG, err))
		return nil
	}
	rw.Cover, rw.cover = true, data
	return nil
}

// Lines describe the rewrite.
func (rw MetadataRewrite) Lines() []string { return i18n.Strings(rw.Texts()) }

// Texts are Lines as messages of the dictionary.
func (rw MetadataRewrite) Texts() []i18n.Msg {
	manga := strconv.FormatInt(rw.Manga.ID, 10)
	if rw.Note != "" {
		return []i18n.Msg{msg("plan.line.rewrite.note", "manga", manga, "title", rw.Manga.Title, "note", rw.Note)}
	}
	code := "plan.line.rewrite.head"
	if rw.Nothing() {
		code = "plan.line.rewrite.head_nothing"
	}
	out := []i18n.Msg{msg(code, "manga", manga, "title", rw.Manga.Title, "site", sourceName(rw.ID.Code), "site_id", rw.ID.Raw, "meta_title", rw.Title)}
	for _, f := range rw.Fields {
		var old []string
		for _, o := range f.Old {
			old = append(old, short(o))
		}
		if f.New == "" {
			out = append(out, msg("plan.line.rewrite.field_removed", "field", f.Name, "old", strings.Join(old, " / "), "files", strconv.Itoa(f.Files)))
			continue
		}
		out = append(out, msg("plan.line.rewrite.field", "field", f.Name, "old", strings.Join(old, " / "), "new", short(f.New), "files", strconv.Itoa(f.Files)))
	}
	if len(rw.Kept) != 0 {
		out = append(out, msg("plan.line.rewrite.kept", "fields", strings.Join(rw.Kept, ", ")))
	}
	if len(rw.Chapters) != 0 {
		out = append(out, msg("plan.line.rewrite.chapters", "file", metadata.FilenameComicInfoXML, "chapters", strconv.Itoa(len(rw.Chapters)), "unchanged", strconv.Itoa(rw.Unchanged)))
	}
	var files []string
	for _, f := range []struct {
		name string
		do   bool
	}{{metadata.FilenameSeriesJSON, rw.SeriesJSON}, {metadata.FilenameCoverJPG, rw.Cover}, {libmangal.FilenameMangaDirInfo, rw.Marker}} {
		if f.do {
			files = append(files, f.name)
		}
	}
	if len(files) != 0 {
		out = append(out, msg("plan.line.rewrite.write", "files", strings.Join(files, ", ")))
	}
	for _, s := range rw.Skipped {
		out = append(out, msg("plan.line.rewrite.skipped", "file", filepath.Base(s.Download.Path), "format", s.Download.Format, "why", s.Why))
	}
	for _, w := range rw.Warnings {
		out = append(out, msg("plan.line.indent", "line", w))
	}
	return out
}

// short is a text quoted, cut at 60 characters, "none" when empty.
func short(s string) string {
	if s == "" {
		return "none"
	}
	if r := []rune(s); len(r) > 60 {
		s = string(r[:59]) + "…"
	}
	return fmt.Sprintf("%q", s)
}

// ApplyRewriteContext rewrites the files, each one whole or not at all: a chapter, the
// series.json and the cover get a new file, the original goes to the trash. onDone (may be
// nil) is told each file and its error; it stops when ctx is done.
func (r MetadataRewriter) ApplyRewriteContext(ctx context.Context, rewrites []MetadataRewrite, onDone func(path string, err error)) error {
	batch := newTrashBatch()
	done := func(path string, err error) {
		if onDone != nil {
			onDone(path, err)
		}
	}
	for _, rw := range rewrites {
		fields := r.fields(rw)
		for i, dl := range rw.Chapters {
			if err := ctx.Err(); err != nil {
				return err
			}
			report(ctx, Progress{Message: "rewriting the metadata", Done: i + 1, Total: len(rw.Chapters), Item: filepath.Base(dl.Path)})
			done(dl.Path, r.rewriteChapter(ctx, batch, dl, fields))
		}
		for _, f := range []struct {
			name string
			data []byte
		}{{metadata.FilenameSeriesJSON, rw.seriesJSON}, {metadata.FilenameCoverJPG, rw.cover}} {
			if f.data == nil {
				continue
			}
			path := filepath.Join(rw.Manga.Path(), f.name)
			m := &mover{ctx: ctx, files: r.Files}
			write := func(staged string) error { return afero.WriteFile(r.FS, staged, f.data, r.Modes.File) }
			if err := r.replaceFile(batch, "metadata", path, path, write, m.move); err != nil {
				err = m.fail(err)
				done(path, err)
				continue
			}
			done(path, nil)
		}
		if rw.Marker {
			_, _, err := r.SyncMarker(rw.Manga, false)
			done(filepath.Join(rw.Manga.Path(), libmangal.FilenameMangaDirInfo), err)
		}
	}
	return nil
}

// fields are the ComicInfo.xml changes of the rewrite.
func (r MetadataRewriter) fields(rw MetadataRewrite) []ComicInfoField {
	var fields []ComicInfoField
	for _, f := range rw.Fields {
		fields = append(fields, ComicInfoField{Name: f.Name, Set: func(string) string { return f.New }})
	}
	return fields
}

func (r MetadataRewriter) rewriteChapter(ctx context.Context, batch string, dl storage.Download, fields []ComicInfoField) error {
	m := &mover{ctx: ctx, files: r.Files}
	write := func(staged string) error { return writeComicInfoZip(r.FS, dl.Path, staged, fields, r.Modes.File) }
	if err := r.replaceFile(batch, "metadata", dl.Path, dl.Path, write, m.move); err != nil {
		return m.fail(err)
	}
	h, err := HashFile(r.FS, dl.Path)
	if err != nil {
		return m.fail(err)
	}
	return r.Library.SetHash(dl.Path, h.Hash, h.Size, h.MTime, time.Time{})
}
