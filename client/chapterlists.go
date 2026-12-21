package client

import (
	"slices"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
)

// ChapterListFresh is how long a manga's chapter list asked of the site is reused (the web's
// found chapters keep theirs as long): every user's provider page and Find chapters share it.
var ChapterListFresh = 30 * time.Minute

type chapterList struct {
	// the client that listed it: a filtered client's own list isn't the shared one's
	client   *libmangal.Client
	chapters []mangadata.Chapter
	at       time.Time
}

// the lists MangaChapters got under libmangal.Fresh (a watch check, a download job, the API's
// list), by provider and manga id; the cap and expiry only bound the memory
var chapterLists = expirable.NewLRU[string, chapterList](512, nil, time.Hour)

func chapterListKey(c *libmangal.Client, mangaID string) string {
	return c.Info().ID + "\x00" + mangaID
}

func keepChapterList(c *libmangal.Client, manga mangadata.Manga, chapters []mangadata.Chapter) {
	chapterLists.Add(chapterListKey(c, manga.Info().ID), chapterList{client: c, chapters: slices.Clone(chapters), at: time.Now()})
}

// ListedChapters are the manga's chapters the site listed through c in the last
// ChapterListFresh, and when.
func ListedChapters(c *libmangal.Client, mangaID string) ([]mangadata.Chapter, time.Time, bool) {
	l, ok := chapterLists.Get(chapterListKey(c, mangaID))
	if !ok || l.client != c || time.Since(l.at) > ChapterListFresh {
		return nil, time.Time{}, false
	}
	return slices.Clone(l.chapters), l.at, true
}
