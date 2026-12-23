package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/path"
	"github.com/luevano/mangal/v5/storage"
)

// Processing is what a repack does to a chapter's pages besides removing some (MANGA-102):
// upscaled, spreads split (in the reading direction, SplitMode), encoded as WebP, written
// as Format. Profile refers to a ProcessingProfile instead: its steps (the other fields
// unused until resolved; resolved, the profile's steps with Profile kept).
type Processing struct {
	Profile   int64    `json:"profile,omitempty"`
	Split     bool     `json:"split,omitempty"`
	SplitMode string   `json:"split_mode,omitempty"`
	Direction string   `json:"direction,omitempty"`
	Upscale   *Upscale `json:"upscale,omitempty"`
	WebP      bool     `json:"webp,omitempty"`
	Quality   int      `json:"quality,omitempty"`
	// Format is library.RepackFormats' name (CBZ, ZIP, TAR, TARGZ, EPUB, PDF), "" for CBZ.
	Format string `json:"format,omitempty"`
}

// Split modes: cut in the middle (the default, ""), or at the fold (the gutter found near
// the middle).
const (
	SplitMiddle = "middle"
	SplitFold   = "fold"
)

// Upscale is an upscaler's options (library.Upscaler): Tool library.UpscalerWaifu2x or
// library.UpscalerRealESRGAN, Scale (0 for 2), Noise (waifu2x: -1 to 3), Model
// (realesrgan: library.RealESRGANModels, "" for its default).
type Upscale struct {
	Tool  string `json:"tool"`
	Scale int    `json:"scale,omitempty"`
	Noise int    `json:"noise,omitempty"`
	Model string `json:"model,omitempty"`
}

// Any is whether p does anything: a format other than CBZ converts.
func (p Processing) Any() bool {
	return p.Split || p.Upscale != nil || p.WebP || p.format() != libmangal.FormatCBZ
}

// format is p's Format (CBZ when it's not one).
func (p Processing) format() libmangal.Format {
	f, err := libmangal.FormatString(p.Format)
	if err != nil || !slices.Contains(library.RepackFormats, f) {
		return libmangal.FormatCBZ
	}
	return f
}

// UpscalerInfo is whether an upscaler is set up on this machine.
type UpscalerInfo struct {
	Tool string `json:"tool"`
	// Key is the setting with its program's path (tools.<tool>.path), empty for its
	// command on PATH.
	Key string `json:"key"`
	// Ready is false when Key is empty and the command isn't on PATH; Error says why it
	// can't run otherwise (Key's program not found, or gone since it was found).
	Ready bool   `json:"ready"`
	Error string `json:"error,omitempty"`
	// Path is the program found, FromPath true when it's the command on PATH (Key empty).
	Path     string `json:"path,omitempty"`
	FromPath bool   `json:"from_path,omitempty"`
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
	s := upscalerStatus(u.Tool)
	if s.err != nil {
		// a request's error: without the program's path (Upscalers has it for an admin)
		return nil, invalid("%s", s.reason)
	}
	up.Path = s.path
	return &up, nil
}

// Upscalers says which upscalers are set up on this machine (as last checked:
// CheckUpscalers).
func Upscalers() []UpscalerInfo {
	var out []UpscalerInfo
	for _, tool := range library.Upscalers {
		s := upscalerStatus(tool)
		info := UpscalerInfo{Tool: tool, Key: toolKeys[tool].path, Ready: s.err == nil, Path: s.path, FromPath: s.path != "" && s.configured == ""}
		if s.err != nil && !s.unset {
			info.Error = s.err.Error()
		}
		out = append(out, info)
	}
	return out
}

// upscaleTemp is where the upscalers' pages go: a folder of mangal's cache.
func upscaleTemp() string { return filepath.Join(path.Cache(), "upscale") }

