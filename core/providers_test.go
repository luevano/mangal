package core

import (
	"context"
	"errors"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
)

// the providers of the loaders: browsed and held by id, an old one too
func TestProvidersLoaders(t *testing.T) {
	ctx := context.Background()
	info := libmangal.ProviderInfo{ID: "p", Name: "p", Version: "1.0.0", History: []libmangal.ProviderAlias{{ID: "old"}}}
	p := NewProviders(func() ([]libmangal.ProviderLoader, error) { return []libmangal.ProviderLoader{infoLoader{info}}, nil })
	loaders, problems, err := p.Loaders(ctx)
	if err != nil || len(loaders) != 1 || problems != nil {
		t.Fatalf("loaders %v %v %v", loaders, problems, err)
	}
	if _, _, err := p.Hold(ctx, "q"); !errors.Is(err, client.ErrProviderNotFound) {
		t.Errorf("another provider: %v", err)
	}
	c, release, err := p.Hold(ctx, "old")
	if err != nil || c.Info().ID != "p" {
		t.Fatalf("hold %v %v", c, err)
	}
	release()
}

// a disabled provider isn't listed nor browsed, held it says so; Info still has it
func TestProvidersDisabled(t *testing.T) {
	ctx := context.Background()
	saved := config.Providers.Disabled.Get()
	if err := config.Providers.Disabled.Set([]string{"p"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { config.Providers.Disabled.Set(saved) })
	infos := []libmangal.ProviderInfo{{ID: "p", Name: "P", Version: "1.0.0"}, {ID: "q", Name: "Q", Version: "1.0.0"}}
	p := NewProviders(func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{infoLoader{infos[0]}, infoLoader{infos[1]}}, nil
	})
	loaders, _, err := p.Loaders(ctx)
	if err != nil || len(loaders) != 1 || loaders[0].Info().ID != "q" {
		t.Errorf("loaders %v %v", loaders, err)
	}
	list, err := p.List(ctx)
	if err != nil || len(list) != 1 || list[0].ID != "q" {
		t.Errorf("list %v %v", list, err)
	}
	if _, _, err := p.Hold(ctx, "p"); !errors.Is(err, client.ErrProviderDisabled) || err.Error() != "P is disabled (providers.disabled)" {
		t.Errorf("hold %v", err)
	}
	if info, err := p.Info(ctx, "p"); err != nil || info.Name != "P" {
		t.Errorf("info %v %v", info, err)
	}
}

// a hidden provider isn't listed nor browsed, but it's still held and got by id
func TestProvidersHidden(t *testing.T) {
	ctx := context.Background()
	infos := []libmangal.ProviderInfo{{ID: "p", Name: "P", Version: "1.0.0", Traits: libmangal.ProviderTraits{Hidden: true}}, {ID: "q", Name: "Q", Version: "1.0.0"}}
	p := NewProviders(func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{infoLoader{infos[0]}, infoLoader{infos[1]}}, nil
	})
	loaders, _, err := p.Loaders(ctx)
	if err != nil || len(loaders) != 1 || loaders[0].Info().ID != "q" {
		t.Errorf("loaders %v %v", loaders, err)
	}
	if list, err := p.List(ctx); err != nil || len(list) != 1 || list[0].ID != "q" {
		t.Errorf("list %v %v", list, err)
	}
	c, release, err := p.Hold(ctx, "p")
	if err != nil || c.Info().ID != "p" {
		t.Fatalf("hold %v %v", c, err)
	}
	release()
	if info, err := p.Info(ctx, "p"); err != nil || info.Name != "P" {
		t.Errorf("info %v %v", info, err)
	}
}
