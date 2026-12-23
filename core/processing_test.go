package core

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/internal/fakeupscaler"
	"github.com/luevano/mangal/v5/storage"
)

func TestMain(m *testing.M) {
	fakeupscaler.Main()
	// nothing here may open the user's databases (client's go by these)
	dir, err := os.MkdirTemp("", "mangal-core-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("MANGAL_CACHE_PATH", filepath.Join(dir, "cache"))
	os.Setenv("MANGAL_AUTH_KEYRING", "false")
	xdg.DataHome = filepath.Join(dir, "data")
	xdg.StateHome = filepath.Join(dir, "state")
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// an upscale repack: refused while the tool isn't set up or found, then run by the
// configured program with tools.gpu, its pages reported
func TestRepackUpscale(t *testing.T) {
	c, _ := testCore(t)
	t.Setenv("PATH", t.TempDir())
	t.Cleanup(forgetUpscalers)
	CheckUpscalers()
	ctx := context.Background()
	setConfig(t, config.Cache.Path.Key, t.TempDir())
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	page := encodePNG(t, image.NewGray(image.Rect(0, 0, 6, 9)))
	writeTestCBZ(t, dl.Path, page, page)

	req := RepackReq{Manga: m.ID, Chapters: []RepackChapter{{Path: "1"}}, Processing: Processing{Upscale: &Upscale{Tool: "waifu2x", Noise: 2}}}
	if _, err := c.Changes.Plan(ctx, req); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "set tools.waifu2x.path") {
		t.Errorf("not set up: %v", err)
	}
	setConfig(t, config.Tools.Waifu2x.Path.Key, filepath.Join(t.TempDir(), "nope"))
	if _, err := c.Changes.Plan(ctx, req); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "isn't found (tools.waifu2x.path)") {
		t.Errorf("misconfigured: %v", err)
	}
	if u := Upscalers(); u[0].Ready || u[0].Error == "" || u[1].Ready || u[1].Error != "" {
		t.Errorf("upscalers %+v", u)
	}
	bad := req
	bad.Upscale = &Upscale{Tool: "waifu2x", Scale: 3}
	if _, err := c.Changes.Plan(ctx, bad); !errors.Is(err, ErrInvalid) {
		t.Errorf("scale 3: %v", err)
	}

	program, argsFile := fakeupscaler.Program(t, "")
	setConfig(t, config.Tools.Waifu2x.Path.Key, program)
	setConfig(t, config.Tools.GPU.Key, "1")
	if u := Upscalers(); !u[0].Ready {
		t.Errorf("upscalers %+v", u)
	}
	p, err := c.Changes.Plan(ctx, req)
	if err != nil || len(p.Lines) == 0 || !strings.Contains(p.Lines[0], "upscaled 2x (waifu2x, noise 2)") {
		t.Fatalf("plan %q %v", p.Lines, err)
	}
	var upscaling int
	pctx := progress.WithReporter(ctx, func(s progress.Status) {
		if strings.HasSuffix(s.Message, ": upscaling") && s.Done == 2 {
			upscaling++
		}
	})
	if _, err := c.Changes.ApplyPlan(pctx, p, ApplyOpts{}); err != nil {
		t.Fatal(err)
	}
	if upscaling == 0 {
		t.Error("no upscaling progress")
	}
	args, _ := os.ReadFile(argsFile)
	if !strings.Contains(string(args), "-g\n1") || !strings.Contains(string(args), "-n\n2") {
		t.Errorf("args %q", args)
	}
	list, _ := c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 1 || list.Versions[0].Kind != storage.VersionRepack || list.Versions[0].Info == nil || list.Versions[0].Info.Width != 12 {
		t.Errorf("versions %+v", list.Versions)
	}
}

// a download's processing: the manga's own steps (or the server's default) repack the new
// chapters, keeping the original when the manga keeps originals; none does nothing
func TestProcessDownloads(t *testing.T) {
	c, _ := testCore(t)
	ctx := context.Background()
	m := addManga(t, c, "Berserk", "p", "b", "Berserk", 1)
	dl := downloadsOf(t, c, m.ID)[0]
	portrait := encodePNG(t, image.NewGray(image.Rect(0, 0, 60, 90)))
	writeTestCBZ(t, dl.Path, portrait, encodePNG(t, image.NewGray(image.Rect(0, 0, 200, 80))))

	c.processDownloads(ctx, []string{dl.Path, "/not/recorded.cbz"})
	if list, _ := c.Versions.List(ctx, m.ID); len(list.Versions) != 0 || list.Processing != nil {
		t.Fatalf("processed by default: %+v", list)
	}
	if _, err := c.Versions.SetProcessing(ctx, m.ID, &Processing{Upscale: &Upscale{Tool: "gimp"}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a made-up upscaler: %v", err)
	}
	list, err := c.Versions.SetProcessing(ctx, m.ID, &Processing{Split: true})
	if err != nil || list.Processing == nil || !list.Processing.Split {
		t.Fatalf("set %+v %v", list.Processing, err)
	}
	if _, err := c.Versions.SetKeepOriginal(ctx, m.ID, storage.KeepOriginalOn); err != nil {
		t.Fatal(err)
	}
	c.processDownloads(ctx, []string{dl.Path})
	list, _ = c.Versions.List(ctx, m.ID)
	if len(list.Versions) != 2 || list.Versions[0].Kind != storage.VersionRepack || !list.Versions[0].Active || list.Versions[0].Pages != 3 || list.Versions[1].Kind != storage.VersionOriginal {
		t.Fatalf("versions %+v", list.Versions)
	}

	// the server's default, back from its own
	setConfig(t, config.Download.Process.WebP.Key, true)
	if list, err = c.Versions.SetProcessing(ctx, m.ID, nil); err != nil || list.Processing != nil {
		t.Fatalf("default %+v %v", list.Processing, err)
	}
	if p, _ := c.processing(m.ID); !p.WebP || p.Split || p.Quality != config.Download.ImageQuality.Get() {
		t.Errorf("default processing %+v", p)
	}
	if info, _ := c.Versions.ProcessingInfo(ctx); !info.Default.WebP || len(info.Upscalers) != 2 {
		t.Errorf("info %+v", info)
	}
}
