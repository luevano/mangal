package core

import (
	"testing"
	"time"

	"github.com/luevano/mangal/v5/storage"
	"github.com/stretchr/testify/require"
)

func TestReadingAt(t *testing.T) {
	now := time.Now()
	list := []storage.ReaderPosition{
		{Chapter: 1, Page: 9, Pages: 50, Updated: now},
		{Chapter: 1, Volume: 2, Page: 3, Pages: 50, Updated: now},
		{Chapter: 2, Page: 49, Pages: 50, Updated: now},
		{Chapter: 3, Page: 0, Pages: 50, Updated: now},
		{Chapter: 4, Page: 7, Updated: now},
	}
	at := func(volume, chapter float32, read time.Time) int {
		p, ok := ReadingAt(list, volume, chapter, storage.Read{Last: read})
		if !ok {
			return -1
		}
		return p.Page
	}
	require.Equal(t, 9, at(1, 1, time.Time{}), "one saved without a volume")
	require.Equal(t, 3, at(2, 1, time.Time{}), "its volume's")
	require.Equal(t, 9, at(1, 1, now.Add(-time.Hour)), "read again")
	require.Equal(t, -1, at(1, 1, now.Add(time.Second)), "finished since")
	require.Equal(t, -1, at(0, 2, time.Time{}), "the last page")
	require.Equal(t, -1, at(0, 3, time.Time{}), "only opened")
	require.Equal(t, 7, at(0, 4, time.Time{}), "pages unknown")
	require.Equal(t, -1, at(0, 5, time.Time{}))
}
