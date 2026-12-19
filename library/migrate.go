package library

import (
	"context"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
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
}

// FindMigration finds the data under old provider ids: library entries, downloads and
// cache in the databases, and the .libmangal.json files under root.
func FindMigration(ctx context.Context, fsys afero.Fs, st storage.Storage, root string, providerDirs bool, loaders []libmangal.ProviderLoader) (Migration, error) {
	report(ctx, Progress{Message: "looking for old provider ids in the databases"})
	oldIDs, err := st.FindOldIDs(loaders)
	if err != nil {
		return Migration{}, err
	}
	report(ctx, Progress{Message: "looking for old provider ids in the manga folders"})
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
func (m Migration) Lines() []string { return i18n.Strings(m.Texts()) }

// Texts are Lines as messages of the dictionary.
func (m Migration) Texts() []i18n.Msg {
	var out []i18n.Msg
	for _, id := range m.OldIDs {
		code := "plan.line.migrate.old_id"
		if id.Watches != 0 {
			code = "plan.line.migrate.old_id_watches"
		}
		out = append(out, msg(code, "old", id.Old, "new", id.New, "name", id.Name, "sources", strconv.Itoa(id.Sources), "downloads", strconv.Itoa(id.Downloads),
			"reads", strconv.Itoa(id.Reads), "cache", strconv.Itoa(id.Cache), "watches", strconv.Itoa(id.Watches)))
	}
	for _, marker := range m.Markers {
		out = append(out, msg("plan.line.migrate.marker", "dir", marker.Dir, "old", marker.Old, "new", marker.New))
	}
	for _, r := range m.Tags {
		if r.Skip != "" {
			out = append(out, msg("plan.line.migrate.tag_skipped", "from", r.From, "to", filepath.Base(r.To), "skip", r.Skip))
		} else {
			out = append(out, msg("plan.line.migrate.tag", "from", r.From, "to", filepath.Base(r.To)))
		}
	}
	return out
}

// ApplyTo moves the data to the current ids, recording the file changes in j (may be nil).
func (m Migration) ApplyTo(ctx context.Context, fsys afero.Fs, j Journal, st storage.Storage, modes Modes) error {
	report(ctx, Progress{Message: "migrating the databases"})
	if err := st.MigrateOldIDs(m.OldIDs); err != nil {
		return err
	}
	for i, marker := range m.Markers {
		report(ctx, Progress{Message: "updating the manga folders", Done: i + 1, Total: len(m.Markers), Item: filepath.Base(marker.Dir)})
		if err := UpdateMarker(fsys, j, marker, modes.File); err != nil {
			return err
		}
	}
	if len(m.Tags) == 0 {
		return nil
	}
	report(ctx, Progress{Message: "renaming the folders with old tags"})
	// a skipped or failed rename leaves its folder as it was, the others go on
	return ApplyRenamesContext(ctx, fsys, modes, st.Library(), j, m.Tags, nil)
}
