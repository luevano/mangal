package library

import (
	"strings"

	"github.com/luevano/mangal/v5/storage"
)

// SourcesSummary is a library manga's providers, the current one first and the previous
// ones after: "mango-weebcentral (was mango-asurascans, mango-mangasee)".
func SourcesSummary(sources []storage.Source) string {
	if len(sources) == 0 {
		return ""
	}
	summary := sources[0].Provider
	var was []string
	for _, src := range sources[1:] {
		was = append(was, src.Provider)
	}
	if len(was) != 0 {
		summary += " (was " + strings.Join(was, ", ") + ")"
	}
	return summary
}
