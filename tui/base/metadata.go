package base

import (
	"context"
	"fmt"
	"strconv"

	lmmeta "github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/client"
	"github.com/luevano/mangal/v5/core"
)

// MetadataSearcher searches the source: through the server on one (its login, its rate limits,
// browse), else on this machine. An error when the source isn't enabled there.
func MetadataSearcher(src client.MetadataSource) (client.MetadataSearcher, error) {
	if r := CurrentRemote; r != nil {
		if !r.metadataEnabled(string(src.Code)) {
			return nil, fmt.Errorf("%s isn't enabled on %s", src.Name, r.Name())
		}
		return r.Client.Metadata(src), nil
	}
	return client.MetadataProvider(src.Source)
}

// MetadataGettable is true when the source's mangas can be looked up: always on this
// machine, on a server only with browse and the source enabled there (else only the
// links' ids are known).
func MetadataGettable(src client.MetadataSource) bool {
	r := CurrentRemote
	return r == nil || r.Has(core.ScopeBrowse) && r.metadataEnabled(string(src.Code))
}

// MetadataGet is the source's manga with the id (Services.Metadata), nil when it can't
// be looked up (MetadataGettable).
func MetadataGet(ctx context.Context, src client.MetadataSource, id string) (lmmeta.Metadata, error) {
	if !MetadataGettable(src) {
		return nil, nil
	}
	svc, err := Services()
	if err != nil {
		return nil, err
	}
	return svc.Metadata.Get(ctx, src, id)
}

// RemoteMetadata is the source's manga with the id through the server. Without browse there it
// asks nothing and has none: on a server only the links' ids are known then.
func (r *Remote) RemoteMetadata(ctx context.Context, src client.MetadataSource, id string) (lmmeta.Metadata, error) {
	if !r.Has(core.ScopeBrowse) || !r.metadataEnabled(string(src.Code)) {
		return nil, nil
	}
	n, err := strconv.Atoi(id)
	if err != nil || n <= 0 {
		return nil, fmt.Errorf("%s id %q isn't a positive integer", src.Name, id)
	}
	meta, found, err := r.Client.Metadata(src).SearchByIDContext(ctx, n)
	if err != nil || !found {
		return nil, err
	}
	return meta, nil
}
