package library

import (
	"strings"

	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/anilist"
	"github.com/luevano/libmangal/metadata/kitsu"
)

// SlugTitle is the title a library manga's slug is made of (storage.Slug): AniList's
// romaji, Kitsu's canonical (usually romanized) one, a provider metadata's romaji; the
// main title of the others (MyAnimeList's and MangaUpdates' are the romanized ones).
func SlugTitle(meta metadata.Metadata) string {
	var t string
	switch m := meta.(type) {
	case *anilist.Manga:
		t = m.TitleGroup.Romaji
	case *kitsu.Manga:
		t = m.CanonicalTitle
	case *mangadata.Metadata:
		t = m.RomajiTitle
	}
	if t = strings.TrimSpace(t); t == "" && meta != nil {
		t = meta.Title()
	}
	return t
}
