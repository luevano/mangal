package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func init() {
	// client/watch can't import the API client (the API imports it): Find dials through here
	watch.Dial = func(address, token string, hc *http.Client) (watch.Manager, error) {
		c, err := New(Options{URL: address, Token: token})
		if err != nil {
			return nil, err
		}
		c.HTTP.Transport, c.HTTP.Timeout = hc.Transport, hc.Timeout
		return c.Watches(), nil
	}
}

// Watches is the watch.Manager of the server, over its API.
//
// Check runs in the server: OnEvent and OnRun aren't called (Subscribe has the progress),
// the Report has what the server recorded (the Result's Gaps, Unavailable and Failed
// aren't). A cancelled ctx cancels the check in the server. Errors are *watch.APIError.
type Watches struct {
	c *Client
	// PollInterval is how often Check asks whether its run finished, 1s if 0.
	PollInterval time.Duration
}

var _ watch.Manager = (*Watches)(nil)

// Watches are the server's watches.
func (c *Client) Watches() *Watches { return &Watches{c: c} }

// watchAnswer is the success value of a response, else its *watch.APIError.
func watchAnswer[T any](r interface{ StatusCode() int }, body []byte, ok *T, e *apiv1.Error, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, fmt.Errorf("mangal serve: %w", err)
	}
	if status := r.StatusCode(); status >= 300 || ok == nil {
		return zero, watchError(status, body, e)
	}
	return *ok, nil
}

// convert is the answer as f has it: convert(f)(answer), the zero value with an error.
func convert[A, B any](f func(A) B) func(A, error) (B, error) {
	return func(a A, err error) (B, error) {
		if err != nil {
			var zero B
			return zero, err
		}
		return f(a), nil
	}
}

func watchError(status int, body []byte, e *apiv1.Error) error {
	if status < 300 {
		return &watch.APIError{Status: status, Message: fmt.Sprintf("mangal serve: an answer this mangal doesn't read (%d)", status)}
	}
	if e == nil || e.Error == "" {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 || msg == "" {
			msg = http.StatusText(status)
		}
		return &watch.APIError{Status: status, Message: msg}
	}
	apiErr := &watch.APIError{Status: status, Message: e.Error}
	if e.Code != nil {
		apiErr.Code = *e.Code
	}
	return apiErr
}

// noContent is the error of a response without a body, nil for a success.
func noContent(r interface{ StatusCode() int }, body []byte, e *apiv1.Error, err error) error {
	if err != nil {
		return fmt.Errorf("mangal serve: %w", err)
	}
	if r.StatusCode() >= 300 {
		return watchError(r.StatusCode(), body, e)
	}
	return nil
}

