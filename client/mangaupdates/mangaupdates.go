// Package mangaupdates is the MangaUpdates metadata provider shared by every client
// (read-only: MangaUpdates has no login or progress here).
package mangaupdates

import (
	"fmt"
	"sync"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/metadata/mangaupdates"
	"github.com/luevano/mangal/v5/client/internal/logins"
	"github.com/luevano/mangal/v5/config"
	mlog "github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/provider/loader"
)

// MangaUpdates is the MangaUpdates metadata provider shared by every client.
var MangaUpdates = sync.OnceValues(func() (*metadata.ProviderWithCache, error) {
	opts := mangaupdates.DefaultOptions()
	opts.HTTPClient = loader.HTTPClient()
	mu, err := mangaupdates.NewMangaUpdates(opts)
	if err != nil {
		return nil, fmt.Errorf("create mangaupdates: %w", err)
	}
	cacheOpts := metadata.DefaultProviderWithCacheOptions()
	cacheOpts.Provider = mu
	cacheOpts.CacheStore = logins.Store
	// mangal binds provider mangas (client/bindings.go), not titles
	cacheOpts.NoTitleBindings = true
	cacheOpts.MatchScore = config.Metadata.MatchScore.Get
	p, err := metadata.NewProviderWithCache(cacheOpts)
	if err != nil {
		return nil, fmt.Errorf("create mangaupdates: %w", err)
	}
	p.Logger().SetOnLog(mlog.ProviderHook("mangaupdates"))
	return p, nil
})
