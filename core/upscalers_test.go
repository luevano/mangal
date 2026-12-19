package core

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/internal/fakeupscaler"
	"github.com/luevano/mangal/v5/storage"
)

// the upscaler found on PATH with no path set; a path set is the only one tried (broken:
// no fallback to PATH); back to empty, PATH's again
func TestUpscalerOnPath(t *testing.T) {
	c, _ := testCore(t)
	setConfig(t, config.Cache.Path.Key, t.TempDir())
	t.Cleanup(forgetUpscalers)
	program, _ := fakeupscaler.OnPath(t, "", "waifu2x-ncnn-vulkan")
	CheckUpscalers()
	if u := Upscalers(); !u[0].Ready || !u[0].FromPath || u[0].Path != program || u[1].Ready || u[1].Error != "" {
		t.Fatalf("on PATH %+v", u)
	}
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	writeTestCBZ(t, downloadsOf(t, c, m.ID)[0].Path, encodePNG(t, image.NewGray(image.Rect(0, 0, 6, 9))))
	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Upscale: &Upscale{Tool: "waifu2x"}}}
	if _, err := c.Changes.Apply(context.Background(), req, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}

	setConfig(t, config.Tools.Waifu2x.Path.Key, filepath.Join(t.TempDir(), "nope"))
	if u := Upscalers(); u[0].Ready || !strings.Contains(u[0].Error, "nope") {
		t.Errorf("broken path %+v", u)
	}
	if _, err := c.Changes.Plan(context.Background(), req); err == nil || !strings.Contains(err.Error(), "isn't found (tools.waifu2x.path)") {
		t.Errorf("broken path, PATH used: %v", err)
	}
	setConfig(t, config.Tools.Waifu2x.Path.Key, "")
	if u := Upscalers(); !u[0].Ready || !u[0].FromPath {
		t.Errorf("back to PATH %+v", u)
	}
}

// the program removed after startup: a download's processing that needs it fails (the
// chapter kept as downloaded, nothing retries it), the upscaler is unavailable, its
// watches (the manga's own processing, or the default's) are paused with one
// notification, a watch the user paused stays so; a config change finds it again and
// they resume
func TestUpscalerGone(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	setConfig(t, config.Cache.Path.Key, t.TempDir())
	t.Cleanup(forgetUpscalers)
	program, _ := fakeupscaler.OnPath(t, "", "waifu2x-ncnn-vulkan")
	CheckUpscalers()
	page := encodePNG(t, image.NewGray(image.Rect(0, 0, 6, 9)))
	own := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	writeTestCBZ(t, downloadsOf(t, c, own.ID)[0].Path, page)
	if _, err := c.Versions.SetProcessing(ctx, own.ID, &Processing{Upscale: &Upscale{Tool: "waifu2x"}}); err != nil {
		t.Fatal(err)
	}
	byDefault := addManga(t, c, "Vagabond", "p", "v", "Vagabond", 1)
	userPaused := addManga(t, c, "Monster", "p", "m", "Monster", 1)
	plain := addManga(t, c, "Pluto", "p", "pl", "Pluto", 1)
	if _, err := c.Versions.SetProcessing(ctx, plain.ID, &Processing{Split: true}); err != nil {
		t.Fatal(err)
	}
	setConfig(t, config.Download.Process.Upscale.Key, "waifu2x")
	svc := &watch.Service{Watches: c.env.Storage.Watches(), Library: c.env.Storage.Library(), WaitingFor: waitingFor}
	for _, w := range []storage.Watch{
		{Provider: "p", MangaID: "b", Title: "Berserk", LibraryManga: own.ID, Enabled: true},
		{Provider: "p", MangaID: "v", Title: "Vagabond", LibraryManga: byDefault.ID, Enabled: true},
		{Provider: "p", MangaID: "m", Title: "Monster", LibraryManga: userPaused.ID},
		{Provider: "p", MangaID: "pl", Title: "Pluto", LibraryManga: plain.ID, Enabled: true},
	} {
		if _, err := svc.Watches.Add(w); err != nil {
			t.Fatal(err)
		}
	}
	states := func() []string {
		list, err := svc.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, w := range list {
			out = append(out, w.Title+" "+w.WaitingFor+" "+map[bool]string{true: "scheduled", false: "skipped"}[w.Scheduled()])
		}
		return out
	}
	if s := states(); !slices.Equal(s, []string{"Berserk  scheduled", "Vagabond  scheduled", "Monster  skipped", "Pluto  scheduled"}) {
		t.Fatalf("before %q", s)
	}

	if err := os.Remove(program); err != nil {
		t.Fatal(err)
	}
	dl := downloadsOf(t, c, own.ID)[0].Path
	c.processDownloads(ctx, []string{dl})
	if u := Upscalers(); u[0].Ready || !strings.Contains(u[0].Error, "isn't there anymore") {
		t.Fatalf("gone %+v", u)
	}
	if repacked(c, own.ID) {
		t.Error("processed")
	}
	// a second download's processing fails at once, without running anything
	c.processDownloads(ctx, []string{dl})
	if s := states(); !slices.Equal(s, []string{"Berserk waifu2x skipped", "Vagabond waifu2x skipped", "Monster waifu2x skipped", "Pluto  scheduled"}) {
		t.Errorf("gone %q", s)
	}
	user := c.user(ctx)
	got := texts(t, c, user)
	failed, paused := 0, 0
	for _, n := range got {
		switch {
		case strings.HasPrefix(n, "error Processing of Berserk"):
			failed++
		case strings.HasPrefix(n, "warning Watches paused, waiting for waifu2x"):
			paused++
		}
	}
	if failed != 2 || paused != 1 {
		t.Errorf("notifications %q", got)
	}

	// back: a config change checks it again
	program, _ = fakeupscaler.OnPath(t, "", "waifu2x-ncnn-vulkan")
	setConfig(t, config.Tools.Waifu2x.Path.Key, program)
	c.SyncUpscalerWatches()
	if s := states(); !slices.Equal(s, []string{"Berserk  scheduled", "Vagabond  scheduled", "Monster  skipped", "Pluto  scheduled"}) {
		t.Errorf("back %q", s)
	}
	c.background.Wait()
	got = texts(t, c, user)
	if !slices.ContainsFunc(got, func(n string) bool { return strings.HasPrefix(n, "success Watches waiting for waifu2x resumed") }) {
		t.Errorf("resumed %q", got)
	}
	// the failed processing ran once it was back
	if !repacked(c, own.ID) || !strings.HasPrefix(got[0], "success Processing of Berserk") {
		t.Errorf("not processed once back %q", got)
	}
}

