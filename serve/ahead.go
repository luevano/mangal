package serve

import (
	"context"
	"sync"
	"time"

	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// aheadAgain is how long a chapter being read doesn't download the next ones again: the reader
// tells its place every few pages.
const aheadAgain = 30 * time.Minute

type aheadKey struct {
	manga int64
	at    selector.Position
}

// aheadRuns are the chapters whose next ones were looked for lately, and the mangas they're
// being looked for now.
type aheadRuns struct {
	mu      sync.Mutex
	done    map[aheadKey]time.Time
	running map[int64]bool
}

// start is false when there's nothing to look for now. One at a time per manga: a second would
// queue the same chapters.
func (r *aheadRuns) start(key aheadKey, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, at := range r.done {
		if now.Sub(at) >= aheadAgain {
			delete(r.done, k)
		}
	}
	if _, ok := r.done[key]; ok || r.running[key.manga] {
		return false
	}
	if r.done == nil {
		r.done, r.running = map[aheadKey]time.Time{}, map[int64]bool{}
	}
	r.done[key], r.running[key.manga] = now, true
	return true
}

func (r *aheadRuns) end(manga int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, manga)
}

// readAhead downloads the library manga's next chapters (download.ahead, or its own number)
// behind the request of who reads the one at. The job is the server's, not theirs.
func (a *API) readAhead(ctx context.Context, svc *core.Core, manga int64, at selector.Position) {
	if manga == 0 || a.Jobs == nil {
		return
	}
	ahead, err := svc.Library.Ahead(ctx, manga)
	if err != nil {
		log.Warn("download ahead: %s", err)
		return
	}
	if ahead.Chapters() == 0 {
		return
	}
	jobs, err := a.jobService(ctx)
	if err != nil || !a.startCheck() {
		return
	}
	if !a.ahead.start(aheadKey{manga, at}, time.Now()) {
		a.checks.Done()
		return
	}
	id, _ := identityOf(ctx)
	go func() {
		defer a.checks.Done()
		defer a.ahead.end(manga)
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
		defer cancel()
		job, queued, err := svc.DownloadAhead(ctx, jobs, manga, at, "ahead: "+id.String())
		switch {
		case err != nil:
			log.Warn("download ahead of library manga %d, chapter %s: %s", manga, at, err)
		case queued:
			log.Info("download ahead: %s, %s reads chapter %s", job.Title, id, at)
		}
	}()
}

// GetLibraryAhead implements apiv1.StrictServerInterface.
func (a *API) GetLibraryAhead(ctx context.Context, request apiv1.GetLibraryAheadRequestObject) (apiv1.GetLibraryAheadResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	ahead, err := svc.Library.Ahead(ctx, request.Id)
	if err != nil {
		return nil, err
	}
	return apiv1.GetLibraryAhead200JSONResponse{Own: ahead.Own, Default: ahead.Default}, nil
}

// SetLibraryAhead implements apiv1.StrictServerInterface.
func (a *API) SetLibraryAhead(ctx context.Context, request apiv1.SetLibraryAheadRequestObject) (apiv1.SetLibraryAheadResponseObject, error) {
	svc, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	ahead, err := svc.Library.SetAhead(ctx, request.Id, deref(request.Body).Chapters)
	if err != nil {
		return nil, err
	}
	return apiv1.SetLibraryAhead200JSONResponse{Own: ahead.Own, Default: ahead.Default}, nil
}
