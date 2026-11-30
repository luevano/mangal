package core

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/storage"
)

func TestNextChapter(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct {
		numbers, read []float32
		want          int
	}{
		{[]float32{1, 2, 3}, nil, 0},
		{[]float32{3, 2, 1}, nil, 2},
		{[]float32{1, 2, 3}, []float32{1}, 1},
		{[]float32{1, 2, 2.5, 3}, []float32{2, 1}, 2},
		{[]float32{1, 2, 3}, []float32{5}, -1},
		{[]float32{1, nan, 3}, []float32{1}, 2},
		{nil, nil, -1},
	} {
		if got := NextChapter(tc.numbers, tc.read); got != tc.want {
			t.Errorf("NextChapter(%v, %v) = %d, want %d", tc.numbers, tc.read, got, tc.want)
		}
	}
}

func TestMarkRead(t *testing.T) {
	c, _ := testCore(t)
	ctx := WithHistoryUser(context.Background(), "ana")
	m := addManga(t, c, "Berserk", "mango-mangadex", "b", "Berserk", 1, 2, 3, 4)
	type tracked struct {
		key     storage.TrackKey
		chapter float32
	}
	var sent []tracked
	trackRead = func(_ context.Context, user string, key storage.TrackKey, chapter float32) ([]string, error) {
		if user != "ana" {
			t.Errorf("tracked for %q", user)
		}
		sent = append(sent, tracked{key, chapter})
		return []string{"AniList"}, nil
	}
	t.Cleanup(func() { trackRead = defaultTrackRead })
	history := c.env.Storage.History().Of("ana")
	read := func() map[float32]bool {
		t.Helper()
		got, err := history.ReadChapters([]string{"mango-mangadex"}, "b", m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	mark := func(req MarkReadReq) MarkedRead {
		t.Helper()
		req.LibraryManga = m.ID
		out, err := c.History.Mark(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// up to here
	if out := mark(MarkReadReq{Chapters: "-2"}); out.Chapters != 2 || out.Changed != 2 || len(out.Synced) != 1 {
		t.Errorf("up to 2: %+v", out)
	}
	if got := read(); len(got) != 2 || !got[1] || !got[2] {
		t.Errorf("read %v", got)
	}
	if len(sent) != 1 || sent[0] != (tracked{storage.TrackKey{Manga: m.ID}, 2}) {
		t.Errorf("tracked %+v", sent)
	}
	// a chapter read already stays as it is, the highest marked counts
	if out := mark(MarkReadReq{Chapters: "1,3"}); out.Chapters != 2 || out.Changed != 1 {
		t.Errorf("1,3: %+v", out)
	}
	if len(sent) != 2 || sent[1].chapter != 3 {
		t.Errorf("tracked %+v", sent)
	}
	if reads, _ := history.List("mango-mangadex", "b"); len(reads) != 3 || reads[0].Count != 1 || reads[0].LibraryManga != m.ID {
		t.Errorf("reads %+v", reads)
	}

	// a read of another provider's under the library manga is unread too; nothing is sent
	if err := history.Record(storage.Read{Provider: "mango-weebcentral", MangaID: "bw", Chapter: 2, LibraryManga: m.ID, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if out := mark(MarkReadReq{Chapters: "2", Unread: true}); out.Changed != 2 {
		t.Errorf("unread 2: %+v", out)
	}
	if got := read(); len(got) != 2 || got[2] {
		t.Errorf("read after unread %v", got)
	}
	if out := mark(MarkReadReq{Chapters: "unread", NoSync: true}); out.Chapters != 2 || out.Changed != 2 {
		t.Errorf("unread ones: %+v", out)
	}
	if len(sent) != 2 {
		t.Errorf("sent after unread or no sync: %+v", sent)
	}
	// another user's history is theirs
	if got, _ := c.env.Storage.History().Of("bob").ReadChapters(nil, "", m.ID); len(got) != 0 {
		t.Errorf("bob's %v", got)
	}

	// up to past the last chapter: every one (a tracker's count)
	if out := mark(MarkReadReq{Chapters: "-40", NoSync: true}); out.Chapters != 4 || out.Changed != 0 {
		t.Errorf("up to 40: %+v", out)
	}
	if _, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "-0.5"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("none up to 0.5: %v", err)
	}
	if _, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "9"}); err == nil {
		t.Error("no chapter 9, no error")
	}
	if _, err := c.History.Mark(ctx, MarkReadReq{Chapters: "1"}); err == nil {
		t.Error("no manga, no error")
	}
}

func TestTrackAhead(t *testing.T) {
	for _, tc := range []struct {
		t    Track
		want int
	}{
		{Track{Suggestion: 3}, 0},
		{Track{Suggestion: 3, Remote: &TrackerEntry{Found: true, Progress: 10}}, 10},
		{Track{Suggestion: 10, Remote: &TrackerEntry{Found: true, Progress: 10}}, 0},
		{Track{Remote: &TrackerEntry{Progress: 10}}, 0},
	} {
		if got := tc.t.Ahead(); got != tc.want {
			t.Errorf("%+v: %d, want %d", tc.t, got, tc.want)
		}
	}
	if r := MarkTrackedReq(storage.TrackKey{Manga: 4}, 12); r.Chapters != "-12" || !r.NoSync || r.LibraryManga != 4 {
		t.Errorf("req %+v", r)
	}
}

// a download recorded without its provider (an adopted folder's) is marked as the manga's
// current source's chapter, not skipped
func TestMarkReadAdoptedDownload(t *testing.T) {
	c, _ := testCore(t)
	ctx := WithHistoryUser(context.Background(), "ana")
	m := addManga(t, c, "Overgeared", "mango-mangadex", "o", "Overgeared", 1)
	root := c.env.Root()
	path := filepath.Join(root, "Overgeared", "[000002.0] Chapter 2.cbz")
	if err := os.WriteFile(path, []byte("cbz"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.env.Storage.Library().RecordDownload(root, "Overgeared", storage.Download{Path: path, Chapter: 2, Format: "CBZ", Downloaded: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	out, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "-2", NoSync: true})
	if err != nil || out.Changed != 2 || out.Skipped != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	if got, _ := c.env.Storage.History().Of("ana").ReadChapters([]string{"mango-mangadex"}, "o", 0); !got[1] || !got[2] {
		t.Errorf("read %v", got)
	}
}
