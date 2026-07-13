package summarize

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ikuruzum/scribed/internal/config"
)

func TestEnabled(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Summarize
		want bool
	}{
		{"off by default", config.Summarize{}, false},
		{"enabled but no key", config.Summarize{Enabled: true, BaseURL: "x"}, false},
		{"enabled with key", config.Summarize{Enabled: true, BaseURL: "x", APIKey: "k"}, true},
	}
	for _, c := range cases {
		if got := New(c.cfg).Enabled(); got != c.want {
			t.Errorf("%s: Enabled()=%v want %v", c.name, got, c.want)
		}
	}
}

// TestSummarizeRequestAndResponse verifies, without any real API key or network,
// that Summarize builds a correct OpenAI-compatible request and parses the reply.
func TestSummarizeRequestAndResponse(t *testing.T) {
	var gotAuth, gotPath, gotModel, gotSystem, gotUser string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")

		body, _ := io.ReadAll(r.Body)
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role, Content string
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("server got invalid JSON: %v", err)
		}
		gotModel = req.Model
		for _, m := range req.Messages {
			switch m.Role {
			case "system":
				gotSystem = m.Content
			case "user":
				gotUser = m.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"key point: the invoice is unpaid"}}]}`)
	}))
	defer srv.Close()

	s := New(config.Summarize{
		Enabled: true,
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Model:   "gpt-4o-mini",
		Prompt:  "Summarize this.",
	})

	got, err := s.Summarize(context.Background(), "the customer says the invoice is unpaid")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}

	if got != "key point: the invoice is unpaid" {
		t.Errorf("unexpected summary: %q", got)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("auth = %q, want Bearer test-key", gotAuth)
	}
	if gotModel != "gpt-4o-mini" {
		t.Errorf("model = %q", gotModel)
	}
	if gotSystem != "Summarize this." {
		t.Errorf("system prompt = %q", gotSystem)
	}
	if !strings.Contains(gotUser, "invoice is unpaid") {
		t.Errorf("user message did not carry the transcript: %q", gotUser)
	}
}

// TestSummarizeAPIError verifies that an API-level error is surfaced.
func TestSummarizeAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"invalid api key"}}`)
	}))
	defer srv.Close()

	s := New(config.Summarize{Enabled: true, BaseURL: srv.URL, APIKey: "bad", Model: "m"})
	_, err := s.Summarize(context.Background(), "hi")
	if err == nil || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("expected surfaced API error, got %v", err)
	}
}

// TestSummarizeDisabled verifies the guard when summarization is not configured.
func TestSummarizeDisabled(t *testing.T) {
	s := New(config.Summarize{})
	if _, err := s.Summarize(context.Background(), "hi"); err == nil {
		t.Fatal("expected error when summarization is disabled")
	}
}
