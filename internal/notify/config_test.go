package notify_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mohamedsoufellou/choreo/internal/notify"
)

func TestLoadSaveConfig(t *testing.T) {
	dir := t.TempDir()

	cfg := notify.Config{
		SlackWebhookURL: "https://hooks.slack.com/test",
		Enabled:         true,
		NotifyOnFailure: true,
	}
	if err := notify.SaveConfig(dir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded, err := notify.LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if loaded.SlackWebhookURL != cfg.SlackWebhookURL {
		t.Fatalf("SlackWebhookURL = %q, want %q", loaded.SlackWebhookURL, cfg.SlackWebhookURL)
	}
	if !loaded.Enabled || !loaded.NotifyOnFailure {
		t.Fatal("expected enabled failure notifications")
	}

	path := filepath.Join(dir, "notifications.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file missing: %v", err)
	}
}

func TestLoadConfigMissingReturnsEmpty(t *testing.T) {
	cfg, err := notify.LoadConfig(t.TempDir())
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Enabled || cfg.SlackWebhookURL != "" {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestNotifierDisabledSkipsSend(t *testing.T) {
	n := notify.New(notify.Config{Enabled: false})
	if err := n.Notify(notify.RunResult{Status: "failed"}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
}
