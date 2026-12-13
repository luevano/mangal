package library

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The upscalers (MANGA-102): external programs the user installs, never downloaded by
// mangal, run on a folder of pages.
const (
	// UpscalerWaifu2x is waifu2x-ncnn-vulkan.
	UpscalerWaifu2x = "waifu2x"
	// UpscalerRealESRGAN is realesrgan-ncnn-vulkan.
	UpscalerRealESRGAN = "realesrgan"
)

// Upscalers are the upscalers' names.
var Upscalers = []string{UpscalerWaifu2x, UpscalerRealESRGAN}

// UpscalerCommands are the upscalers' programs, looked up on PATH when their path isn't set.
var UpscalerCommands = map[string]string{
	UpscalerWaifu2x:    "waifu2x-ncnn-vulkan",
	UpscalerRealESRGAN: "realesrgan-ncnn-vulkan",
}

// ErrUpscalerMissing is matched by Run's error when the program isn't there (anymore).
var ErrUpscalerMissing = errors.New("upscaler program missing")

// The tools' documented values (their READMEs' usage).
var (
	waifu2xScales    = []int{1, 2, 4, 8, 16, 32}
	realesrganScales = []int{2, 3, 4}
	// RealESRGANModels are the models realesrgan-ncnn-vulkan ships, its default first.
	RealESRGANModels = []string{"realesr-animevideov3", "realesrgan-x4plus-anime", "realesrgan-x4plus"}
	gpuID            = regexp.MustCompile(`^-?\d+(,\d+)*$`)
)

// Upscaler runs an upscaler over a folder of pages.
type Upscaler struct {
	// Tool is UpscalerWaifu2x or UpscalerRealESRGAN.
	Tool string
	// Path is the program (a path, or a name looked up in PATH; "" for its command on
	// PATH, UpscalerCommands); Models its models folder,
	// "" for the program's own default. GPU is its -g: "" for the program's choice, -1 for
	// the CPU, or GPU ids ("0", "0,1").
	Path, Models, GPU string
	// Scale is 0 for the default (2); Noise is waifu2x's denoise level (-1 to 3, 0 by
	// default); Model is realesrgan's (RealESRGANModels, its default for "").
	Scale, Noise int
	Model        string
}

// Defaults is u with its zero values set to the tool's defaults.
func (u Upscaler) Defaults() Upscaler {
	if u.Scale == 0 {
		u.Scale = 2
		if u.Tool == UpscalerRealESRGAN && u.Model != "" && u.Model != RealESRGANModels[0] {
			// the x4plus models only scale 4 times
			u.Scale = 4
		}
	}
	if u.Tool == UpscalerRealESRGAN && u.Model == "" {
		u.Model = RealESRGANModels[0]
	}
	return u
}

// Validate checks the tool's options (not its path: Check).
func (u Upscaler) Validate() error {
	u = u.Defaults()
	switch u.Tool {
	case UpscalerWaifu2x:
		if !slices.Contains(waifu2xScales, u.Scale) {
			return fmt.Errorf("waifu2x scale %d: one of 1, 2, 4, 8, 16, 32", u.Scale)
		}
		if u.Noise < -1 || u.Noise > 3 {
			return fmt.Errorf("waifu2x noise %d: -1 (none) to 3", u.Noise)
		}
	case UpscalerRealESRGAN:
		if !slices.Contains(RealESRGANModels, u.Model) {
			return fmt.Errorf("realesrgan model %q: one of %s", u.Model, strings.Join(RealESRGANModels, ", "))
		}
		if !slices.Contains(realesrganScales, u.Scale) {
			return fmt.Errorf("realesrgan scale %d: 2, 3 or 4", u.Scale)
		}
		if u.Model != RealESRGANModels[0] && u.Scale != 4 {
			return fmt.Errorf("realesrgan model %s only scales 4 times", u.Model)
		}
		if u.Noise != 0 {
			return errors.New("realesrgan has no noise level (it's waifu2x's)")
		}
	default:
		return fmt.Errorf("upscaler %q: one of %s", u.Tool, strings.Join(Upscalers, ", "))
	}
	if u.GPU != "" && !gpuID.MatchString(u.GPU) {
		return fmt.Errorf("gpu %q: -1 for the CPU, or GPU ids (0, or 0,1)", u.GPU)
	}
	return nil
}

// Check is whether the program can be run: its command on PATH when Path is empty, else
// Path alone (no fallback to PATH); a clear error when it isn't found or isn't executable.
// key is the setting that has it.
func (u Upscaler) Check(key string) (string, error) {
	if u.Path == "" {
		p, err := exec.LookPath(UpscalerCommands[u.Tool])
		if err != nil {
			return "", fmt.Errorf("upscaling with %s isn't set up: %s isn't on PATH, install it or set %s to the installed program", u.Tool, UpscalerCommands[u.Tool], key)
		}
		return p, nil
	}
	p, err := exec.LookPath(u.Path)
	if err != nil {
		return "", fmt.Errorf("%s = %q: %w", key, u.Path, err)
	}
	return p, nil
}

// Step is what the upscale does, as a version's step: "upscaled 2x (waifu2x, noise 0)".
func (u Upscaler) Step() string {
	u = u.Defaults()
	if u.Tool == UpscalerWaifu2x {
		return fmt.Sprintf("upscaled %dx (waifu2x, noise %d)", u.Scale, u.Noise)
	}
	return fmt.Sprintf("upscaled %dx (realesrgan, %s)", u.Scale, u.Model)
}

// Args are the program's arguments to upscale the pages of in into out as PNG.
func (u Upscaler) Args(in, out string) []string {
	u = u.Defaults()
	args := []string{"-i", in, "-o", out, "-s", strconv.Itoa(u.Scale), "-f", "png", "-v"}
	switch u.Tool {
	case UpscalerWaifu2x:
		args = append(args, "-n", strconv.Itoa(u.Noise))
	case UpscalerRealESRGAN:
		args = append(args, "-n", u.Model)
	}
	if u.Models != "" {
		args = append(args, "-m", u.Models)
	}
	if u.GPU != "" {
		args = append(args, "-g", u.GPU)
	}
	return args
}

// Run upscales the total pages of in into out with the program at Path, never through a
// shell; a cancelled ctx stops the program. onPage, if set, is told each page the program
// says it did (its -v lines).
func (u Upscaler) Run(ctx context.Context, in, out string, total int, onPage func(done, total int)) error {
	cmd := exec.CommandContext(ctx, u.Path, u.Args(in, out)...)
	cmd.WaitDelay = 5 * time.Second
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			err = fmt.Errorf("%w: %w", ErrUpscalerMissing, err)
		}
		return fmt.Errorf("run %s: %w", u.Tool, err)
	}
	// the last lines say why it failed
	var last []string
	done := 0
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasSuffix(line, " done") {
			done++
			if onPage != nil {
				onPage(min(done, total), total)
			}
			continue
		}
		if line != "" {
			last = append(last, line)
			if len(last) > 5 {
				last = last[1:]
			}
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if len(last) != 0 {
			return fmt.Errorf("%s: %w: %s", u.Tool, err, strings.Join(last, "; "))
		}
		return fmt.Errorf("%s: %w", u.Tool, err)
	}
	return nil
}

// upscaled is the program's output of the page named base (without extension) in out.
func upscaled(out, base string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(out, base+".*"))
	if len(matches) == 0 {
		return "", fmt.Errorf("the upscaler wrote no %s", base)
	}
	return matches[0], nil
}

// upscaleDir is a new folder for an upscale's pages under tmp (created).
func upscaleDir(tmp string) (string, error) {
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(tmp, "upscale-")
}
