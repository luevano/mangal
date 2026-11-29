package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luevano/mangal/v5/config"
)

func TestConfigInfoMasksSecrets(t *testing.T) {
	if err := config.Set(config.Notification.Discord.WebhookURL.Key, "https://discord.com/api/webhooks/1/s3cret-token"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.Set(config.Notification.Discord.WebhookURL.Key, "") })
	for _, json := range []bool{false, true} {
		configInfoArgs.JSON = json
		var out bytes.Buffer
		configInfoCmd.SetOut(&out)
		if err := configInfoCmd.RunE(configInfoCmd, nil); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "s3cret-token") || !strings.Contains(out.String(), "notification.discord.webhook_url") {
			t.Errorf("json %t: the token is shown", json)
		}
	}
	configInfoArgs.JSON = false
}

func TestRunEditor(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mangal.toml")
	script := filepath.Join(dir, "ed.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'edited = true' >> \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", script)
	if err := runEditor(context.Background(), file); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "edited = true") {
		t.Errorf("the editor didn't get the file: %q", b)
	}
	t.Setenv("EDITOR", filepath.Join(dir, "missing"))
	if err := runEditor(context.Background(), file); err == nil {
		t.Error("a missing editor isn't an error")
	}
}
