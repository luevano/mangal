package core

import (
	"context"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/util/cache"
	"github.com/stretchr/testify/require"
)

func TestDefaultSource(t *testing.T) {
	def := func(current, other ChapterSource) string {
		current.Current, current.Provider, other.Provider = true, "current", "other"
		list := []ChapterSource{current, other}
		defaultSource(list)
		for _, s := range list {
			if s.Default {
				return s.Provider
			}
		}
		return ""
	}
	has := func(n int) ChapterSource {
		return ChapterSource{Asked: 2, Checked: true, Have: make([]VolumeChapterRef, n)}
	}
	require.Equal(t, "current", def(has(2), has(2)))
	require.Equal(t, "other", def(has(1), has(2)))
	require.Equal(t, "current", def(has(1), has(1)))
	require.Equal(t, "current", def(ChapterSource{Asked: 2, Reason: SourceUnchecked}, has(2)))
}

// a missing chapter only another provider has, and a misplaced one dismissed and back
func TestChapterSourcesAndMisplaced(t *testing.T) {
	ctx := context.Background()
	st, err := cache.Storage()
	require.NoError(t, err)
	c, _ := testCore(t)
	c.env.Storage.Cache = st.Cache
	loaders := []libmangal.ProviderLoader{vLoader{libmangal.ProviderInfo{ID: "mango-home", Name: "Home", Version: "1.0.0"}},
		vLoader{libmangal.ProviderInfo{ID: "mango-other", Name: "Other", Version: "1.0.0"}}}
	c.env.Loaders = func() ([]libmangal.ProviderLoader, error) { return loaders, nil }
	manga := &fillManga{mangadata.MangaInfo{ID: "h", Title: "Sources"}}
	var core *Core
	c.env.ProviderChapters = func(ctx context.Context, provider, _, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		cl, release, err := core.Providers.Hold(ctx, provider)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		list := vList(manga, "Chapter %[1]g", "1:1", "1:2")
		if provider == "mango-other" {
			list = vList(manga, "Chapter %[1]g", "1:1", "1:2", "1:2.5", "1:3-")
		}
		return cl, manga, list, release, nil
	}
	core, err = New(ctx, c.env)
	require.NoError(t, err)
	c = core
	m := addManga(t, c, "Sources", "mango-home", "h", "Sources", 1)
	lib := c.env.Storage.Library()
	require.NoError(t, lib.SetLayout(m.ID, storage.BuiltJSON(Layout{From: VolumeFrom{Provider: "mango-other", ID: "o"}})))

	refs := []VolumeChapterRef{{Number: 2}, {Number: 2.5}, {Number: 3}}
	got, err := c.Volumes.ChapterSources(ctx, m.ID, refs, true)
	require.NoError(t, err)
	require.Len(t, got.Sources, 2)
	require.Equal(t, refs[:1], got.Sources[0].Have)
	require.Equal(t, SourceNotListed, got.Sources[0].Reason)
	require.Equal(t, refs[:2], got.Sources[1].Have)
	require.Equal(t, SourceUnavailable, got.Sources[1].Reason)
	require.True(t, got.Sources[1].Default)

	plan, err := c.PlanFill(ctx, FillReq{Provider: "mango-home", MangaID: "h", From: RetitleFrom{Provider: "mango-other", MangaID: "o"}, Missing: refs[1:]})
	require.NoError(t, err)
	require.Equal(t, m.Path(), plan.Folder)
	require.Len(t, plan.Found, 1)
	require.EqualValues(t, 2.5, plan.Found[0].Number)
	require.Len(t, plan.NotFound, 1)

	require.NoError(t, lib.LookedUpVolumes(m.ID, "mango-other", []storage.ChapterVolume{{Number: 1, Volume: 1}},
		[]storage.Misplaced{{Number: 9, Volume: 1}}, time.Now()))
	misplaced := func() []MisplacedChapter {
		list, err := c.Volumes.List(ctx, m.ID)
		require.NoError(t, err)
		return list.Volumes[0].Misplaced
	}
	require.Len(t, misplaced(), 1)
	key := misplaced()[0].Key
	_, err = c.Health.Dismiss(ctx, DismissReq{Keys: []string{key}})
	require.NoError(t, err)
	require.Empty(t, misplaced())
	require.NoError(t, c.Health.Undismiss(ctx, key))
	require.Len(t, misplaced(), 1)
	// set by hand, it's decided
	one := float32(1)
	_, err = c.Volumes.Tag(ctx, m.ID, []VolumeChapterRef{{Number: 9}}, &one)
	require.NoError(t, err)
	require.Empty(t, misplaced())
}

// Chapters only in other languages aren't missing, unless the manga's own provider lists them;
// the volumes a site has stay known without their covers.
func TestVolumesOtherLanguages(t *testing.T) {
	ctx := context.Background()
	st, err := cache.Storage()
	require.NoError(t, err)
	c, _ := testCore(t)
	c.env.Storage.Cache = st.Cache
	c.env.Loaders = func() ([]libmangal.ProviderLoader, error) {
		return []libmangal.ProviderLoader{vLoader{libmangal.ProviderInfo{ID: "mango-home", Name: "Home", Version: "1.0.0"}}}, nil
	}
	manga := &fillManga{mangadata.MangaInfo{ID: "h", Title: "Languages"}}
	var core *Core
	c.env.ProviderChapters = func(ctx context.Context, provider, _, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		cl, release, err := core.Providers.Hold(ctx, provider)
		return cl, manga, vList(manga, "Chapter %[1]g", "1:1", "1:2"), release, err
	}
	core, err = New(ctx, c.env)
	require.NoError(t, err)
	m := addManga(t, core, "Languages", "mango-home", "h", "Languages", 1)
	m, err = core.manga(m.ID)
	require.NoError(t, err)

	found := []storage.ChapterVolume{{Number: 1, Volume: 1}, {Number: 2, Volume: 1, OtherLanguage: true},
		{Number: 2.5, Volume: 1, OtherLanguage: true}, {Number: 3, Volume: 1, OtherLanguage: true}, {Number: 4, Volume: 2}}
	core.elsewhere(ctx, m, "mango-site", found)
	lib := core.env.Storage.Library()
	require.NoError(t, lib.LookedUpVolumes(m.ID, "mango-site", found, nil, time.Now()))
	require.NoError(t, lib.KnownVolumes(m.ID, []float32{1, 2, 3}))
	list, err := core.Volumes.List(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, list.Volumes, 3)
	require.Equal(t, []VolumeChapterRef{{Number: 2}}, list.Volumes[0].Missing)
	require.Equal(t, []VolumeChapterRef{{Number: 2.5}, {Number: 3}}, list.Volumes[0].Extras)
	require.Equal(t, "mango-site", list.Site)

	// another site's volumes take their place
	require.NoError(t, lib.KnownVolumes(m.ID, []float32{1}))
	list, err = core.Volumes.List(ctx, m.ID)
	require.NoError(t, err)
	require.Len(t, list.Volumes, 2)

	tags := storage.NewVolumeTags([]storage.ChapterVolume{{Number: 7, Volume: 1}, {Number: 8, Volume: 2}}, nil)
	require.EqualValues(t, 2, tags.In(8, 1), "as looked up, not as its site has it")
	require.Zero(t, tags.In(17, 1), "a site with every chapter in volume 1")
	require.EqualValues(t, 3, tags.In(17, 3))
}
