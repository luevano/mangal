package core

import (
	"context"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/notify"
)

// WatchOptions are how a local watch service reports.
type WatchOptions struct {
	// Notifier is told the new chapters (notify.Watches), nil tells nobody.
	Notifier watch.Notifier
	// OnError is told the service's errors, logged when nil.
	OnError func(error)
	// Events broadcasts the checks' progress, the service's own when nil.
	Events *watch.Hub
}

// WatchManager is the running mangal serve's watches, else the local service with opts.
func WatchManager(ctx context.Context, opts WatchOptions) (watch.Manager, error) {
	remote, _, err := watch.Find(ctx, watch.DataDB())
	if err != nil {
		return nil, err
	}
	if remote != nil {
		return remote, nil
	}
	return localWatchService(opts)
}

// WatchService is the local watch service, notifying through the configured notifiers and
// logging its errors: what mangal serve runs.
func WatchService() (*watch.Service, error) {
	return localWatchService(WatchOptions{Notifier: notify.Watches()})
}

func localWatchService(opts WatchOptions) (*watch.Service, error) {
	svc, err := watch.New(opts.Notifier)
	if err != nil {
		return nil, err
	}
	svc.WaitingFor = waitingFor
	svc.OnError = opts.OnError
	if svc.OnError == nil {
		svc.OnError = func(err error) { log.Warn("%s", err) }
	}
	if opts.Events != nil {
		svc.Events = opts.Events
	}
	return svc, nil
}
