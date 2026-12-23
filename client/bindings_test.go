package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/logger"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

type fakeMeta struct {
	metadata.Metadata
	id    metadata.ID
	title string
}

func (m *fakeMeta) ID() metadata.ID         { return m.id }
func (m *fakeMeta) Title() string           { return m.title }
func (m *fakeMeta) String() string          { return m.title }
func (m *fakeMeta) ExtraIDs() []metadata.ID { return nil }

// fakeMetaProvider is a metadata source with fixed mangas, recording the calls.
type fakeMetaProvider struct {
	src    MetadataSource
	byID   map[int]string
	logger *logger.Logger
	// err is SearchByID's
	err error

	mu       sync.Mutex
	ids      []int
	searches []string
	progress map[int]int
}

func (p *fakeMetaProvider) String() string { return p.src.Name }
func (p *fakeMetaProvider) Info() metadata.ProviderInfo {
	return metadata.ProviderInfo{ID: p.src.Key, Code: p.src.Code, Source: p.src.Source, Name: p.src.Name, Version: "0.1.0"}
}
func (p *fakeMetaProvider) SetLogger(l *logger.Logger) { p.logger = l }
func (p *fakeMetaProvider) Logger() *logger.Logger     { return p.logger }
func (p *fakeMetaProvider) SearchByID(_ context.Context, id int) (metadata.Metadata, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ids = append(p.ids, id)
	if p.err != nil {
		return nil, false, p.err
	}
	title, ok := p.byID[id]
	if !ok {
		return nil, false, nil
	}
	return &fakeMeta{id: metadata.ID{Raw: strconv.Itoa(id), Source: p.src.Source, Code: p.src.Code}, title: title}, true, nil
}
func (p *fakeMetaProvider) Search(_ context.Context, query string) ([]metadata.Metadata, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.searches = append(p.searches, query)
	return nil, nil
}
func (p *fakeMetaProvider) SetMangaProgress(_ context.Context, id, chapter int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.progress == nil {
		p.progress = map[int]int{}
	}
	p.progress[id] = chapter
	return nil
}
func (p *fakeMetaProvider) Authenticated() bool                 { return true }
func (p *fakeMetaProvider) User() metadata.User                 { return nil }
func (p *fakeMetaProvider) Login(context.Context, string) error { return nil }
func (p *fakeMetaProvider) Logout() error                       { return nil }

type fakeMetaProviders map[metadata.IDSource]*metadata.ProviderWithCache

func (f fakeMetaProviders) GetMetadataProvider(id metadata.IDSource) (*metadata.ProviderWithCache, error) {
	p, ok := f[id]
	if !ok {
		return nil, fmt.Errorf("no metadata provider with source %d", id)
	}
	return p, nil
}

func newFakeMetaProviders(t *testing.T, fakes ...*fakeMetaProvider) fakeMetaProviders {
	t.Helper()
	providers := fakeMetaProviders{}
	for _, f := range fakes {
		opts := metadata.DefaultProviderWithCacheOptions()
		opts.Provider = f
		p, err := metadata.NewProviderWithCache(opts)
		if err != nil {
			t.Fatal(err)
		}
		providers[f.src.Source] = p
	}
	return providers
}

type bindManga struct {
	mangadata.Manga
	id   string
	meta metadata.Metadata
}

func (m *bindManga) Info() mangadata.MangaInfo {
	return mangadata.MangaInfo{ID: m.id, Title: "One Piece"}
}
func (m *bindManga) Metadata() metadata.Metadata        { return m.meta }
func (m *bindManga) SetMetadata(meta metadata.Metadata) { m.meta = meta }
func (m *bindManga) String() string                     { return m.Info().Title }

type bindVolume struct {
	mangadata.Volume
	manga mangadata.Manga
}

func (v bindVolume) Manga() mangadata.Manga { return v.manga }

type bindChapter struct {
	mangadata.Chapter
	manga  mangadata.Manga
	number float32
}

func (c bindChapter) Info() mangadata.ChapterInfo { return mangadata.ChapterInfo{Number: c.number} }
func (c bindChapter) Volume() mangadata.Volume    { return bindVolume{manga: c.manga} }

func openBindings(t *testing.T) storage.Bindings {
	t.Helper()
	data, err := storage.OpenData(t.TempDir() + "/" + storage.FilenameData)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	return storage.Bindings{DB: data}
}

var (
	srcAnilist, _ = MetadataSourceOf(metadata.IDCodeAnilist)
	srcKitsu, _   = MetadataSourceOf(metadata.IDCodeKitsu)
)

// bind binds as core.BindReq does: the metadata checked, then set.
func bind(ctx context.Context, bindings storage.Bindings, c metadataProvider, provider, mangaID string, manga mangadata.Manga, code metadata.IDCode, id string) (metadata.Metadata, error) {
	meta, err := boundMetadata(ctx, c, code, id)
	if err != nil {
		return nil, err
	}
	if err := bindings.Set(storage.Binding{Provider: provider, MangaID: mangaID, Source: code, ID: id}); err != nil {
		return nil, err
	}
	if d, found, err := bindings.Default(provider, mangaID); err == nil && found && d.Source == code && manga != nil {
		manga.SetMetadata(meta)
	}
	return meta, nil
}

