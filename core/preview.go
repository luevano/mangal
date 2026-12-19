package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"github.com/luevano/mangal/v5/i18n"
	"sync"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/library"
)

// PreviewTTL is how long a preview is held once made: past it, it's dropped (its memory
// freed) unless kept.
const PreviewTTL = 10 * time.Minute

// Preview states.
const (
	PreviewMaking = "making"
	PreviewReady  = "ready"
	PreviewFailed = "failed"
)

// Preview is a chapter repacked in memory and not written (MANGA-102): a manual repack's
// or a version fetch's processing, held to be compared with the chapter, then kept
// (KeepPreviewReq, the usual journaled write) or discarded. A login has one at a time: a
// newer one drops the older.
type Preview struct {
	ID    string `json:"id"`
	Manga int64  `json:"manga"`
	Title string `json:"title"`
	// Chapter and Path are the library chapter's it's a version of (Path as recorded, as the
	// pages endpoints take it).
	Chapter float32 `json:"chapter"`
	Path    string  `json:"path"`
	State   string  `json:"state"`
	Error   string  `json:"error,omitempty"`
	// Pages, Bytes (the pages'), Format and Steps of the repacked chapter, once ready.
	Pages   int       `json:"pages,omitempty"`
	Bytes   int64     `json:"bytes,omitempty"`
	Format  string    `json:"format,omitempty"`
	Steps   []string  `json:"steps,omitempty"`
	Expires time.Time `json:"expires,omitzero"`

	user string
	// memory is the run's estimate: past bigRun, dropping it frees the memory at once
	memory   int64
	repacked library.Repacked
	// keep plans keeping it: the plan's summary, lines and detail, and its apply
	keep *previewKeep
	// release frees what it holds besides its pages (a fetch's downloaded file)
	release func()
	timer   *time.Timer
}

type previewKeep struct {
	kind    Kind
	summary Text
	lines   planTexts
	detail  any
	tables  []string
	// check refuses a keep when the library changed (the chapter gone)
	check func() error
	apply func(ctx context.Context, files library.Files, batch string, r library.Repacked) ([]i18n.Msg, error)
}

// previewStore holds the previews of the process.
type previewStore struct {
	mu   sync.Mutex
	byID map[string]*Preview
}

func (c *Core) previewStore() *previewStore {
	c.previewsOnce.Do(func() { c.previews = &previewStore{byID: map[string]*Preview{}} })
	return c.previews
}

// NewPreviewID is a new preview's id.
func NewPreviewID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ReservePreview starts the preview id of ctx's login, being made: whoever queues the run
// reserves it, so it can be asked for before the run starts. The login's other previews
// are dropped.
func (c *Core) ReservePreview(ctx context.Context, id string, manga int64, path string) {
	s := c.previewStore()
	s.mu.Lock()
	user := RequestUser(ctx)
	var dropped []*Preview
	for _, p := range s.byID {
		if p.user == user {
			dropped = append(dropped, p)
			delete(s.byID, p.ID)
		}
	}
	s.byID[id] = &Preview{ID: id, Manga: manga, Path: path, State: PreviewMaking, user: user}
	s.mu.Unlock()
	for _, p := range dropped {
		p.free()
	}
}

// FailPreview marks the reserved preview failed (its run refused or failed before it got
// to the pages), dropped after PreviewTTL.
func (c *Core) FailPreview(id string, err error) {
	s := c.previewStore()
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.byID[id]; ok && p.State == PreviewMaking {
		p.State, p.Error = PreviewFailed, err.Error()
		s.expire(p)
	}
}

// readyPreview holds the pages made as the reserved preview id. A preview dropped while
// it was made (a newer one replaced it) frees them.
func (c *Core) readyPreview(id string, p Preview, r library.Repacked, keep *previewKeep, release func()) error {
	s := c.previewStore()
	s.mu.Lock()
	held, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()
		p.repacked, p.release = r, release
		p.free()
		return fmt.Errorf("the preview was replaced by a newer one")
	}
	p.ID, p.user, p.State = id, held.user, PreviewReady
	p.Pages, p.Bytes, p.Format, p.Steps = len(r.Pages), r.Size(), r.Format.String(), r.Result.Steps
	p.repacked, p.keep, p.release = r, keep, release
	*held = p
	s.expire(held)
	s.mu.Unlock()
	return nil
}

// take removes the preview to keep it (no expiry while it's written), put gives it back
// when that failed.
func (s *previewStore) take(id string) (*Preview, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byID[id]
	if ok {
		delete(s.byID, id)
		if p.timer != nil {
			p.timer.Stop()
		}
	}
	return p, ok
}

func (s *previewStore) put(p *Preview) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[p.ID] = p
	s.expire(p)
}

