package client

import (
	"context"
	"testing"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/path"
)

func TestMarkDownloaded(t *testing.T) {
	type call struct{ id, progress int }
	var calls []call
	old := anilistProgress
	t.Cleanup(func() {
		anilistProgress = old
		_ = config.Read.History.AnilistOnDownload.Set(false)
		config.Incognito = false
		for _, e := range []func(bool) error{config.Read.History.Local.Set, config.Read.History.Anilist.Set} {
			_ = e(true)
		}
	})
	anilistProgress = func(_ context.Context, id, progress int) (bool, error) {
		calls = append(calls, call{id, progress})
		return true, nil
	}
	m := &bindManga{id: "op", meta: &fakeMeta{id: metadata.ID{Raw: "30013", Source: metadata.IDSourceAnilist, Code: metadata.IDCodeAnilist}}}
	results := Results{
		{Chapter: bindChapter{manga: m, number: 3}, Down: &metadata.DownloadedChapter{}},
		{Chapter: bindChapter{manga: m, number: 5.5}, Down: &metadata.DownloadedChapter{}},
		{Chapter: bindChapter{manga: m, number: 9}, Err: context.DeadlineExceeded},
	}
	options := libmangal.DownloadOptions{Directory: t.TempDir()}

	markDownloaded(context.Background(), "p", results, options)
	if calls != nil {
		t.Fatalf("off by default, synced %v", calls)
	}
	if err := config.Read.History.AnilistOnDownload.Set(true); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if len(calls) != 1 || calls[0] != (call{30013, 5}) {
		t.Errorf("synced %v, want the highest downloaded: 30013 to 5", calls)
	}
	// a read to the temp dir isn't a download
	markDownloaded(context.Background(), "p", results, libmangal.DownloadOptions{Directory: path.Temp()})
	if len(calls) != 1 {
		t.Errorf("temp dir synced: %v", calls)
	}
	if err := config.SetIncognito(); err != nil {
		t.Fatal(err)
	}
	markDownloaded(context.Background(), "p", results, options)
	if len(calls) != 1 || config.Read.History.Local.Get() || config.Read.History.Anilist.Get() {
		t.Errorf("incognito: synced %v, local %v", calls, config.Read.History.Local.Get())
	}
}
