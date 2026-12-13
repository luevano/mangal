package core

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/libmangal/progress"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/internal/fakeupscaler"
	"github.com/luevano/mangal/v5/storage"
)

func TestMain(m *testing.M) {
	fakeupscaler.Main()
	os.Exit(m.Run())
}

// an upscale repack: refused while the tool isn't set up or found, then run by the
// configured program with tools.gpu, its pages reported
func TestRepackUpscale(t *testing.T) {
	c, _ := testCore(t)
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
	if _, err := c.Changes.Plan(ctx, req); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "tools.waifu2x.path = ") {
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
