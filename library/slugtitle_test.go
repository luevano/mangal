package library

import (
	"slices"
	"testing"

	"github.com/luevano/mangal/v5/storage"
)

// the slugs pick the main metadata as LinkInfo.Primary does
func TestSlugSources(t *testing.T) {
	if !slices.Equal(storage.SlugSources, LinkSources) {
		t.Errorf("storage.SlugSources %v, LinkSources %v", storage.SlugSources, LinkSources)
	}
}
