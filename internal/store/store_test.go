package store_test

import (
	"path/filepath"
	"testing"

	"ingestqc/internal/store"
)

func TestStore_MarkAndIsArchived(t *testing.T) {
	s, err := store.New(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if s.IsArchived("A1", "hash123") {
		t.Error("expected not archived initially")
	}

	s.MarkArchived("A1", "BATCH-1", "hash123")

	if !s.IsArchived("A1", "hash123") {
		t.Error("expected archived after marking")
	}
}

func TestStore_DifferentHash(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "state.json"))
	s.MarkArchived("A1", "BATCH-1", "hash123")

	if s.IsArchived("A1", "different") {
		t.Error("expected not archived with different hash")
	}
}

func TestStore_Persist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s1, _ := store.New(path)
	s1.MarkArchived("A1", "BATCH-1", "hash123")
	s1.MarkFailed("A2", "BATCH-1")
	s1.Save()

	s2, _ := store.New(path)
	if !s2.IsArchived("A1", "hash123") {
		t.Error("expected A1 archived after reload")
	}
	rec, ok := s2.Get("A2")
	if !ok {
		t.Fatal("expected A2 record to exist")
	}
	if rec.Status != "failed" {
		t.Errorf("expected failed, got %s", rec.Status)
	}
}

func TestStore_ManualReview(t *testing.T) {
	s, _ := store.New(filepath.Join(t.TempDir(), "state.json"))
	s.MarkFailed("A1", "BATCH-1")
	count := s.IncrementRetry("A1")
	if count != 1 {
		t.Errorf("expected retry count 1, got %d", count)
	}
	s.MarkManualReview("A1", "BATCH-1")

	rec, ok := s.Get("A1")
	if !ok {
		t.Fatal("expected record to exist")
	}
	if !rec.ManualReview {
		t.Error("expected manual_review flag")
	}
	if rec.Status != "manual_review" {
		t.Errorf("expected manual_review, got %s", rec.Status)
	}
}
