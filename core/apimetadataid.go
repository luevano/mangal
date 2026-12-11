package core

import (
	"strings"

	lmmeta "github.com/luevano/libmangal/metadata"
)

// metadataIDSources are the sources of the metadata id codes the API sends.
var metadataIDSources = map[lmmeta.IDCode]lmmeta.IDSource{
	lmmeta.IDCodeAnilist: lmmeta.IDSourceAnilist, lmmeta.IDCodeMyAnimeList: lmmeta.IDSourceMyAnimeList,
	lmmeta.IDCodeKitsu: lmmeta.IDSourceKitsu, lmmeta.IDCodeMangaUpdates: lmmeta.IDSourceMangaUpdates,
	lmmeta.IDCodeAnimePlanet: lmmeta.IDSourceAnimePlanet,
}

// MetadataIDOf is the metadata id of the API's source code and id.
func MetadataIDOf(code, raw string) lmmeta.ID {
	c := lmmeta.IDCode(code)
	return lmmeta.ID{Raw: raw, Code: c, Source: metadataIDSources[c]}
}

// MetadataIDParam is the id as the API's query parameters have it: source:id (al:30002).
func MetadataIDParam(id lmmeta.ID) string { return string(id.Code) + ":" + id.Raw }

// ParseMetadataIDParam is a MetadataIDParam's id.
func ParseMetadataIDParam(s string) (lmmeta.ID, error) {
	code, raw, ok := strings.Cut(s, ":")
	if !ok || raw == "" {
		return lmmeta.ID{}, invalid("%q isn't a metadata id (source:id, e.g. al:30002)", s)
	}
	id := MetadataIDOf(code, raw)
	if id.Source == 0 {
		return lmmeta.ID{}, invalid("%q: unknown metadata source %q", s, code)
	}
	return id, nil
}
