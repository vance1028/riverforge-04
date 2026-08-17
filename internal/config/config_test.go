package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"ingestqc/internal/config"
)

func TestDefault(t *testing.T) {
	c := config.Default()
	if c.HashAlgorithm != "sha256" {
		t.Errorf("expected sha256, got %s", c.HashAlgorithm)
	}
	if c.Concurrency != 4 {
		t.Errorf("expected concurrency 4, got %d", c.Concurrency)
	}
	if c.MaxFileSizeBytes != 10*1024*1024*1024 {
		t.Errorf("expected 10GiB, got %d", c.MaxFileSizeBytes)
	}
}

func TestLoad_Valid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
		"manifest_path": "/data/manifest.json",
		"artwork_dir": "/data/artworks",
		"member_db_path": "/data/members.json",
		"hash_algorithm": "sha512",
		"max_file_size_bytes": 5368709120,
		"hash_timeout_seconds": 60,
		"concurrency": 8
	}`
	os.WriteFile(path, []byte(content), 0o644)

	c, err := config.Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.HashAlgorithm != "sha512" {
		t.Errorf("expected sha512, got %s", c.HashAlgorithm)
	}
	if c.Concurrency != 8 {
		t.Errorf("expected concurrency 8, got %d", c.Concurrency)
	}
	if c.StateDir != "./state" {
		t.Errorf("expected default state dir, got %s", c.StateDir)
	}
}

func TestLoad_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	os.WriteFile(path, []byte("{invalid json"), 0o644)

	_, err := config.Load(path)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestValidate_MissingFields(t *testing.T) {
	c := config.Default()
	err := c.Validate()
	if err == nil {
		t.Fatal("expected error for missing manifest_path")
	}

	c.ManifestPath = "/manifest.json"
	err = c.Validate()
	if err == nil {
		t.Fatal("expected error for missing artwork_dir")
	}

	c.ArtworkDir = "/artworks"
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate_DryRunAndRetry(t *testing.T) {
	c := config.Default()
	c.ManifestPath = "/m.json"
	c.ArtworkDir = "/art"
	c.DryRun = true
	c.RetryItemID = "ART-001"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error when dry-run and retry are both set")
	}
}
