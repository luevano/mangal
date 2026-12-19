package core

import (
	"cmp"
	"context"
	"runtime/debug"

	"github.com/dustin/go-humanize"
	"github.com/luevano/libmangal"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/i18n"
	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/storage"
	"github.com/shirou/gopsutil/v4/mem"
)

// Memory is how a repack or processing run of a chapter uses memory (MANGA-102): its
// estimate, the memory available and download.process.memory_limit's choice.
type Memory struct {
	// Bytes is the peak of a run in memory: the processed pages held until written (or
	// kept as a preview) and a page being worked on, or the upscaler program's own memory
	// when larger (it runs first). A GPU's memory isn't counted.
	Bytes int64 `json:"bytes"`
	// Streamed is the peak written page by page: a page being worked on (a PDF is still
	// written whole), or the upscaler program's.
	Streamed int64 `json:"streamed"`
	// Available is the memory available now (MemAvailable on Linux), 0 when not known.
	Available int64 `json:"available,omitempty"`
	// Limit is download.process.memory_limit; Threshold the bytes above which it streams
	// (auto: half of Available; a size), 0 for none.
	Limit     string `json:"limit"`
	Threshold int64  `json:"threshold,omitempty"`
	// Stream is when the run writes page by page (too big for memory, or always).
	Stream bool `json:"stream,omitempty"`
	// Blocked is why it can't run either way (more than the memory available), "" when it can.
	Blocked string `json:"blocked,omitempty"`
	// BlockedCode and BlockedArgs are Blocked as a code of the wording dictionary.
	BlockedCode string            `json:"blocked_code,omitempty"`
	BlockedArgs map[string]string `json:"blocked_args,omitempty"`
}

// block sets why it can't run, as a code.
func (m *Memory) block(code string, args map[string]string) {
	m.BlockedCode, m.BlockedArgs = code, args
	m.Blocked = i18n.T(code, args)
}

// bigRun is the estimate past which a run's end gives the memory back to the system
// (debug.FreeOSMemory): smaller ones leave it to the runtime.
const bigRun = 256 << 20

// Bytes per pixel of an upscaled page (always PNG, lossless) held as PNG or after WebP.
const (
	pngBytesPerPixel  = 3
	webpBytesPerPixel = 0.5
	// a page being worked on: decoded (RGBA), its halves or re-encoding next to it
	workBytesPerPixel = 4 * 2
)

// estimateMemory estimates a repack of the chapter (its info) with o, removed pages left
// out. A chapter without page sizes (a PDF) estimates 0.
func estimateMemory(info storage.ChapterInfo, o library.RepackOptions, removed int) Memory {
	pages := int64(max(info.Pages-removed, 0))
	if info.Pages == 0 || pages == 0 {
		return Memory{}
	}
	scale := int64(1)
	if o.Upscale != nil {
		scale = int64(max(o.Upscale.Scale, 1))
		if o.Upscale.Scale == 0 {
			scale = 2
		}
	}
	w, h := int64(info.Width), int64(info.Height)
	maxW, maxH := int64(max(info.MaxWidth, info.Width)), int64(max(info.MaxHeight, info.Height))
	// a page held: as it is (WebP keeps it when it isn't smaller), or the upscaled PNG
	perPage := info.ImageBytes / int64(info.Pages)
	if o.Upscale != nil {
		bpp := float64(pngBytesPerPixel)
		if o.WebP {
			bpp = webpBytesPerPixel
		}
		perPage = int64(float64(w*h*scale*scale) * bpp)
	}
	held := pages * perPage
	work := maxW * maxH * scale * scale * workBytesPerPixel
	m := Memory{Bytes: held + work, Streamed: work + perPage}
	if o.Format == libmangal.FormatPDF {
		// pdfcpu builds the whole document next to the pages
		m.Bytes += held
		m.Streamed = m.Bytes
	}
	if o.Upscale != nil {
		// the program runs before the pages are made: the larger of the two
		tool := upscalerMemory(o.Upscale.Tool, maxW*maxH*scale*scale)
		m.Bytes, m.Streamed = max(m.Bytes, tool), max(m.Streamed, tool)
	}
	return m
}

// upscalerMemory is the upscaler program's peak RSS for pages of up to pixels once
// upscaled: a base plus bytes per pixel, the upper envelope of peak RSS measured
// (2026-12-19, 6-page folders of 800x1200, 1200x1800 and 1600x2400 at 2x and 4x, run as
// mangal runs them, on a discrete GPU through WSL's Vulkan): waifu2x-ncnn-vulkan
// 362 MiB to 1233 MiB, realesrgan-ncnn-vulkan 345 MiB to 1572 MiB. Its GPU memory
// (2.1-2.6 GiB and 0.3-0.4 GiB there) isn't system RAM and isn't counted; neither runs
// on the CPU (-g -1) there, untested.
func upscalerMemory(tool string, pixels int64) int64 {
	if tool == library.UpscalerWaifu2x {
		return 384<<20 + pixels*16
	}
	return 384<<20 + pixels*22
}

// memAvailable is the memory available now, 0 when not known (a var for the tests).
var memAvailable = readMemAvailable

