package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/libmangal/netutil"
	"github.com/luevano/mangal/v5/client/anilist"
	"github.com/luevano/mangal/v5/client/kitsu"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

// MetadataSource is a metadata source mangas can be bound to (storage.Bindings).
type MetadataSource struct {
	Code   metadata.IDCode
	Source metadata.IDSource
	// Name is for display, Key for flags and arguments (anilist, kitsu, mal, mangaupdates).
	Name, Key string
	// URL is the page of a manga of the source without its id, see MangaURL.
	URL string
}

// MangaURL is the page of the source's manga with the id. MangaUpdates' pages have its
// ids in base 36.
func (s MetadataSource) MangaURL(id string) string {
	if s.Code == metadata.IDCodeMangaUpdates {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			id = strconv.FormatInt(n, 36)
		}
	}
	return s.URL + id
}

// ParseID is the source's id of what a user gives: an integer, or for MangaUpdates also
// the id in its page's url (base 36).
func (s MetadataSource) ParseID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if n, err := strconv.Atoi(id); err == nil && n > 0 {
		return id, nil
	}
	if s.Code == metadata.IDCodeMangaUpdates {
		if mu, ok := metadata.MangaUpdatesID(id); ok {
			return mu.Raw, nil
		}
		return "", fmt.Errorf("MangaUpdates id %q isn't an integer or the id of its page (mangaupdates.com/series/<id>)", id)
	}
	return "", fmt.Errorf("%s id %q isn't a positive integer", s.Name, id)
}

// MetadataSources are the sources a manga can be bound to, in their order of priority (the
// first bound one is the default, see storage.Bindings).
var MetadataSources = []MetadataSource{
	{Code: metadata.IDCodeAnilist, Source: metadata.IDSourceAnilist, Name: library.SourceName(metadata.IDCodeAnilist), Key: "anilist", URL: "https://anilist.co/manga/"},
	{Code: metadata.IDCodeKitsu, Source: metadata.IDSourceKitsu, Name: library.SourceName(metadata.IDCodeKitsu), Key: "kitsu", URL: "https://kitsu.app/manga/"},
	{Code: metadata.IDCodeMyAnimeList, Source: metadata.IDSourceMyAnimeList, Name: library.SourceName(metadata.IDCodeMyAnimeList), Key: "mal", URL: "https://myanimelist.net/manga/"},
	{Code: metadata.IDCodeMangaUpdates, Source: metadata.IDSourceMangaUpdates, Name: library.SourceName(metadata.IDCodeMangaUpdates), Key: "mangaupdates", URL: "https://www.mangaupdates.com/series/"},
}

// MetadataSourceOf is the source with the code.
func MetadataSourceOf(code metadata.IDCode) (MetadataSource, bool) {
	for _, s := range MetadataSources {
		if s.Code == code {
			return s, true
		}
	}
	return MetadataSource{}, false
}

// ParseMetadataSource is a source by key, code or name (anilist/al, kitsu/kt,
// mal/myanimelist, mangaupdates/mu), any case.
func ParseMetadataSource(s string) (MetadataSource, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, src := range MetadataSources {
		if s == src.Key || s == string(src.Code) || s == strings.ToLower(src.Name) {
			return src, nil
		}
	}
	return MetadataSource{}, fmt.Errorf("unknown metadata source %q (anilist, kitsu, mal or mangaupdates)", s)
}

// SourceName is the name of the source with the code, the code if unknown
// (library.SourceName).
func SourceName(code metadata.IDCode) string { return library.SourceName(code) }

// metadataProvider is a libmangal.Client's metadata providers.
type metadataProvider interface {
	GetMetadataProvider(id metadata.IDSource) (*metadata.ProviderWithCache, error)
}

// BoundMetadata is the metadata of the source's manga id, an error if there's no such
// manga or the client has no provider for the source (MyAnimeList without a client id).
func BoundMetadata(ctx context.Context, c metadataProvider, code metadata.IDCode, id string) (metadata.Metadata, error) {
	ensureLogin(ctx, code)
	return boundMetadata(ctx, c, code, id)
}

