package core

import (
	"slices"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

// Chapter numbers that restart each volume (MANGA-136): a list has a number under two
// different volumes, and a download by volume keeps them as two chapters.

// repeatedNumbers are the numbers the list has under two different volumes, with those
// volumes, lowest first.
func repeatedNumbers(chapters []mangadata.Chapter) map[float32][]float32 {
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

// byVolume marks the chapters of the repeated numbers (client.ByVolume).
func byVolume(chapters, listed []mangadata.Chapter) []mangadata.Chapter {
	repeated := repeatedNumbers(listed)
	out := slices.Clone(chapters)
	for i, ch := range out {
		if repeated[ch.Info().Number] != nil {
			out[i] = client.ByVolume(ch)
		}
	}
	return out
}

// libraryChaptersOf are the library's chapters the downloads are of, per number, each with
// its files' volumes. Without chapter ids (a server's answer) a volume is a chapter.
func libraryChaptersOf(downloads []storage.Download) map[float32]map[[2]int64][]float32 {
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

// volumeExtras are what a download by volume adds: of each volume of a repeated number the
// library lacks, the first chapter take accepts, without the ones base gets anyway (the
// plan's own pick of a number the library lacks). A library chapter whose volume the list
// doesn't have (none, or another site's) stands for the lowest one left, so it's never
// downloaded again.
func volumeExtras(chapters []mangadata.Chapter, downloads []storage.Download, take func(mangadata.Chapter) bool, base []mangadata.Chapter) []mangadata.Chapter {
	lacking := repeatedNumbers(chapters)
	cover := func(n float32, volumes []float32) {
		left := lacking[n]
		if len(left) == 0 {
			return
		}
		i := slices.IndexFunc(left, func(v float32) bool { return slices.Contains(volumes, v) })
		lacking[n] = slices.Delete(left, max(i, 0), max(i, 0)+1)
	}
	have := libraryChaptersOf(downloads)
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

// firstOfNumbers are the first chapter of each number take accepts.
func firstOfNumbers(chapters []mangadata.Chapter, take func(mangadata.Chapter) bool) []mangadata.Chapter {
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

// ChapterDownloads are the downloads (of one manga) that are the chapter at the volume and
// number: every one with the number, unless the library keeps the number in several
// chapters, then those of the volume.
func ChapterDownloads(downloads []storage.Download, volume, number float32) []storage.Download {
	all := slices.DeleteFunc(slices.Clone(downloads), func(d storage.Download) bool { return d.Chapter != number })
	if len(libraryChaptersOf(all)[number]) < 2 {
		return all
	}
	return slices.DeleteFunc(all, func(d storage.Download) bool { return d.Volume != volume })
}
