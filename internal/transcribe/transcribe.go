// Package transcribe drives whisper.cpp to turn an audio file into text plus
// .txt/.srt/.json artifacts. scribed shells out to the binary so it stays
// decoupled from any particular whisper.cpp build or model.
package transcribe

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ikuruzum/scribed/internal/config"
)

// Result is the outcome of transcribing one audio file.
type Result struct {
	Text     string
	Language string
	TxtPath  string
	SrtPath  string
	JSONPath string
}

// Transcriber runs whisper.cpp using the supplied configuration.
type Transcriber struct {
	cfg config.Whisper
	// outputDir receives the generated .txt/.srt/.json files.
	outputDir string
}

// New returns a Transcriber that writes artifacts into outputDir.
func New(cfg config.Whisper, outputDir string) *Transcriber {
	return &Transcriber{cfg: cfg, outputDir: outputDir}
}

// Transcribe transcribes audioPath. It returns an error if the whisper binary
// is missing or exits non-zero (whisper's own stderr is included for context).
func (t *Transcriber) Transcribe(ctx context.Context, audioPath string) (Result, error) {
	if _, err := exec.LookPath(t.cfg.Binary); err != nil {
		return Result{}, fmt.Errorf("whisper binary %q not found in PATH: %w", t.cfg.Binary, err)
	}
	if _, err := os.Stat(t.cfg.Model); err != nil {
		return Result{}, fmt.Errorf("whisper model %q not readable: %w", t.cfg.Model, err)
	}
	if err := os.MkdirAll(t.outputDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create output dir: %w", err)
	}

	// whisper.cpp only reads 16 kHz mono WAV. Anything else (mp3, m4a, …) — and
	// WAVs that may not be 16 kHz — is normalized through ffmpeg first. The
	// original path is still used for naming and storage.
	input := audioPath
	if needsConversion(audioPath) {
		wav, cleanup, err := t.toWAV(ctx, audioPath)
		if err != nil {
			return Result{}, err
		}
		defer cleanup()
		input = wav
	}

	base := strings.TrimSuffix(filepath.Base(audioPath), filepath.Ext(audioPath))
	outPrefix := filepath.Join(t.outputDir, base)

	args := []string{
		"-m", t.cfg.Model,
		"-f", input,
		"-otxt", "-osrt", "-oj",
		"-of", outPrefix,
	}
	if t.cfg.Language != "" {
		args = append(args, "-l", t.cfg.Language)
	}
	args = append(args, t.cfg.ExtraArgs...)

	cmd := exec.CommandContext(ctx, t.cfg.Binary, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return Result{}, fmt.Errorf("whisper failed: %w\n%s", err, strings.TrimSpace(string(out)))
	}

	res := Result{
		TxtPath:  outPrefix + ".txt",
		SrtPath:  outPrefix + ".srt",
		JSONPath: outPrefix + ".json",
		Language: t.cfg.Language,
	}

	text, err := os.ReadFile(res.TxtPath)
	if err != nil {
		return Result{}, fmt.Errorf("read transcript %s: %w", res.TxtPath, err)
	}
	res.Text = strings.TrimSpace(string(text))

	// Prefer the detected language reported in whisper's JSON output, if present.
	if lang := languageFromJSON(res.JSONPath); lang != "" {
		res.Language = lang
	}
	return res, nil
}

// needsConversion reports whether ffmpeg must pre-process the file. WAVs are
// passed straight to whisper; every other supported format is converted.
func needsConversion(path string) bool {
	return strings.ToLower(filepath.Ext(path)) != ".wav"
}

// toWAV converts in to a temporary 16 kHz mono WAV via ffmpeg and returns its
// path plus a cleanup func the caller must defer.
func (t *Transcriber) toWAV(ctx context.Context, in string) (string, func(), error) {
	ff := t.cfg.FFmpeg
	if ff == "" {
		ff = "ffmpeg"
	}
	if _, err := exec.LookPath(ff); err != nil {
		return "", nil, fmt.Errorf("%q needs conversion but ffmpeg (%q) not found in PATH: %w", in, ff, err)
	}

	tmp, err := os.CreateTemp("", "scribed-*.wav")
	if err != nil {
		return "", nil, fmt.Errorf("create temp wav: %w", err)
	}
	out := tmp.Name()
	tmp.Close()
	cleanup := func() { os.Remove(out) }

	cmd := exec.CommandContext(ctx, ff,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", in,
		"-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le",
		out,
	)
	if o, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("ffmpeg convert %s: %w\n%s", in, err, strings.TrimSpace(string(o)))
	}
	return out, cleanup, nil
}

// languageFromJSON best-effort reads the detected language from whisper.cpp's
// JSON output. It never fails hard: an unreadable file just yields "".
func languageFromJSON(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var doc struct {
		Result struct {
			Language string `json:"language"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return ""
	}
	return doc.Result.Language
}

// AudioExtensions are the file types scribed treats as transcribable input.
var AudioExtensions = map[string]bool{
	".wav": true, ".mp3": true, ".m4a": true, ".ogg": true,
	".flac": true, ".opus": true, ".mp4": true, ".webm": true,
}

// IsAudio reports whether path has a recognized audio extension.
func IsAudio(path string) bool {
	return AudioExtensions[strings.ToLower(filepath.Ext(path))]
}