// readMemAvailable is the memory available now (Linux: MemAvailable of /proc/meminfo;
// Windows, macOS, the BSDs: their own counters), 0 when not known.
func readMemAvailable() int64 {
	vm, err := mem.VirtualMemory()
	if err != nil {
		return 0
	}
	return int64(vm.Available)
}

// decide fills m's choice for a run with download.process.memory_limit as it's set now.
func (m Memory) decide(format libmangal.Format) Memory {
	return m.decideWith(config.Download.Process.MemoryLimit.Get(), memAvailable(), format)
}

func (m Memory) decideWith(limit string, available int64, format libmangal.Format) Memory {
	m.Limit, m.Available = limit, available
	mode, size, err := config.ParseMemoryLimit(limit)
	if err != nil {
		mode = config.MemoryLimitAuto
	}
	switch {
	case size > 0:
		m.Threshold = size
	case mode == config.MemoryLimitAuto:
		m.Threshold = available / 2
	}
	canStream := format != libmangal.FormatPDF
	m.Stream = canStream && (mode == config.MemoryLimitAlways || m.Threshold > 0 && m.Bytes > m.Threshold)
	peak := m.Bytes
	if m.Stream {
		peak = m.Streamed
	}
	if available > 0 && peak > available {
		switch {
		case !canStream:
			m.block("memory.blocked.pdf_whole", map[string]string{"size": humanBytes(peak), "available": humanBytes(available)})
		case mode == config.MemoryLimitNever:
			m.block("memory.blocked.never", map[string]string{"size": humanBytes(peak), "available": humanBytes(available), "key": config.Download.Process.MemoryLimit.Key, "streamed": humanBytes(m.Streamed)})
		default:
			m.block("memory.blocked.page_by_page", map[string]string{"size": humanBytes(peak), "available": humanBytes(available)})
		}
	}
	return m
}

// Line is the run's estimate for a plan's lines: not the memory available nor the choice
// made from it, which change from one plan to the next (a queued run would be refused as
// a changed plan); Mode says that.
func (m Memory) Line() string {
	if m.Bytes == 0 {
		return ""
	}
	return m.Text().String()
}

// Text is Line as a message of the dictionary.
func (m Memory) Text() i18n.Msg {
	return tx("plan.line.memory", "held", humanBytes(m.Bytes), "streamed", humanBytes(m.Streamed))
}

// Mode is how the run goes: "in memory", or "streamed: too big for memory".
func (m Memory) Mode() string {
	switch {
	case m.Bytes == 0:
		return ""
	case m.Stream && m.Limit == config.MemoryLimitAlways:
		return "streamed page by page (" + config.Download.Process.MemoryLimit.Key + " is always)"
	case m.Stream:
		return "streamed page by page: too big for memory"
	}
	return "in memory"
}

// most is the larger of two chapters' memory, for a plan of several: the biggest
// chapter's (one runs at a time), streamed when any is.
func (m Memory) most(o Memory) Memory {
	out := m
	if o.Bytes > m.Bytes {
		out = o
	}
	out.Stream = m.Stream || o.Stream
	out.Streamed = max(m.Streamed, o.Streamed)
	if out.Blocked == "" {
		out.Blocked = cmp.Or(m.Blocked, o.Blocked)
	}
	return out
}

// freeAfter gives the memory of a run estimated at bytes back to the system when it was
// big: the runtime keeps freed memory a while otherwise.
func freeAfter(bytes int64) {
	if bytes > bigRun {
		debug.FreeOSMemory()
	}
}

func humanBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	return humanize.Bytes(uint64(n))
}

// EstimateMemory is how a repack or processing of the manga's chapters (paths, file names
// or numbers; every one without) with p would use memory: the biggest chapter's, its info
// read from the pages' headers when it wasn't. Nothing to estimate (no steps, a PDF) has
// no Bytes.
func (c *Core) EstimateMemory(ctx context.Context, manga int64, chapters []string, p Processing) (Memory, error) {
	p, err := c.requestProcessing(ctx, p)
	if err != nil {
		return Memory{}, err
	}
	m, err := c.manga(manga)
	if err != nil {
		return Memory{}, err
	}
	downloads, err := c.env.Storage.Library().Downloads(m.ID)
	if err != nil {
		return Memory{}, err
	}
	if len(chapters) != 0 {
		var picked []storage.Download
		for _, ch := range chapters {
			dl, err := findDownload(downloads, ch, m.Path(), c.env.Root())
			if err != nil {
				return Memory{}, err
			}
			picked = append(picked, dl)
		}
		downloads = picked
	}
	var most Memory
	if !p.Any() {
		return most.decide(libmangal.FormatCBZ), nil
	}
	for _, dl := range downloads {
		if err := ctx.Err(); err != nil {
			return Memory{}, err
		}
		info, err := c.chapterInfo(dl.Path)
		if err != nil {
			continue
		}
		o, _, _ := c.repackOptions(p, upscalerOf(p.Upscale), dl.Path, dl.Format)
		most = most.most(estimateMemory(info, o, 0).decide(o.Format))
	}
	if most.Bytes == 0 {
		most = most.decide(p.format())
	}
	return most, nil
}
