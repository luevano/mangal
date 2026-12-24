package core

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/libmangal/mangadata"
	"github.com/luevano/mangal/v5/client/selector"
	"github.com/luevano/mangal/v5/storage"
)

// readSet is the reads of the chapters (volume, number), old ones (any volume) with volume -1.
func readSet(read ...selector.Position) storage.ReadSet {
	set := storage.ReadSet{}
	for _, p := range read {
		set[p.Number] = append(set[p.Number], storage.Read{Volume: max(p.Volume, 0), Chapter: p.Number, AnyVolume: p.Volume < 0})
	}
	return set
}

func TestNextChapter(t *testing.T) {
	nan := float32(math.NaN())
	n := func(numbers ...float32) []selector.Position {
		var ps []selector.Position
		for _, n := range numbers {
			ps = append(ps, selector.Position{Number: n})
		}
		return ps
	}
	// volumes 1 and 2 with chapters 1 and 2 each
	vols := []selector.Position{{Volume: 1, Number: 1}, {Volume: 1, Number: 2}, {Volume: 2, Number: 1}, {Volume: 2, Number: 2}}
	for _, tc := range []struct {
		chapters []selector.Position
		read     storage.ReadSet
		want     int
	}{
		{n(1, 2, 3), nil, 0},
		{n(3, 2, 1), nil, 2},
		{n(1, 2, 3), readSet(n(1)...), 1},
		{n(1, 2, 2.5, 3), readSet(n(2, 1)...), 2},
		{n(1, 2, 3), readSet(n(5)...), -1},
		{n(1, nan, 3), readSet(n(1)...), 2},
		{nil, nil, -1},
		{vols, readSet(vols[1]), 2},
		{vols, readSet(vols[2]), 3},
		// an old read counts by number only, as before
		{vols, readSet(selector.Position{Volume: -1, Number: 1}), 1},
	} {
		if got := NextChapter(tc.chapters, tc.read); got != tc.want {
			t.Errorf("NextChapter(%v, %v) = %d, want %d", tc.chapters, tc.read, got, tc.want)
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
	trackRead = func(_ context.Context, _ storage.Storage, user string, key storage.TrackKey, chapter float32, _ time.Time) ([]string, error) {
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
		set, err := history.ReadSet(storage.TrackKey{Manga: m.ID})
		if err != nil {
			t.Fatal(err)
		}
		got := map[float32]bool{}
		for n := range set {
			got[n] = true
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

	// a read through another provider is the library manga's chapter; unread sends nothing
	if err := history.Record(storage.Read{Provider: "mango-weebcentral", MangaID: "bw", Chapter: 2, LibraryManga: m.ID, Last: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if out := mark(MarkReadReq{Chapters: "2", Unread: true}); out.Changed != 1 {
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
	if got, _ := c.env.Storage.History().Of("bob").ReadSet(storage.TrackKey{Manga: m.ID}); len(got) != 0 {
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

// a library manga's mark with one of its sources covers the chapters it lists and the
// library lacks, in one mark (one tracker update)
func TestMarkReadNotDownloaded(t *testing.T) {
	c, _ := testCore(t)
	ctx := WithHistoryUser(context.Background(), "ana")
	info := &fillManga{info: mangadata.MangaInfo{ID: "b", Title: "Berserk"}}
	env := c.env
	env.ProviderChapters = func(ctx context.Context, provider, _, _, _ string) (*libmangal.Client, mangadata.Manga, []mangadata.Chapter, func(), error) {
		var list []mangadata.Chapter
		for n := range 4 {
			list = append(list, fillCh{mangadata.ChapterInfo{Number: float32(n + 1)}, fillVol{info}})
		}
		cl, err := libmangal.NewClientContext(ctx, infoLoader{libmangal.ProviderInfo{ID: provider, Name: provider, Version: "1.0.0"}}, libmangal.DefaultClientOptions())
		return cl, info, list, func() {}, err
	}
	c, _ = New(ctx, env)
	m := addManga(t, c, "Berserk", "mango-mangadex", "b", "Berserk", 1, 3)
	var sent []float32
	trackRead = func(_ context.Context, _ storage.Storage, _ string, _ storage.TrackKey, chapter float32, _ time.Time) ([]string, error) {
		sent = append(sent, chapter)
		return nil, nil
	}
	t.Cleanup(func() { trackRead = defaultTrackRead })
	req := MarkReadReq{LibraryManga: m.ID, Provider: "mango-mangadex", MangaID: "b", Chapters: "1,2,4"}
	if out, err := c.History.Mark(ctx, req); err != nil || out.Chapters != 3 || out.Changed != 3 {
		t.Errorf("mark %+v %v", out, err)
	}
	set, err := c.env.Storage.History().Of("ana").ReadSet(storage.TrackKey{Manga: m.ID})
	if err != nil || len(set) != 3 || len(set[2]) != 1 || len(set[4]) != 1 {
		t.Errorf("read %v %v", set, err)
	}
	if len(sent) != 1 || sent[0] != 4 {
		t.Errorf("tracked %v", sent)
	}
	req.Unread = true
	if out, err := c.History.Mark(ctx, req); err != nil || out.Changed != 3 {
		t.Errorf("unread %+v %v", out, err)
	}
	req.MangaID = "other"
	if _, err := c.History.Mark(ctx, req); !errors.Is(err, ErrInvalid) {
		t.Errorf("not its source: %v", err)
	}
}

// an adopted folder without a source is marked (and synced, by its own metadata ids) like
// any library manga; a provider manga read online, the same manga once it's a source
func TestMarkReadAdopted(t *testing.T) {
	c, _ := testCore(t)
	ctx := WithHistoryUser(context.Background(), "ana")
	var sent []storage.TrackKey
	trackRead = func(_ context.Context, _ storage.Storage, _ string, key storage.TrackKey, _ float32, _ time.Time) ([]string, error) {
		sent = append(sent, key)
		return nil, nil
	}
	t.Cleanup(func() { trackRead = defaultTrackRead })
	root := c.env.Root()
	lib := c.env.Storage.Library()
	if err := lib.RememberMangaDir(root, "Overgeared", libmangal.MangaDirInfo{}); err != nil {
		t.Fatal(err)
	}
	m, _, _ := lib.MangaByFolder(root, "Overgeared")
	if err := os.MkdirAll(filepath.Join(root, "Overgeared"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []float32{1, 2} {
		path := filepath.Join(root, "Overgeared", fmt.Sprintf("[%06.1f] Chapter.cbz", n))
		if err := os.WriteFile(path, []byte("cbz"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := lib.RecordDownload(root, "Overgeared", storage.Download{Path: path, Chapter: n, Format: "CBZ", Downloaded: time.Unix(1, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	out, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "-1"})
	if err != nil || out.Changed != 1 || len(sent) != 1 || sent[0] != (storage.TrackKey{Manga: m.ID}) {
		t.Fatalf("%+v %v, sent %v", out, err, sent)
	}
	// "continue" is the next unread chapter of the read set
	if got, _ := c.History.ReadSet(ctx, storage.TrackKey{Manga: m.ID}); len(got) != 1 || NextChapter([]selector.Position{{Number: 1}, {Number: 2}}, got) != 1 {
		t.Errorf("read %v", got)
	}
	// it gets a source: the chapters are that provider manga's, its reads the library manga's
	if ok, err := lib.AddSource(m.ID, storage.Source{Provider: "mango-mangadex", MangaID: "o", Title: "Overgeared"}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if got, _ := c.History.ReadSet(ctx, storage.TrackKey{Provider: "mango-mangadex", MangaID: "o"}); len(got) != 1 {
		t.Errorf("through the source %v", got)
	}
	if out, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: "2", Unread: false, NoSync: true}); err != nil || out.Changed != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if reads, _ := c.env.Storage.History().Of("ana").List("mango-mangadex", "o"); len(reads) != 1 || reads[0].Chapter != 2 || reads[0].LibraryManga != m.ID {
		t.Errorf("where chapter 2 is from: %+v", reads)
	}
}

// chapters 1 and 2 in volumes 1 and 2: marks, mark up to here and continue go by volume
func TestMarkReadVolumes(t *testing.T) {
	c, _ := testCore(t)
	trackRead = func(context.Context, storage.Storage, string, storage.TrackKey, float32, time.Time) ([]string, error) {
		return nil, nil
	}
	t.Cleanup(func() { trackRead = defaultTrackRead })
	ctx := WithHistoryUser(context.Background(), "ana")
	m := addManga(t, c, "Berserk", "p", "b", "Berserk")
	root := c.env.Root()
	var positions []selector.Position
	for _, p := range []selector.Position{{Volume: 1, Number: 1}, {Volume: 1, Number: 2}, {Volume: 2, Number: 1}, {Volume: 2, Number: 2}} {
		err := c.env.Storage.Library().RecordDownload(root, "Berserk", storage.Download{Path: filepath.Join(root, "Berserk", p.String()+".cbz"),
			Provider: "p", MangaID: "b", MangaTitle: "Berserk", Volume: p.Volume, Chapter: p.Number, Format: "CBZ"})
		if err != nil {
			t.Fatal(err)
		}
		positions = append(positions, p)
	}
	key := storage.TrackKey{Manga: m.ID}
	state := func() (read []selector.Position, next int) {
		t.Helper()
		set, err := c.History.ReadSet(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range positions {
			if set.Has(p.Volume, p.Number) {
				read = append(read, p)
			}
		}
		return read, NextChapter(positions, set)
	}
	mark := func(sel string, unread bool) {
		t.Helper()
		if _, err := c.History.Mark(ctx, MarkReadReq{LibraryManga: m.ID, Chapters: sel, Unread: unread}); err != nil {
			t.Fatal(err)
		}
	}
	mark("v1:1", false)
	if read, next := state(); len(read) != 1 || read[0] != positions[0] || next != 1 {
		t.Fatalf("volume 1's chapter 1 only: %v, next %d", read, next)
	}
	mark("-v2:1", false)
	if read, next := state(); len(read) != 3 || next != 3 {
		t.Fatalf("up to volume 2's chapter 1: %v, next %d", read, next)
	}
	mark("v1:2", true)
	if read, next := state(); len(read) != 2 || read[1] != positions[2] || next != 3 {
		t.Fatalf("volume 1's chapter 2 unread, volume 2's left: %v, next %d", read, next)
	}
}
