// Package config loads and validates scribed's YAML configuration.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the top-level scribed configuration.
type Config struct {
	// WatchDir is the directory monitored by `scribed watch` for new audio.
	WatchDir string `yaml:"watch_dir"`
	// OutputDir is where per-recording .txt/.srt/.json artifacts are written.
	OutputDir string `yaml:"output_dir"`
	// DBPath is the SQLite database that stores transcripts and the FTS index.
	DBPath string `yaml:"db_path"`

	Whisper   Whisper   `yaml:"whisper"`
	Summarize Summarize `yaml:"summarize"`
}

// Whisper configures the external whisper.cpp invocation. scribed shells out to
// the binary rather than binding it, so any whisper.cpp build works.
type Whisper struct {
	// Binary is the whisper.cpp executable (e.g. "whisper-cli" or "main").
	Binary string `yaml:"binary"`
	// Model is the path to a ggml model file (e.g. models/ggml-base.bin).
	Model string `yaml:"model"`
	// Language is the spoken language hint ("auto" lets whisper detect it).
	Language string `yaml:"language"`
	// FFmpeg is the ffmpeg executable used to convert non-WAV inputs (mp3, m4a,
	// …) into the 16 kHz mono WAV that whisper.cpp requires.
	FFmpeg string `yaml:"ffmpeg"`
	// ExtraArgs are appended verbatim to the whisper command line.
	ExtraArgs []string `yaml:"extra_args"`
}

// Summarize configures an optional post-transcription LLM pass. It is off by
// default; the core pipeline never requires an API key.
type Summarize struct {
	Enabled bool   `yaml:"enabled"`
	BaseURL string `yaml:"base_url"` // OpenAI-compatible /chat/completions host
	APIKey  string `yaml:"api_key"`  // falls back to $SCRIBED_API_KEY
	Model   string `yaml:"model"`
	Prompt  string `yaml:"prompt"`
}

// Default returns a config populated with sensible defaults.
func Default() Config {
	return Config{
		WatchDir:  "./recordings",
		OutputDir: "./transcripts",
		DBPath:    "./scribed.db",
		Whisper: Whisper{
			Binary:   "whisper-cli",
			Model:    "models/ggml-base.bin",
			Language: "auto",
			FFmpeg:   "ffmpeg",
		},
		Summarize: Summarize{
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
			Prompt:  "Summarize the following transcript. List key points and any action items.",
		},
	}
}

// Load reads config from path, layering it over Default(). A missing file is not
// an error: defaults are returned so the tool is usable with zero setup.
func Load(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg.withEnv(), nil
		}
		return cfg, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg.withEnv(), nil
}

// withEnv applies environment overrides for secrets so keys stay out of the file.
func (c Config) withEnv() Config {
	if v := os.Getenv("SCRIBED_API_KEY"); v != "" {
		c.Summarize.APIKey = v
	}
	return c
}

// Validate checks the fields the transcription pipeline depends on.
func (c Config) Validate() error {
	if c.Whisper.Binary == "" {
		return fmt.Errorf("whisper.binary must be set")
	}
	if c.Whisper.Model == "" {
		return fmt.Errorf("whisper.model must be set")
	}
	if c.DBPath == "" {
		return fmt.Errorf("db_path must be set")
	}
	return nil
}
