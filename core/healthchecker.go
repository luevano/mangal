package core

import (
	"context"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/health"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
)

// healthChecker is the health checker over the watches of m, its library, files, name
// templates, metadata and finders the Env's (the rest health.NewWith's: the providers,
// the accounts, the config).
func (e Env) healthChecker(m watch.Manager) (health.Checker, error) {
	c, err := health.NewWith(e.Storage, m)
	if err != nil {
		return c, err
	}
	providerDirs := e.ProviderDirs()
	c.Library = e.Storage.Library()
	c.FS = e.FS
	c.Root = e.Root()
	c.ProviderDirs = providerDirs
	c.Mark.ProviderDirs, c.Mark.ProviderName = providerDirs, e.ProviderName
	c.ProviderName, c.MangaName = e.ProviderName, e.MangaName
	c.Metadata = func(ctx context.Context, ids [][]metadata.ID, fetch bool) ([]metadata.Metadata, error) {
		if fetch {
			return e.MetadataBatch(ctx, ids)
		}
		return e.MetadataCached(ctx, ids)
	}
	c.Backups = func(ctx context.Context, mangas []storage.Manga) ([]library.Backup, error) {
		finder, err := e.BackupFinder()
		if err != nil {
			return nil, err
		}
		return finder.Find(ctx, mangas)
	}
	c.FindSources = func(ctx context.Context, mangas []storage.Manga) ([]library.SourceFind, error) {
		finder, err := e.SourceFinder()
		if err != nil {
			return nil, err
		}
		return finder.Find(ctx, mangas)
	}
	return c, nil
}
