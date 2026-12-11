package base

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
)

// Core is the app's services (core.Default). Swapped in tests.
var Core = core.Default

// Services are the core's services, a remote server's when the TUI runs on one.
func Services() (core.Services, error) {
	if CurrentRemote != nil {
		return CurrentRemote.Services, nil
	}
	c, err := Core()
	if err != nil {
		return core.Services{}, err
	}
	return c.Services, nil
}

// Searches are this machine's search histories (local on purpose, on a server too).
func Searches() cache.Searches {
	c, err := Core()
	if err != nil {
		return cache.SearchesFrom(storage.Storage{}, err)
	}
	return c.Searches()
}

// Library is the services' Library.
func Library() (core.Library, error) {
	s, err := Services()
	return s.Library, err
}

// Changes is the services' Changes.
func Changes() (core.Changes, error) {
	s, err := Services()
	return s.Changes, err
}

// WithStatus is ctx telling status where a change's plan or apply is.
func WithStatus(ctx context.Context, status func(string)) context.Context {
	return progress.WithReporter(ctx, func(p progress.Status) { status(p.String()) })
}

// ApplyOpts are a change's apply options telling status while it waits for the library.
func ApplyOpts(status func(string)) core.ApplyOpts {
	return core.ApplyOpts{OnWait: func(b client.LibraryBusy) { status(b.Message()) }}
}

// PlanChange plans the change (its progress on the Load label), then done of the plan.
func PlanChange(ctx context.Context, label string, ch core.Change, done func(core.Plan) tea.Msg) tea.Cmd {
	return LoadWithStatus(ctx, label, func(ctx context.Context, status func(string)) (core.Plan, error) {
		changes, err := Changes()
		if err != nil {
			return core.Plan{}, err
		}
		return changes.Plan(WithStatus(ctx, status), ch)
	}, done)
}

// ApplyPlan applies the plan with the status telling where it is.
func ApplyPlan(ctx context.Context, p core.Plan, status func(string)) (core.OpResult, error) {
	changes, err := Changes()
	if err != nil {
		return core.OpResult{}, err
	}
	return changes.ApplyPlan(WithStatus(ctx, status), p, ApplyOpts(status))
}

// ApplyVariant applies ch, a variant of the plan p (another of its choices), made from
// what p was made from: what the user saw, refused when the library changed since.
func ApplyVariant(ctx context.Context, p core.Plan, ch core.Change, status func(string)) (core.OpResult, error) {
	changes, err := Changes()
	if err != nil {
		return core.OpResult{}, err
	}
	v, err := changes.Variant(WithStatus(ctx, status), p, ch)
	if err != nil {
		return core.OpResult{}, err
	}
	return changes.ApplyPlan(WithStatus(ctx, status), v, ApplyOpts(status))
}

// ApplyChange plans and applies the change (confirmed by the user as the screen says it).
func ApplyChange(ctx context.Context, ch core.Change, status func(string)) (core.OpResult, error) {
	changes, err := Changes()
	if err != nil {
		return core.OpResult{}, err
	}
	return changes.Apply(WithStatus(ctx, status), ch, ApplyOpts(status))
}