// ensureLogin logs into AniList or Kitsu for its sources: a logged in user sees adult mangas
// too (Kitsu answers "not found" for them otherwise).
func ensureLogin(ctx context.Context, code metadata.IDCode) {
	switch code {
	case metadata.IDCodeAnilist:
		_ = anilist.EnsureLogin(ctx)
	case metadata.IDCodeKitsu:
		_ = kitsu.EnsureLogin(ctx)
	}
}

func boundMetadata(ctx context.Context, c metadataProvider, code metadata.IDCode, id string) (metadata.Metadata, error) {
	src, ok := MetadataSourceOf(code)
	if !ok {
		return nil, fmt.Errorf("unknown metadata source %q", code)
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return nil, fmt.Errorf("%s id %q isn't a positive integer", src.Name, id)
	}
	p, err := c.GetMetadataProvider(src.Source)
	if err != nil {
		return nil, fmt.Errorf("%s isn't available (not enabled or configured): %w", src.Name, err)
	}
	meta, found, err := p.SearchByIDContext(ctx, n)
	if err != nil {
		return nil, fmt.Errorf("get %s manga %d: %w", src.Name, n, err)
	}
	if !found {
		return nil, fmt.Errorf("%s manga %d: %w", src.Name, n, libmangal.ErrNotFound)
	}
	recordTitle(code, id, meta)
	return meta, nil
}

// recordTitle keeps the metadata's title for the library slugs (storage.MetadataTitles),
// when client has the databases.
func recordTitle(code metadata.IDCode, id string, meta metadata.Metadata) {
	st, err := Stores()
	if err != nil || st.Data == nil {
		return
	}
	if err := (storage.MetadataTitles{DB: st.Data}).Set(code, id, library.SlugTitle(meta)); err != nil {
		log.Warn("%s", err)
	}
}

type withoutBindingKey struct{}

// WithoutBinding makes the downloads with the ctx keep the manga's metadata (e.g. inline's
// --anilist-id or the provider's metadata), not the default binding's.
func WithoutBinding(ctx context.Context) context.Context {
	return context.WithValue(ctx, withoutBindingKey{}, true)
}

// ChosenMetadata sets the manga's metadata a download asks for: the provider's own when
// preferProvider and it's valid, else the AniList manga anilistID (an error when it can't be
// had). chosen is true when it did: the download then keeps it, no search, no binding
// (WithoutBinding).
func ChosenMetadata(ctx context.Context, c *libmangal.Client, manga mangadata.Manga, anilistID int, preferProvider bool) (chosen bool, err error) {
	if preferProvider {
		err := metadata.Validate(manga.Metadata())
		if err == nil {
			return true, nil
		}
		log.Warn("manga %q: provider metadata is preferred but it's not valid: %s", manga, err)
	}
	if anilistID == 0 {
		return false, nil
	}
	meta, err := BoundMetadata(ctx, c, metadata.IDCodeAnilist, strconv.Itoa(anilistID))
	if err != nil {
		return false, err
	}
	manga.SetMetadata(meta)
	return true, nil
}

func bindingsOff(ctx context.Context) bool {
	off, _ := ctx.Value(withoutBindingKey{}).(bool)
	return off
}

// ApplyBinding sets the metadata of the manga's default binding (if any) as its metadata,
// false when it has none. When the default can't be fetched (not found, any error but a
// rate limit) the next bound source by priority is used, logged. Downloads do it (see
// WithoutBinding), so libmangal doesn't search.
func ApplyBinding(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) (bool, error) {
	bindings, err := bindingsStore()
	if err != nil {
		return false, err
	}
	loginBound(ctx, bindings, c.Info().ID, manga.Info().ID)
	return applyBinding(ctx, bindings, c.Info().ID, c, manga)
}

// AutoBind binds the manga without bindings to the metadata search's best match, even one
// under metadata.match_score so it has something (storage.OriginAutomatic with its score,
// to be reviewed), or to the id its provider gave (OriginProvided), and sets its metadata.
// false when nothing was found: the download's own search then has its say (its errors).
func AutoBind(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) (bool, error) {
	bindings, err := bindingsStore()
	if err != nil {
		return false, err
	}
	return autoBind(ctx, bindings, c, manga)
}

