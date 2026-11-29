package core

import (
	"context"
	"errors"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/client"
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
