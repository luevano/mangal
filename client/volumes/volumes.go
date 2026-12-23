// Package volumes is about chapter numbers that restart each volume (MANGA-136): a list has a
// number under two different volumes, and a download by volume keeps them as two chapters.
package volumes

import (
	"maps"
	"slices"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

// Repeated are the numbers the list has under two different volumes, with those
// volumes, lowest first.
func Repeated(chapters []mangadata.Chapter) map[float32][]float32 {
	volumes := map[float32][]float32{}
	for _, ch := range chapters {
		p := selector.PositionOf(ch)
		if p.Volume != 0 && !slices.Contains(volumes[p.Number], p.Volume) {
			volumes[p.Number] = append(volumes[p.Number], p.Volume)
		}
	}
	for n, v := range volumes {
		if len(v) < 2 {
			delete(volumes, n)
		}
		slices.Sort(v)
	}
	return volumes
}

// Restart is true when the manga's chapter numbers start over with a volume: it starts at
// chapter 1 again (or where the first does) and most of its numbers are earlier volumes' too. A
// volume of one chapter may be a site's mistake: then most volumes have to.
func Restart(chapters []mangadata.Chapter) bool {
	numbers := map[float32][]float32{}
	for _, ch := range chapters {
		if p := selector.PositionOf(ch); p.Volume != 0 {
			numbers[p.Volume] = append(numbers[p.Volume], p.Number)
		}
	}
	return restart(numbers)
}

func restart(numbers map[float32][]float32) bool {
	if len(numbers) < 2 {
		return false
	}
	seen := map[float32]bool{}
	first, restarted := float32(1), 0
	sure := false
	for i, v := range slices.Sorted(maps.Keys(numbers)) {
		lowest := slices.Min(numbers[v])
		repeated := 0
		for _, n := range numbers[v] {
			if seen[n] {
				repeated++
			}
		}
		if i == 0 {
			first = max(first, lowest)
		} else if lowest <= first && repeated*2 > len(numbers[v]) {
			restarted++
			sure = sure || repeated > 1
		}
		for _, n := range numbers[v] {
			seen[n] = true
		}
	}
	return sure || restarted*2 > len(numbers)-1
}

// Apart is whether a download keeps the list's repeated numbers apart: as asked, or by
// itself (nil) when the numbers restart.
func Apart(asked *bool, chapters []mangadata.Chapter) bool {
	if asked != nil {
		return *asked
	}
	return Restart(chapters)
}

// Mark marks the chapters of the repeated numbers (client.ByVolume).
func Mark(chapters, listed []mangadata.Chapter) []mangadata.Chapter {
	repeated := Repeated(listed)
	out := slices.Clone(chapters)
	for i, ch := range out {
		if repeated[ch.Info().Number] != nil {
			out[i] = client.ByVolume(ch)
		}
	}
	return out
}

// Newer are the extras past everything the library has: a later volume's, or its last
// volume's after the last chapter it has of it. older are the rest, gaps. A library without
// volumes can't tell: every one is a gap.
func Newer(extras []mangadata.Chapter, downloads []storage.Download) (newer, older []mangadata.Chapter) {
	var last selector.Position
	for _, d := range downloads {
		if p := (selector.Position{Volume: d.Volume, Number: d.Chapter}); after(p, last) {
			last = p
		}
	}
	for _, ch := range extras {
		if last.Volume != 0 && after(selector.PositionOf(ch), last) {
			newer = append(newer, ch)
		} else {
			older = append(older, ch)
		}
	}
	return newer, older
}

func after(a, b selector.Position) bool {
	return a.Volume > b.Volume || a.Volume == b.Volume && a.Number > b.Number
}

// InLibrary are the library's chapters the downloads are of, per number, each with
// its files' volumes. Without chapter ids (a server's answer) a volume is a chapter.
func InLibrary(downloads []storage.Download) map[float32]map[[2]int64][]float32 {
	out := map[float32]map[[2]int64][]float32{}
	for _, d := range downloads {
		key := [2]int64{d.ChapterID}
		if d.ChapterID == 0 {
			key[1] = int64(d.Volume * 10)
		}
		if out[d.Chapter] == nil {
			out[d.Chapter] = map[[2]int64][]float32{}
		}
		out[d.Chapter][key] = append(out[d.Chapter][key], d.Volume)
	}
	return out
}

// Extras are what a download by volume adds: of each volume of a repeated number the
// library lacks, the first chapter take accepts, without the ones base gets anyway (the
// plan's own pick of a number the library lacks). A library chapter whose volume the list
// doesn't have (none, or another site's) stands for the lowest one left, so it's never
// downloaded again.
func Extras(chapters []mangadata.Chapter, downloads []storage.Download, take func(mangadata.Chapter) bool, base []mangadata.Chapter) []mangadata.Chapter {
	lacking := Repeated(chapters)
	cover := func(n float32, volumes []float32) {
		left := lacking[n]
		if len(left) == 0 {
			return
		}
		i := slices.IndexFunc(left, func(v float32) bool { return slices.Contains(volumes, v) })
		lacking[n] = slices.Delete(left, max(i, 0), max(i, 0)+1)
	}
	have := InLibrary(downloads)
	for n := range lacking {
		// the ones with a listed volume first: the others take what's left
		var others int
		for _, volumes := range have[n] {
			if slices.ContainsFunc(lacking[n], func(v float32) bool { return slices.Contains(volumes, v) }) {
				cover(n, volumes)
			} else {
				others++
			}
		}
		for range others {
			cover(n, nil)
		}
	}
	for _, ch := range base {
		p := selector.PositionOf(ch)
		if len(have[p.Number]) == 0 {
			cover(p.Number, []float32{p.Volume})
		}
	}
	var out []mangadata.Chapter
	for _, ch := range chapters {
		p := selector.PositionOf(ch)
		if i := slices.Index(lacking[p.Number], p.Volume); i >= 0 && take(ch) {
			lacking[p.Number] = slices.Delete(lacking[p.Number], i, i+1)
			out = append(out, ch)
		}
	}
	return out
}

// Firsts are the first chapter of each number take accepts.
func Firsts(chapters []mangadata.Chapter, take func(mangadata.Chapter) bool) []mangadata.Chapter {
	seen := map[float32]bool{}
	var out []mangadata.Chapter
	for _, ch := range chapters {
		if n := ch.Info().Number; !seen[n] && take(ch) {
			seen[n] = true
			out = append(out, ch)
		}
	}
	return out
}

// Downloads are the downloads (of one manga) that are the chapter at the volume and
// number: every one with the number, unless the library keeps the number in several
// chapters, then those of the volume.
func Downloads(downloads []storage.Download, volume, number float32) []storage.Download {
	all := slices.DeleteFunc(slices.Clone(downloads), func(d storage.Download) bool { return d.Chapter != number })
	if len(InLibrary(all)[number]) < 2 {
		return all
	}
	return slices.DeleteFunc(all, func(d storage.Download) bool { return d.Volume != volume })
}