// metadataMatcher is the libmangal.Client's metadata search.
type metadataMatcher interface {
	metadataProvider
	Info() libmangal.ProviderInfo
	MatchMetadataContext(ctx context.Context, manga mangadata.Manga) (metadata.Match, bool, error)
}

func autoBind(ctx context.Context, bindings storage.Bindings, c metadataMatcher, manga mangadata.Manga) (bool, error) {
	if list, err := bindings.Get(c.Info().ID, manga.Info().ID); err != nil || len(list) != 0 {
		return false, err
	}
	// a match keeps the provider's ids, the binding replaces its metadata
	keepReportedIDs(c.Info().ID, manga, nil)
	b, match, found, err := matchBinding(ctx, c, manga)
	if !found {
		return false, err
	}
	if err := bindings.Set(b); err != nil {
		return false, err
	}
	if match.Bad() {
		log.Warn("bound %s %q to %s %s (%s), a %.0f%% match: review it", b.Provider, b.MangaID, SourceName(b.Source), b.ID, match.Metadata, match.Score*100)
	} else {
		log.Info("bound %s %q to %s %s (%s), %s", b.Provider, b.MangaID, SourceName(b.Source), b.ID, match.Metadata, b.Origin)
	}
	// its whole metadata (a bad match's may be partial)
	return applyBinding(ctx, bindings, b.Provider, c, manga)
}

// MatchBinding is the binding a download would give the manga without bindings (AutoBind):
// the id its provider gives (OriginProvided), else the metadata search's best match
// (OriginAutomatic with its score); false when nothing was found.
func MatchBinding(ctx context.Context, c *libmangal.Client, manga mangadata.Manga) (storage.Binding, bool, error) {
	b, _, found, err := matchBinding(ctx, c, manga)
	return b, found, err
}

func matchBinding(ctx context.Context, c metadataMatcher, manga mangadata.Manga) (storage.Binding, metadata.Match, bool, error) {
	match, found, err := c.MatchMetadataContext(ctx, manga)
	if !found {
		if err != nil {
			log.Warn("search metadata of %q: %s", manga, err)
		}
		return storage.Binding{}, match, false, ctx.Err()
	}
	id := match.Metadata.ID()
	if id.Code == "" || id.Raw == "" {
		return storage.Binding{}, match, false, nil
	}
	b := storage.Binding{Provider: c.Info().ID, MangaID: manga.Info().ID, Source: id.Code, ID: id.Raw, Origin: storage.OriginAutomatic, Score: match.Score}
	if match.Bound {
		b.Origin, b.Score = storage.OriginProvided, 0
	}
	return b, match, true, nil
}

// loginBound logs into the sources the manga is bound to that need it (see ensureLogin).
func loginBound(ctx context.Context, bindings storage.Bindings, provider, mangaID string) {
	if list, err := bindings.Get(provider, mangaID); err == nil {
		for _, b := range list {
			ensureLogin(ctx, b.Source)
		}
	}
}

func applyBinding(ctx context.Context, bindings storage.Bindings, provider string, c metadataProvider, manga mangadata.Manga) (bool, error) {
	list, err := bindings.Get(provider, manga.Info().ID)
	if err != nil {
		return false, err
	}
	keepReportedIDs(provider, manga, list)
	list = WithMetadata(c, list)
	if len(list) == 0 {
		return false, nil
	}
	if meta := manga.Metadata(); meta != nil {
		for _, b := range list {
			if meta.ID().Code == b.Source && meta.ID().Raw == b.ID {
				// a backup stays while the ones before it keep failing
				return true, nil
			}
			if !recentlyFailed(b) {
				break
			}
		}
	}
	meta, err := firstBound(ctx, c, list, manga.String())
	if err != nil {
		return false, fmt.Errorf("bound metadata of %q: %w", manga, err)
	}
	manga.SetMetadata(meta)
	return true, nil
}

// reported are the metadata ids providers reported of their mangas (e.g. MangaDex's
// links), kept before a binding or a metadata search replaces a manga's metadata:
// downloads write them in the .libmangal.json too (libraryIndex.MangaDirInfoContext).
var reported sync.Map

