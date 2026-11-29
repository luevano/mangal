package base

import (
	"context"

	"github.com/luevano/libmangal"
)

// ProviderLoaders are the services' providers to browse: this machine's, the server's on a
// remote TUI (problems are the ones that can't be loaded).
func ProviderLoaders(ctx context.Context) (loaders []libmangal.ProviderLoader, problems []error, err error) {
	svc, err := Services()
	if err != nil {
		return nil, nil, err
	}
	return svc.Providers.Loaders(ctx)
}

// HoldProvider is the client of the services' provider with the id (an old id too), held
// until release is called.
func HoldProvider(ctx context.Context, id string) (*libmangal.Client, func(), error) {
	svc, err := Services()
	if err != nil {
		return nil, nil, err
	}
	return svc.Providers.Hold(ctx, id)
}
