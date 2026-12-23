package volumes

import (
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/storage"
	"github.com/stretchr/testify/require"
)

func TestAssign(t *testing.T) {
	vol := func(n float32, chapters ...float32) libmangal.MangaVolume {
		return libmangal.MangaVolume{Number: n, Chapters: chapters}
	}
	of := func(list ...libmangal.MangaVolume) map[[2]float32]float32 {
		out := map[[2]float32]float32{}
		for _, v := range Assign(list) {
			out[[2]float32{v.Number, v.Apart}] = v.Volume
		}
		return out
	}
	// 3 is in both, 2.5 and 9 in none
	require.Equal(t, map[[2]float32]float32{{1}: 1, {2}: 1, {2.5}: 1, {3}: 1, {4}: 2, {5}: 2},
		of(vol(0, 2.5, 9), vol(1, 1, 2, 3), vol(2, 3, 4, 5)))
	// 9 is the last chapter, once uploaded as volume 1's; 4 is in 2 by some only
	require.Equal(t, map[[2]float32]float32{{1}: 1, {2}: 1, {3}: 2, {4}: 2, {5}: 3},
		of(vol(0, 4, 8, 9), vol(1, 1, 2, 9), vol(2, 3, 4), vol(3, 5)))
	require.Empty(t, of(vol(1, 1, 2, 3)), "a site without volumes")
	require.Equal(t, map[[2]float32]float32{{1, 1}: 1, {2, 1}: 1, {1, 2}: 2, {2, 2}: 2}, of(vol(1, 1, 2), vol(2, 1, 2)))

	tags := storage.NewVolumeTags([]storage.ChapterVolume{{Number: 1, Volume: 1}, {Number: 1, Apart: 2, Volume: 5}},
		[]storage.Download{{Volume: 2, Chapter: 1}})
	require.Equal(t, float32(5), tags.Of(storage.Download{Volume: 2, Chapter: 1}))
	require.Equal(t, float32(1), tags.Of(storage.Download{Volume: 9, Chapter: 1}))
	require.Equal(t, float32(9), tags.Of(storage.Download{Volume: 9, Chapter: 7}))
}

func TestAssignMisplaced(t *testing.T) {
	vol := func(n float32, chapters ...float32) libmangal.MangaVolume {
		return libmangal.MangaVolume{Number: n, Chapters: chapters}
	}
	// 9 is also in 1, which it doesn't fit; 4 is in 1 and 2, between which it goes
	_, got := AssignAll([]libmangal.MangaVolume{vol(0, 4, 9), vol(1, 1, 2, 9), vol(2, 4, 5)})
	require.Equal(t, []storage.Misplaced{{Number: 9, Volume: 1}}, got)
	_, got = AssignAll([]libmangal.MangaVolume{vol(1, 1, 2, 5), vol(2, 3, 4), vol(3, 5, 6)})
	require.Equal(t, []storage.Misplaced{{Number: 5, Volume: 1, Belongs: 3}}, got)
}

func TestAssignOtherLanguage(t *testing.T) {
	out := Assign([]libmangal.MangaVolume{
		{Number: 1, Chapters: []float32{1, 1.5, 2}, OtherLanguages: []float32{1.5, 2}},
		{Number: 2, Chapters: []float32{2, 3}},
	})
	var other []float32
	for _, v := range out {
		if v.OtherLanguage {
			other = append(other, v.Number)
		}
	}
	// 2 is there in the language as volume 2's
	require.Equal(t, []float32{1.5}, other)
}
