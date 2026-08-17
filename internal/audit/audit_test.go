package audit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ingestqc/internal/audit"
)

func TestLogger_Log(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	logger, err := audit.NewLogger(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := []audit.Entry{
		{BatchID: "B1", ItemID: "A1", Stage: audit.StageIntegrity, Status: audit.StatusPassed},
		{BatchID: "B1", ItemID: "A2", Stage: audit.StageVerify, Status: audit.StatusFailed, Reason: "missing field"},
	}
	for _, e := range entries {
		if err := logger.Log(e); err != nil {
			t.Fatalf("log error: %v", err)
		}
	}
	logger.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if !strings.Contains(lines[1], "missing field") {
		t.Error("expected reason in second line")
	}
}

func TestReport_AddItem(t *testing.T) {
	r := audit.NewReport("BATCH-1", false)
	r.AddItem(audit.ReportItem{ItemID: "A1", Status: string(audit.StatusPassed)})
	r.AddItem(audit.ReportItem{ItemID: "A2", Status: string(audit.StatusArchived)})
	r.AddItem(audit.ReportItem{ItemID: "A3", Status: string(audit.StatusFailed)})
	r.AddItem(audit.ReportItem{ItemID: "A4", Status: string(audit.StatusAlreadyArchived)})

	if r.Total != 4 {
		t.Errorf("expected total 4, got %d", r.Total)
	}
	if r.Passed != 1 {
		t.Errorf("expected passed 1, got %d", r.Passed)
	}
	if r.Archived != 1 {
		t.Errorf("expected archived 1, got %d", r.Archived)
	}
	if r.Failed != 1 {
		t.Errorf("expected failed 1, got %d", r.Failed)
	}
	if r.AlreadyArchived != 1 {
		t.Errorf("expected already_archived 1, got %d", r.AlreadyArchived)
	}
	if r.EstimatedIngest != 2 {
		t.Errorf("expected estimated_ingest 2 (passed+archived), got %d", r.EstimatedIngest)
	}
}

func TestReport_Text(t *testing.T) {
	r := audit.NewReport("BATCH-1", true)
	r.AddItem(audit.ReportItem{ItemID: "A1", Title: "春风图", Author: "张三", Status: string(audit.StatusPassed), Stage: "archive"})

	text := r.Text()
	if !strings.Contains(text, "BATCH-1") {
		t.Error("expected batch ID in text")
	}
	if !strings.Contains(text, "预演") {
		t.Error("expected dry-run indicator in text")
	}
	if !strings.Contains(text, "春风图") {
		t.Error("expected item title in text")
	}
}

func TestWriteReport(t *testing.T) {
	dir := t.TempDir()
	r := audit.NewReport("BATCH-1", false)
	r.AddItem(audit.ReportItem{ItemID: "A1", Title: "Test", Status: string(audit.StatusPassed)})

	if err := audit.WriteReport(r, dir); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.json")); err != nil {
		t.Error("expected report.json to exist")
	}
	if _, err := os.Stat(filepath.Join(dir, "report.txt")); err != nil {
		t.Error("expected report.txt to exist")
	}
}
