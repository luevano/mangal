package library

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/internal/fakeupscaler"
	"github.com/spf13/afero"
)

func TestMain(m *testing.M) {
	fakeupscaler.Main()
	os.Exit(m.Run())
}

func TestUpscalerArgs(t *testing.T) {
	w := Upscaler{Tool: UpscalerWaifu2x, Noise: 1, GPU: "0", Models: "/m"}
	if got, want := strings.Join(w.Args("in", "out"), " "), "-i in -o out -s 2 -f png -v -n 1 -m /m -g 0"; got != want {
		t.Errorf("waifu2x: %s, want %s", got, want)
	}
	r := Upscaler{Tool: UpscalerRealESRGAN, Scale: 3}
	if got, want := strings.Join(r.Args("in", "out"), " "), "-i in -o out -s 3 -f png -v -n realesr-animevideov3"; got != want {
		t.Errorf("realesrgan: %s, want %s", got, want)
	}
	if s := (Upscaler{Tool: UpscalerRealESRGAN, Model: "realesrgan-x4plus"}).Defaults().Scale; s != 4 {
		t.Errorf("x4plus default scale %d", s)
	}
	for _, bad := range []Upscaler{
		{Tool: "gimp"},
		{Tool: UpscalerWaifu2x, Scale: 3},
		{Tool: UpscalerWaifu2x, Noise: 4},
		{Tool: UpscalerRealESRGAN, Scale: 8},
		{Tool: UpscalerRealESRGAN, Model: "realesrgan-x4plus", Scale: 2},
		{Tool: UpscalerRealESRGAN, Model: "x"},
		{Tool: UpscalerRealESRGAN, Noise: 1},
		{Tool: UpscalerWaifu2x, GPU: "0; rm -rf /"},
	} {
		if err := bad.Validate(); err == nil {
			t.Errorf("%+v is valid", bad)
		}
	}
	if err := w.Validate(); err != nil {
		t.Error(err)
	}
}

func TestUpscalerCheck(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if _, err := (Upscaler{Tool: UpscalerWaifu2x}).Check("tools.waifu2x.path"); err == nil || !strings.Contains(err.Error(), "isn't on PATH, install it or set tools.waifu2x.path") {
		t.Errorf("unset: %v", err)
	}
	onPath := filepath.Join(bin, "waifu2x-ncnn-vulkan")
	_ = os.WriteFile(onPath, []byte("#!/bin/sh\n"), 0o755)
	if p, err := (Upscaler{Tool: UpscalerWaifu2x}).Check("tools.waifu2x.path"); err != nil || p != onPath {
		t.Errorf("on PATH: %q %v", p, err)
	}
	// a path set is the only one tried, even with the command on PATH
	missing := filepath.Join(t.TempDir(), "waifu2x-ncnn-vulkan")
	if _, err := (Upscaler{Tool: UpscalerWaifu2x, Path: missing}).Check("tools.waifu2x.path"); err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("missing: %v", err)
	}
	if err := (Upscaler{Tool: UpscalerWaifu2x, Path: missing}).Run(context.Background(), t.TempDir(), t.TempDir(), 1, nil); !errors.Is(err, ErrUpscalerMissing) {
		t.Errorf("run missing: %v", err)
	}
	notExec := filepath.Join(t.TempDir(), "x")
	_ = os.WriteFile(notExec, []byte("x"), 0o644)
	if _, err := (Upscaler{Tool: UpscalerWaifu2x, Path: notExec}).Check("tools.waifu2x.path"); err == nil {
		t.Error("not executable: no error")
	}
}

func upscaleChapter(t *testing.T) afero.Fs {
	fsys := afero.NewMemMapFs()
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i, p := range [][]byte{pngPage(t, 4, 6, red, red), pngPage(t, 4, 6, blue, blue), pngPage(t, 12, 6, red, blue)} {
		w, _ := zw.Create(string(rune('a'+i)) + ".png")
		_, _ = w.Write(p)
	}
	_ = zw.Close()
	_ = afero.WriteFile(fsys, "/m/1.cbz", b.Bytes(), 0o644)
	return fsys
}

func TestRepackUpscale(t *testing.T) {
	program, argsFile := fakeupscaler.Program(t, "")
	fsys := upscaleChapter(t)
	tmp := t.TempDir()
	o := RepackOptions{Remove: []int{2}, Split: true, RightToLeft: true, TempDir: tmp,
		Upscale: &Upscaler{Tool: UpscalerWaifu2x, Path: program, Scale: 2, Noise: 1, GPU: "-1"}}
	var steps []string
	res, err := Repack(context.Background(), fsys, "/m/1.cbz", "/m/new.cbz", 0o644, o, func(step string, done, total int) {
		steps = append(steps, step)
		if step == "upscaling" && total != 2 {
			t.Errorf("upscaling %d pages, want 2", total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 3 || !slices.Contains(res.Steps, "upscaled 2x (waifu2x, noise 1)") {
		t.Errorf("result %+v", res)
	}
	if !slices.Contains(steps, "upscaling") || !slices.Contains(steps, "packing") {
		t.Errorf("progress steps %v", steps)
	}
	args, _ := os.ReadFile(argsFile)
	if a := strings.Split(string(args), "\n"); !slices.Contains(a, "-g") || !slices.Contains(a, "-1") || !slices.Contains(a, "-n") || a[0] != "-i" {
		t.Errorf("args %q", a)
	}
	data, _ := afero.ReadFile(fsys, "/m/new.cbz")
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	// page 1 doubled, the spread's halves doubled
	for i, want := range []image.Point{{8, 12}, {12, 12}, {12, 12}} {
		f, _ := zr.File[i].Open()
		cfg, _, err := image.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != want.X || cfg.Height != want.Y {
			t.Errorf("page %d: %dx%d %v, want %v", i+1, cfg.Width, cfg.Height, err, want)
		}
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Errorf("temp files left: %v", left)
	}
}

func TestRepackUpscaleFails(t *testing.T) {
	program, _ := fakeupscaler.Program(t, "fail")
	fsys := upscaleChapter(t)
	o := RepackOptions{TempDir: t.TempDir(), Upscale: &Upscaler{Tool: UpscalerRealESRGAN, Path: program}}
	_, err := Repack(context.Background(), fsys, "/m/1.cbz", "/m/new.cbz", 0o644, o, nil)
	if err == nil || !strings.Contains(err.Error(), "vkCreateInstance failed") {
		t.Errorf("err %v", err)
	}
	if ok, _ := afero.Exists(fsys, "/m/new.cbz"); ok {
		t.Error("the failed repack's file is left")
	}
}

func TestRepackUpscaleCancel(t *testing.T) {
	program, _ := fakeupscaler.Program(t, "hang")
	fsys := upscaleChapter(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	o := RepackOptions{TempDir: t.TempDir(), Upscale: &Upscaler{Tool: UpscalerWaifu2x, Path: program}}
	_, err := Repack(ctx, fsys, "/m/1.cbz", "/m/new.cbz", 0o644, o, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("the program wasn't stopped")
	}
}
