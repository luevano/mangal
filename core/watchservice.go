package core

import (
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/notify"
)

// WatchService is the local watch service, notifying through the configured notifiers and
// logging its errors: what mangal serve runs.
func WatchService() (*watch.Service, error) {
	svc, err := watch.New(notify.Watches())
	if err != nil {
		return nil, err
	}
	svc.OnError = func(err error) { log.Warn("%s", err) }
	return svc, nil
}
