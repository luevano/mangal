package volumes

import (
	"maps"
	"slices"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

// ListOf is the volume list a chapter list gives, for a site that has no other.
func ListOf(chapters []mangadata.Chapter) []libmangal.MangaVolume {
	numbers := map[float32][]float32{}
	for _, ch := range chapters {
		p := selector.PositionOf(ch)
		numbers[p.Volume] = append(numbers[p.Volume], p.Number)
	}
	out := make([]libmangal.MangaVolume, 0, len(numbers))
	for _, v := range slices.Sorted(maps.Keys(numbers)) {
		slices.Sort(numbers[v])
		out = append(out, libmangal.MangaVolume{Number: v, Chapters: slices.Compact(numbers[v])})
	}
	return out
}

// Assign is the volume of each chapter of a site's volume list, by number: one volume per
// number, unless the numbers restart each volume (then each is of its own, Apart). A number
// uploaders put in several volumes goes where its neighbours are, and one without a volume
// between two chapters of the same goes there too. One some uploads put in a volume and others
// in none is the volume's only where it fits between its neighbours (a last chapter filed in
// volume 1 is a mistake). A list with one volume says nothing: sites
// without volumes put everything in 1.
func Assign(list []libmangal.MangaVolume) []storage.ChapterVolume {
	out, _ := AssignAll(list)
	return out
}

// AssignAll is Assign, with the volumes it leaves a chapter out of: listed there by some
// uploads, but not fitting between its neighbours.
func AssignAll(list []libmangal.MangaVolume) ([]storage.ChapterVolume, []storage.Misplaced) {
	in := map[float32][]float32{}
	// how many of a number's listings are only in other languages
	listed, other := map[float32]int{}, map[float32]int{}
	loose := map[float32]bool{}
	numbers := map[float32][]float32{}
	for _, v := range list {
		for _, n := range v.OtherLanguages {
			other[n]++
		}
		for _, n := range v.Chapters {
			listed[n]++
			if v.Number != 0 {
				in[n] = append(in[n], v.Number)
				numbers[v.Number] = append(numbers[v.Number], n)
			} else {
				loose[n] = true
				if _, ok := in[n]; !ok {
					in[n] = nil
				}
			}
		}
	}
	if len(numbers) < 2 {
		return nil, nil
	}
	var out []storage.ChapterVolume
	if restart(numbers) {
		others := map[float32]map[float32]bool{}
		for _, v := range list {
			others[v.Number] = map[float32]bool{}
			for _, n := range v.OtherLanguages {
				others[v.Number][n] = true
			}
		}
		for _, v := range slices.Sorted(maps.Keys(numbers)) {
			for _, n := range numbers[v] {
				out = append(out, storage.ChapterVolume{Number: n, Apart: v, Volume: v, OtherLanguage: others[v][n]})
			}
		}
		return out, nil
	}
	all := slices.Sorted(maps.Keys(in))
	volume := make([]float32, len(all))
	for i, n := range all {
		if len(in[n]) == 1 && !loose[n] {
			volume[i] = in[n][0]
		}
	}
	around := func(i int, known []float32) (before, after float32) {
		for j := i - 1; j >= 0 && before == 0; j-- {
			before = known[j]
		}
		for j := i + 1; j < len(all) && after == 0; j++ {
			after = known[j]
		}
		return before, after
	}
	sure := slices.Clone(volume)
	for i, n := range all {
		if len(in[n]) == 0 || volume[i] != 0 {
			continue
		}
		before, after := around(i, sure)
		slices.Sort(in[n])
		if !loose[n] {
			volume[i] = in[n][0]
		}
		if j := slices.IndexFunc(in[n], func(v float32) bool { return v >= before && (after == 0 || v <= after) }); j >= 0 {
			volume[i] = in[n][j]
		}
	}
	var misplaced []storage.Misplaced
	for i, n := range all {
		if !loose[n] && len(in[n]) < 2 {
			continue
		}
		before, after := around(i, sure)
		for _, v := range slices.Compact(slices.Sorted(slices.Values(in[n]))) {
			if v != volume[i] && (v < before || after != 0 && v > after) {
				misplaced = append(misplaced, storage.Misplaced{Number: n, Volume: v})
			}
		}
	}
	sure = slices.Clone(volume)
	for i := range all {
		if before, after := around(i, sure); volume[i] == 0 && before == after {
			volume[i] = before
		}
	}
	for i, n := range all {
		if volume[i] != 0 {
			out = append(out, storage.ChapterVolume{Number: n, Volume: volume[i], OtherLanguage: other[n] == listed[n]})
		}
	}
	for i := range misplaced {
		j, _ := slices.BinarySearch(all, misplaced[i].Number)
		misplaced[i].Belongs = volume[j]
	}
	return out, misplaced
}
