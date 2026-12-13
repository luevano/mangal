// Package fakeupscaler is an upscaler for tests: the test binary runs as one (Main in
// TestMain) when Program's environment is set, so no real upscaler is needed.
package fakeupscaler

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "image/jpeg"
)

const (
	envOn   = "MANGAL_FAKE_UPSCALER"
	envArgs = "MANGAL_FAKE_UPSCALER_ARGS"
	// envMode: "" upscales, "fail" fails, "hang" waits to be killed
	envMode = "MANGAL_FAKE_UPSCALER_MODE"
)

// Main runs the test binary as the upscaler when it's asked to, never returning then.
func Main() {
	if os.Getenv(envOn) == "" {
		return
	}
	os.Exit(run(os.Args[1:]))
}

// Program sets up the test binary as the upscaler in mode, its arguments recorded in a
// file of dir: the program's path and the arguments' file.
func Program(t interface {
	Setenv(key, value string)
	TempDir() string
}, mode string,
) (program, argsFile string) {
	argsFile = filepath.Join(t.TempDir(), "args")
	t.Setenv(envOn, "1")
	t.Setenv(envArgs, argsFile)
	t.Setenv(envMode, mode)
	exe, _ := os.Executable()
	return exe, argsFile
}

func run(args []string) int {
	_ = os.WriteFile(os.Getenv(envArgs), []byte(strings.Join(args, "\n")), 0o600)
	switch os.Getenv(envMode) {
	case "fail":
		fmt.Fprintln(os.Stderr, "vkCreateInstance failed -9")
		return 255
	case "hang":
		time.Sleep(time.Minute)
		return 0
	}
	fs := flag.NewFlagSet("fake", flag.ContinueOnError)
	in, out := fs.String("i", "", ""), fs.String("o", "", "")
	scale := fs.Int("s", 2, "")
	fs.String("n", "", "")
	fs.String("f", "png", "")
	fs.String("m", "", "")
	fs.String("g", "", "")
	fs.Bool("v", false, "")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	entries, err := os.ReadDir(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, e := range entries {
		src := filepath.Join(*in, e.Name())
		dst := filepath.Join(*out, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))+".png")
		if err := upscale(src, dst, *scale); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "%s -> %s done\n", src, dst)
	}
	return 0
}

// upscale writes src scaled by n (nearest neighbour) as a PNG.
func upscale(src, dst string, n int) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return err
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()*n, b.Dy()*n))
	for y := range out.Bounds().Dy() {
		for x := range out.Bounds().Dx() {
			out.Set(x, y, img.At(b.Min.X+x/n, b.Min.Y+y/n))
		}
	}
	w, err := os.Create(dst)
	if err != nil {
		return err
	}
	if err := png.Encode(w, out); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// OnPath is Program installed as the command (waifu2x-ncnn-vulkan) in a folder that's
// the whole PATH: its path, and the arguments' file.
func OnPath(t interface {
	Setenv(key, value string)
	TempDir() string
	Fatal(args ...any)
}, mode, command string,
) (program, argsFile string) {
	exe, argsFile := Program(t, mode)
	dir := t.TempDir()
	program = filepath.Join(dir, command)
	if err := os.Symlink(exe, program); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return program, argsFile
}
