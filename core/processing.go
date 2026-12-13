package core

import (
	"path/filepath"

	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/path"
)

// Processing is what a repack does to a chapter's pages besides removing some (MANGA-102):
// upscaled, spreads split (in the reading direction), encoded as WebP.
type Processing struct {
	Split     bool     `json:"split,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Upscale   *Upscale `json:"upscale,omitempty"`
	WebP      bool     `json:"webp,omitempty"`
	Quality   int      `json:"quality,omitempty"`
}

// Upscale is an upscaler's options (library.Upscaler): Tool library.UpscalerWaifu2x or
// library.UpscalerRealESRGAN, Scale (0 for 2), Noise (waifu2x: -1 to 3), Model
// (realesrgan: library.RealESRGANModels, "" for its default).
type Upscale struct {
	Tool  string `json:"tool"`
	Scale int    `json:"scale,omitempty"`
	Noise int    `json:"noise,omitempty"`
	Model string `json:"model,omitempty"`
}

// Any is whether p does anything.
func (p Processing) Any() bool { return p.Split || p.Upscale != nil || p.WebP }

// UpscalerInfo is whether an upscaler is set up on this machine.
type UpscalerInfo struct {
	Tool string `json:"tool"`
	// Key is the setting with its program's path (tools.<tool>.path).
	Key string `json:"key"`
	// Ready is false when Key is empty; Error says why it can't run when it's set.
	Ready bool   `json:"ready"`
	Error string `json:"error,omitempty"`
}

// toolKeys are the settings with the upscalers' programs.
var toolKeys = map[string]struct{ path, models string }{
	library.UpscalerWaifu2x:    {config.Tools.Waifu2x.Path.Key, config.Tools.Waifu2x.Models.Key},
	library.UpscalerRealESRGAN: {config.Tools.RealESRGAN.Path.Key, config.Tools.RealESRGAN.Models.Key},
}

// upscaler is u with this machine's program, models and GPU (tools.*).
func upscaler(u Upscale) library.Upscaler {
	out := library.Upscaler{Tool: u.Tool, Scale: u.Scale, Noise: u.Noise, Model: u.Model, GPU: config.Tools.GPU.Get()}
	switch u.Tool {
	case library.UpscalerWaifu2x:
		out.Path, out.Models = config.Tools.Waifu2x.Path.Get(), config.Tools.Waifu2x.Models.Get()
	case library.UpscalerRealESRGAN:
		out.Path, out.Models = config.Tools.RealESRGAN.Path.Get(), config.Tools.RealESRGAN.Models.Get()
	}
	return out
}

// readyUpscaler is u's upscaler, its program found: an invalid error when its options are
// wrong, or it isn't set up or found.
func readyUpscaler(u Upscale) (*library.Upscaler, error) {
	up := upscaler(u)
	if err := up.Validate(); err != nil {
		return nil, invalid("%s", err)
	}
	p, err := up.Check(toolKeys[u.Tool].path)
	if err != nil {
		return nil, invalid("%s", err)
	}
	up.Path = p
	return &up, nil
}

// Upscalers says which upscalers are set up on this machine.
func Upscalers() []UpscalerInfo {
	var out []UpscalerInfo
	for _, tool := range library.Upscalers {
		up := upscaler(Upscale{Tool: tool})
		info := UpscalerInfo{Tool: tool, Key: toolKeys[tool].path}
		if up.Path != "" {
			if _, err := up.Check(info.Key); err != nil {
				info.Error = err.Error()
			} else {
				info.Ready = true
			}
		}
		out = append(out, info)
	}
	return out
}

// upscaleTemp is where the upscalers' pages go: a folder of mangal's cache.
func upscaleTemp() string { return filepath.Join(path.Cache(), "upscale") }

// Validate checks the steps' options (not whether the upscaler is set up).
func (p Processing) Validate() error {
	if p.Direction != DirectionAuto && p.Direction != DirectionRTL && p.Direction != DirectionLTR {
		return invalid("direction %q: rtl, ltr, or empty for the manga's", p.Direction)
	}
	if p.Quality < 0 || p.Quality > 100 {
		return invalid("quality %d: 1 to 100", p.Quality)
	}
	if p.Upscale != nil {
		if err := upscaler(*p.Upscale).Validate(); err != nil {
			return invalid("%s", err)
		}
	}
	return nil
}
