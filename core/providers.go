package core

import (
	"context"
	"fmt"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/provider/loader"
	"github.com/luevano/mangal/v5/provider/manager"
	"github.com/luevano/mangal/v5/util/cache"
)

// Providers are the installed providers.
type Providers interface {
	List(ctx context.Context) ([]libmangal.ProviderInfo, error)
	// Info is the provider with the id (an old id too), a *NotFoundError when there's none.
	Info(ctx context.Context, id string) (libmangal.ProviderInfo, error)
	// Loaders are the providers to browse (a server's through it), problems the ones that
	// can't be loaded.
	Loaders(ctx context.Context) (loaders []libmangal.ProviderLoader, problems []error, err error)
	// Hold is the client of the provider with the id (an old id too), held until release
	// is called.
	Hold(ctx context.Context, id string) (c *libmangal.Client, release func(), err error)
	// SetMirror makes the provider prefer the mirror ("" its website) over the one that
	// last worked.
	SetMirror(ctx context.Context, id, mirror string) error
}

// NewProviders are the providers of loaders (manager.Loaders when nil), without the rest
// of the services (no storage).
func NewProviders(loaders func() ([]libmangal.ProviderLoader, error)) Providers {
	p := &localProviders{loaders: loaders, load: manager.Load}
	if loaders == nil {
		p.loaders = manager.Loaders
	} else {
		p.custom = true
		p.load = func(...loader.FilterOption) ([]libmangal.ProviderLoader, []error, error) {
			l, err := loaders()
			return l, nil, err
		}
	}
	return p
}

type localProviders struct {
	loaders func() ([]libmangal.ProviderLoader, error)
	load    func(...loader.FilterOption) ([]libmangal.ProviderLoader, []error, error)
	// custom: loaders aren't the installed ones
	custom bool
}

func (p *localProviders) Loaders(context.Context) ([]libmangal.ProviderLoader, []error, error) {
	return p.load()
}

func (p *localProviders) Hold(ctx context.Context, id string) (*libmangal.Client, func(), error) {
	if p.custom {
		loaders, err := p.loaders()
		if err != nil {
			return nil, nil, err
		}
		l, _, ok := libmangal.FindLoader(loaders, id)
		if !ok {
			return nil, nil, fmt.Errorf("provider with id %q: %w", id, client.ErrProviderNotFound)
		}
		return client.Hold(ctx, l)
	}
	// it logs the warnings: an old id, the old ids notice
	c, _, release, err := client.HoldByID(ctx, id)
	return c, release, err
}

func (p *localProviders) SetMirror(_ context.Context, id, mirror string) error {
	if err := config.SetMirror(id, mirror); err != nil {
		return fmt.Errorf("set the mirror of %s: %w", id, err)
	}
	// the choice wins over the mirror that last worked
	return cache.DeleteMirror(id)
}

func (p *localProviders) List(context.Context) ([]libmangal.ProviderInfo, error) {
	loaders, err := p.loaders()
	if err != nil {
		return nil, err
	}
	infos := make([]libmangal.ProviderInfo, len(loaders))
	for i, l := range loaders {
		infos[i] = l.Info()
	}
	return infos, nil
}

func (p *localProviders) Info(_ context.Context, id string) (libmangal.ProviderInfo, error) {
	loaders, err := p.loaders()
	if err != nil {
		return libmangal.ProviderInfo{}, err
	}
	l, _, ok := libmangal.FindLoader(loaders, id)
	if !ok {
		return libmangal.ProviderInfo{}, &NotFoundError{What: fmt.Sprintf("no provider %q", id)}
	}
	return l.Info(), nil
}
