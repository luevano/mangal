package library

import (
	"archive/zip"
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// Info is what a manga's files tell about it, for its page (the description may hold html,
// AniList's <br>, <i>, links: the page sanitizes it): the description, year and run
// from its series.json, the genres and tags from its newest chapter's ComicInfo.xml (and
// the description, when there's no series.json).
type Info struct {
	Description    string
	Year           int
	PublicationRun string
	Genres         []string
	Tags           []string
}

// ReadInfo reads the Info of the manga folder and its downloads; whatever can't be read is
// left empty.
func ReadInfo(fsys afero.Fs, folder string, downloads []storage.Download) Info {
	var info Info
	if f, err := fsys.Open(filepath.Join(folder, metadata.FilenameSeriesJSON)); err == nil {
		series, err := metadata.ReadSeriesJSON(f)
		_ = f.Close()
		if err == nil {
			// the formatted one keeps the html (series.json from before only has the text)
			info.Description = strings.TrimSpace(cmp.Or(series.DescriptionFormatted, series.DescriptionText))
			info.Year, info.PublicationRun = series.Year, series.PublicationRun
		}
	}
	var newest *storage.Download
	for i, dl := range downloads {
		if dl.Format != libmangal.FormatCBZ.String() && dl.Format != libmangal.FormatZIP.String() {
			continue
		}
		if newest == nil || dl.Downloaded.After(newest.Downloaded) {
			newest = &downloads[i]
		}
	}
	if newest == nil {
		return info
	}
	comic, ok := readComicInfo(fsys, newest.Path)
	if !ok {
		return info
	}
	if info.Description == "" {
		info.Description = strings.TrimSpace(comic.Summary)
	}
	if info.Year == 0 {
		info.Year = comic.Year
	}
	info.Genres, info.Tags = Trimmed(comic.Genres), Trimmed(comic.Tags)
	return info
}

func readComicInfo(fsys afero.Fs, path string) (metadata.ComicInfoXML, bool) {
	f, err := fsys.Open(path)
	if err != nil {
		return metadata.ComicInfoXML{}, false
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return metadata.ComicInfoXML{}, false
	}
	zr, err := zip.NewReader(f, stat.Size())
	if err != nil {
		return metadata.ComicInfoXML{}, false
	}
	for _, entry := range zr.File {
		if entry.Name != metadata.FilenameComicInfoXML {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			return metadata.ComicInfoXML{}, false
		}
		comic, err := metadata.ReadComicInfoXML(rc)
		_ = rc.Close()
		return comic, err == nil
	}
	return metadata.ComicInfoXML{}, false
}

// Trimmed are the non-empty values, trimmed, without repeats.
func Trimmed(values []string) []string {
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
