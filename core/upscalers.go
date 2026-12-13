package core

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/luevano/mangal/v5/library"
	"github.com/luevano/mangal/v5/log"
	"github.com/luevano/mangal/v5/storage"
)

// upscalerState is an upscaler's program as last checked: at startup (CheckUpscalers),
// when its tools.<tool>.path changes, or found gone by a run (upscalerGone). Never
// checked per request: a program removed later is only found out by running it.
type upscalerState struct {
	// configured is the tools.<tool>.path it was checked with
	configured string
	// path is the program found
	path string
	// err is why it can't run; unset when it's not set up and not on PATH
	err   error
	unset bool
	// reason is err without the program's path: for whoever can't see tools.* (requests,
	// notifications)
	reason string
}

// upscalers are the upscalers' states, one place for every frontend of this process.
var upscalers = struct {
	sync.Mutex
	m map[string]upscalerState
}{m: map[string]upscalerState{}}

// CheckUpscalers checks the upscalers' programs again (at startup, when a tools.* key is
// set): their path, else their command on PATH. A program found gone is found again.
func CheckUpscalers() {
	upscalers.Lock()
	clear(upscalers.m)
	upscalers.Unlock()
	for _, tool := range library.Upscalers {
		upscalerStatus(tool)
	}
}

// upscalerStatus is the tool's state, checked when its path setting isn't the one it was
// checked with.
func upscalerStatus(tool string) upscalerState {
	configured := upscaler(Upscale{Tool: tool}).Path
	upscalers.Lock()
	defer upscalers.Unlock()
	if s, ok := upscalers.m[tool]; ok && s.configured == configured {
		return s
	}
	s := upscalerState{configured: configured}
	s.path, s.err = library.Upscaler{Tool: tool, Path: configured}.Check(toolKeys[tool].path)
	s.unset = s.err != nil && configured == ""
	switch {
	case s.unset:
		s.reason = s.err.Error()
	case s.err != nil:
		s.reason = fmt.Sprintf("upscaling with %s: its program isn't found (%s)", tool, toolKeys[tool].path)
	}
	upscalers.m[tool] = s
	return s
}

// upscalerGone marks the tool's program unavailable (a run found it missing) until its
// setting is set again or mangal starts again, and pauses the watches that need it.
func (c *Core) upscalerGone(tool string) {
	s := upscalerStatus(tool)
	if s.err != nil {
		return
	}
	s.reason = fmt.Sprintf("%s isn't there anymore: set %s again once it's back (or restart mangal)", library.UpscalerCommands[tool], toolKeys[tool].path)
	s.err = fmt.Errorf("%s (%s) isn't there anymore: set %s again once it's back (or restart mangal)", library.UpscalerCommands[tool], s.path, toolKeys[tool].path)
	s.path = ""
	upscalers.Lock()
	upscalers.m[tool] = s
	upscalers.Unlock()
	log.Warn("upscaler %s: %s", tool, s.err)
	c.SyncUpscalerWatches()
}

// waitingFor is the upscaler the library manga's processing of new chapters needs (its
// own, else the default; the default for 0, a manga not in the library yet) when it's
// unavailable, "" otherwise: its watch is paused until it's back.
func waitingFor(lib storage.Library, manga int64) string {
	p := DefaultProcessing()
	if manga != 0 {
		v, err := lib.Processing(manga)
		if err != nil {
			return ""
		}
		if own, err := processingOf(v); err == nil && own != nil {
			p = *own
		}
	}
	if p.Upscale == nil || upscalerStatus(p.Upscale.Tool).err == nil {
		return ""
	}
	return p.Upscale.Tool
}

// processingFailed tells that a download's processing failed for its unavailable
// upscaler: the chapters stay as downloaded, nothing retries them (a repack does once
// it's back), the watch waits for it.
func (c *Core) processingFailed(manga int64, chapters []RepackChapter, cause string) {
	title := fmt.Sprint(manga)
	if m, err := c.manga(manga); err == nil {
		title = m.Title
	}
	names := make([]string, len(chapters))
	for i, ch := range chapters {
		names[i] = filepath.Base(ch.Path)
	}
	text := fmt.Sprintf("Processing of %s (%s) failed, kept as downloaded: %s; repack them once it's back", title, strings.Join(names, ", "), cause)
	log.Warn("%s", text)
	c.notifyUser("", storage.CategoryDownload, storage.LevelError, text)
	c.SyncUpscalerWatches()
}

// upscalersPausedKey keeps the upscalers whose watches were told paused (in the cache
// db, shared by this machine's processes): told once, and told again when they resume.
var upscalersPausedKey = storage.KV{Table: storage.TableOther, Owner: storage.OwnerMangal + "/upscalers"}

// SyncUpscalerWatches tells the watches paused for an upscaler the processing needs
// (the default's, a manga's own) that's unavailable, and resumed once it's back: once
// each, whichever process finds it.
func (c *Core) SyncUpscalerWatches() {
	used, err := c.upscalersUsed()
	if err != nil {
		log.Warn("upscalers' watches: %s", err)
		return
	}
	var paused []string
	for _, tool := range used {
		if upscalerStatus(tool).err != nil {
			paused = append(paused, tool)
		}
	}
	kv := upscalersPausedKey
	kv.DB = c.env.Storage.Cache
	var told []string
	if _, err := kv.Get("paused", &told); err != nil {
		log.Warn("upscalers' watches: %s", err)
		return
	}
	if slices.Equal(told, paused) {
		return
	}
	for _, tool := range paused {
		if !slices.Contains(told, tool) {
			c.notifyUser("", storage.CategoryWatch, storage.LevelWarning, fmt.Sprintf("Watches paused, waiting for %s: the processing of their manga upscales with it, %s", tool, upscalerStatus(tool).reason))
		}
	}
	for _, tool := range told {
		if !slices.Contains(paused, tool) {
			c.notifyUser("", storage.CategoryWatch, storage.LevelSuccess, fmt.Sprintf("Watches waiting for %s resumed: it's available again", tool))
		}
	}
	if err := kv.Set("paused", paused); err != nil {
		log.Warn("upscalers' watches: %s", err)
	}
}

// upscalersUsed are the upscalers the default processing and the mangas' own use, sorted.
func (c *Core) upscalersUsed() ([]string, error) {
	values, err := c.env.Storage.Library().ProcessingValues()
	if err != nil {
		return nil, err
	}
	var out []string
	if p := DefaultProcessing(); p.Upscale != nil {
		out = append(out, p.Upscale.Tool)
	}
	for _, v := range values {
		if p, err := processingOf(v); err == nil && p != nil && p.Upscale != nil && !slices.Contains(out, p.Upscale.Tool) {
			out = append(out, p.Upscale.Tool)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Public is u for someone who can't see the tools.* keys: ready, not set up or not found,
// and the key, without the program's path.
func (u UpscalerInfo) Public() UpscalerInfo {
	u.Path = ""
	if u.Error != "" {
		u.Error = upscalerStatus(u.Tool).reason
	}
	return u
}
