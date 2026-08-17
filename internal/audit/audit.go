package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Stage identifies which pipeline stage produced an audit entry.
type Stage string

const (
	StageIntegrity Stage = "integrity"
	StageVerify    Stage = "verify"
	StageArchive   Stage = "archive"
)

// Status represents the final disposition of an item.
type Status string

const (
	StatusPassed          Status = "passed"
	StatusFailed          Status = "failed"
	StatusSkipped         Status = "skipped"
	StatusManualReview    Status = "manual_review"
	StatusArchived        Status = "archived"
	StatusAlreadyArchived Status = "already_archived"
)

// Entry is a single line in the audit log.
type Entry struct {
	Timestamp time.Time `json:"timestamp"`
	BatchID   string    `json:"batch_id"`
	ItemID    string    `json:"item_id"`
	Stage     Stage     `json:"stage"`
	Status    Status    `json:"status"`
	Reason    string    `json:"reason,omitempty"`
	Details   string    `json:"details,omitempty"`
}

// Logger writes audit entries as JSON Lines to a file.
type Logger struct {
	path string
	mu   sync.Mutex
	file *os.File
}

// NewLogger opens (or creates) the audit log file for appending.
func NewLogger(path string) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create audit dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	return &Logger{path: path, file: f}, nil
}

// Log appends a single entry to the audit log.
func (l *Logger) Log(entry Entry) error {
	if l == nil || l.file == nil {
		return nil
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now()
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal audit entry: %w", err)
	}
	data = append(data, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.file.Write(data)
	return err
}

// Close closes the underlying audit log file.
func (l *Logger) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	return l.file.Close()
}

// ReportItem is a per-item summary in the ingestion report.
type ReportItem struct {
	ItemID string `json:"item_id"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Status string `json:"status"`
	Stage  string `json:"stage"`
	Reason string `json:"reason,omitempty"`
}

// Report summarizes the outcome of an ingestion batch.
type Report struct {
	BatchID         string       `json:"batch_id"`
	GeneratedAt     time.Time    `json:"generated_at"`
	DryRun          bool         `json:"dry_run"`
	Total           int          `json:"total"`
	Passed          int          `json:"passed"`
	Failed          int          `json:"failed"`
	Skipped         int          `json:"skipped"`
	ManualReview    int          `json:"manual_review"`
	Archived        int          `json:"archived"`
	AlreadyArchived int          `json:"already_archived"`
	EstimatedIngest int          `json:"estimated_ingest"`
	Items           []ReportItem `json:"items"`
}

// NewReport creates a new empty report for the given batch.
func NewReport(batchID string, dryRun bool) *Report {
	return &Report{
		BatchID:     batchID,
		GeneratedAt: time.Now(),
		DryRun:      dryRun,
		Items:       []ReportItem{},
	}
}

// AddItem records a per-item result and updates summary counters.
func (r *Report) AddItem(item ReportItem) {
	r.Items = append(r.Items, item)
	r.Total++
	switch Status(item.Status) {
	case StatusPassed:
		r.Passed++
	case StatusFailed:
		r.Failed++
	case StatusSkipped:
		r.Skipped++
	case StatusManualReview:
		r.ManualReview++
	case StatusArchived:
		r.Archived++
	case StatusAlreadyArchived:
		r.AlreadyArchived++
	}
	if Status(item.Status) == StatusPassed || Status(item.Status) == StatusArchived {
		r.EstimatedIngest++
	}
}

// Text returns a human-readable summary of the report.
func (r *Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "=== 入库质检报告 ===\n")
	fmt.Fprintf(&b, "批次: %s\n", r.BatchID)
	fmt.Fprintf(&b, "生成时间: %s\n", r.GeneratedAt.Format("2006-01-02 15:04:05"))
	if r.DryRun {
		fmt.Fprintf(&b, "模式: 预演 (dry-run)\n")
	} else {
		fmt.Fprintf(&b, "模式: 正式\n")
	}
	fmt.Fprintf(&b, "总数: %d\n", r.Total)
	fmt.Fprintf(&b, "通过: %d | 失败: %d | 跳过: %d | 待人工复核: %d\n",
		r.Passed, r.Failed, r.Skipped, r.ManualReview)
	fmt.Fprintf(&b, "已入库: %d | 已存在(跳过): %d\n", r.Archived, r.AlreadyArchived)
	fmt.Fprintf(&b, "预计入库数量: %d\n", r.EstimatedIngest)
	if len(r.Items) > 0 {
		fmt.Fprintf(&b, "\n--- 逐件明细 ---\n")
		for _, item := range r.Items {
			if item.Reason != "" {
				fmt.Fprintf(&b, "  [%s] %s (%s) — %s: %s\n",
					item.Status, item.ItemID, item.Title, item.Stage, item.Reason)
			} else {
				fmt.Fprintf(&b, "  [%s] %s (%s) — %s\n",
					item.Status, item.ItemID, item.Title, item.Stage)
			}
		}
	}
	return b.String()
}

// WriteReport writes the report as both JSON and text files to the given directory.
func WriteReport(r *Report, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create report dir: %w", err)
	}
	jsonData, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), jsonData, 0o644); err != nil {
		return fmt.Errorf("write report json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.txt"), []byte(r.Text()), 0o644); err != nil {
		return fmt.Errorf("write report txt: %w", err)
	}
	return nil
}
