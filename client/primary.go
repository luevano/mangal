package client

import (
	"context"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/anilist"
)

// The folder names' metadata lookups (rename, link plans): the first id is the primary
// one's (library.LinkInfo.Primary). AniList's go through the anilist lookups (batched,
// cached); another site's through LinkMetadata, AniList's being the fallback when it has
// nothing.

// MetadataByIDs is the metadata of the first of ids, else AniList's (anilist.MetadataByIDs).
func MetadataByIDs(ctx context.Context, ids []metadata.ID) (metadata.Metadata, error) {
	if meta := otherSite(ctx, ids); meta != nil {
		return meta, nil
	}
	return anilist.MetadataByIDs(ctx, ids)
}

// MetadataByIDsBatch is MetadataByIDs for several mangas (anilist.MetadataByIDsBatch).
func MetadataByIDsBatch(ctx context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error) {
	return primaryBatch(ctx, ids, anilist.MetadataByIDsBatch, true)
}

// MetadataByIDsFresh is anilist.MetadataByIDsFresh, another site's id as MetadataByIDs.
func MetadataByIDsFresh(ctx context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error) {
	return primaryBatch(ctx, ids, anilist.MetadataByIDsFresh, true)
}

// MetadataByIDsCached is anilist.MetadataByIDsCached: no request, so a manga whose first
// id is another site's gets nil.
func MetadataByIDsCached(ctx context.Context, ids [][]metadata.ID) ([]metadata.Metadata, error) {
	return primaryBatch(ctx, ids, anilist.MetadataByIDsCached, false)
}

func primaryBatch(ctx context.Context, ids [][]metadata.ID, ani func(context.Context, [][]metadata.ID) ([]metadata.Metadata, error), ask bool) ([]metadata.Metadata, error) {
	metas, err := ani(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i, list := range ids {
		if len(list) == 0 || list[0].Source == metadata.IDSourceAnilist {
			continue
		}
		if !ask {
			metas[i] = nil
			continue
		}
		if meta := otherSite(ctx, list); meta != nil {
			metas[i] = meta
		}
	}
	return metas, nil
}

// otherSite is the metadata of the first id when it isn't AniList's, nil when it has none:
// shortcut: an error (site down) also gives nil, so the AniList name is used; a per-manga
// request for each such manga, fine while few pick another primary.
func otherSite(ctx context.Context, ids []metadata.ID) metadata.Metadata {
	if len(ids) == 0 || ids[0].Source == metadata.IDSourceAnilist || ids[0].Source == metadata.IDSourceProvider {
		return nil
	}
	meta, err := LinkMetadata(ctx, ids[0].Code, ids[0].Raw)
	if err != nil || metadata.Validate(meta) != nil {
		return nil
	}
	return meta
}