// expire drops p after PreviewTTL (s.mu held).
func (s *previewStore) expire(p *Preview) {
	p.Expires = time.Now().Add(PreviewTTL).UTC()
	id := p.ID
	p.timer = time.AfterFunc(PreviewTTL, func() { s.drop(id) })
}

// drop removes the preview and frees it, false when there's none.
func (s *previewStore) drop(id string) bool {
	s.mu.Lock()
	p, ok := s.byID[id]
	delete(s.byID, id)
	s.mu.Unlock()
	if ok {
		p.free()
	}
	return ok
}

// free releases what p holds; its memory goes back to the system when the run was big.
func (p *Preview) free() {
	if p.timer != nil {
		p.timer.Stop()
	}
	p.repacked.Release()
	if p.release != nil {
		p.release()
		p.release = nil
	}
	freeAfter(p.memory)
}

// get is ctx's login's preview id.
func (c *Core) getPreview(ctx context.Context, id string) (*Preview, error) {
	s := c.previewStore()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byID[id]
	if !ok || p.user != RequestUser(ctx) {
		return nil, &NotFoundError{What: fmt.Sprintf("no preview %q (expired, replaced or kept): make it again", id)}
	}
	return p, nil
}

// Preview is ctx's login's preview id.
func (c *Core) Preview(ctx context.Context, id string) (Preview, error) {
	p, err := c.getPreview(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	c.previews.mu.Lock()
	defer c.previews.mu.Unlock()
	out := *p
	out.repacked, out.keep, out.release, out.timer = library.Repacked{}, nil, nil, nil
	return out, nil
}

// PreviewPage is a page (from 0) of ctx's login's preview id.
func (c *Core) PreviewPage(ctx context.Context, id string, page int) (libmangal.PageImage, error) {
	p, err := c.getPreview(ctx, id)
	if err != nil {
		return libmangal.PageImage{}, err
	}
	c.previews.mu.Lock()
	defer c.previews.mu.Unlock()
	if page < 0 || page >= len(p.repacked.Pages) {
		return libmangal.PageImage{}, &NotFoundError{What: fmt.Sprintf("no page %d (%d pages)", page, len(p.repacked.Pages))}
	}
	return p.repacked.Pages[page], nil
}

// DiscardPreview drops ctx's login's preview id and frees its memory.
func (c *Core) DiscardPreview(ctx context.Context, id string) error {
	if _, err := c.getPreview(ctx, id); err != nil {
		return err
	}
	c.previews.drop(id)
	return nil
}

// previewBytes are the bytes the previews hold, for the tests.
func (c *Core) previewBytes() (n int64, count int) {
	s := c.previewStore()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.byID {
		n += p.repacked.Size()
	}
	return n, len(s.byID)
}

// KeepPreviewReq keeps a preview: written as its run would have (a repack's new version,
// active or not, the one it replaces kept or trashed; a fetch's version), journaled and
// undoable. The preview is dropped once kept.
type KeepPreviewReq struct {
	ID string `json:"id"`
}

func (KeepPreviewReq) Kind() Kind { return KindRepack }

func (r KeepPreviewReq) plan(ctx context.Context, c *Core) (*prepared, error) {
	p, err := c.getPreview(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	c.previews.mu.Lock()
	state, keep := p.State, p.keep
	c.previews.mu.Unlock()
	switch {
	case state == PreviewMaking:
		return nil, invalid("the preview isn't ready yet")
	case state == PreviewFailed || keep == nil:
		return nil, invalid("the preview failed: %s", p.Error)
	}
	var blocked []string
	if err := keep.check(); err != nil {
		blocked = append(blocked, err.Error())
	}
	return &prepared{
		plan:   Plan{Summary: keep.summary.String(), SummaryCode: keep.summary.Code, SummaryArgs: keep.summary.Args, Lines: keep.lines.en, LineCodes: keep.lines.codes, Blocked: blocked, Detail: keep.detail},
		tables: keep.tables,
		apply: func(ctx context.Context, opts ApplyOpts, res *OpResult) error {
			held, ok := c.previews.take(r.ID)
			if !ok {
				return &NotFoundError{What: "the preview expired: make it again"}
			}
			err := c.journaled(ctx, string(keep.kind), keep.summary.String(), res, func(j library.Journal) error {
				files := c.files()
				files.Journal = j
				lines, err := keep.apply(ctx, files, library.NewTrashBatch(), held.repacked)
				for _, l := range lines {
					opts.lineMsg(res, l, false)
				}
				return err
			})
			if err != nil {
				c.previews.put(held)
				return err
			}
			held.free()
			return nil
		},
	}, nil
}
