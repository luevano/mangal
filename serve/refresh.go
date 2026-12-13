package serve

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// refreshes are the last refreshes of the providers' mangas, by provider and manga id. In
// memory: a restart forgets them.
type refreshes struct {
	mu   sync.Mutex
	last map[[2]string]time.Time
}

// start takes the manga's refresh, or says how long until it can be refreshed again.
func (r *refreshes) start(key [2]string, cooldown time.Duration) (cancel func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if wait := r.last[key].Add(cooldown).Sub(now); wait > 0 {
		return nil, errRefreshLimited{wait}
	}
	if r.last == nil {
		r.last = map[[2]string]time.Time{}
	}
	before, had := r.last[key]
	r.last[key] = now
	// a failed refresh can be tried again
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if had {
			r.last[key] = before
		} else {
			delete(r.last, key)
		}
	}, nil
}

// errRefreshLimited is a refresh refused for now, the manga was refreshed recently.
type errRefreshLimited struct{ wait time.Duration }

func (e errRefreshLimited) Error() string {
	return fmt.Sprintf("refreshed recently, it can be refreshed again in %s", e.wait.Round(time.Second))
}
func (e errRefreshLimited) Is(target error) bool { return target == netutil.ErrRateLimited }

// RetryAfterDuration is how long to wait (netutil.RateLimited).
func (e errRefreshLimited) RetryAfterDuration() time.Duration { return e.wait }

// RefreshProviderManga implements apiv1.StrictServerInterface.
func (a *API) RefreshProviderManga(ctx context.Context, request apiv1.RefreshProviderMangaRequestObject) (apiv1.RefreshProviderMangaResponseObject, error) {
	cooldown, err := time.ParseDuration(config.Providers.RefreshCooldown.Current())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config.Providers.RefreshCooldown.Key, err)
	}
	provider := request.Provider
	res, err := withClient(ctx, a, request.Provider, func(c *libmangal.Client) (apiv1.RefreshProviderMangaResponseObject, error) {
		provider = c.Info().ID
		cancel, err := a.refreshes.start([2]string{c.Info().ID, request.Params.MangaId}, cooldown)
		if err != nil {
			return nil, err
		}
		ctx := libmangal.Fresh(ctx)
		m, err := providerManga(ctx, c, request.Params.MangaId, deref(request.Params.Q))
		if err == nil {
			if _, err = client.MangaChapters(ctx, c, m); err != nil {
				err = providerError(err)
			}
		}
		if err != nil {
			cancel()
			return nil, err
		}
		return apiv1.RefreshProviderManga204Response{}, nil
	})
	if err == nil {
		a.refreshCovers(libmangal.Fresh(ctx), provider, request.Params.MangaId)
	}
	return res, err
}

// refreshCovers keeps the new covers of the library manga a refreshed manga is a source of.
func (a *API) refreshCovers(ctx context.Context, provider, mangaID string) {
	c, err := a.services(ctx)
	if err != nil {
		return
	}
	if m, ok, err := c.Library.MangaBySource(ctx, provider, mangaID); err == nil && ok {
		c.CollectCovers(ctx, m.ID)
	}
}
