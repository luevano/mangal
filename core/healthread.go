package core

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

// Health runs the health checks and keeps what's dismissed; the fixes are Changes
// (HealthFixReq). Progress goes through the ctx (WithProgress).
type Health interface {
	Report(ctx context.Context, opts health.Options) (health.Report, error)
	// Finding is the finding with the key there now, from a run of its check (with the
	// network checks too when network), a *NotFoundError when it isn't there.
	Finding(ctx context.Context, key string, network bool) (health.Finding, error)
	// Dismiss dismisses the findings with the keys, which must be there now (Known, or
	// a run of their checks), and returns them.
	Dismiss(ctx context.Context, req DismissReq) ([]health.Finding, error)
	// Undismiss brings dismissed findings back, a *NotFoundError for one that isn't.
	Undismiss(ctx context.Context, keys ...string) error
	// Status is how the server is doing (the health page's widgets).
	Status(ctx context.Context) (health.Status, error)
}

// DismissReq are findings to dismiss.
type DismissReq struct {
	Keys []string `json:"keys"`
	// Network runs the network checks too to find them.
	Network bool `json:"network,omitempty"`
	// Known are findings at hand (a report just shown): those dismissed as they are,
	// without a run of their checks.
	Known []health.Finding `json:"-"`
	// Fallback are findings looked in for those a run doesn't find (the last network
	// report).
	Fallback []health.Finding `json:"-"`
}

type localHealth struct {
	core *Core
}

func (h *localHealth) checker(ctx context.Context) (health.Checker, error) {
	m, err := h.core.env.Watches(ctx)
	if err != nil {
		return health.Checker{}, err
	}
	checker, err := h.core.env.Checker(m)
	if err != nil {
		return checker, err
	}
	if checker.Status == nil {
		checker.Status = func(ctx context.Context) (health.Status, error) { return h.core.HealthStatus(ctx, m) }
	}
	return checker, nil
}

func (h *localHealth) Status(ctx context.Context) (health.Status, error) {
	m, err := h.core.env.Watches(ctx)
	if err != nil {
		return health.Status{}, err
	}
	return h.core.HealthStatus(ctx, m)
}

func (h *localHealth) Report(ctx context.Context, opts health.Options) (health.Report, error) {
	checker, err := h.checker(ctx)
	if err != nil {
		return health.Report{}, err
	}
	var saved health.Saved
	if opts.Saved && !opts.Network {
		if saved, err = h.core.SavedHealth(); err != nil {
			return health.Report{}, err
		}
		opts.Kept = saved.Findings
	}
	report, err := checker.Run(ctx, opts)
	if err != nil {
		return report, err
	}
	if opts.Network {
		h.core.saveHealth(report, opts)
	} else if !saved.Checked.IsZero() {
		report.NetworkChecked = saved.Checked
		for _, e := range saved.Errors {
			if len(opts.Only) == 0 && !slices.Contains(report.Errors, e) {
				report.Errors = append(report.Errors, e)
			}
		}
	}
	h.core.notifyHealth(opts, report)
	return report, nil
}

// healthKey is the key of the saved findings in storage.HealthStore.
const healthKey = "network"

// SavedHealth is what the last network checks found (mangal health --network, a job's or
// the web UI's), empty before any.
func (c *Core) SavedHealth() (health.Saved, error) {
	var data []byte
	var saved health.Saved
	found, err := c.env.Storage.HealthStore().Get(healthKey, &data)
	if err != nil || !found {
		return saved, err
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return health.Saved{}, fmt.Errorf("saved network checks: %w", err)
	}
	return saved, nil
}

// saveHealth saves what the network run found, an error is only logged: the run is done.
func (c *Core) saveHealth(report health.Report, opts health.Options) {
	saved, err := c.SavedHealth()
	if err != nil {
		log.Warn("%s", err)
	}
	data, err := json.Marshal(saved.With(report, opts, c.env.Now()))
	if err == nil {
		err = c.env.Storage.HealthStore().Set(healthKey, data)
	}
	if err != nil {
		log.Warn("save the network checks: %s", err)
	}
}

func (h *localHealth) Finding(ctx context.Context, key string, network bool) (health.Finding, error) {
	check, subject, err := health.SplitKey(key)
	if err != nil {
		return health.Finding{}, invalid("%s", err)
	}
	report, err := h.Report(ctx, health.Options{Only: []string{check}, Network: network, All: true})
	if err != nil {
		return health.Finding{}, err
	}
	f, ok := report.Find(check + "/" + subject)
	if !ok {
		return health.Finding{}, noFinding(key, check, network)
	}
	return f, nil
}

func noFinding(key, check string, network bool) error {
	what := fmt.Sprintf("no finding %s now (the health report shows the keys", key)
	if health.IsNetwork(check) && !network {
		what += "; a network check's needs the network checks"
	}
	return &NotFoundError{What: what + ")"}
}

func (h *localHealth) ignores() storage.HealthIgnores {
	return storage.HealthIgnores{DB: h.core.env.Storage.Data}
}

func (h *localHealth) Dismiss(ctx context.Context, req DismissReq) ([]health.Finding, error) {
	found := map[string]health.Finding{}
	var only []string
	for _, key := range req.Keys {
		check, subject, err := health.SplitKey(key)
		if err != nil {
			return nil, invalid("%s", err)
		}
		if f, ok := (health.Report{Findings: req.Known}).Find(check + "/" + subject); ok {
			found[key] = f
			continue
		}
		only = append(only, check)
	}
	if len(only) != 0 {
		report, err := h.Report(ctx, health.Options{Only: only, Network: req.Network, All: true})
		if err != nil {
			return nil, err
		}
		for _, key := range req.Keys {
			check, subject, _ := health.SplitKey(key)
			if f, ok := report.Find(check + "/" + subject); ok {
				found[key] = f
			} else if f, ok := (health.Report{Findings: req.Fallback}).Find(check + "/" + subject); ok {
				found[key] = f
			}
		}
	}
	var dismissed []health.Finding
	for _, key := range req.Keys {
		f, ok := found[key]
		if !ok {
			check, _, _ := health.SplitKey(key)
			return dismissed, noFinding(key, check, req.Network)
		}
		check, subject, _ := health.SplitKey(f.Key)
		if err := h.ignores().Dismiss(storage.HealthIgnore{Check: check, Subject: subject, Message: f.Message}); err != nil {
			return dismissed, err
		}
		f.Dismissed = true
		dismissed = append(dismissed, f)
	}
	return dismissed, nil
}

func (h *localHealth) Undismiss(_ context.Context, keys ...string) error {
	for _, key := range keys {
		check, subject, err := health.SplitKey(key)
		if err != nil {
			return invalid("%s", err)
		}
		ok, err := h.ignores().Undismiss(check, subject)
		if err != nil {
			return err
		}
		if !ok {
			return &NotFoundError{What: key + " isn't dismissed"}
		}
	}
	return nil
}

// Finding is Health.Finding.
func (c *Core) Finding(ctx context.Context, key string, network bool) (health.Finding, error) {
	return c.Health.Finding(ctx, key, network)
}
