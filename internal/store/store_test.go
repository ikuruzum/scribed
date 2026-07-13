package store

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSaveAndList(t *testing.T) {
	s := newTestStore(t)

	for _, text := range []string{"first call about an invoice", "second call about a refund"} {
		if _, err := s.Save(Record{SourcePath: "a.wav", Language: "en", Text: text}); err != nil {
			t.Fatalf("save: %v", err)
		}
	}

	got, err := s.List(10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 records, got %d", len(got))
	}
	// List is newest-first.
	if got[0].Text != "second call about a refund" {
		t.Errorf("unexpected ordering: %q", got[0].Text)
	}
}

func TestSearchMatchesAndRanks(t *testing.T) {
	s := newTestStore(t)

	ids := map[string]int64{}
	for path, text := range map[string]string{
		"invoice.wav": "the customer asked about the invoice total and tax",
		"refund.wav":  "the customer wanted a refund on the last order",
		"hello.wav":   "just a friendly hello and goodbye",
	} {
		id, err := s.Save(Record{SourcePath: path, Text: text})
		if err != nil {
			t.Fatalf("save: %v", err)
		}
		ids[path] = id
	}

	results, err := s.Search("invoice", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("want 1 hit for 'invoice', got %d", len(results))
	}
	if results[0].SourcePath != "invoice.wav" {
		t.Errorf("wrong hit: %q", results[0].SourcePath)
	}
	if results[0].Snippet == "" {
		t.Error("expected a non-empty snippet")
	}

	// A term shared by two records should return both.
	results, err = s.Search("customer", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("want 2 hits for 'customer', got %d", len(results))
	}
}

func TestSearchNoMatch(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Save(Record{SourcePath: "a.wav", Text: "nothing relevant here"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	results, err := s.Search("zebra", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("want 0 hits, got %d", len(results))
	}
}
