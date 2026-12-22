package client

import (
	"context"
	"slices"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/philippgille/gokv"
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

// Listing is when the site listed a manga's chapters and the cache that keeps the list
// longest: "shared" (ListedChapters) or "provider" (the provider's own), until Until, zero
// when it never drops it.
type Listing struct {
	Provider string
	At       time.Time
	Until    time.Time
	Cache    string
}

// ListingOf is the Listing of the list the site gave at.
func ListingOf(c *libmangal.Client, mangaID string, at time.Time) Listing {
	l := Listing{Provider: c.Info().ID, At: at, Until: at.Add(ChapterListFresh), Cache: "shared"}
	if _, expires, ok := ListedAt(c, mangaID); ok && (expires.IsZero() || expires.After(l.Until)) {
		l.Until, l.Cache = expires, "provider"
	}
	return l
}

// KeptChapters are the manga's chapters from the shared list, else the provider's cache,
// never asking the site: false when neither has them.
func KeptChapters(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) ([]mangadata.Chapter, Listing, bool) {
	id := manga.Info().ID
	chapters, at, ok := ListedChapters(c, id)
	if !ok {
		if at, _, ok = ListedAt(c, id); !ok {
			return nil, Listing{}, false
		}
		var err error
		if chapters, err = MangaChapters(loader.Offline(ctx), c, manga); err != nil {
			return nil, Listing{}, false
		}
	}
	return chapters, ListingOf(c, id, at), true
}

// listedBucket keeps when the site last listed a manga's chapters, in the provider's cache db
// with its cache.ttl: the provider's cached list is that old (cleared with its cache).
const listedBucket = "listed"

func listedStore(c *libmangal.Client) (gokv.Store, error) {
	st, err := Stores()
	if err != nil {
		return nil, err
	}
	return cache.StoreOf(st, c.Info().ID, listedBucket)
}

func keepListedAt(c *libmangal.Client, mangaID string, at time.Time) {
	store, err := listedStore(c)
	if err == nil {
		err = store.Set(mangaID, at)
	}
	if err != nil {
		log.Warn("keep when %s listed %q: %s", c.Info().ID, mangaID, err)
	}
}

// ListedAt is when the site last listed the manga's chapters through c's provider (any
// listing that asked it), while its cache keeps them; expires is when that cache drops them,
// zero when it never does.
func ListedAt(c *libmangal.Client, mangaID string) (at, expires time.Time, ok bool) {
	store, err := listedStore(c)
	if err != nil {
		return
	}
	if ok, err = store.Get(mangaID, &at); err != nil || !ok {
		return time.Time{}, time.Time{}, false
	}
	if ttl, err := time.ParseDuration(config.Cache.TTL.Get()); err == nil && ttl > 0 {
		expires = at.Add(ttl)
	}
	return at, expires, true
}
