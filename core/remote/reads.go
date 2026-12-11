package remote

import (
	"context"
	"fmt"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/core"
	"github.com/luevano/mangal/v5/storage"
	"github.com/luevano/mangal/v5/web/apiv1"
)

func deref[T any](p *T) T {
	var v T
	if p != nil {
		v = *p
	}
	return v
}

// Ops are the server's journal, newest first, at most limit (0 for all).
func (c *Client) Ops(ctx context.Context, limit int) ([]storage.Op, error) {
	r, err := c.API.ListOpsWithResponse(ctx, &apiv1.ListOpsParams{Limit: opt(limit)})
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	ops := make([]storage.Op, len(list))
	for i, op := range list {
		ops[i] = storage.Op{ID: op.Id, Kind: op.Kind, Summary: op.Summary, Started: op.Started, Steps: op.Steps,
			Finished: deref(op.Finished), Undone: deref(op.Undone), Error: deref(op.Error), Snapshot: deref(op.Snapshot),
			Interfered: deref(op.Interfered), Origin: deref(op.Origin)}
	}
	return ops, nil
}

// History is the token's user's read chapters on the server (of the provider, of its
// manga when mangaID is set), last read first.
func (c *Client) History(ctx context.Context, provider, mangaID string) ([]storage.Read, error) {
	params := &apiv1.ListHistoryParams{MangaId: opt(mangaID)}
	if provider != "" {
		params.Provider = &[]string{provider}
	}
	r, err := c.API.ListHistoryWithResponse(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	reads := make([]storage.Read, len(list.Reads))
	for i, rd := range list.Reads {
		reads[i] = readOf(rd)
	}
	return reads, nil
}

func readOf(rd apiv1.Read) storage.Read {
	return storage.Read{Provider: rd.Provider, MangaID: rd.MangaId, MangaTitle: rd.MangaTitle, Volume: rd.Volume,
		Chapter: rd.Chapter, ChapterTitle: rd.ChapterTitle, ChapterURL: deref(rd.ChapterUrl), LibraryManga: deref(rd.LibraryManga),
		Count: rd.Count, First: rd.First, Last: rd.Last, AnyVolume: rd.AnyVolume == nil || *rd.AnyVolume}
}

// ReadSet is the chapters of the manga the token's user read (the server resolves a
// provider's manga to its library manga). A server before 5.31.0 doesn't say which reads
// count for any volume: all of them do.
func (c *Client) ReadSet(ctx context.Context, key storage.TrackKey) (storage.ReadSet, error) {
	params := &apiv1.ListReadChaptersParams{LibraryManga: opt(key.Manga), Provider: opt(key.Provider), MangaId: opt(key.MangaID)}
	r, err := c.API.ListReadChaptersWithResponse(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("mangal serve: %w", err)
	}
	list, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return nil, err
	}
	set := make(storage.ReadSet, len(list))
	for _, rd := range list {
		set[rd.Chapter] = append(set[rd.Chapter], readOf(rd))
	}
	return set, nil
}

// Services are the core services over the server. What only its machine can do answers an
// error matching errors.ErrUnsupported; the jobs are Jobs.
func (c *Client) Services() core.Services {
	return core.Services{Remote: c.URL, Changes: c.Changes(), Library: remoteLibrary{c}, History: history{c},
		Bindings: remoteBindings{c}, Journal: c, Health: remoteHealth{c}, Logs: remoteLogs{c}, Providers: remoteProviders{c},
		Config: remoteConfig{c}, Accounts: remoteAccounts{c}, Users: remoteUsers{c}, Tracking: remoteTracking{c}, Notifications: remoteNotifications{c},
		Metadata: remoteMetadata{c},
		Watches:  func(context.Context) (watch.Manager, error) { return c.Watches(), nil }}
}

type history struct{ c *Client }

func (h history) List(ctx context.Context, provider, mangaID string) ([]storage.Read, error) {
	return h.c.History(ctx, provider, mangaID)
}

func (h history) ReadSet(ctx context.Context, key storage.TrackKey) (storage.ReadSet, error) {
	return h.c.ReadSet(ctx, key)
}

func (h history) Mark(ctx context.Context, req core.MarkReadReq) (core.MarkedRead, error) {
	body := apiv1.MarkReadsRequest{LibraryManga: opt(req.LibraryManga), Provider: opt(req.Provider), MangaId: opt(req.MangaID), Chapters: req.Chapters,
		Unread: opt(req.Unread)}
	if req.NoSync {
		body.Sync = new(false)
	}
	r, err := h.c.API.MarkReadsWithResponse(ctx, body)
	if err != nil {
		return core.MarkedRead{}, fmt.Errorf("mangal serve: %w", err)
	}
	m, err := answer(r.StatusCode(), r.Body, r.JSON200, r.JSONDefault)
	if err != nil {
		return core.MarkedRead{}, err
	}
	return core.MarkedRead{Chapters: m.Chapters, Changed: m.Changed, Synced: m.Synced, Error: deref(m.Error)}, nil
}
