package core

import (
	"context"

	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
)

// Metadata looks up the metadata sites: with this machine's logins and caches, or a
// server's.
type Metadata interface {
	// Get is the source's manga with the id, nil when the source hasn't it.
	Get(ctx context.Context, src client.MetadataSource, id string) (lmmeta.Metadata, error)
	// Search is the source's part of an interactive search (client.SearchMetadataSource):
	// a number or "id:<n>" is the manga with the id, else the closest match first.
	Search(ctx context.Context, src client.MetadataSource, query string) ([]client.MetadataHit, error)
}

type localMetadata struct{}

func (localMetadata) Get(ctx context.Context, src client.MetadataSource, id string) (lmmeta.Metadata, error) {
	return client.LinkMetadata(ctx, src.Code, id)
}

func (localMetadata) Search(ctx context.Context, src client.MetadataSource, query string) ([]client.MetadataHit, error) {
	p, err := client.MetadataProvider(src.Source)
	if err != nil {
		return nil, err
	}
	return client.SearchMetadataSource(ctx, src, p, query)
}
