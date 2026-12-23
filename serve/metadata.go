package serve

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"

	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// metadataProvider is client.MetadataProvider, swapped in tests.
var metadataProvider, defaultMetadataProvider = clientMetadataProvider, clientMetadataProvider

func clientMetadataProvider(source lmmeta.IDSource) (metadataSearcher, error) {
	return client.MetadataProvider(source)
}

type metadataSearcher = client.MetadataSearcher

// ListMetadataSources implements apiv1.StrictServerInterface.
func (a *API) ListMetadataSources(context.Context, apiv1.ListMetadataSourcesRequestObject) (apiv1.ListMetadataSourcesResponseObject, error) {
	out := apiv1.ListMetadataSources200JSONResponse{}
	for _, src := range client.MetadataSources {
		s := apiv1.MetadataSource{Code: string(src.Code), Key: src.Key, Name: src.Name, Url: src.URL, Enabled: true, MatchScore: config.Metadata.MatchScore.Get()}
		if _, err := metadataProvider(src.Source); err != nil {
			s.Enabled, s.Reason = false, new(err.Error())
		}
		out = append(out, s)
	}
	return out, nil
}

// metadataSites are the metadata sites' (and Discord's) websites and icons (none: the website's
// /favicon.ico), by code and key.
var metadataSites = []struct{ code, key, website, icon string }{
	{string(lmmeta.IDCodeAnilist), "anilist", "https://anilist.co/", "https://anilist.co/img/icons/favicon-32x32.png"},
	{string(lmmeta.IDCodeKitsu), "kitsu", "https://kitsu.app/", ""},
	{string(lmmeta.IDCodeMyAnimeList), "myanimelist", "https://myanimelist.net/", "https://cdn.myanimelist.net/images/favicon.ico"},
	// its only <link rel="icon">, no raster one
	{string(lmmeta.IDCodeMangaUpdates), "mangaupdates", "https://www.mangaupdates.com/", "https://www.mangaupdates.com/images/manga-updates.svg"},
	// only its ids are known (MangaDex's links), it has no API to search
	{string(lmmeta.IDCodeAnimePlanet), "animeplanet", "https://www.anime-planet.com/", ""},
	// not a metadata site: the notifications' service, among the server's accounts
	{"discord", "discord", "https://discord.com/", "https://discord.com/assets/favicon.ico"},
}

// GetMetadataIcon implements apiv1.StrictServerInterface.
func (a *API) GetMetadataIcon(ctx context.Context, request apiv1.GetMetadataIconRequestObject) (apiv1.GetMetadataIconResponseObject, error) {
	if a.Browser == nil {
		return nil, newAPIError(http.StatusServiceUnavailable, CodeUnavailable, "no image proxy here")
	}
	source := strings.ToLower(request.Source)
	for _, site := range metadataSites {
		if source != site.code && source != site.key {
			continue
		}
		data, contentType, err := a.Browser.Icon(ctx, site.icon, site.website)
		if err != nil {
			return nil, err
		}
		return apiv1.GetMetadataIcon200ImageResponse{Body: bytes.NewReader(data), ContentType: contentType, ContentLength: int64(len(data)),
			Headers: apiv1.GetMetadataIcon200ResponseHeaders{CacheControl: new(iconCache)}}, nil
	}
	return nil, fmt.Errorf("metadata source %q: %w", request.Source, core.ErrNotFound)
}

// SearchMetadata implements apiv1.StrictServerInterface: the TUI's metadata search (the
// closest match on top, then the results scored).
func (a *API) SearchMetadata(ctx context.Context, request apiv1.SearchMetadataRequestObject) (apiv1.SearchMetadataResponseObject, error) {
	src, err := client.ParseMetadataSource(request.Source)
	if err != nil {
		return nil, badRequest("%w", err)
	}
	query := strings.TrimSpace(request.Params.Q)
	if query == "" {
		return nil, badRequest("q is needed")
	}
	p, err := metadataProvider(src.Source)
	if err != nil {
		return nil, unprocessable(err)
	}
	hits, err := client.SearchMetadataSource(ctx, src, p, query)
	if err != nil {
		return nil, unprocessable(err)
	}
	out := apiv1.SearchMetadata200JSONResponse{}
	for _, h := range hits {
		out = append(out, toAPIMetadata(src, h.Meta, h.Score, h.Bad))
	}
	return out, nil
}

func toAPIMetadata(src client.MetadataSource, m lmmeta.Metadata, score float64, bad bool) apiv1.MetadataResult {
	r := apiv1.MetadataResult{Source: string(src.Code), Id: m.ID().Raw, Title: m.Title(), Url: m.URL(), Score: score, Bad: bad}
	if lmmeta.IsPartial(m) {
		r.Partial = new(true)
	}
	if r.Url == "" {
		r.Url = src.MangaURL(r.Id)
	}
	if y := m.StartDate().Year; y != 0 {
		r.Year = &y
	}
	for _, f := range []struct {
		v string
		p **string
	}{{m.Format(), &r.Format}, {m.Cover(), &r.Cover}} {
		if f.v != "" {
			v := f.v
			*f.p = &v
		}
	}
	if s := storage.PublicationStatus(m.Status()); s != storage.PublicationUnknown {
		r.Status = new(apiv1.PublicationStatus(s))
	}
	if n := m.Chapters(); n != 0 {
		r.Chapters = &n
	}
	if d := strings.TrimSpace(m.Description()); d != "" {
		r.Description = &d
	}
	if alt := m.AlternateTitles(); len(alt) != 0 {
		r.AlternateTitles = &alt
	}
	if authors := m.Authors(); len(authors) != 0 {
		r.Authors = &authors
	}
	return r
}
