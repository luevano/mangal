package serve

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// CodeOnlineLimit is a chapter read online refused for now (429): its user opened
// serve.online.chapters_per_hour in the last hour.
const CodeOnlineLimit = "online_limit"

// onlineLimits are who reads chapters online: how much of the sites each user takes.
type onlineLimits struct {
	mu sync.Mutex
	// opened are each user's chapters (onlineKey) of the last hour, and when each was last read
	opened map[string]map[string]time.Time
	// fetching are the requests to the sites running now, per user and in all; freed is
	// closed when one ends
	fetching map[string]int
	total    int
	freed    chan struct{}
}

type errOnlineLimit struct {
	perHour int
	wait    time.Duration
}

func (e errOnlineLimit) Error() string {
	return fmt.Sprintf("%d chapters read online in the last hour, the server's limit for each user (serve.online.chapters_per_hour): try again in %d minutes",
		e.perHour, int(e.wait.Minutes())+1)
}
func (e errOnlineLimit) RetryAfterDuration() time.Duration { return e.wait }

// open counts the chapter as one who reads online, refused when it's past perHour others in
// the last hour (0: no limit). One already open goes on.
func (o *onlineLimits) open(who, chapter string, perHour int, now time.Time) error {
	if perHour <= 0 {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	oldest := now
	for user, chapters := range o.opened {
		for key, at := range chapters {
			switch {
			case now.Sub(at) >= time.Hour:
				delete(chapters, key)
			case user == who && at.Before(oldest):
				oldest = at
			}
		}
		if len(chapters) == 0 {
			delete(o.opened, user)
		}
	}
	mine := o.opened[who]
	if _, ok := mine[chapter]; !ok && len(mine) >= perHour {
		return &apiError{status: http.StatusTooManyRequests, code: CodeOnlineLimit,
			err: errOnlineLimit{perHour: perHour, wait: oldest.Add(time.Hour).Sub(now)}}
	}
	if mine == nil {
		if o.opened == nil {
			o.opened = map[string]map[string]time.Time{}
		}
		mine = map[string]time.Time{}
		o.opened[who] = mine
	}
	mine[chapter] = now
	return nil
}

// fetch waits for a request to the sites of who's: at most perUser of theirs and total in
// all run at once. done ends it.
func (o *onlineLimits) fetch(ctx context.Context, who string, perUser, total int) (done func(), err error) {
	for {
		o.mu.Lock()
		if o.fetching[who] < perUser && o.total < total {
			if o.fetching == nil {
				o.fetching = map[string]int{}
			}
			o.fetching[who]++
			o.total++
			o.mu.Unlock()
			return func() { o.fetched(who) }, nil
		}
		if o.freed == nil {
			o.freed = make(chan struct{})
		}
		freed := o.freed
		o.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-freed:
		}
	}
}

func (o *onlineLimits) fetched(who string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fetching[who]--; o.fetching[who] <= 0 {
		delete(o.fetching, who)
	}
	o.total--
	if o.freed != nil {
		close(o.freed)
		o.freed = nil
	}
}
