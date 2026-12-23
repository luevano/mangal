package core

import (
	"context"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

// SearchMetadata is the metadata of the manga's default binding (or the next that can be
// fetched, see client.ApplyBinding), else libmangal's search (title bindings, the closest match of
// each metadata provider).
func SearchMetadata(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) (metadata.Metadata, error) {
	d, err := Default()
	if err != nil {
		return nil, err
	}
	list, err := d.env.Storage.Bindings().Get(c.Info().ID, manga.Info().ID)
	if err != nil {
		return nil, err
	}
	if list = client.WithMetadata(c, list); len(list) > 0 {
		return client.FirstBound(ctx, c, list, manga.String())
	}
	return c.SearchMetadataContext(ctx, manga)
}

// boundID is the manga's binding of the source, "" for none.
func boundID(bindings storage.Bindings, provider, mangaID string, code metadata.IDCode) (string, error) {
	list, err := bindings.Get(provider, mangaID)
	if err != nil {
		return "", err
	}
	for _, b := range list {
		if b.Source == code {
			return b.ID, nil
		}
	}
	return "", nil
}

// setBound binds the provider's manga to the source's id, whose metadata is meta. When
// it's the default (the first bound source by priority) and manga isn't nil, the
// metadata is set on it.
func setBound(bindings storage.Bindings, provider, mangaID string, manga mangadata.Manga, code metadata.IDCode, id string, meta metadata.Metadata) error {
	if err := bindings.Set(storage.Binding{Provider: provider, MangaID: mangaID, Source: code, ID: id}); err != nil {
		return err
	}
	title := "not checked"
	if meta != nil {
		title = meta.String()
	}
	log.Info("bound %s %q to %s %s (%s)", provider, mangaID, client.SourceName(code), id, title)
	if manga != nil && meta != nil {
		if d, found, err := bindings.Default(provider, mangaID); err == nil && found && d.Source == code {
			manga.SetMetadata(meta)
		}
	}
	return nil
}
