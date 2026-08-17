package integrity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ingestqc/internal/integrity"
	"ingestqc/internal/manifest"
)

func sha256hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func writeArtwork(t *testing.T, dir, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestCheck_ValidFile(t *testing.T) {
	dir := t.TempDir()
	content := []byte("valid artwork data")
	writeArtwork(t, dir, "art1.tif", content)

	item := manifest.Item{
		ID:                "ART-1",
		FilePath:          "art1.tif",
		ExpectedHash:      sha256hex(content),
		ExpectedSizeBytes: int64(len(content)),
	}
	c := integrity.NewChecker(dir, "sha256", 1<<30, 30*time.Second)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusPassed {
		t.Errorf("expected passed, got %s: %s", res.Status, res.Reason)
	}
	if res.ActualHash != sha256hex(content) {
		t.Errorf("hash mismatch: %s != %s", res.ActualHash, sha256hex(content))
	}
}

func TestCheck_MissingFile(t *testing.T) {
	dir := t.TempDir()
	item := manifest.Item{ID: "ART-2", FilePath: "missing.tif"}
	c := integrity.NewChecker(dir, "sha256", 1<<30, 30*time.Second)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusMissing {
		t.Errorf("expected missing, got %s", res.Status)
	}
}

func TestCheck_HashMismatch(t *testing.T) {
	dir := t.TempDir()
	content := []byte("actual content")
	writeArtwork(t, dir, "art3.tif", content)

	item := manifest.Item{
		ID:           "ART-3",
		FilePath:     "art3.tif",
		ExpectedHash: "0000000000000000000000000000000000000000000000000000000000000000",
	}
	c := integrity.NewChecker(dir, "sha256", 1<<30, 30*time.Second)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusHashMismatch {
		t.Errorf("expected hash_mismatch, got %s", res.Status)
	}
}

func TestCheck_Truncated(t *testing.T) {
	dir := t.TempDir()
	content := []byte("short")
	writeArtwork(t, dir, "art4.tif", content)

	item := manifest.Item{
		ID:                "ART-4",
		FilePath:          "art4.tif",
		ExpectedHash:      sha256hex(content),
		ExpectedSizeBytes: 1024,
	}
	c := integrity.NewChecker(dir, "sha256", 1<<30, 30*time.Second)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusTruncated {
		t.Errorf("expected truncated, got %s: %s", res.Status, res.Reason)
	}
}

func TestCheck_Oversized(t *testing.T) {
	dir := t.TempDir()
	content := []byte("this is more than 4 bytes")
	writeArtwork(t, dir, "art5.tif", content)

	item := manifest.Item{
		ID:                "ART-5",
		FilePath:          "art5.tif",
		ExpectedHash:      sha256hex(content),
		ExpectedSizeBytes: int64(len(content)),
	}
	c := integrity.NewChecker(dir, "sha256", 4, 30*time.Second)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusOversized {
		t.Errorf("expected oversized, got %s", res.Status)
	}
}

func TestCheck_Timeout(t *testing.T) {
	dir := t.TempDir()
	content := []byte("content for timeout test")
	writeArtwork(t, dir, "art6.tif", content)

	item := manifest.Item{
		ID:                "ART-6",
		FilePath:          "art6.tif",
		ExpectedHash:      sha256hex(content),
		ExpectedSizeBytes: int64(len(content)),
	}
	c := integrity.NewChecker(dir, "sha256", 1<<30, -1*time.Nanosecond)
	res := c.Check(context.Background(), item)

	if res.Status != integrity.StatusTimeout {
		t.Errorf("expected timeout, got %s: %s", res.Status, res.Reason)
	}
}
