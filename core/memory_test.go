package core

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/library/pages"
	"github.com/luevano/mangal/v5/storage"
	"github.com/spf13/afero"
)

func TestEstimateMemory(t *testing.T) {
	info := storage.ChapterInfo{Pages: 20, Width: 1000, Height: 1500, MaxWidth: 2000, MaxHeight: 1500, ImageBytes: 20 << 20}
	plain := estimateMemory(info, library.RepackOptions{Split: true}, 0)
	if want := int64(20<<20) + 2000*1500*workBytesPerPixel; plain.Bytes != want {
		t.Errorf("split: %d, want the pages as they are and one spread worked on, %d", plain.Bytes, want)
	}
	if plain.Streamed >= plain.Bytes {
		t.Errorf("streamed %d, not under in memory %d", plain.Streamed, plain.Bytes)
	}
	up := estimateMemory(info, library.RepackOptions{Upscale: &library.Upscaler{Scale: 4}}, 2)
	if want := int64(18*1000*1500*16*pngBytesPerPixel) + 2000*1500*16*workBytesPerPixel; up.Bytes != want {
		t.Errorf("4x upscale, 2 removed: %d, want %d", up.Bytes, want)
	}
	if up.Streamed != upscalerMemory("", 2000*1500*16) {
		t.Errorf("4x upscale streamed: %d, want the program's own memory", up.Streamed)
	}
	// the program's own memory is more than mangal's pages: it counts (a base and per pixel)
	webp := estimateMemory(info, library.RepackOptions{Upscale: &library.Upscaler{Tool: library.UpscalerWaifu2x}, WebP: true}, 0)
	if pages := int64(float64(20*1000*1500*4)*webpBytesPerPixel) + 2000*1500*4*workBytesPerPixel; webp.Bytes != 384<<20+2000*1500*4*16 || webp.Bytes <= pages {
		t.Errorf("2x (the default) waifu2x then WebP: %d, want the program's %d over the pages' %d", webp.Bytes, int64(384<<20+2000*1500*4*16), pages)
	}
	if w, r := upscalerMemory(library.UpscalerWaifu2x, 10e6), upscalerMemory(library.UpscalerRealESRGAN, 10e6); w <= 384<<20 || r <= w {
		t.Errorf("upscalers at 10 MP: waifu2x %d, realesrgan %d", w, r)
	}
	if pdf := estimateMemory(info, library.RepackOptions{Format: libmangal.FormatPDF}, 0); pdf.Streamed != pdf.Bytes || pdf.Bytes <= plain.Bytes {
		t.Errorf("PDF %+v: written whole, more than the pages", pdf)
	}
	if none := estimateMemory(storage.ChapterInfo{}, library.RepackOptions{}, 0); none.Bytes != 0 {
		t.Errorf("no pages: %+v", none)
	}
}

func TestMemoryDecision(t *testing.T) {
	const gb = 1 << 30
	m := Memory{Bytes: 3 * gb, Streamed: 100 << 20}
	for _, c := range []struct {
		limit     string
		available int64
		format    libmangal.Format
		stream    bool
		blocked   string
	}{
		{"auto", 8 * gb, libmangal.FormatCBZ, false, ""},
		{"auto", 4 * gb, libmangal.FormatCBZ, true, ""},
		{"auto", 0, libmangal.FormatCBZ, false, ""}, // not known: in memory
		{"auto", 2 * gb, libmangal.FormatPDF, false, "a PDF is written whole"},
		{"2GB", 64 * gb, libmangal.FormatEPUB, true, ""},
		{"4GiB", 64 * gb, libmangal.FormatCBZ, false, ""},
		{"always", 64 * gb, libmangal.FormatZIP, true, ""},
		{"always", 64 * gb, libmangal.FormatPDF, false, ""},
		{"never", 4 * gb, libmangal.FormatCBZ, false, ""},
		{"never", 2 * gb, libmangal.FormatCBZ, false, "is never"},
		{"auto", 50 << 20, libmangal.FormatCBZ, true, "even page by page"},
	} {
		got := m.decideWith(c.limit, c.available, c.format)
		if got.Stream != c.stream || (c.blocked == "") != (got.Blocked == "") || !strings.Contains(got.Blocked, c.blocked) {
			t.Errorf("%s, %d available, %s: stream %v, blocked %q", c.limit, c.available, c.format, got.Stream, got.Blocked)
		}
	}
	if _, _, err := config.ParseMemoryLimit("lots"); err == nil {
		t.Error("lots: a limit")
	}
}

