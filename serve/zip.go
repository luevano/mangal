package serve

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/dustin/go-humanize"
	"golang.org/x/time/rate"
)

// The codes of a zip refused for now (429): its user's zips, or the server's, are all busy.
const (
	CodeZipBusyUser   = "zip_busy_user"
	CodeZipBusyServer = "zip_busy_server"
)

// zipRetry is the Retry-After of a refused zip: how long the zip running takes is unknown.
var zipRetry = 10 * time.Second

// zipSlots are the zips streaming now, per identity (identity.user) and in all.
type zipSlots struct {
	mu    sync.Mutex
	users map[string]int
	total int
}

type errZipBusy struct{ msg string }

func (e errZipBusy) Error() string                     { return e.msg }
func (e errZipBusy) RetryAfterDuration() time.Duration { return zipRetry }

// take takes a slot for who, refused past perUser of theirs or total in all; release gives
// it back (once).
func (z *zipSlots) take(who string, perUser, total int) (release func(), err error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	switch {
	case z.users[who] >= perUser:
		return nil, &apiError{status: http.StatusTooManyRequests, code: CodeZipBusyUser,
			err: errZipBusy{fmt.Sprintf("%s has %d zips downloading already (serve.zip.per_user)", who, z.users[who])}}
	case z.total >= total:
		return nil, &apiError{status: http.StatusTooManyRequests, code: CodeZipBusyServer,
			err: errZipBusy{fmt.Sprintf("the server streams %d zips already (serve.zip.total)", z.total)}}
	}
	if z.users == nil {
		z.users = map[string]int{}
	}
	z.users[who]++
	z.total++
	var once sync.Once
	return func() {
		once.Do(func() {
			z.mu.Lock()
			defer z.mu.Unlock()
			if z.users[who]--; z.users[who] <= 0 {
				delete(z.users, who)
			}
			z.total--
		})
	}, nil
}

// zipWriter counts what's written to w and, with a limiter, holds each write to its rate
// (a cancelled ctx ends the wait).
type zipWriter struct {
	ctx context.Context
	w   io.Writer
	lim *rate.Limiter
	n   int64
}

func newZipWriter(ctx context.Context, w io.Writer, bytesPerSecond int64) *zipWriter {
	zw := &zipWriter{ctx: ctx, w: w}
	if bytesPerSecond > 0 {
		zw.lim = rate.NewLimiter(rate.Limit(bytesPerSecond), int(min(bytesPerSecond, 64<<10)))
	}
	return zw
}

func (z *zipWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		chunk := p
		if z.lim != nil {
			chunk = p[:min(len(p), z.lim.Burst())]
			if err := z.lim.WaitN(z.ctx, len(chunk)); err != nil {
				return written, err
			}
		}
		n, err := z.w.Write(chunk)
		written += n
		z.n += int64(n)
		if err != nil {
			return written, err
		}
		p = p[n:]
	}
	return written, nil
}

// zipSize is n bytes as the log says it.
func zipSize(n int64) string { return humanize.Bytes(uint64(max(n, 0))) }
