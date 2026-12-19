package health

import (
	"errors"
	"github.com/luevano/mangal/v5/i18n"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	stringutil "github.com/luevano/mangal/v5/util/string"
	"github.com/spf13/afero"
)

// The choices of ActionUseVersion and ActionVersionFiles that aren't the default.
const (
	ChoiceAllVersions = "all"
	ChoiceDelete      = "delete"
	// ChoiceRestore is ActionVersionFiles' default.
	ChoiceRestore = "restore"
)

func (s *snapshot) loadGone(lib storage.Library) error {
	var err error
	if s.goneChapters, err = lib.GoneDownloads(); err != nil {
		return err
	}
	s.goneVersions = map[string][]storage.Version{}
	for _, dls := range s.goneChapters {
		for _, dl := range dls {
			list, err := lib.DownloadVersions(dl.Path)
			if err != nil {
				return err
			}
			s.goneVersions[dl.Path] = slices.DeleteFunc(list, func(v storage.Version) bool { return v.Active })
		}
	}
	return nil
}

// L15: chapters whose file is gone but have other versions (a scan kept them): one of
// them takes over, the most recently made by default.
func checkGoneChapters(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		for _, dl := range s.goneChapters[m.ID] {
			versions := s.goneVersions[dl.Path]
			ids := make([]string, len(versions))
			for i, v := range versions {
				ids[i] = strconv.FormatInt(v.ID, 10)
			}
			number := stringutil.FormatFloat32(dl.Chapter)
			a := Action{Kind: ActionUseVersion, Manga: m.ID, Paths: []string{dl.Path}, IDs: ids}
			out = append(out, Finding{Severity: Warning, Subject: mangaSubject(m), Part: number,
				MessageCode: "health.message.gone_chapter", MessageArgs: map[string]string{"chapter": number, "n": strconv.Itoa(len(versions)), "path": s.rel(dl.Path)},
				Fix: Fix{
					Steps:    []Action{a},
					NoteCode: "health.note.gone_chapter_version",
					Action:   &a,
				}})
		}
	}
	return out
}

// loadOrphans reads the files of the manga's .versions/ no version points to.
func (c Checker) loadOrphans(m storage.Manga, d *fsData) error {
	entries, err := afero.ReadDir(c.FS, filepath.Join(m.Path(), library.VersionsDir))
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(entries) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	list, err := c.Library.Versions(m.ID)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !slices.ContainsFunc(list, func(v storage.Version) bool { return v.File == e.Name() }) {
			if d.orphans == nil {
				d.orphans = map[int64][]string{}
			}
			d.orphans[m.ID] = append(d.orphans[m.ID], e.Name())
		}
	}
	return nil
}

// L16: files of a manga's .versions/ no version points to (a scan before 5.x forgot
// their chapter): brought back as versions of their chapter, or deleted.
func checkOrphanVersions(s *snapshot) []Finding {
	var out []Finding
	for _, m := range s.mangas {
		files := s.fs.orphans[m.ID]
		if len(files) == 0 {
			continue
		}
		a := Action{Kind: ActionVersionFiles, Manga: m.ID, Paths: files}
		out = append(out, Finding{Severity: Warning, Subject: mangaSubject(m),
			MessageCode: "health.message.orphan_versions", MessageArgs: map[string]string{"n": strconv.Itoa(len(files)), "dir": library.VersionsDir},
			Details: files, DetailCodes: make([]i18n.Msg, len(files)),
			Fix: Fix{
				Steps:    []Action{a},
				NoteCode: "health.note.orphan_versions",
				Action:   &a,
			}})
	}
	return out
}
