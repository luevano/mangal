package core

import (
	"context"
	"fmt"
	"testing"

	"github.com/luevano/libmangal/metadata"
	"github.com/luevano/mangal/v5/storage"
)

func TestSyncTrackerReads(t *testing.T) {
	c, root := testCore(t)
	st := c.env.Storage
	for n := 1; n <= 4; n++ {
		d := storage.Download{Path: fmt.Sprintf("%s/A/%d.cbz", root, n), Provider: "p", MangaID: "m", MangaTitle: "A", Chapter: float32(n), Format: "CBZ"}
		if err := st.Library().RecordDownload(root, "A", d); err != nil {
			t.Fatal(err)
		}
	}
	m, _, err := st.Library().MangaBySource("p", "m")
	if err != nil {
		t.Fatal(err)
	}
	key := storage.TrackKey{Manga: m.ID}
	ctx := WithHistoryUser(context.Background(), "reader")
	if err := st.Tracking().Of("reader").Set(storage.Track{TrackKey: key, Source: metadata.IDCodeAnilist, ID: "7", Progress: 1}); err != nil {
		t.Fatal(err)
	}
	there := 3
	old := listProgress
	t.Cleanup(func() { listProgress = old })
	listProgress = func(context.Context, string, metadata.IDCode) (map[int]int, error) {
		return map[int]int{7: there}, nil
	}
	sync := func(plan bool, marked int) {
		t.Helper()
		res, err := c.Tracking.SyncReads(ctx, TrackerReadOptions{Plan: plan})
		if err != nil || res.Error != "" || res.Marked != marked {
			t.Fatalf("plan %v: %+v %v, want %d marked", plan, res, err, marked)
		}
	}
	sync(true, 3)
	sync(false, 3)
	if rows, err := st.Tracking().Of("reader").List(key); err != nil || rows[0].Progress != 3 || rows[0].Pending != 0 {
		t.Fatalf("row %+v %v", rows, err)
	}
	// marked unread by hand: the same count doesn't mark it again, a higher one does
	if _, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "2-3", Unread: true}); err != nil {
		t.Fatal(err)
	}
	sync(false, 0)
	if _, err := c.Tracking.SetReads(ctx, m.ID, true); err != nil {
		t.Fatal(err)
	}
	there = 4
	sync(false, 0)
	if _, err := c.Tracking.SetReads(ctx, m.ID, false); err != nil {
		t.Fatal(err)
	}
	sync(false, 3)
	if state, err := c.Tracking.Reads(ctx, m.ID); err != nil || state.Off || state.Auto || state.Last == nil || state.Last.Marked != 3 {
		t.Fatalf("state %+v %v", state, err)
	}
}

// A count doesn't say of which volume when the numbers restart each volume.
func TestSyncTrackerReadsRestarts(t *testing.T) {
	c, root := testCore(t)
	st := c.env.Storage
	for v := 1; v <= 2; v++ {
		for n := 1; n <= 2; n++ {
			d := storage.Download{Path: fmt.Sprintf("%s/A/v%d %d.cbz", root, v, n), Provider: "p", MangaID: "m", MangaTitle: "A", Volume: float32(v), Chapter: float32(n), Format: "CBZ", ByVolume: true}
			if err := st.Library().RecordDownload(root, "A", d); err != nil {
				t.Fatal(err)
			}
		}
	}
	m, _, err := st.Library().MangaBySource("p", "m")
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithHistoryUser(context.Background(), "reader")
	if err := st.Tracking().Of("reader").Set(storage.Track{TrackKey: storage.TrackKey{Manga: m.ID}, Source: metadata.IDCodeAnilist, ID: "7"}); err != nil {
		t.Fatal(err)
	}
	old := listProgress
	t.Cleanup(func() { listProgress = old })
	listProgress = func(context.Context, string, metadata.IDCode) (map[int]int, error) { return map[int]int{7: 2}, nil }
	res, err := c.Tracking.SyncReads(ctx, TrackerReadOptions{})
	if err != nil || res.Marked != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}
