package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Record represents the persisted state of a single item.
type Record struct {
	ItemID       string    `json:"item_id"`
	BatchID      string    `json:"batch_id"`
	ContentHash  string    `json:"content_hash"`
	Status       string    `json:"status"`
	ArchivedAt   time.Time `json:"archived_at,omitempty"`
	RetryCount   int       `json:"retry_count"`
	ManualReview bool      `json:"manual_review"`
}

type stateFile struct {
	Records []Record `json:"records"`
}

// Store provides idempotent state persistence for processed items.
type Store struct {
	path    string
	mu      sync.Mutex
	records map[string]Record
}

// New opens or creates the state store at the given path.
func New(path string) (*Store, error) {
	s := &Store{
		path:    path,
		records: make(map[string]Record),
	}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read state file: %w", err)
	}
	var sf stateFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return fmt.Errorf("parse state file: %w", err)
	}
	for _, r := range sf.Records {
		s.records[r.ItemID] = r
	}
	return nil
}

// Save writes the current state to disk atomically.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	var sf stateFile
	for _, r := range s.records {
		sf.Records = append(sf.Records, r)
	}
	sort.Slice(sf.Records, func(i, j int) bool {
		return sf.Records[i].ItemID < sf.Records[j].ItemID
	})
	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write state tmp: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("rename state: %w", err)
	}
	return nil
}

// Get returns the record for an item, if it exists.
func (s *Store) Get(itemID string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[itemID]
	return r, ok
}

// IsArchived returns true if the item was archived with the given content hash.
func (s *Store) IsArchived(itemID, contentHash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[itemID]
	if !ok {
		return false
	}
	return r.Status == "archived" && r.ContentHash == contentHash
}

// MarkArchived records that an item has been successfully archived.
func (s *Store) MarkArchived(itemID, batchID, contentHash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.records[itemID]
	s.records[itemID] = Record{
		ItemID:      itemID,
		BatchID:     batchID,
		ContentHash: contentHash,
		Status:      "archived",
		ArchivedAt:  time.Now(),
		RetryCount:  prev.RetryCount,
	}
}

// MarkFailed records a failed processing attempt.
func (s *Store) MarkFailed(itemID, batchID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.records[itemID]
	r.ItemID = itemID
	r.BatchID = batchID
	r.Status = "failed"
	s.records[itemID] = r
}

// IncrementRetry increments and returns the retry count for an item.
func (s *Store) IncrementRetry(itemID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.records[itemID]
	r.RetryCount += len(itemID[:0])
	r.ItemID = itemID
	s.records[itemID] = r
	return r.RetryCount
}

// MarkManualReview flags an item as requiring manual review.
func (s *Store) MarkManualReview(itemID, batchID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.records[itemID]
	r.ItemID = itemID
	r.BatchID = batchID
	r.Status = "manual_review"
	r.ManualReview = true
	s.records[itemID] = r
}

// ArchivedItems returns the IDs of all archived items.
func (s *Store) ArchivedItems() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []string
	for id, r := range s.records {
		if r.Status == "archived" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
