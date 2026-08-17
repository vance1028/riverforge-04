package verify

import (
	"fmt"
	"strings"
	"sync"

	"ingestqc/internal/manifest"
	"ingestqc/internal/members"
)

// FieldError describes a single metadata field validation error.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Result holds the outcome of metadata verification for one item.
type Result struct {
	ItemID            string          `json:"item_id"`
	Valid             bool            `json:"valid"`
	FieldErrors       []FieldError    `json:"field_errors,omitempty"`
	AuthorMatched     bool            `json:"author_matched"`
	AuthorMember      *members.Member `json:"author_member,omitempty"`
	AuthorSuggestions []string        `json:"author_suggestions,omitempty"`
	IsDuplicate       bool            `json:"is_duplicate"`
	DuplicateOf       string          `json:"duplicate_of,omitempty"`
	Warnings          []string        `json:"warnings,omitempty"`
}

// Verifier checks metadata completeness, author membership, and duplicates.
type Verifier struct {
	memberDB  *members.Database
	mu        sync.Mutex
	seen      map[string]string
	titleSeen map[string][]string
}

// NewVerifier creates a new metadata verifier.
func NewVerifier(memberDB *members.Database) *Verifier {
	return &Verifier{
		memberDB:  memberDB,
		seen:      make(map[string]string),
		titleSeen: make(map[string][]string),
	}
}

// Reset clears the duplicate-tracking state for a fresh batch.
func (v *Verifier) Reset() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.seen = make(map[string]string)
	v.titleSeen = make(map[string][]string)
}

// Verify checks a single item's metadata.
func (v *Verifier) Verify(item manifest.Item) Result {
	v.mu.Lock()
	defer v.mu.Unlock()

	res := Result{ItemID: item.ID, Valid: true}

	res.FieldErrors = checkRequiredFields(item)
	if len(res.FieldErrors) > 0 {
		res.Valid = false
	}

	if !isValidCopyrightStatus(item.CopyrightStatus) {
		res.FieldErrors = append(res.FieldErrors, FieldError{
			Field:   "copyright_status",
			Message: fmt.Sprintf("invalid status %q; expected authorized, pending, restricted, or unknown", item.CopyrightStatus),
		})
		res.Valid = false
	}

	if v.memberDB != nil && v.memberDB.HasMembers() {
		match := v.memberDB.Match(item.Author)
		if match.Found {
			res.AuthorMatched = true
			res.AuthorMember = match.Member
		} else {
			res.AuthorMatched = false
			res.AuthorSuggestions = match.Suggestions
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("author %q not found in member database", item.Author))
		}
	}

	titleLower := strings.ToLower(strings.TrimSpace(item.Title))
	authorLower := strings.ToLower(strings.TrimSpace(item.Author))
	key := titleLower + "|" + authorLower

	if existingID, ok := v.seen[key]; ok && existingID != item.ID {
		res.IsDuplicate = true
		res.DuplicateOf = existingID
		res.Valid = false
	}
	if _, ok := v.seen[key]; !ok {
		v.seen[key] = item.ID
	}

	v.titleSeen[titleLower] = append(v.titleSeen[titleLower], item.ID)
	if ids := v.titleSeen[titleLower]; len(ids) > 1 {
		for _, id := range ids {
			if id != item.ID {
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("title %q also registered under another author (item %s)", item.Title, id))
				break
			}
		}
	}

	return res
}

func checkRequiredFields(item manifest.Item) []FieldError {
	var errs []FieldError
	if strings.TrimSpace(item.Author) == "" {
		errs = append(errs, FieldError{Field: "author", Message: "author is required"})
	}
	if strings.TrimSpace(item.Title) == "" {
		errs = append(errs, FieldError{Field: "title", Message: "title is required"})
	}
	if strings.TrimSpace(item.Year) == "" {
		errs = append(errs, FieldError{Field: "year", Message: "year is required"})
	}
	if strings.TrimSpace(item.ExhibitionSession) == "" {
		errs = append(errs, FieldError{Field: "exhibition_session", Message: "exhibition_session is required"})
	}
	if strings.TrimSpace(item.FilePath) == "" {
		errs = append(errs, FieldError{Field: "file_path", Message: "file_path is required"})
	}
	if strings.TrimSpace(item.ExpectedHash) == "" {
		errs = append(errs, FieldError{Field: "expected_hash", Message: "expected_hash is required"})
	}
	return errs
}

func isValidCopyrightStatus(s manifest.CopyrightStatus) bool {
	switch s {
	case manifest.CopyrightAuthorized, manifest.CopyrightPending,
		manifest.CopyrightRestricted, manifest.CopyrightUnknown:
		return true
	}
	return false
}