// a download's processing that waits for its upscaler: marked pending, run once when it's
// back with the manga's processing then (a deleted chapter skipped), cleared; a run that
// fails is told once and never retried
func TestPendingProcessing(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	setConfig(t, config.Cache.Path.Key, t.TempDir())
	t.Cleanup(forgetUpscalers)
	lib := c.env.Storage.Library()
	user := c.user(ctx)
	page := encodePNG(t, image.NewGray(image.Rect(0, 0, 6, 9)))
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1, 2, 3)
	var paths []string
	for _, dl := range downloadsOf(t, c, m.ID) {
		writeTestCBZ(t, dl.Path, page)
		paths = append(paths, dl.Path)
	}
	if _, err := c.Versions.SetProcessing(ctx, m.ID, &Processing{Upscale: &Upscale{Tool: "waifu2x"}}); err != nil {
		t.Fatal(err)
	}
	countRepacks := func() int {
		list, _ := c.Versions.List(ctx, m.ID)
		n := 0
		for _, v := range list.Versions {
			if v.Kind == storage.VersionRepack {
				n++
			}
		}
		return n
	}

	// not set up: pending
	t.Setenv("PATH", t.TempDir())
	CheckUpscalers()
	c.processDownloads(ctx, paths)
	if pending, _ := lib.ProcessPending(); !slices.Equal(pending[m.ID], paths) {
		t.Fatalf("pending %v", pending)
	}
	// a chapter deleted meanwhile
	if err := lib.RemoveDownload(paths[2]); err != nil {
		t.Fatal(err)
	}

	// back, but the run fails: one notification, cleared, never run again
	program, args := fakeupscaler.OnPath(t, "fail", "waifu2x-ncnn-vulkan")
	setConfig(t, config.Tools.Waifu2x.Path.Key, program)
	c.SyncUpscalerWatches()
	c.background.Wait()
	failed := func() int {
		n := 0
		for _, text := range texts(t, c, user) {
			if strings.HasPrefix(text, "error Processing of Berserk") && strings.Contains(text, "failed again") {
				n++
				if strings.Contains(text, filepath.Base(paths[2])) {
					t.Errorf("the deleted chapter: %q", text)
				}
			}
		}
		return n
	}
	if _, err := os.Stat(args); err != nil || failed() != 1 || countRepacks() != 0 {
		t.Fatalf("failed run: ran %v, %d notifications, %d repacks", err, failed(), countRepacks())
	}
	if pending, _ := lib.ProcessPending(); len(pending) != 0 {
		t.Errorf("still pending %v", pending)
	}
	_ = os.Remove(args)
	c.processPending(ctx)
	if _, err := os.Stat(args); err == nil || failed() != 1 {
		t.Error("ran again")
	}

	// gone again, then back working: runs once, the chapters repacked since skipped
	setConfig(t, config.Tools.Waifu2x.Path.Key, filepath.Join(t.TempDir(), "nope"))
	c.processDownloads(ctx, paths[:2])
	if _, err := c.Changes.Apply(ctx, RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: paths[0]}}, Processing: Processing{WebP: true}}, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	program, _ = fakeupscaler.OnPath(t, "", "waifu2x-ncnn-vulkan")
	setConfig(t, config.Tools.Waifu2x.Path.Key, program)
	c.SyncUpscalerWatches()
	c.background.Wait()
	if n := countRepacks(); n != 2 {
		t.Errorf("%d repacks, want the hand one and chapter 2's", n)
	}
	if got := texts(t, c, user); !strings.HasPrefix(got[0], "success Processing of Berserk (") || !strings.Contains(got[0], filepath.Base(paths[1])) || strings.Contains(got[0], filepath.Base(paths[0])) {
		t.Errorf("done %q", got)
	}
	if list, _ := c.notifications(user).List(storage.NotificationsFilter{}); list[0].Subject != mangaSubject(m.ID) {
		t.Errorf("about %+v", list[0].Subject)
	}
	c.processPending(ctx)
	if n := countRepacks(); n != 2 {
		t.Errorf("ran twice: %d repacks", n)
	}
}

func repacked(c *Core, manga int64) bool {
	list, _ := c.Versions.List(context.Background(), manga)
	return slices.ContainsFunc(list.Versions, func(v storage.Version) bool { return v.Kind == storage.VersionRepack })
}

// forgetUpscalers drops the checks: the next test checks with its own PATH and config
func forgetUpscalers() {
	upscalers.Lock()
	clear(upscalers.m)
	upscalers.Unlock()
}