// Validate checks the steps' options (not whether the upscaler is set up).
func (p Processing) Validate() error {
	if p.Profile < 0 {
		return invalid("processing profile %d: not a profile id", p.Profile)
	}
	if p.Direction != DirectionAuto && p.Direction != DirectionRTL && p.Direction != DirectionLTR {
		return invalid("direction %q: rtl, ltr, or empty for the manga's", p.Direction)
	}
	if p.SplitMode != "" && p.SplitMode != SplitMiddle && p.SplitMode != SplitFold {
		return invalid("split mode %q: middle or fold", p.SplitMode)
	}
	if p.Format != "" {
		if f, err := libmangal.FormatString(p.Format); err != nil || !slices.Contains(library.RepackFormats, f) {
			return invalid("format %q: %s", p.Format, strings.Join(RepackFormats(), ", "))
		}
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

// RepackFormats are the names of the formats a repack writes.
func RepackFormats() []string {
	out := make([]string, len(library.RepackFormats))
	for i, f := range library.RepackFormats {
		out[i] = f.String()
	}
	return out
}

// Steps says what p does: "split spreads", "upscale 2x (waifu2x, noise 0)", "webp 90",
// "as ZIP".
func (p Processing) Steps() []string {
	var out []string
	if p.Upscale != nil {
		out = append(out, upscaler(*p.Upscale).Step())
	}
	if p.Split {
		if p.SplitMode == SplitFold {
			out = append(out, "split spreads at the fold")
		} else {
			out = append(out, "split spreads")
		}
	}
	if p.WebP {
		out = append(out, library.RepackOptions{WebP: true, Quality: p.Quality}.Steps(0, 0)[0])
	}
	if f := p.format(); f != libmangal.FormatCBZ {
		out = append(out, "as "+f.String())
	}
	return out
}

// DefaultProcessing is the server's processing of new chapter downloads
// (download.process.*), none by default.
func DefaultProcessing() Processing {
	d := config.Download.Process
	p := Processing{Split: d.Split.Get(), WebP: d.WebP.Get()}
	if p.Split && d.SplitMode.Get() != SplitMiddle {
		p.SplitMode = d.SplitMode.Get()
	}
	if f := d.Format.Get(); f != libmangal.FormatCBZ.String() {
		p.Format = f
	}
	if p.WebP {
		p.Quality = config.Download.ImageQuality.Get()
	}
	switch tool := d.Upscale.Get(); tool {
	case library.UpscalerWaifu2x:
		p.Upscale = &Upscale{Tool: tool, Scale: d.UpscaleScale.Get(), Noise: d.UpscaleNoise.Get()}
	case library.UpscalerRealESRGAN:
		p.Upscale = &Upscale{Tool: tool, Scale: d.UpscaleScale.Get(), Model: d.UpscaleModel.Get()}
	}
	return p
}

// ProcessingInfo is the server's default processing of new chapters (resolved: its
// profile's steps when it's one, DefaultProfile its name) and the upscalers set up on it,
// for a manga's own processing to be picked.
type ProcessingInfo struct {
	Default        Processing     `json:"default"`
	DefaultProfile string         `json:"default_profile,omitempty"`
	Upscalers      []UpscalerInfo `json:"upscalers"`
}

// processingOf is a manga's processing column: nil for the default.
func processingOf(v string) (*Processing, error) {
	if v == "" {
		return nil, nil
	}
	var p Processing
	if err := json.Unmarshal([]byte(v), &p); err != nil {
		return nil, fmt.Errorf("processing %q: %w", v, err)
	}
	return &p, nil
}

// processing is the manga's processing of new chapters: its own, else the default,
// resolved (a profile that's gone is an error).
func (c *Core) processing(manga int64) (Processing, error) {
	return mangaProcessing(c.env.Storage.Library(), manga)
}

// mangaProcessing is the manga's processing of new chapters, resolved: its own, else the
// default (the default for 0, a manga not in the library yet).
func mangaProcessing(lib storage.Library, manga int64) (Processing, error) {
	if manga != 0 {
		v, err := lib.Processing(manga)
		if err != nil {
			return Processing{}, err
		}
		own, err := processingOf(v)
		if err != nil {
			return Processing{}, err
		}
		if own != nil {
			return resolveProcessing(lib.DB, *own)
		}
	}
	return defaultProcessingOf(lib.DB)
}

// DownloadProcessing is what a download of a manga gets, before it's queued (MANGA-123):
// Format (download.format), then Processing, its library manga's (Library, 0 when the
// library doesn't have it) else the server's default, resolved; Profile its profile's
// name, ProfileDeleted a profile that isn't there (its processing fails).
type DownloadProcessing struct {
	Format         string     `json:"format"`
	Processing     Processing `json:"processing"`
	Profile        string     `json:"profile,omitempty"`
	ProfileDeleted bool       `json:"profile_deleted,omitempty"`
	Library        int64      `json:"library,omitempty"`
}

// DownloadProcessing is what a download of the manga (a library manga, or a provider's
// resolved as processDownloads finds it) gets.
func (e Env) DownloadProcessing(key storage.TrackKey) (DownloadProcessing, error) {
	key, err := e.Resolve(key)
	if err != nil {
		return DownloadProcessing{}, err
	}
	out := DownloadProcessing{Format: config.Download.Format.Get().String(), Library: key.Manga}
	p, err := mangaProcessing(e.Storage.Library(), key.Manga)
	if errors.Is(err, ErrNotFound) && key.Manga != 0 {
		out.ProfileDeleted = true
		return out, nil
	}
	if err != nil {
		return DownloadProcessing{}, err
	}
	out.Processing = p
	if p.Profile != 0 {
		prof, _ := e.Storage.Profiles().Get(p.Profile)
		out.Profile = prof.Name
	}
	return out, nil
}

// setProcessing sets the manga's own processing (nil for the default), checked: a
// profile one ctx's user may use, kept as the reference.
func (c *Core) setProcessing(ctx context.Context, manga int64, p *Processing) error {
	v := ""
	if p != nil {
		if p.Profile != 0 {
			if _, err := c.visibleProfile(ctx, p.Profile); err != nil {
				return err
			}
			p = &Processing{Profile: p.Profile}
		} else if err := p.Validate(); err != nil {
			return err
		}
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		v = string(data)
	}
	if err := c.env.Storage.Library().SetProcessing(manga, v); err != nil {
		return err
	}
	c.SyncUpscalerWatches()
	return nil
}

// processAfterDownload is client.App.Downloaded's processing: the chapters a Download
// wrote into the library repacked with their manga's processing (one journaled repack
// per manga, the original kept as its keep-original says). Failures are logged: the
// chapters stay as downloaded.
func processAfterDownload(ctx context.Context, paths []string) {
	c, err := Default()
	if err != nil {
		log.Warn("processing: %s", err)
		return
	}
	// before a repack gives them another path
	var mangas []int64
	for _, p := range paths {
		if id, ok, err := c.env.Storage.Library().DownloadManga(p); err == nil && ok && !slices.Contains(mangas, id) {
			mangas = append(mangas, id)
		}
	}
	c.processDownloads(ctx, paths)
	c.layoutAfterDownload(ctx, mangas)
}

func (c *Core) processDownloads(ctx context.Context, paths []string) {
	// what waited for an upscaler that's back, should the process that found it back
	// have ended before running it
	c.processPending(ctx)
	lib := c.env.Storage.Library()
	var order []int64
	byManga := map[int64][]RepackChapter{}
	for _, p := range paths {
		id, ok, err := lib.DownloadManga(p)
		if err != nil || !ok {
			continue
		}
		if _, seen := byManga[id]; !seen {
			order = append(order, id)
		}
		byManga[id] = append(byManga[id], RepackChapter{Path: p})
	}
	for _, id := range order {
		if ctx.Err() != nil {
			return
		}
		p, err := c.processing(id)
		if errors.Is(err, ErrNotFound) {
			// its profile is gone: nothing to wait for, said once per download
			text := fmt.Sprintf("Processing of %s failed, kept as downloaded: %s", c.processingNames(id, chapterPaths(byManga[id])), err)
			log.Warn("%s", text)
			c.notifyAbout("", mangaSubject(id), storage.CategoryDownload, storage.LevelError, text)
			continue
		}
		if err != nil {
			log.Warn("processing of library manga %d: %s", id, err)
			continue
		}
		if !p.Any() {
			continue
		}
		if p.Upscale != nil {
			if s := upscalerStatus(p.Upscale.Tool); s.err != nil {
				c.processingFailed(id, byManga[id], s.reason)
				continue
			}
		}
		summary, err := c.repackProcessing(ctx, id, byManga[id], p)
		switch {
		case errors.Is(err, library.ErrUpscalerMissing):
			c.processingFailed(id, byManga[id], upscalerStatus(p.Upscale.Tool).reason)
		case err != nil:
			log.Warn("processing of library manga %d: %s", id, err)
		case summary != "":
			log.Info("processed: %s", summary)
		}
	}
}

func chapterPaths(chapters []RepackChapter) []string {
	out := make([]string, len(chapters))
	for i, ch := range chapters {
		out[i] = ch.Path
	}
	return out
}

// repackProcessing repacks the manga's chapters with p, one journaled repack (the
// chapters that can't be are logged): its summary, "" when there was nothing to do.
func (c *Core) repackProcessing(ctx context.Context, manga int64, chapters []RepackChapter, p Processing) (string, error) {
	// resolved already: its profile may be another user's
	p.Profile = 0
	plan, err := c.Changes.Plan(ctx, RepackReq{Manga: manga, Chapters: chapters, Processing: p, skipBlocked: true})
	if err != nil {
		return "", err
	}
	for _, w := range plan.Warnings {
		log.Warn("processing of library manga %d: %s", manga, w)
	}
	if plan.Nothing {
		return "", nil
	}
	res, err := c.Changes.ApplyPlan(ctx, plan, ApplyOpts{})
	if err != nil {
		return "", err
	}
	return res.Summary, nil
}