func TestMemAvailable(t *testing.T) {
	if n := readMemAvailable(); n <= 0 {
		t.Errorf("memory available %d, want it known here", n)
	}
	// not known (an unsupported system): never streams on auto, never blocks
	memAvailable = func() int64 { return 0 }
	t.Cleanup(func() { memAvailable = readMemAvailable })
	if m := (Memory{Bytes: 1 << 50, Streamed: 1 << 50}).decide(libmangal.FormatCBZ); m.Available != 0 || m.Stream || m.Blocked != "" {
		t.Errorf("unknown: %+v", m)
	}
}

// spreadChapter writes a CBZ of 3 pages, the second a spread, at path
func spreadChapter(t *testing.T, path string) {
	t.Helper()
	portrait := encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90)))
	writeTestCBZ(t, path, portrait, encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))), portrait)
}

// a plan says how the chapter goes (streamed when the limit says so), and blocks one that
// can't fit either way
func TestRepackMemoryPlan(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	spreadChapter(t, downloadsOf(t, c, m.ID)[0].Path)
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Split: true}}

	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Blocked) != 0 {
		t.Fatalf("plan %q %v", p.Blocked, err)
	}
	d := p.Detail.(RepackDetail)
	if d.Memory == nil || d.Memory.Bytes == 0 || d.Memory.Stream || d.Memory.Mode() != "in memory" || !strings.HasPrefix(p.Lines[len(p.Lines)-1], "  memory: about ") {
		t.Fatalf("memory %+v, lines %q", d.Memory, p.Lines)
	}

	setConfig(t, config.Download.Process.MemoryLimit.Key, "always")
	p, _ = c.Changes.Plan(ctx, req)
	if d := p.Detail.(RepackDetail); !d.Memory.Stream || !d.Chapters[0].Stream {
		t.Errorf("always: %+v", d.Memory)
	}
	// a preview is made in memory only
	req.Preview = true
	if p, _ = c.Changes.Plan(ctx, req); len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], "too big for a preview") {
		t.Errorf("preview of a streamed chapter: %q", p.Blocked)
	}
	req.Preview = false

	setConfig(t, config.Download.Process.MemoryLimit.Key, "never")
	memAvailable = func() int64 { return 1000 }
	t.Cleanup(func() { memAvailable = readMemAvailable })
	if p, _ = c.Changes.Plan(ctx, req); len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], "is never") {
		t.Errorf("never, too little memory: %q", p.Blocked)
	}
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); !errors.As(err, new(*RefusedError)) {
		t.Errorf("applied a blocked plan: %v", err)
	}
	setConfig(t, config.Download.Process.MemoryLimit.Key, "auto")
	if p, _ = c.Changes.Plan(ctx, req); len(p.Blocked) != 1 || !strings.Contains(p.Blocked[0], "even page by page") {
		t.Errorf("auto, too little memory: %q", p.Blocked)
	}
}

// a streamed repack writes the same chapter as one in memory
func TestRepackStreamed(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1, 2)
	dls := downloadsOf(t, c, m.ID)
	spreadChapter(t, dls[0].Path)
	spreadChapter(t, dls[1].Path)
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Split: true, WebP: true}, Inactive: true}
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	setConfig(t, config.Download.Process.MemoryLimit.Key, "always")
	req.Chapters[0].Path = "2"
	if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	var files []string
	for _, v := range list.Versions {
		if v.Kind == storage.VersionRepack {
			files = append(files, library.VersionPath(m.Path(), v))
		}
	}
	if len(files) != 2 {
		t.Fatalf("versions %+v", list.Versions)
	}
	a, b := chapterPages(t, files[0]), chapterPages(t, files[1])
	if len(a) != 4 || len(a) != len(b) {
		t.Fatalf("%d and %d pages", len(a), len(b))
	}
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			t.Errorf("page %d differs streamed", i+1)
		}
	}
}

func chapterPages(t *testing.T, path string) [][]byte {
	t.Helper()
	ch, err := pages.Open(afero.NewOsFs(), path)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for i := range ch.Pages {
		r, _, err := ch.Read(i)
		if err != nil {
			t.Fatal(err)
		}
		data := new(bytes.Buffer)
		_, _ = data.ReadFrom(r)
		r.Close()
		out = append(out, data.Bytes())
	}
	return out
}

