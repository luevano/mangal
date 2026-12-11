package display

import (
	"fmt"
	"time"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// DuplicateLines describe the duplicates (folders relative to root): a header per source
// with how many ids, then per id its mangas, the suggested keep first, and the merge
// command. Empty when there are none.
func DuplicateLines(dups []library.Duplicate, root string) []string {
	var lines []string
	for _, code := range library.LinkSources {
		var of []library.Duplicate
		for _, d := range dups {
			if d.ID == code {
				of = append(of, d)
			}
		}
		if len(of) == 0 {
			continue
		}
		ids := "ids are"
		if len(of) == 1 {
			ids = "id is"
		}
		lines = append(lines, fmt.Sprintf("%d %s %s in more than one folder (merge them into the keep):", len(of), of[0].Source(), ids))
		for _, d := range of {
			lines = append(lines, fmt.Sprintf("  %s %s:", d.Source(), d.Raw))
			for i, m := range d.Mangas {
				mark := "     "
				if i == 0 {
					mark = "keep "
				}
				lines = append(lines, "    "+mark+m.Line(root))
			}
		}
	}
	return lines
}

// SourceLines are a library manga's sources with their manga ids, one per line: the
// current one, then the previous ones, with when a move set each.
func SourceLines(sources []storage.Source) []string {
	lines := make([]string, len(sources))
	for i, src := range sources {
		label := "source: "
		if i > 0 {
			label = "previous: "
		}
		lines[i] = label + src.Provider + " " + src.MangaID
		if !src.Moved.IsZero() {
			lines[i] += " · moved " + src.Moved.Format(time.DateOnly)
		}
	}
	return lines
}