func (w *Watches) Add(ctx context.Context, opts watch.AddOptions) (watch.Watch, error) {
	r, err := w.c.API.AddWatchWithResponse(ctx, core.AddWatchRequest(opts))
	if err != nil {
		return watch.Watch{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watch.Watch)(watchAnswer(r, r.Body, r.JSON201, r.JSONDefault, nil))
}

func (w *Watches) List(ctx context.Context) ([]watch.Watch, error) {
	r, err := w.c.API.ListWatchesWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watches)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) Get(ctx context.Context, id int64) (watch.Watch, error) {
	r, err := w.c.API.GetWatchWithResponse(ctx, id)
	if err != nil {
		return watch.Watch{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watch.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) Remove(ctx context.Context, id int64) error {
	r, err := w.c.API.RemoveWatchWithResponse(ctx, id)
	if err != nil {
		return fmt.Errorf("mangal serve: %w", err)
	}
	return noContent(r, r.Body, r.JSONDefault, nil)
}

func (w *Watches) SetEnabled(ctx context.Context, id int64, enabled bool) (watch.Watch, error) {
	return w.patch(ctx, id, watch.PatchRequest{Enabled: &enabled})
}

func (w *Watches) Update(ctx context.Context, id int64, opts watch.UpdateOptions) (watch.Watch, error) {
	return w.patch(ctx, id, watch.PatchRequest{Schedule: opts.Schedule, Gaps: opts.Gaps, AnilistID: opts.AnilistID, From: opts.From, Skip: opts.Skip})
}

func (w *Watches) patch(ctx context.Context, id int64, req watch.PatchRequest) (watch.Watch, error) {
	r, err := w.c.API.UpdateWatchWithResponse(ctx, id, core.PatchWatchRequest(req))
	if err != nil {
		return watch.Watch{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watch.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) Relink(ctx context.Context, id int64, opts watch.RelinkOptions) (watch.Watch, error) {
	r, err := w.c.API.RelinkWatchWithResponse(ctx, id, core.RelinkRequest(opts))
	if err != nil {
		return watch.Watch{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watch.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

// Hold checks the watches first as Check does (OnEvent isn't called), then has the server
// mark them without checking again.
func (w *Watches) Hold(ctx context.Context, opts watch.HoldOptions) (watch.HoldResult, error) {
	var res watch.HoldResult
	if opts.Mark != "" && !slices.Contains(watch.Marks, opts.Mark) {
		return res, fmt.Errorf("mark %q: not one of %v", opts.Mark, watch.Marks)
	}
	if opts.Mark != "" && opts.Mark != watch.MarkProvider && !opts.NoCheck {
		ids, err := w.holdWatches(ctx, opts)
		if err != nil {
			return res, err
		}
		if len(ids) > 0 {
			report, err := w.Check(ctx, ids, watch.CheckOptions{Kind: watch.KindHold})
			switch {
			case ctx.Err() != nil:
				return res, ctx.Err()
			case err != nil:
				res.CheckError = err.Error()
			default:
				res.Check = &report
			}
		}
	}
	checked := res
	req := core.HoldRequest{Mark: opts.Mark, Reason: opts.Reason, NoCheck: true}
	var err error
	if opts.Manga != 0 {
		r, rerr := w.c.API.HoldLibraryMangaWithResponse(ctx, opts.Manga, req)
		if rerr != nil {
			return res, fmt.Errorf("mangal serve: %w", rerr)
		}
		res, err = convert(core.HoldResult.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
	} else {
		r, rerr := w.c.API.HoldWatchWithResponse(ctx, opts.Watch, req)
		if rerr != nil {
			return res, fmt.Errorf("mangal serve: %w", rerr)
		}
		res, err = convert(core.HoldResult.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
	}
	res.Check, res.CheckError = checked.Check, checked.CheckError
	return res, err
}

// holdWatches are the watches a hold checks: the watch's library manga's, or the manga's.
func (w *Watches) holdWatches(ctx context.Context, opts watch.HoldOptions) ([]int64, error) {
	manga := opts.Manga
	if opts.Watch != 0 {
		got, err := w.Get(ctx, opts.Watch)
		if err != nil {
			return nil, err
		}
		if manga = got.LibraryManga; manga == 0 {
			return []int64{got.ID}, nil
		}
	}
	all, err := w.List(ctx)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, got := range all {
		if got.LibraryManga == manga {
			ids = append(ids, got.ID)
		}
	}
	return ids, nil
}

func (w *Watches) Stale(ctx context.Context, since time.Duration) ([]watch.Watch, error) {
	s := since.String()
	r, err := w.c.API.ListStaleWatchesWithResponse(ctx, &apiv1.ListStaleWatchesParams{Since: &s})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.Watches)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) Runs(ctx context.Context, filter watch.RunFilter) ([]watch.CheckRun, error) {
	var p apiv1.ListRunsParams
	if !filter.Since.IsZero() {
		p.Since = new(filter.Since.Format(time.RFC3339Nano))
	}
	if filter.Watch != 0 {
		p.Watch = &filter.Watch
	}
	if filter.Provider != "" {
		p.Provider = &filter.Provider
	}
	if filter.MangaID != "" {
		p.MangaId = &filter.MangaID
	}
	if filter.Limit != 0 {
		p.Limit = &filter.Limit
	}
	r, err := w.c.API.ListRunsWithResponse(ctx, &p)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(convertRuns)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) RunDetails(ctx context.Context, id int64) (watch.CheckRun, error) {
	r, err := w.c.API.GetRunWithResponse(ctx, id)
	if err != nil {
		return watch.CheckRun{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.CheckRun.Storage)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func convertRuns(list []core.CheckRun) []watch.CheckRun {
	if list == nil {
		return nil
	}
	out := make([]watch.CheckRun, len(list))
	for i, r := range list {
		out[i] = r.Storage()
	}
	return out
}

func (w *Watches) RemoveRun(ctx context.Context, id int64) (watch.RemovedRun, error) {
	r, err := w.c.API.RemoveWatchRunWithResponse(ctx, id)
	if err != nil {
		return watch.RemovedRun{}, fmt.Errorf("mangal serve: %w", err)
	}
	return convert(core.RemovedRun.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
}

func (w *Watches) Status(ctx context.Context) (watch.Status, error) {
	r, err := w.c.API.GetStatusWithResponse(ctx)
	if err != nil {
		return watch.Status{}, fmt.Errorf("mangal serve: %w", err)
	}
	s, err := watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil)
	if err != nil {
		return watch.Status{}, err
	}
	st := watch.Status{Server: s.Server, Checking: s.Checking}
	if s.Address != nil {
		st.Address = *s.Address
	}
	if s.Version != nil {
		st.Version = *s.Version
	}
	if s.Started != nil {
		st.Started = *s.Started
	}
	if s.Since != nil {
		st.Since = *s.Since
	}
	if s.Providers != nil {
		for _, p := range *s.Providers {
			st.Providers = append(st.Providers, watch.ProviderStatus(p))
		}
	}
	if s.Run != nil {
		st.Run = *s.Run
	}
	if s.Runs != nil {
		st.Runs = *s.Runs
	}
	if s.NextCheck != nil {
		st.NextCheck = *s.NextCheck
	}
	return st, nil
}

// Check asks the server to check and waits until it's done.
func (w *Watches) Check(ctx context.Context, ids []int64, opts watch.CheckOptions) (watch.Report, error) {
	req := core.CheckRequest{IDs: ids, Gaps: opts.Gaps, Hold: opts.Kind == watch.KindHold, DryRun: opts.DryRun}
	r, err := w.c.API.CheckWatchesWithResponse(ctx, req)
	if err != nil {
		return watch.Report{}, fmt.Errorf("mangal serve: %w", err)
	}
	if opts.DryRun {
		return convert(core.CheckReport.Watch)(watchAnswer(r, r.Body, r.JSON200, r.JSONDefault, nil))
	}
	started, err := watchAnswer(r, r.Body, r.JSON202, r.JSONDefault, nil)
	if err != nil {
		return watch.Report{}, err
	}
	if opts.OnLive != nil {
		defer w.follow(ctx, started.Run, opts.OnLive)()
	}
	run, err := w.wait(ctx, started.Run)
	if ctx.Err() != nil {
		// like a local check: cancelled, what was done is recorded and reported
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		cr, cerr := w.c.API.CancelRunWithResponse(stop, started.Run)
		if cerr == nil {
			cerr = noContent(cr, cr.Body, cr.JSONDefault, nil)
		} else {
			cerr = fmt.Errorf("mangal serve: %w", cerr)
		}
		if cerr != nil && !errors.Is(cerr, watch.ErrNotFound) {
			return watch.Report{}, cerr
		}
		run, err = w.wait(stop, started.Run)
	}
	if err != nil {
		return watch.Report{}, err
	}
	report := watch.Report{CheckRun: run, Results: make([]watch.Result, len(run.Results))}
	for i, wr := range run.Results {
		report.Results[i] = watch.Result{WatchRun: wr}
	}
	report.CheckRun.Results = nil
	report.Busy = started.Busy
	return report, nil
}

// follow passes the live events of the run to onLive (the server replays the ones that
// came before), until the returned stop is called: it waits a moment for the run's last
// events first.
func (w *Watches) follow(ctx context.Context, run int64, onLive func(watch.LiveEvent)) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	ch, err := w.Subscribe(ctx)
	if err != nil {
		// an older server: only the results at the end
		cancel()
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range ch {
			if e.Run != run {
				continue
			}
			onLive(e)
			if e.Kind == watch.LiveRunDone {
				return
			}
		}
	}()
	return func() {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		cancel()
		<-done
	}
}

// wait polls the check run until it's finished.
func (w *Watches) wait(ctx context.Context, id int64) (watch.CheckRun, error) {
	interval := w.PollInterval
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		run, err := w.RunDetails(ctx, id)
		if err != nil {
			return run, err
		}
		if !run.Finished.IsZero() {
			return run, nil
		}
		select {
		case <-ctx.Done():
			return run, ctx.Err()
		case <-ticker.C:
		}
	}
}

// watchTopics are the topics of the watches' live events.
var watchTopics = []string{"watch", "health"}

// Subscribe streams the watch and health events of the server's event stream. The first
// connection is made here (its error returned); when it drops it's made again (from the
// last event seen) until ctx is done.
func (w *Watches) Subscribe(ctx context.Context) (<-chan watch.LiveEvent, error) {
	resp, err := w.c.events(ctx, watchTopics, 0)
	if err != nil {
		return nil, err
	}
	out := make(chan watch.LiveEvent, 64)
	send := func(e Event) {
		var live watch.LiveEvent
		if json.Unmarshal(e.Data, &live) != nil {
			return
		}
		select {
		case out <- live:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(out)
		last := readStream(ctx, resp.Body, 0, send)
		resp.Body.Close()
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(reconnectAfter):
		}
		_ = w.c.Events(ctx, watchTopics, last, send)
	}()
	return out, nil
}
