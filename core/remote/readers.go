package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/web/apiv1"
)

// remoteReaders are the login's readers on the server (core.Readers).
type remoteReaders struct{ c *Client }

var _ core.Readers = remoteReaders{}

func (r remoteReaders) List(ctx context.Context) ([]core.ReaderConn, error) {
	resp, err := r.c.API.ListMyReadersWithResponse(ctx)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteReaders) Connect(ctx context.Context, req core.ReaderConnect) (core.ReaderConn, error) {
	resp, err := r.c.API.ConnectMyReaderWithResponse(ctx, req.Reader, apiv1.ReaderLogin{Url: req.URL, Key: opt(req.Key), NoTrackers: opt(req.NoTrackers)})
	if err != nil {
		return core.ReaderConn{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}

func (r remoteReaders) Disconnect(ctx context.Context, reader string) error {
	resp, err := r.c.API.DisconnectMyReaderWithResponse(ctx, reader)
	if err != nil {
		return fmt.Errorf("mangal serve: %w", err)
	}
	return done(resp.StatusCode(), resp.Body, resp.JSONDefault)
}

func (r remoteReaders) Sync(ctx context.Context, reader string, opts core.ReaderSyncOptions) (core.ReaderSync, error) {
	resp, err := r.c.API.SyncMyReaderWithResponse(ctx, reader, opts)
	if err != nil {
		return core.ReaderSync{}, fmt.Errorf("mangal serve: %w", err)
	}
	return answer(resp.StatusCode(), resp.Body, resp.JSON200, resp.JSONDefault)
}
