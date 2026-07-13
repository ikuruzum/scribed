package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "does-not-exist.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Whisper.Binary != "whisper-cli" {
		t.Errorf("expected default binary, got %q", cfg.Whisper.Binary)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("defaults should validate: %v", err)
	}
}

func TestLoadOverlaysFileAndEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scribed.yaml")
	body := "db_path: /tmp/custom.db\nwhisper:\n  model: /models/large.bin\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SCRIBED_API_KEY", "secret-from-env")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DBPath != "/tmp/custom.db" {
		t.Errorf("db_path not applied: %q", cfg.DBPath)
	}
	if cfg.Whisper.Model != "/models/large.bin" {
		t.Errorf("model not applied: %q", cfg.Whisper.Model)
	}
	// Unset fields keep their defaults.
	if cfg.Whisper.Binary != "whisper-cli" {
		t.Errorf("binary default lost: %q", cfg.Whisper.Binary)
	}
	if cfg.Summarize.APIKey != "secret-from-env" {
		t.Errorf("env override not applied: %q", cfg.Summarize.APIKey)
	}
}

func TestValidate(t *testing.T) {
	cfg := Default()
	cfg.Whisper.Model = ""
	if err := cfg.Validate(); err == nil {
		t.Error("expected validation error for empty model")
	}
}
