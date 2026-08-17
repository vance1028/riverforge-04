package members

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Member represents a CAA member's academic profile.
type Member struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Affiliation string `json:"affiliation"`
	Expertise   string `json:"expertise"`
}

// Database is the in-memory representation of the member database.
type Database struct {
	Members []Member `json:"members"`
}

// Load reads a member database JSON file.
func Load(path string) (*Database, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read member db %s: %w", path, err)
	}
	var db Database
	if err := json.Unmarshal(data, &db); err != nil {
		return nil, fmt.Errorf("parse member db: %w", err)
	}
	return &db, nil
}

// Empty returns an empty member database.
func Empty() *Database {
	return &Database{}
}

// Lookup performs an exact case-insensitive name match.
func (db *Database) Lookup(name string) (*Member, bool) {
	target := strings.ToLower(strings.TrimSpace(name))
	for i := range db.Members {
		if strings.ToLower(strings.TrimSpace(db.Members[i].Name)) == target {
			return &db.Members[i], true
		}
	}
	return nil, false
}

// MatchResult holds the outcome of an author-name match.
type MatchResult struct {
	Found       bool
	Member      *Member
	Suggestions []string
}

// Match looks up an author by name, returning the member and similar-name suggestions.
func (db *Database) Match(name string) MatchResult {
	if m, ok := db.Lookup(name); ok {
		return MatchResult{Found: true, Member: m}
	}
	target := strings.ToLower(strings.TrimSpace(name))
	var suggestions []string
	for _, m := range db.Members {
		cand := strings.ToLower(strings.TrimSpace(m.Name))
		if target != "" && (strings.Contains(cand, target) || strings.Contains(target, cand)) {
			suggestions = append(suggestions, m.Name)
		}
	}
	return MatchResult{Found: false, Suggestions: suggestions}
}

// HasMembers returns true if the database contains at least one member.
func (db *Database) HasMembers() bool {
	return len(db.Members) > 0
}
