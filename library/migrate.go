package library

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

// OldMarker is a manga directory whose libmangal.MangaDirInfo has an old provider id.
type OldMarker struct {
	Dir      string
	Old, New string
}

// OldMarkers lists the manga directories under dir (and its provider directories when
// providerDirs is set) whose info has an old id of one of the loaders.
func OldMarkers(fsys afero.Fs, dir string, providerDirs bool, loaders []libmangal.ProviderLoader) ([]OldMarker, error) {
	folders, err := markedDirs(fsys, dir, providerDirs)
	if err != nil {
		return nil, err
	}
	var markers []OldMarker
	for _, f := range folders {
		if loader, alias, ok := libmangal.FindLoader(loaders, f.info.Provider); ok && alias != nil {
			markers = append(markers, OldMarker{Dir: f.path, Old: f.info.Provider, New: loader.Info().ID})
		}
	}
	return markers, nil
}

// UpdateMarker writes the new provider id into the directory's info (with the mode),
// recording it in j (may be nil).
func UpdateMarker(fsys afero.Fs, j Journal, marker OldMarker, mode fs.FileMode) error {
	info, err := libmangal.ReadMangaDirInfo(fsys, marker.Dir)
	if err != nil {
		return err
	}
	info.Provider = marker.New
	if err := writeDirInfo(fsys, j, marker.Dir, info, mode); err != nil {
		return fmt.Errorf("update %s: %w", marker.Dir, err)
	}
	return nil
}

// oldTagProviders are the tag codes (mangoprovider's provider ids without "mango-") of its
// short codes in folder tags before "[<code>-<id>]" (libmangal's metadata.ID.Tag):
// "[mpid-100310]". Only integer ids got one, so "mp" is MangaPlus: Mangapill's ids never were.
var oldTagProviders = map[string]string{
	"mp": "mangaplus", "mpc": "mangapluscreators", "fc": "flamecomics",
	"asura": "asurascans", "dex": "mangadex", "mbox": "mangabat",
	"tl": "toonily", "wc": "weebcentral",
}

var oldTag = regexp.MustCompile(`\[([a-z]+)id-(\d+)\]`)

// OldTags are the renames of the manga folders under dir whose names have an old provider
// tag (oldTagProviders) to the current one.
func OldTags(fsys afero.Fs, dir string, providerDirs bool) ([]Rename, error) {
	folders, err := walkMangaDirs(fsys, dir, providerDirs)
	if err != nil {
		return nil, err
	}
	var renames []Rename
	for _, f := range folders {
		name := filepath.Base(f.path)
		to := oldTag.ReplaceAllStringFunc(name, func(tag string) string {
			m := oldTag.FindStringSubmatch(tag)
			code, ok := oldTagProviders[m[1]]
			if !ok {
				return tag
			}
			return metadata.ID{Raw: m[2], Source: metadata.IDSourceProvider, Code: metadata.IDCode(code)}.Tag()
		})
		if to == name {
			continue
		}
		r := Rename{From: f.path, To: filepath.Join(filepath.Dir(f.path), to)}
		if exists, err := afero.Exists(fsys, r.To); err != nil {
			return nil, err
		} else if exists {
			r.Skip = r.To + " exists"
		}
		renames = append(renames, r)
	}
	return renames, nil
}

// Migration is the data still under old provider ids, see PlanMigration.
type Migration struct {
	OldIDs  []storage.OldID
	Markers []OldMarker
	// Tags are the folders renamed to their current provider tag (OldTags).
	Tags []Rename
	// OnProgress, if set, is told what ApplyTo does.
	OnProgress func(Progress) `json:"-"`
}

// FindMigration finds the data under old provider ids: library entries, downloads and
// cache in the databases, and the .libmangal.json files under root. onProgress may be nil.
func FindMigration(fsys afero.Fs, st storage.Storage, root string, providerDirs bool, loaders []libmangal.ProviderLoader, onProgress func(Progress)) (Migration, error) {
	report(onProgress, Progress{Message: "looking for old provider ids in the databases"})
	oldIDs, err := st.FindOldIDs(loaders)
	if err != nil {
		return Migration{}, err
	}
	report(onProgress, Progress{Message: "looking for old provider ids in the manga folders"})
	markers, err := OldMarkers(fsys, root, providerDirs, loaders)
	if err != nil {
		return Migration{}, err
	}
	tags, err := OldTags(fsys, root, providerDirs)
	if err != nil {
		return Migration{}, err
	}
	return Migration{OldIDs: oldIDs, Markers: markers, Tags: tags}, nil
}

// Empty is true when there's nothing to migrate.
func (m Migration) Empty() bool {
	return len(m.OldIDs) == 0 && len(m.Markers) == 0 && len(m.Tags) == 0
}

// Lines describe what the migration changes, one per line.
func (m Migration) Lines() []string {
	var lines []string
	for _, id := range m.OldIDs {
		line := fmt.Sprintf("%s -> %s (%s): %d library mangas, %d downloads, %d read chapters, %d cache entries (dropped)", id.Old, id.New, id.Name, id.Sources, id.Downloads, id.Reads, id.Cache)
		if id.Watches != 0 {
			line += fmt.Sprintf(", %d watches (to check or re-link after)", id.Watches)
		}
		lines = append(lines, line)
	}
	for _, marker := range m.Markers {
		lines = append(lines, fmt.Sprintf("%s: %s -> %s", marker.Dir, marker.Old, marker.New))
	}
	for _, r := range m.Tags {
		line := fmt.Sprintf("%s -> %s", r.From, filepath.Base(r.To))
		if r.Skip != "" {
			line += " (skipped: " + r.Skip + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

// ApplyTo moves the data to the current ids, recording the file changes in j (may be nil).
func (m Migration) ApplyTo(fsys afero.Fs, j Journal, st storage.Storage, modes Modes) error {
	report(m.OnProgress, Progress{Message: "migrating the databases"})
	if err := st.MigrateOldIDs(m.OldIDs); err != nil {
		return err
	}
	for i, marker := range m.Markers {
		report(m.OnProgress, Progress{Message: "updating the manga folders", Done: i + 1, Total: len(m.Markers), Item: filepath.Base(marker.Dir)})
		if err := UpdateMarker(fsys, j, marker, modes.File); err != nil {
			return err
		}
	}
	if len(m.Tags) == 0 {
		return nil
	}
	report(m.OnProgress, Progress{Message: "renaming the folders with old tags"})
	ctx := context.Background()
	if m.OnProgress != nil {
		ctx = progress.WithReporter(ctx, m.OnProgress)
	}
	// a skipped or failed rename leaves its folder as it was, the others go on
	return ApplyRenamesContext(ctx, fsys, modes, st.Library(), j, m.Tags, nil)
}