func TestApplyBinding(t *testing.T) {
	ctx := context.Background()
	failed.at = map[string]time.Time{}
	bindings := openBindings(t)
	ani := &fakeMetaProvider{src: srcAnilist, byID: map[int]string{30013: "One Piece (AniList)"}}
	kitsu := &fakeMetaProvider{src: srcKitsu, byID: map[int]string{11: "One Piece (Kitsu)"}}
	providers := newFakeMetaProviders(t, ani, kitsu)
	manga := &bindManga{id: "2"}

	if bound, err := applyBinding(ctx, bindings, "mango-mangapill", providers, manga); err != nil || bound || manga.meta != nil {
		t.Fatalf("unbound manga: %v, %v, %v", bound, err, manga.meta)
	}

	// AniList is the default whatever the order of binding, the other sources aren't asked
	if _, err := bind(ctx, bindings, providers, "mango-mangapill", "2", manga, metadata.IDCodeKitsu, "11"); err != nil {
		t.Fatal(err)
	}
	if manga.meta == nil || manga.meta.Title() != "One Piece (Kitsu)" {
		t.Fatalf("bind didn't set the default's metadata: %v", manga.meta)
	}
	if _, err := bind(ctx, bindings, providers, "mango-mangapill", "2", manga, metadata.IDCodeAnilist, "30013"); err != nil {
		t.Fatal(err)
	}
	if manga.meta.Title() != "One Piece (AniList)" {
		t.Fatalf("bind didn't set the new default's metadata: %v", manga.meta)
	}
	manga.meta = nil
	kitsu.ids = nil
	bound, err := applyBinding(ctx, bindings, "mango-mangapill", providers, manga)
	if err != nil || !bound || manga.meta == nil || manga.meta.ID().Code != metadata.IDCodeAnilist || manga.meta.ID().Raw != "30013" {
		t.Fatalf("applied %v, %v, %v", bound, err, manga.meta)
	}
	if len(kitsu.searches)+len(ani.searches)+len(kitsu.ids) != 0 {
		t.Errorf("searched: %v %v %v", kitsu.searches, ani.searches, kitsu.ids)
	}
	// already set: no request (the provider's cache aside)
	ani.ids = nil
	if bound, err := applyBinding(ctx, bindings, "mango-mangapill", providers, manga); err != nil || !bound || len(ani.ids) != 0 {
		t.Errorf("applied again: %v, %v, ids %v", bound, err, ani.ids)
	}

	// an AniList id that isn't found falls back to Kitsu, and Kitsu stays for the next chapters
	if err := bindings.Set(storage.Binding{Provider: "mango-mangapill", MangaID: "2", Source: metadata.IDCodeAnilist, ID: "999999999"}); err != nil {
		t.Fatal(err)
	}
	manga.meta = nil
	bound, err = applyBinding(ctx, bindings, "mango-mangapill", providers, manga)
	if err != nil || !bound || manga.meta == nil || manga.meta.ID().Code != metadata.IDCodeKitsu || manga.meta.ID().Raw != "11" {
		t.Fatalf("fallback %v, %v, %v", bound, err, manga.meta)
	}
	ani.ids, kitsu.ids = nil, nil
	if bound, err := applyBinding(ctx, bindings, "mango-mangapill", providers, manga); err != nil || !bound || len(ani.ids)+len(kitsu.ids) != 0 ||
		manga.meta.ID().Code != metadata.IDCodeKitsu {
		t.Errorf("fallback again: %v, %v, ids %v %v", bound, err, ani.ids, kitsu.ids)
	}

	// a binding that's gone (and no backup) is an error, not a silent search
	if err := bindings.Set(storage.Binding{Provider: "mango-mangapill", MangaID: "3", Source: metadata.IDCodeAnilist, ID: "404"}); err != nil {
		t.Fatal(err)
	}
	if _, err := applyBinding(ctx, bindings, "mango-mangapill", providers, &bindManga{id: "3"}); err == nil {
		t.Error("missing bound manga applied")
	}
	// a source without a provider (MyAnimeList not configured)
	if _, err := bind(ctx, bindings, providers, "p", "m", nil, metadata.IDCodeMyAnimeList, "1"); err == nil {
		t.Error("bound to an unavailable source")
	}
	if _, err := bind(ctx, bindings, providers, "p", "m", nil, metadata.IDCodeAnilist, "abc"); err == nil {
		t.Error("bound to a non-integer id")
	}
}

