package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// CopyrightStatus represents the copyright authorization state of an artwork.
type CopyrightStatus string

const (
	CopyrightAuthorized CopyrightStatus = "authorized"
	CopyrightPending    CopyrightStatus = "pending"
	CopyrightRestricted CopyrightStatus = "restricted"
	CopyrightUnknown    CopyrightStatus = "unknown"
)

// Item represents a single artwork entry in the ingestion manifest.
type Item struct {
	ID                string          `json:"id"`
	Author            string          `json:"author"`
	Title             string          `json:"title"`
	Year              string          `json:"year"`
	ExhibitionSession string          `json:"exhibition_session"`
	CopyrightStatus   CopyrightStatus `json:"copyright_status"`
	FilePath          string          `json:"file_path"`
	ExpectedHash      string          `json:"expected_hash"`
	ExpectedSizeBytes int64           `json:"expected_size_bytes"`
}

// Manifest is the top-level structure of the ingestion manifest file.
type Manifest struct {
	BatchID string `json:"batch_id"`
	Items   []Item `json:"items"`
}

// Load reads and parses a manifest JSON file.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read manifest %s: %w", path, err)
	}
	return Parse(data)
}

// Parse validates and parses manifest data from a byte slice.
func Parse(data []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if m.BatchID == "" {
		return nil, fmt.Errorf("manifest batch_id is required")
	}
	if len(m.Items) == 0 {
		return nil, fmt.Errorf("manifest has no items")
	}
	seen := make(map[string]int)
	for i, item := range m.Items {
		if item.ID == "" {
			return nil, fmt.Errorf("item at index %d has empty id", i)
		}
		if prev, ok := seen[item.ID]; ok {
			return nil, fmt.Errorf("duplicate item id %q at indices %d and %d", item.ID, prev, i)
		}
		seen[item.ID] = i
	}
	return &m, nil
}

// FindByID returns the item with the given ID and true, or nil and false.
func (m *Manifest) FindByID(id string) (*Item, bool) {
	for i := range m.Items {
		if m.Items[i].ID == id {
			return &m.Items[i], true
		}
	}
	return nil, false
}

// NormalizeHash strips any algorithm prefix (e.g. "sha256:") from a hash string.
func NormalizeHash(h string) string {
	h = strings.TrimSpace(h)
	lower := strings.ToLower(h)
	for _, prefix := range []string{"sha256:", "sha512:"} {
		if strings.HasPrefix(lower, prefix) {
			return h[len(prefix):]
		}
	}
	return h
}
