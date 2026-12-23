package core

import (
	"context"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/luevano/mangal/v5/util/cache"
)

// The kinds of searches a user's history keeps apart: the providers' mangas and the
// metadata sites'. The TUI's searches are in the same ones.
const (
	SearchesMangas   = "mangas"
	SearchesMetadata = "metadata"
)

const (
	// maxSearch bounds a query kept.
	maxSearch = 200
	// recentSearches is how many are listed.
	recentSearches = 50
)

// searchesMu keeps two requests from losing each other's change (read, then written whole).
var searchesMu sync.Mutex

// RecentSearches are the ctx's user's last searches of the kind, the newest first.
func RecentSearches(ctx context.Context, kind string) ([]string, error) {
	records, _, err := searches(ctx, kind)
	if err != nil {
		return nil, err
	}
	recent := records.Recent()
	return recent[:min(len(recent), recentSearches)], nil
}

// AddSearch records the ctx's user's search.
func AddSearch(ctx context.Context, kind, query string) error {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxSearch {
		return invalid("a search has 1 to %d characters", maxSearch)
	}
	return changeSearches(ctx, kind, func(r *cache.Records) { r.Add(query) })
}

// RemoveSearches removes the query from the ctx's user's searches of the kind, all of them
// when it's nil.
func RemoveSearches(ctx context.Context, kind string, query *string) error {
	return changeSearches(ctx, kind, func(r *cache.Records) {
		if query == nil {
			*r = cache.Records{}
			return
		}
		r.Remove(*query)
	})
}

func changeSearches(ctx context.Context, kind string, change func(*cache.Records)) error {
	searchesMu.Lock()
	defer searchesMu.Unlock()
	records, set, err := searches(ctx, kind)
	if err != nil {
		return err
	}
	change(&records)
	records.Sort()
	return set(records)
}

func searches(ctx context.Context, kind string) (cache.Records, func(cache.Records) error, error) {
	c, err := Default()
	if err != nil {
		return nil, nil, err
	}
	s := cache.SearchesOfUser(c.env.Storage, HistoryUser(ctx))
	var records cache.Records
	switch kind {
	case SearchesMangas:
		_, err = s.Mangas(&records)
		return records, s.SetMangas, err
	case SearchesMetadata:
		_, err = s.Anilist(&records)
		return records, s.SetAnilist, err
	}
	return nil, nil, invalid("%q isn't a kind of search: %s, %s", kind, SearchesMangas, SearchesMetadata)
}
