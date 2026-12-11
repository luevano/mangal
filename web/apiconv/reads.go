package apiconv

import (
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// Read is the read as the API answers it.
func Read(r storage.Read) apiv1.Read {
	read := apiv1.Read{Provider: r.Provider, MangaId: r.MangaID, MangaTitle: r.MangaTitle, Volume: r.Volume, Chapter: r.Chapter,
		ChapterTitle: r.ChapterTitle, Count: r.Count, First: r.First, Last: r.Last, AnyVolume: new(r.AnyVolume)}
	if r.ChapterURL != "" {
		read.ChapterUrl = &r.ChapterURL
	}
	if r.LibraryManga != 0 {
		read.LibraryManga = &r.LibraryManga
	}
	return read
}

// ReadOf is the API's read as the history's row.
func ReadOf(rd apiv1.Read) storage.Read {
	return storage.Read{Provider: rd.Provider, MangaID: rd.MangaId, MangaTitle: rd.MangaTitle, Volume: rd.Volume,
		Chapter: rd.Chapter, ChapterTitle: rd.ChapterTitle, ChapterURL: deref(rd.ChapterUrl), LibraryManga: deref(rd.LibraryManga),
		Count: rd.Count, First: rd.First, Last: rd.Last, AnyVolume: rd.AnyVolume == nil || *rd.AnyVolume}
}
