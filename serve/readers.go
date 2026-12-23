package serve

import (
	"context"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// ListMyReaders implements apiv1.StrictServerInterface.
func (a *API) ListMyReaders(ctx context.Context, _ apiv1.ListMyReadersRequestObject) (apiv1.ListMyReadersResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Readers.List(ctx)
	if err != nil {
		return nil, err
	}
	return apiv1.ListMyReaders200JSONResponse(list), nil
}

// ConnectMyReader implements apiv1.StrictServerInterface.
func (a *API) ConnectMyReader(ctx context.Context, request apiv1.ConnectMyReaderRequestObject) (apiv1.ConnectMyReaderResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	b := deref(request.Body)
	conn, err := c.Readers.Connect(ctx, core.ReaderConnect{Reader: request.Reader, URL: b.Url, Key: deref(b.Key), NoTrackers: deref(b.NoTrackers)})
	if err != nil {
		return nil, err
	}
	a.kindsChanged()
	return apiv1.ConnectMyReader200JSONResponse(conn), nil
}

// DisconnectMyReader implements apiv1.StrictServerInterface.
func (a *API) DisconnectMyReader(ctx context.Context, request apiv1.DisconnectMyReaderRequestObject) (apiv1.DisconnectMyReaderResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.Readers.Disconnect(ctx, request.Reader); err != nil {
		return nil, err
	}
	a.kindsChanged()
	return apiv1.DisconnectMyReader204Response{}, nil
}

// SyncMyReader implements apiv1.StrictServerInterface.
func (a *API) SyncMyReader(ctx context.Context, request apiv1.SyncMyReaderRequestObject) (apiv1.SyncMyReaderResponseObject, error) {
	c, err := a.services(ctx)
	if err != nil {
		return nil, err
	}
	res, err := c.Readers.Sync(ctx, request.Reader, deref(request.Body))
	if err != nil {
		return nil, err
	}
	return apiv1.SyncMyReader200JSONResponse(res), nil
}
