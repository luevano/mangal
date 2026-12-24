package storage

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestCoverIDs: a deleted cover's id isn't given again: browsers keep the image by it.
func TestCoverIDs(t *testing.T) {
	_, db := openBoth(t)
	lib := Library{DB: db}
	manga, err := lib.AddPlanned(t.TempDir(), "M", Source{Provider: "p", MangaID: "m", Title: "M"}, nil)
	require.NoError(t, err)
	add := func(file string) int64 {
		c, err := lib.AddCover(Cover{Manga: manga, Source: "p", File: file, Hash: file, Added: time.Unix(1, 0)})
		require.NoError(t, err)
		return c.ID
	}
	add("a")
	last := add("b")
	require.NoError(t, lib.RemoveCovers(manga, []int64{last}))
	require.Greater(t, add("c"), last)
}
