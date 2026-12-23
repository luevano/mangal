package core

import (
	"context"
	"math"
	"slices"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/client/volumes"
	"github.com/luevano/mangal/v5/storage"
)

// ChapterState is a chapter as every mode shows it: its file, its reads, and whether
// reading continues with it.
type ChapterState struct {
	// Download is its file, Downloaded false when there's none.
	Download   storage.Download
	Downloaded bool
	// Read is its reads, Read false when it isn't read.
	Reads storage.Read
	Read  bool
	// Next is the chapter reading continues with (NextChapter), Start true when it's
	// also where reading starts (nothing before it is read).
	Next, Start bool
	// VolumeExtra: a download by volume gets it besides the missing ones (DownloadReq.ByVolume),
	// its number being another volume's chapter in the library or the list.
	VolumeExtra bool
	// VolumesRestart: the manga's numbers do restart (volumes.Restart), such a download is
	// the default.
	VolumesRestart bool
}

// LibraryChapters are the library manga's downloaded chapters (s's: this machine's or a
// server's) and its reads.
func LibraryChapters(ctx context.Context, s Services, id int64) ([]ChapterState, storage.ReadSet, error) {
	downloads, err := s.Library.Downloads(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	reads, err := s.History.ReadSet(ctx, storage.TrackKey{Manga: id})
	if err != nil {
		return nil, nil, err
	}
	states := make([]ChapterState, len(downloads))
	positions := make([]selector.Position, len(downloads))
	for i, d := range downloads {
		states[i].Download, states[i].Downloaded = d, true
		states[i].Reads, states[i].Read = reads.Get(d.Volume, d.Chapter)
		positions[i] = selector.Position{Volume: d.Volume, Number: d.Chapter}
		// a chapter whose file is gone isn't read next until a version takes over
		if !d.Gone.IsZero() {
			positions[i].Number = float32(math.NaN())
		}
	}
	markNext(states, positions, reads)
	return states, reads, nil
}

// ProviderChapterStates are a provider manga's chapters with their files and reads
// (Library.ChapterFiles); an unavailable chapter is never the next one.
func ProviderChapterStates(chapters []mangadata.Chapter, files ChapterFiles) []ChapterState {
	byNumber := make(map[float32]storage.Download, len(files.Downloads))
	for _, d := range files.Downloads {
		byNumber[d.Chapter] = d
	}
	available := func(ch mangadata.Chapter) bool { return ch.Info().Unavailable == "" }
	extras := volumes.Extras(chapters, files.Downloads, available, volumes.Firsts(chapters, available))
	kept := volumes.InLibrary(files.Downloads)
	restart := volumes.Restart(chapters)
	states := make([]ChapterState, len(chapters))
	positions := make([]selector.Position, len(chapters))
	for i, ch := range chapters {
		info := ch.Info()
		positions[i] = selector.PositionOf(ch)
		states[i].Reads, states[i].Read = files.Read.Get(positions[i].Volume, info.Number)
		states[i].Download, states[i].Downloaded = byNumber[info.Number]
		states[i].VolumeExtra, states[i].VolumesRestart = slices.Contains(extras, ch), restart
		// kept in several chapters, or restarting: this volume's file, none when it's one the
		// library lacks
		if restart || len(kept[info.Number]) > 1 {
			if own := volumes.Downloads(files.Downloads, positions[i].Volume, info.Number); len(own) != 0 {
				states[i].Download = own[len(own)-1]
			} else if slices.ContainsFunc(extras, func(o mangadata.Chapter) bool { return selector.PositionOf(o) == positions[i] }) {
				states[i].Download, states[i].Downloaded = storage.Download{}, false
			}
		}
		if info.Unavailable != "" {
			positions[i].Number = float32(math.NaN())
		}
	}
	markNext(states, positions, files.Read)
	return states
}

// ReadingAt is where the chapter was left, for one that was started and not finished since
// (its last page, or a read after it).
func ReadingAt(positions []storage.ReaderPosition, volume, chapter float32, read storage.Read) (storage.ReaderPosition, bool) {
	at := -1
	for i, p := range positions {
		if p.Chapter == chapter && (p.Volume == volume || p.Volume == 0 && at < 0) {
			at = i
		}
	}
	if at < 0 {
		return storage.ReaderPosition{}, false
	}
	p := positions[at]
	if p.Page == 0 || p.Pages != 0 && p.Page >= p.Pages-1 || !read.Last.Before(p.Updated) {
		return storage.ReaderPosition{}, false
	}
	return p, true
}

func markNext(states []ChapterState, positions []selector.Position, reads storage.ReadSet) {
	if i := NextChapter(positions, reads); i >= 0 {
		states[i].Next = true
		states[i].Start = i == NextChapter(positions, nil)
	}
}
