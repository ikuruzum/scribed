// Package summarize is an optional post-transcription pass that sends a
// transcript to an OpenAI-compatible chat endpoint and returns a short summary.
// It uses only the standard library and is never invoked unless enabled.
package summarize

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ikuruzum/scribed/internal/config"
)

// Summarizer calls an OpenAI-compatible /chat/completions endpoint.
type Summarizer struct {
	cfg    config.Summarize
	client *http.Client
}

// New returns a Summarizer for the given config.
func New(cfg config.Summarize) *Summarizer {
	return &Summarizer{cfg: cfg, client: &http.Client{Timeout: 60 * time.Second}}
}

// Enabled reports whether summarization is configured and ready to run.
func (s *Summarizer) Enabled() bool {
	return s.cfg.Enabled && s.cfg.APIKey != "" && s.cfg.BaseURL != ""
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Summarize returns a summary of transcript, or an error if the call fails.
func (s *Summarizer) Summarize(ctx context.Context, transcript string) (string, error) {
	if !s.Enabled() {
		return "", fmt.Errorf("summarization is not enabled")
	}

	reqBody, err := json.Marshal(chatRequest{
		Model: s.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: s.cfg.Prompt},
			{Role: "user", Content: transcript},
		},
	})
	if err != nil {
		return "", err
	}

	url := strings.TrimRight(s.cfg.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("summarize request: %w", err)
	}
	defer resp.Body.Close()

	var out chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode summarize response: %w", err)
	}
	if out.Error != nil {
		return "", fmt.Errorf("summarize API error: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("summarize returned no choices (status %d)", resp.StatusCode)
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}
