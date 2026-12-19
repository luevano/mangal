package core

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/luevano/mangal/v5/library"
)

// RenamePlan is what library rename would do (the Detail of a RenameReq plan).
type RenamePlan struct {
	// Root is the download directory.
	Root string `json:"root"`
	// Renames are the chapter files' (they use the paths of now), then the folders', with
	// the ones skipped.
	Renames []library.Rename `json:"renames"`
	// Disagree are the folders whose ids disagree with their links (the links are used):
	// "folder: line", the folder relative to Root.
	Disagree []string `json:"disagree,omitempty"`
	// Unmarked is how many folders have no .libmangal.json: they aren't renamed.
	Unmarked int `json:"unmarked,omitempty"`
	// Untitled is how many chapter files are kept: no chapter title recorded.
	Untitled int `json:"untitled,omitempty"`
	// Folders are the manga folders the renames change (or skip), as a RenamePreview has
	// them; Gone the provider folders removed once empty (relative to Root).
	Folders []RenameFolder `json:"folders,omitempty"`
	Gone    []string       `json:"gone,omitempty"`

	named    []library.NamedFolder
	disagree map[string][]string
}

// Rel is p relative to the download directory.
func (p RenamePlan) Rel(path string) string {
	if r, err := filepath.Rel(p.Root, path); err == nil {
		return r
	}
	return path
}

// NoMetadata are the folders skipped for their metadata not being found (Fallback
// renames them).
func (p RenamePlan) NoMetadata() []library.Rename {
	var skipped []library.Rename
	for _, r := range p.Renames {
		if r.NoMetadata && r.Skip != "" {
			skipped = append(skipped, r)
		}
	}
	return skipped
}

// Line is the rename as the plan lists it: "from -> to", "skip from: why", "remove from
// once empty"; a chapter file's new name only.
func (p RenamePlan) Line(r library.Rename) string {
	switch {
	case r.Skip != "":
		return fmt.Sprintf("skip %s: %s", p.Rel(r.From), r.Skip)
	case r.RemoveEmpty:
		return fmt.Sprintf("remove %s once empty", p.Rel(r.From))
	case r.Chapter:
		return fmt.Sprintf("%s -> %s", p.Rel(r.From), filepath.Base(r.To))
	}
	return fmt.Sprintf("%s -> %s", p.Rel(r.From), p.Rel(r.To))
}

// RenameCounts counts the folder and chapter file renames that aren't skipped.
func RenameCounts(renames []library.Rename) (folders, files int) {
	for _, r := range renames {
		switch {
		case r.Skip != "" || r.RemoveEmpty:
		case r.Chapter:
			files++
		default:
			folders++
		}
	}
	return folders, files
}

// RenameSummary is the journal's summary of a rename.
func RenameSummary(folders, files int) string { return renameSummary(folders, files).String() }

func renameSummary(folders, files int) Text {
	args := map[string]string{"folders": strconv.Itoa(folders), "files": strconv.Itoa(files)}
	switch {
	case files == 0:
		return Text{"plan.summary.rename_folders", args}
	case folders == 0:
		return Text{"plan.summary.rename_files", args}
	}
	return Text{"plan.summary.rename", args}
}

// RenameResult is what a library rename did.
type RenameResult struct {
	Folders, Files int
	// Kept are the directories left as they aren't empty, Failed the renames that failed.
	Kept, Failed int
	// Snapshot is the database snapshot: undoing it reverts the rename.
	Snapshot string
}
