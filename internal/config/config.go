package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Config holds all runtime configuration for the ingestion quality-check tool.
type Config struct {
	ManifestPath       string `json:"manifest_path"`
	ArtworkDir         string `json:"artwork_dir"`
	StateDir           string `json:"state_dir"`
	ReportDir          string `json:"report_dir"`
	ArchiveDir         string `json:"archive_dir"`
	MemberDBPath       string `json:"member_db_path"`
	HashAlgorithm      string `json:"hash_algorithm"`
	MaxFileSizeBytes   int64  `json:"max_file_size_bytes"`
	HashTimeoutSeconds int    `json:"hash_timeout_seconds"`
	Concurrency        int    `json:"concurrency"`
	DryRun             bool   `json:"dry_run"`
	BatchID            string `json:"batch_id"`
	RetryItemID        string `json:"retry_item_id"`
}

// Default returns a Config populated with sensible defaults.
func Default() *Config {
	return &Config{
		HashAlgorithm:      "sha256",
		MaxFileSizeBytes:   10 * 1024 * 1024 * 1024,
		HashTimeoutSeconds: 120,
		Concurrency:        4,
		StateDir:           "./state",
		ReportDir:          "./reports",
		ArchiveDir:         "./archive",
	}
}

// Load reads a JSON config file and returns a Config with defaults applied.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	applyDefaults(&c)
	return &c, nil
}

func applyDefaults(c *Config) {
	if c.HashAlgorithm == "" {
		c.HashAlgorithm = "sha256"
	}
	if c.MaxFileSizeBytes == 0 {
		c.MaxFileSizeBytes = 10 * 1024 * 1024 * 1024
	}
	if c.HashTimeoutSeconds == 0 {
		c.HashTimeoutSeconds = 120
	}
	if c.Concurrency == 0 {
		c.Concurrency = 4
	}
	if c.StateDir == "" {
		c.StateDir = "./state"
	}
	if c.ReportDir == "" {
		c.ReportDir = "./reports"
	}
	if c.ArchiveDir == "" {
		c.ArchiveDir = "./archive"
	}
}

// Validate checks that required fields are set and semantically valid.
func (c *Config) Validate() error {
	if c.ManifestPath == "" {
		return fmt.Errorf("manifest_path is required")
	}
	if c.ArtworkDir == "" {
		return fmt.Errorf("artwork_dir is required")
	}
	if c.HashAlgorithm != "sha256" && c.HashAlgorithm != "sha512" {
		return fmt.Errorf("hash_algorithm must be sha256 or sha512, got %q", c.HashAlgorithm)
	}
	if c.MaxFileSizeBytes < 0 {
		return fmt.Errorf("max_file_size_bytes must be non-negative")
	}
	if c.HashTimeoutSeconds < 0 {
		return fmt.Errorf("hash_timeout_seconds must be non-negative")
	}
	if c.Concurrency < 1 {
		c.Concurrency = 1
	}
	if c.DryRun && c.RetryItemID != "" {
		return fmt.Errorf("dry-run and retry are mutually exclusive")
	}
	return nil
}

// EnsureDirs creates the state, report, and archive directories.
func (c *Config) EnsureDirs() error {
	for _, dir := range []string{c.StateDir, c.ReportDir, c.ArchiveDir} {
		if dir == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}
	return nil
}

// StateFilePath returns the full path to the idempotency state file.
func (c *Config) StateFilePath() string {
	return filepath.Join(c.StateDir, "ingest_state.json")
}

// AuditLogPath returns the full path to the audit log (JSON Lines).
func (c *Config) AuditLogPath() string {
	return filepath.Join(c.StateDir, "audit.jsonl")
}

// ArchiveRegistryPath returns the full path to the archive registry file.
func (c *Config) ArchiveRegistryPath() string {
	return filepath.Join(c.ArchiveDir, "registry.json")
}
