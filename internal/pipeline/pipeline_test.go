package pipeline_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"ingestqc/internal/audit"
	"ingestqc/internal/config"
	"ingestqc/internal/manifest"
	"ingestqc/internal/pipeline"
)

func sha256hex(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func makeItem(id, title, author, filename string) manifest.Item {
	content := []byte("artwork content for " + id)
	return manifest.Item{
		ID:                id,
		Author:            author,
		Title:             title,
		Year:              "2024",
		ExhibitionSession: "第十四届全国美展",
		CopyrightStatus:   manifest.CopyrightAuthorized,
		FilePath:          filename,
		ExpectedHash:      sha256hex(content),
		ExpectedSizeBytes: int64(len(content)),
	}
}

type env struct {
	cfg        *config.Config
	artworkDir string
}

func setup(t *testing.T, items ...manifest.Item) *env {
	t.Helper()
	dir := t.TempDir()
	artworkDir := filepath.Join(dir, "artworks")
	os.MkdirAll(artworkDir, 0o755)

	for _, item := range items {
		if item.FilePath != "" && item.ExpectedHash != "" {
			content := []byte("artwork content for " + item.ID)
			os.WriteFile(filepath.Join(artworkDir, item.FilePath), content, 0o644)
		}
	}

	mf := manifest.Manifest{BatchID: "TEST-BATCH", Items: items}
	mfPath := filepath.Join(dir, "manifest.json")
	data, _ := json.Marshal(mf)
	os.WriteFile(mfPath, data, 0o644)

	memberPath := filepath.Join(dir, "members.json")
	memberData, _ := json.Marshal(map[string]any{
		"members": []map[string]string{
			{"id": "M001", "name": "张三", "title": "一级美术师"},
		},
	})
	os.WriteFile(memberPath, memberData, 0o644)

	cfg := &config.Config{
		ManifestPath:       mfPath,
		ArtworkDir:         artworkDir,
		StateDir:           filepath.Join(dir, "state"),
		ReportDir:          filepath.Join(dir, "reports"),
		ArchiveDir:         filepath.Join(dir, "archive"),
		MemberDBPath:       memberPath,
		HashAlgorithm:      "sha256",
		MaxFileSizeBytes:   10 * 1024 * 1024 * 1024,
		HashTimeoutSeconds: 30,
		Concurrency:        2,
	}

	return &env{cfg: cfg, artworkDir: artworkDir}
}

func TestPipeline_DryRun(t *testing.T) {
	e := setup(t,
		makeItem("A1", "春风图", "张三", "a1.tif"),
		makeItem("A2", "秋韵图", "张三", "a2.tif"),
	)
	e.cfg.DryRun = true

	p, err := pipeline.New(context.Background(), e.cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !result.Report.DryRun {
		t.Error("expected dry-run flag")
	}
	if result.Report.Passed != 2 {
		t.Errorf("expected 2 passed, got %d", result.Report.Passed)
	}
	if result.Report.EstimatedIngest != 2 {
		t.Errorf("expected estimated ingest 2, got %d", result.Report.EstimatedIngest)
	}

	entries, _ := os.ReadDir(e.cfg.ArchiveDir)
	if len(entries) != 0 {
		t.Errorf("expected no archive files in dry-run, got %d", len(entries))
	}
}

func TestPipeline_FormalRun(t *testing.T) {
	e := setup(t,
		makeItem("A1", "春风图", "张三", "a1.tif"),
		makeItem("A2", "秋韵图", "张三", "a2.tif"),
	)

	p, err := pipeline.New(context.Background(), e.cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Report.Archived != 2 {
		t.Errorf("expected 2 archived, got %d", result.Report.Archived)
	}

	archiveBatchDir := filepath.Join(e.cfg.ArchiveDir, "TEST-BATCH")
	entries, _ := os.ReadDir(archiveBatchDir)
	if len(entries) != 2 {
		t.Errorf("expected 2 archived files, got %d", len(entries))
	}

	if _, err := os.Stat(e.cfg.AuditLogPath()); err != nil {
		t.Error("expected audit log to exist")
	}
}

func TestPipeline_Idempotent(t *testing.T) {
	e := setup(t,
		makeItem("A1", "春风图", "张三", "a1.tif"),
		makeItem("A2", "秋韵图", "张三", "a2.tif"),
	)

	p1, _ := pipeline.New(context.Background(), e.cfg)
	r1, err := p1.Run(context.Background())
	if err != nil {
		t.Fatalf("first run error: %v", err)
	}
	if r1.Report.Archived != 2 {
		t.Fatalf("expected 2 archived on first run, got %d", r1.Report.Archived)
	}

	p2, _ := pipeline.New(context.Background(), e.cfg)
	r2, err := p2.Run(context.Background())
	if err != nil {
		t.Fatalf("second run error: %v", err)
	}

	if r2.Report.AlreadyArchived != 2 {
		t.Errorf("expected 2 already_archived on second run, got %d", r2.Report.AlreadyArchived)
	}
	if r2.Report.Archived != 0 {
		t.Errorf("expected 0 newly archived on second run, got %d", r2.Report.Archived)
	}

	archiveBatchDir := filepath.Join(e.cfg.ArchiveDir, "TEST-BATCH")
	entries, _ := os.ReadDir(archiveBatchDir)
	if len(entries) != 2 {
		t.Errorf("expected 2 archive files (no duplicates), got %d", len(entries))
	}
}

func TestPipeline_Retry_ManualReview(t *testing.T) {
	e := setup(t, makeItem("A1", "春风图", "张三", "a1.tif"))

	os.WriteFile(filepath.Join(e.artworkDir, "a1.tif"), []byte("corrupted"), 0o644)

	p1, _ := pipeline.New(context.Background(), e.cfg)
	r1, err := p1.Run(context.Background())
	if err != nil {
		t.Fatalf("first run error: %v", err)
	}
	if r1.Report.Failed != 1 {
		t.Fatalf("expected 1 failed on first run, got %d", r1.Report.Failed)
	}

	e.cfg.RetryItemID = "A1"
	p2, _ := pipeline.New(context.Background(), e.cfg)
	r2, err := p2.Run(context.Background())
	if err != nil {
		t.Fatalf("retry error: %v", err)
	}
	if r2.Report.ManualReview != 1 {
		t.Errorf("expected 1 manual_review after failed retry, got %d", r2.Report.ManualReview)
	}

	content := []byte("artwork content for A1")
	os.WriteFile(filepath.Join(e.artworkDir, "a1.tif"), content, 0o644)
	e.cfg.RetryItemID = "A1"
	p3, _ := pipeline.New(context.Background(), e.cfg)
	r3, err := p3.Run(context.Background())
	if err != nil {
		t.Fatalf("second retry error: %v", err)
	}
	if r3.Report.Archived != 1 {
		t.Errorf("expected 1 archived after successful retry, got %d (status=%s)",
			r3.Report.Archived, r3.Results[0].Status)
	}
}

func TestPipeline_Cancel(t *testing.T) {
	items := make([]manifest.Item, 10)
	for i := 0; i < 10; i++ {
		items[i] = makeItem(
			fmt.Sprintf("A%d", i),
			fmt.Sprintf("作品%d", i),
			"张三",
			fmt.Sprintf("a%d.tif", i),
		)
	}
	e := setup(t, items...)
	e.cfg.Concurrency = 1

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	p, _ := pipeline.New(context.Background(), e.cfg)
	result, err := p.Run(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Report.Skipped != 10 {
		t.Errorf("expected 10 skipped after cancellation, got %d (passed=%d, failed=%d)",
			result.Report.Skipped, result.Report.Passed, result.Report.Failed)
	}
}

func TestPipeline_Concurrent(t *testing.T) {
	items := make([]manifest.Item, 20)
	for i := 0; i < 20; i++ {
		items[i] = makeItem(
			fmt.Sprintf("CC%d", i),
			fmt.Sprintf("并发作品%d", i),
			"张三",
			fmt.Sprintf("cc%d.tif", i),
		)
	}
	e := setup(t, items...)
	e.cfg.Concurrency = 8
	e.cfg.DryRun = true

	p, _ := pipeline.New(context.Background(), e.cfg)
	result, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Report.Passed != 20 {
		t.Errorf("expected 20 passed, got %d", result.Report.Passed)
	}

	seen := make(map[string]bool)
	for _, r := range result.Results {
		seen[r.Item.ID] = true
	}
	if len(seen) != 20 {
		t.Errorf("expected 20 unique item results, got %d", len(seen))
	}
}

func TestPipeline_MissingFile_Fails(t *testing.T) {
	e := setup(t, makeItem("A1", "春风图", "张三", "a1.tif"))

	os.Remove(filepath.Join(e.artworkDir, "a1.tif"))

	p, _ := pipeline.New(context.Background(), e.cfg)
	result, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Report.Failed != 1 {
		t.Errorf("expected 1 failed for missing file, got %d", result.Report.Failed)
	}
	if result.Results[0].Stage != audit.StageIntegrity {
		t.Errorf("expected integrity stage, got %s", result.Results[0].Stage)
	}
}