// a rate limited binding (the shared sentinel, no delay) stops: no fallback to the next
func TestFirstBoundRateLimited(t *testing.T) {
	failed.at = map[string]time.Time{}
	ani := &fakeMetaProvider{src: srcAnilist, err: fmt.Errorf("anilist: %w", libmangal.ErrRateLimited)}
	kitsu := &fakeMetaProvider{src: srcKitsu, byID: map[int]string{11: "One Piece (Kitsu)"}}
	bindings := []storage.Binding{{Source: metadata.IDCodeAnilist, ID: "30013"}, {Source: metadata.IDCodeKitsu, ID: "11"}}
	_, err := firstBound(context.Background(), newFakeMetaProviders(t, ani, kitsu), bindings, "One Piece")
	if !errors.Is(err, libmangal.ErrRateLimited) || len(kitsu.ids) != 0 {
		t.Errorf("%v, kitsu asked %v", err, kitsu.ids)
	}
}

func TestMangaUpdatesIDs(t *testing.T) {
	mu, _ := ParseMetadataSource("mu")
	for in, want := range map[string]string{"55099564912": "55099564912", "pb8uwds": "55099564912", " pb8uwds ": "55099564912", "x!": ""} {
		got, err := mu.ParseID(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ParseID(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	if got := mu.MangaURL("55099564912"); got != "https://www.mangaupdates.com/series/pb8uwds" {
		t.Errorf("MangaURL %s", got)
	}
	al, _ := ParseMetadataSource("anilist")
	if _, err := al.ParseID("pb8uwds"); err == nil {
		t.Error("an AniList id in base 36")
	}
}

// fakeMatcher answers the metadata search with match
type fakeMatcher struct {
	fakeMetaProviders
	match metadata.Match
	found bool
}

func (f fakeMatcher) Info() libmangal.ProviderInfo {
	return libmangal.ProviderInfo{ID: "mango-mangapill"}
}
func (f fakeMatcher) MatchMetadataContext(context.Context, mangadata.Manga) (metadata.Match, bool, error) {
	return f.match, f.found, nil
}

// the best match is bound even under the cutoff, as automatic with its score; the
// provider's id as provided; a manga with a binding isn't searched
func TestAutoBind(t *testing.T) {
	ctx := context.Background()
	failed.at = map[string]time.Time{}
	bindings := openBindings(t)
	ani := &fakeMetaProvider{src: srcAnilist, byID: map[int]string{30013: "One Piece", 7: "One Piece Party"}}
	providers := newFakeMetaProviders(t, ani)
	meta := func(id int) metadata.Metadata {
		return &fakeMeta{id: metadata.ID{Raw: strconv.Itoa(id), Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}
	}

	manga := &bindManga{id: "1"}
	bad := fakeMatcher{providers, metadata.Match{Metadata: meta(7), Score: 0.6}, true}
	if bound, err := autoBind(ctx, bindings, bad, manga); err != nil || !bound || manga.meta == nil || manga.meta.Title() != "One Piece Party" {
		t.Fatalf("bad match: %v %v %v", bound, err, manga.meta)
	}
	if b, _, _ := bindings.Default("mango-mangapill", "1"); b.ID != "7" || b.Origin != storage.OriginAutomatic || b.Score != 0.6 || !b.Unsure() {
		t.Errorf("binding %+v", b)
	}
	good := fakeMatcher{providers, metadata.Match{Metadata: meta(30013), Score: 1}, true}
	if bound, err := autoBind(ctx, bindings, good, manga); err != nil || bound {
		t.Errorf("bound again: %v %v", bound, err)
	}

	provided := fakeMatcher{providers, metadata.Match{Metadata: meta(30013), Score: 1, Bound: true}, true}
	if bound, err := autoBind(ctx, bindings, provided, &bindManga{id: "2"}); err != nil || !bound {
		t.Fatalf("provided: %v %v", bound, err)
	}
	if b, _, _ := bindings.Default("mango-mangapill", "2"); b.Origin != storage.OriginProvided || b.Unsure() {
		t.Errorf("provided binding %+v", b)
	}

	if bound, err := autoBind(ctx, bindings, fakeMatcher{fakeMetaProviders: providers}, &bindManga{id: "3"}); err != nil || bound {
		t.Errorf("nothing found: %v %v", bound, err)
	}
}

// a MyAnimeList id without an API client is only a link: alone it's as no binding (the
// download searches), with another site's id that one's the metadata
func TestWithMetadata(t *testing.T) {
	mal := storage.Binding{Source: metadata.IDCodeMyAnimeList, ID: "583"}
	al := storage.Binding{Source: metadata.IDCodeAnilist, ID: "1"}
	anilist, _ := MetadataSourceOf(metadata.IDCodeAnilist)
	myAnimeList, _ := MetadataSourceOf(metadata.IDCodeMyAnimeList)
	without := newFakeMetaProviders(t, &fakeMetaProvider{src: anilist})
	if got := WithMetadata(without, []storage.Binding{mal}); len(got) != 0 {
		t.Errorf("mal alone: %v", got)
	}
	if got := WithMetadata(without, []storage.Binding{mal, al}); len(got) != 1 || got[0].Source != al.Source {
		t.Errorf("mal and anilist: %v", got)
	}
	with := newFakeMetaProviders(t, &fakeMetaProvider{src: anilist}, &fakeMetaProvider{src: myAnimeList})
	if got := WithMetadata(with, []storage.Binding{mal, al}); len(got) != 2 {
		t.Errorf("with an API client: %v", got)
	}
}
