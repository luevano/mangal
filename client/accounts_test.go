package client

import (
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/util/cache"
)

// isolate keeps the logins and caches away from the user's databases.
func isolate(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("MANGAL_CACHE_PATH", filepath.Join(dir, "cache"))
	t.Setenv("MANGAL_AUTH_KEYRING", "false")
	t.Setenv("MANGAL_PROVIDERS_PATH", filepath.Join(dir, "providers"))
	dataHome := xdg.DataHome
	xdg.DataHome = filepath.Join(dir, "data")
	t.Cleanup(func() {
		xdg.DataHome = dataHome
		_ = config.Metadata.Kitsu.Enabled.Set(true)
		_ = config.Metadata.MyAnimeList.Enabled.Set(true)
		_ = cache.SetMyAnimeListClient("", "")
	})
}

func TestMetadataProvidersMyAnimeListThird(t *testing.T) {
	isolate(t)
	if err := cache.SetMyAnimeListClient("some-id", ""); err != nil {
		t.Fatal(err)
	}
	metas, err := metadataProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(metas) != 4 || metas[2].Info().Source != metadata.IDSourceMyAnimeList || metas[3].Info().Source != metadata.IDSourceMangaUpdates {
		t.Errorf("providers %v, want myanimelist third, mangaupdates last", metas)
	}
	_ = config.Metadata.MyAnimeList.Enabled.Set(false)
	if metas, _ := metadataProviders(); len(metas) != 3 {
		t.Errorf("providers with myanimelist disabled %v", metas)
	}
}