func reportedKey(provider, mangaID string) string { return provider + "\x00" + mangaID }

// keepReportedIDs keeps the ids of the manga's metadata, the first ones seen (later ones
// may be a search's), unless it's one of its bindings'.
func keepReportedIDs(provider string, manga mangadata.Manga, bound []storage.Binding) {
	meta := manga.Metadata()
	if meta == nil || slices.ContainsFunc(bound, func(b storage.Binding) bool { return meta.ID().Code == b.Source && meta.ID().Raw == b.ID }) {
		return
	}
	if ids := storage.MangaMetadataIDs(manga); len(ids) != 0 {
		reported.LoadOrStore(reportedKey(provider, manga.Info().ID), ids)
	}
}

// reportedIDs are the ids the provider reported of its manga (keepReportedIDs).
func reportedIDs(provider, mangaID string) []metadata.ID {
	ids, _ := reported.Load(reportedKey(provider, mangaID))
	list, _ := ids.([]metadata.ID)
	return list
}

// failedTTL is how long a binding that couldn't be fetched is skipped for the backup the
// manga already has, so each chapter of a download doesn't ask again.
const failedTTL = 10 * time.Minute

var failed = struct {
	sync.Mutex
	at map[string]time.Time
}{at: map[string]time.Time{}}

func failedKey(b storage.Binding) string { return string(b.Source) + ":" + b.ID }

func recentlyFailed(b storage.Binding) bool {
	failed.Lock()
	defer failed.Unlock()
	at, ok := failed.at[failedKey(b)]
	return ok && time.Since(at) < failedTTL
}

func setFailed(b storage.Binding, failedNow bool) {
	failed.Lock()
	defer failed.Unlock()
	if failedNow {
		failed.at[failedKey(b)] = time.Now()
	} else {
		delete(failed.at, failedKey(b))
	}
}

// WithMetadata leaves out a MyAnimeList id nobody can fetch (no API client): it's bound as a
// link only (LinkMetadata), a manga with nothing else gets its metadata as one without bindings.
func WithMetadata(c metadataProvider, bindings []storage.Binding) []storage.Binding {
	return slices.DeleteFunc(slices.Clone(bindings), func(b storage.Binding) bool {
		if b.Source != metadata.IDCodeMyAnimeList {
			return false
		}
		_, err := c.GetMetadataProvider(metadata.IDSourceMyAnimeList)
		return err != nil
	})
}

// firstBound is the metadata of the first of the bindings (by priority) that can be
// fetched. A rate limit or a cancelled ctx stops it (the download waits and tries again).
func firstBound(ctx context.Context, c metadataProvider, bindings []storage.Binding, manga string) (metadata.Metadata, error) {
	var errs []error
	for i, b := range bindings {
		meta, err := boundMetadata(ctx, c, b.Source, b.ID)
		if err == nil {
			setFailed(b, false)
			if i > 0 {
				log.Warn("manga %q: using its %s binding %s instead", manga, SourceName(b.Source), b.ID)
			}
			return meta, nil
		}
		if _, limited := netutil.RetryAfterOf(err); limited || ctx.Err() != nil {
			return nil, err
		}
		setFailed(b, true)
		errs = append(errs, err)
		if i < len(bindings)-1 {
			log.Warn("manga %q: %s, falling back to %s", manga, err, SourceName(bindings[i+1].Source))
		}
	}
	return nil, errors.Join(errs...)
}

// FirstBound is the metadata of the first of the manga's bindings (by priority) that can be
// fetched, see ApplyBinding.
func FirstBound(ctx context.Context, c *libmangal.Client, bindings []storage.Binding, manga string) (metadata.Metadata, error) {
	for _, b := range bindings {
		ensureLogin(ctx, b.Source)
	}
	return firstBound(ctx, c, bindings, manga)
}

// BindMetadata is the metadata of the source's id to bind a manga to, from mangal's
// metadata providers (an error when the source's isn't enabled or configured).
func BindMetadata(ctx context.Context, code metadata.IDCode, id string) (metadata.Metadata, error) {
	return BoundMetadata(ctx, metadataSet{}, code, id)
}