// a preview holds the repack in memory: kept it's the version (undoable), discarded or
// expired it's gone, its memory with it
func TestRepackPreview(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.WithValue(context.Background(), historyUserKey{}, "ann")
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	spreadChapter(t, dl.Path)
	original, _ := os.ReadFile(dl.Path)
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Split: true}, Preview: true, PreviewID: NewPreviewID()}

	preview := func() Preview {
		t.Helper()
		c.ReservePreview(ctx, req.PreviewID, m.ID, "x")
		if _, err := c.Changes.Apply(ctx, req, ApplyOpts{}); err != nil {
			t.Fatal(err)
		}
		p, err := c.Preview(ctx, req.PreviewID)
		if err != nil || p.State != PreviewReady || p.Pages != 4 || p.Bytes == 0 || p.Expires.IsZero() {
			t.Fatalf("preview %+v %v", p, err)
		}
		return p
	}
	held := func() int64 {
		n, _ := c.previewBytes()
		return n
	}

	p := preview()
	if data, _ := os.ReadFile(dl.Path); !bytes.Equal(data, original) {
		t.Error("a preview wrote the chapter")
	}
	if list, _ := c.Versions.List(ctx, m.ID); len(list.Versions) != 0 {
		t.Errorf("a preview made versions %+v", list.Versions)
	}
	if page, err := c.PreviewPage(ctx, p.ID, 3); err != nil || len(page.Image) == 0 {
		t.Errorf("page 4: %v", err)
	}
	if _, err := c.Preview(context.WithValue(ctx, historyUserKey{}, "bob"), p.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another login's preview: %v", err)
	}

	// discarded: nothing held
	if err := c.DiscardPreview(ctx, p.ID); err != nil || held() != 0 {
		t.Fatalf("discarded: %d bytes held, %v", held(), err)
	}
	if _, err := c.Changes.Plan(ctx, KeepPreviewReq{ID: p.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("keep a discarded preview: %v", err)
	}

	// kept: the version, made active; undo takes it back
	p = preview()
	kp, err := c.Changes.Plan(ctx, KeepPreviewReq{ID: p.ID})
	if err != nil || len(kp.Blocked) != 0 || kp.Detail.(RepackDetail).Preview {
		t.Fatalf("keep plan %q %v", kp.Blocked, err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, kp, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if n, count := c.previewBytes(); n != 0 || count != 0 {
		t.Errorf("kept: %d bytes in %d previews held", n, count)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 1 || !list.Versions[0].Active || list.Versions[0].Kind != storage.VersionRepack || list.Versions[0].Pages != 4 {
		t.Fatalf("versions %+v", list.Versions)
	}
	up, err := c.Changes.Plan(ctx, UndoReq{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Changes.ApplyPlan(ctx, up, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(dl.Path); !bytes.Equal(data, original) {
		t.Error("undo didn't bring the chapter back")
	}

	// a newer one replaces it; an old one expires
	first := preview()
	req.PreviewID = NewPreviewID()
	preview()
	if _, err := c.Preview(ctx, first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("replaced preview: %v", err)
	}
	if _, count := c.previewBytes(); count != 1 {
		t.Errorf("%d previews held", count)
	}
	c.previews.mu.Lock()
	for _, p := range c.previews.byID {
		p.timer.Reset(time.Millisecond)
	}
	c.previews.mu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for _, count := c.previewBytes(); count != 0 && time.Now().Before(deadline); _, count = c.previewBytes() {
		time.Sleep(10 * time.Millisecond)
	}
	if n, count := c.previewBytes(); n != 0 || count != 0 {
		t.Errorf("expired: %d bytes in %d previews held", n, count)
	}

	// cancelled while made: failed, nothing held
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	req.PreviewID = NewPreviewID()
	c.ReservePreview(ctx, req.PreviewID, m.ID, "x")
	if _, err := c.Changes.Apply(cancelled, req, ApplyOpts{}); err == nil {
		t.Fatal("cancelled: made")
	}
	c.FailPreview(req.PreviewID, context.Canceled)
	if p, _ := c.Preview(ctx, req.PreviewID); p.State != PreviewFailed || held() != 0 {
		t.Errorf("cancelled preview %+v, %d bytes held", p, held())
	}
}
