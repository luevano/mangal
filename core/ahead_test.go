package core

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core/jobs"
	"github.com/luevano/mangal/v5/storage"
)

// TestDownloadAhead: the next chapters of the one read are queued once, the ones the library
// has, unavailable or skipped by the watch left out, by the manga's number or the server's.
func TestDownloadAhead(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	const provider = "mango-mangadex"
	info := &fillManga{info: mangadata.MangaInfo{ID: "b", Title: "Berserk"}}
	env := c.env
	env.ProviderChapters = func(ctx context.Context, provider, _, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		// not in order, a number twice
		var list []mangadata.Chapter
		for _, n := range []float32{8, 7, 6, 5, 5, 4, 3, 2, 1} {
			ch := mangadata.ChapterInfo{Number: n, Title: string(rune('a' + len(list)))}
			if n == 4 {
				ch.Unavailable = "retired"
			}
			list = append(list, fillCh{ch, fillVol{info}})
		}
		cl, err := libmangal.NewClientContext(ctx, infoLoader{libmangal.ProviderInfo{ID: provider, Name: provider, Version: "1.0.0"}}, libmangal.DefaultClientOptions())
		return cl, info, list, func() {}, err
	}
	c, _ = New(ctx, env)
	m := addManga(t, c, "Berserk", provider, "b", "Berserk", 1, 3)
	if _, err := c.env.Storage.Watches().Add(storage.Watch{Provider: provider, MangaID: "b", Title: "Berserk", LibraryManga: m.ID, Enabled: true, Skip: []float32{6}, Added: time.Now()}); err != nil {
		t.Fatal(err)
	}
	jm := jobs.New(ctx)
	t.Cleanup(func() { jm.Shutdown(5 * time.Second) })
	// the provider is busy: what's queued stays queued
	jm.Add(jobs.Spec{Kind: jobs.KindScan, Providers: []string{provider}, Run: func(ctx context.Context, _ *jobs.Progress) error {
		<-ctx.Done()
		return ctx.Err()
	}})
	service := NewJobs(jm, JobsOptions{Find: c.env.ProviderChapters, Library: c.Library})

	if _, err := c.Library.SetAhead(ctx, m.ID, new(config.MaxAhead+1)); !errors.Is(err, ErrInvalid) {
		t.Errorf("too many: %v", err)
	}
	for i, tc := range []struct {
		own     *int
		reading float32
		want    []float32
	}{
		{nil, 1, nil}, // download.ahead is 0
		{new(0), 1, nil},
		{new(2), 1, []float32{2}}, // 2 and 3, which it has
		{new(2), 1, nil},          // queued already
		{new(2), 3, []float32{5, 7}},
		{new(3), 3, []float32{8}},
		{new(3), 8, nil},
	} {
		if _, err := c.Library.SetAhead(ctx, m.ID, tc.own); err != nil {
			t.Fatal(err)
		}
		// the library's volume isn't the provider's
		job, queued, err := c.DownloadAhead(ctx, service, m.ID, selector.Position{Volume: 9, Number: tc.reading}, "")
		var got []float32
		for _, r := range job.Results {
			got = append(got, r.Chapter)
		}
		slices.Sort(got)
		if err != nil || queued != (tc.want != nil) || !slices.Equal(got, tc.want) {
			t.Errorf("%d: %v %v, %v want %v", i, queued, err, got, tc.want)
		}
	}
}
