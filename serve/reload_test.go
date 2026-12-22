package serve

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luevano/mangal/v5/client/watch"
	"github.com/luevano/mangal/v5/config"
	"github.com/luevano/mangal/v5/core"
)

// an edit of a tools.* key in the config file is taken at the next cycle and told once
func TestReloadTools(t *testing.T) {
	saved := config.Path
	t.Cleanup(func() { config.Reset(); config.Path = saved })
	config.Reset()
	path := filepath.Join(t.TempDir(), "mangal.toml")
	if err := os.WriteFile(path, []byte("[tools.waifu2x]\npath = \"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.Load(path); err != nil {
		t.Fatal(err)
	}
	told := 0
	r := &reloader{toolsChanged: func() { told++ }}
	r.reloadTools()
	if told != 0 {
		t.Fatalf("told %d without an edit", told)
	}
	if err := os.WriteFile(path, []byte("[tools.waifu2x]\npath = \"/opt/w2x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.reloadTools()
	r.reloadTools()
	if got := config.Tools.Waifu2x.Path.Get(); got != "/opt/w2x" || told != 1 {
		t.Errorf("path %q, told %d", got, told)
	}
	if src := config.SourceOf(config.Tools.Waifu2x.Path.Key).Kind; src != string(config.StoredFile) {
		t.Errorf("source %q", src)
	}
}

// a tool set again changes what its watches wait for without touching the database: the
// open pages are told
func TestToolsChangedEvent(t *testing.T) {
	t.Cleanup(core.CheckUpscalers)
	a := &API{Events: NewEvents(), Core: func(watch.Manager) (*core.Core, error) { return nil, errors.New("no services") }, Manager: func() watch.Manager { return nil }}
	events := a.Events.Subscribe(t.Context(), []string{TopicWatches}, 0)
	a.toolsChanged(t.Context())
	select {
	case e := <-events:
		if e.Topic != TopicWatches || e.Kind != "changed" {
			t.Errorf("event %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no watches event")
	}
}

// the upscalers' program paths are an admin's to see: a reader gets ready, not found and
// the key
func TestUpscalersFor(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	if err := os.WriteFile(filepath.Join(bin, "realesrgan-ncnn-vulkan"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "w2x")
	t.Cleanup(func() { _ = config.Set(config.Tools.Waifu2x.Path.Key, ""); core.CheckUpscalers() })
	if err := config.Set(config.Tools.Waifu2x.Path.Key, missing); err != nil {
		t.Fatal(err)
	}
	core.CheckUpscalers()
	list := core.Upscalers()
	admin := upscalersFor(withIdentity(context.Background(), identity{Name: "a", Kind: KindUser, Scopes: []string{ScopeAdmin}}), list)
	if !strings.Contains(admin[0].Error, missing) || !admin[1].Ready || admin[1].Path == "" {
		t.Errorf("admin %+v", admin)
	}
	reader := upscalersFor(withIdentity(context.Background(), identity{Name: "r", Kind: KindUser, Scopes: []string{ScopeRead}}), list)
	if reader[0].Ready || reader[0].Error == "" || strings.Contains(reader[0].Error, missing) || !strings.Contains(reader[0].Error, "tools.waifu2x.path") ||
		!reader[1].Ready || reader[1].Path != "" || !reader[1].FromPath {
		t.Errorf("reader %+v", reader)
	}
}
