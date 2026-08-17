package pipeline

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"ingestqc/internal/audit"
	"ingestqc/internal/config"
	"ingestqc/internal/integrity"
	"ingestqc/internal/manifest"
	"ingestqc/internal/members"
	"ingestqc/internal/store"
	"ingestqc/internal/verify"
)

// ItemResult holds the full result for a single processed item.
type ItemResult struct {
	Item      manifest.Item
	Integrity integrity.Result
	Verify    verify.Result
	Status    audit.Status
	Reason    string
	Stage     audit.Stage
	Archived  bool
}

// BatchResult holds results for an entire batch.
type BatchResult struct {
	BatchID string
	Results []ItemResult
	Report  *audit.Report
}

// Pipeline orchestrates the three-stage ingestion quality check.
type Pipeline struct {
	cfg         *config.Config
	manifest    *manifest.Manifest
	checker     *integrity.Checker
	verifier    *verify.Verifier
	auditor     *audit.Logger
	store       *store.Store
	memberDB    *members.Database
	dryRun      bool
	batchID     string
	retryItemID string
	regMu       sync.Mutex
}

// New creates a new Pipeline from the given config, loading all required resources.
func New(ctx context.Context, cfg *config.Config) (*Pipeline, error) {
	mf, err := manifest.Load(cfg.ManifestPath)
	if err != nil {
		return nil, fmt.Errorf("load manifest: %w", err)
	}

	batchID := cfg.BatchID
	if batchID == "" {
		batchID = mf.BatchID
	}

	var memberDB *members.Database
	if cfg.MemberDBPath != "" {
		memberDB, err = members.Load(cfg.MemberDBPath)
		if err != nil {
			return nil, fmt.Errorf("load member db: %w", err)
		}
	} else {
		memberDB = members.Empty()
	}

	if err := cfg.EnsureDirs(); err != nil {
		return nil, fmt.Errorf("ensure dirs: %w", err)
	}

	st, err := store.New(cfg.StateFilePath())
	if err != nil {
		return nil, fmt.Errorf("init state store: %w", err)
	}

	checker := integrity.NewChecker(
		cfg.ArtworkDir,
		cfg.HashAlgorithm,
		cfg.MaxFileSizeBytes,
		time.Duration(cfg.HashTimeoutSeconds)*time.Second,
	)

	verifier := verify.NewVerifier(memberDB)

	var auditor *audit.Logger
	if !cfg.DryRun {
		auditor, err = audit.NewLogger(cfg.AuditLogPath())
		if err != nil {
			return nil, fmt.Errorf("init audit logger: %w", err)
		}
	}

	return &Pipeline{
		cfg:         cfg,
		manifest:    mf,
		checker:     checker,
		verifier:    verifier,
		auditor:     auditor,
		store:       st,
		memberDB:    memberDB,
		dryRun:      cfg.DryRun,
		batchID:     batchID,
		retryItemID: cfg.RetryItemID,
	}, nil
}

// Close releases resources held by the pipeline.
func (p *Pipeline) Close() error {
	if p.auditor != nil {
		return p.auditor.Close()
	}
	return nil
}

// Run executes the pipeline and returns the batch result.
func (p *Pipeline) Run(ctx context.Context) (*BatchResult, error) {
	defer p.Close()

	if p.retryItemID != "" {
		return p.runRetry(ctx)
	}
	return p.runBatch(ctx)
}

func (p *Pipeline) runBatch(ctx context.Context) (*BatchResult, error) {
	items := p.manifest.Items
	results := make([]ItemResult, len(items))

	p.processItems(ctx, items, results)

	report := audit.NewReport(p.batchID, p.dryRun)
	p.buildReport(results, report)

	if !p.dryRun {
		if err := p.store.Save(); err != nil {
			_ = audit.WriteReport(report, p.cfg.ReportDir)
			return &BatchResult{BatchID: p.batchID, Results: results, Report: report},
				fmt.Errorf("save state: %w", err)
		}
	}

	if err := audit.WriteReport(report, p.cfg.ReportDir); err != nil {
		return &BatchResult{BatchID: p.batchID, Results: results, Report: report},
			fmt.Errorf("write report: %w", err)
	}

	return &BatchResult{BatchID: p.batchID, Results: results, Report: report}, nil
}

func (p *Pipeline) processItems(ctx context.Context, items []manifest.Item, results []ItemResult) {
	concurrency := p.cfg.Concurrency
	if concurrency > len(items) {
		concurrency = len(items)
	}
	if concurrency < 1 {
		concurrency = 1
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for i, item := range items {
		if err := ctx.Err(); err != nil {
			p.markSkipped(results, items, i)
			break
		}

		select {
		case <-ctx.Done():
			p.markSkipped(results, items, i)
		case sem <- struct{}{}:
			wg.Add(1)
			go func(idx int, it manifest.Item) {
				defer wg.Done()
				defer func() { <-sem }()

				res := p.processItem(ctx, it)
				results[idx] = res

				if !p.dryRun && p.auditor != nil {
					_ = p.auditor.Log(audit.Entry{
						Timestamp: time.Now(),
						BatchID:   p.batchID,
						ItemID:    it.ID,
						Stage:     res.Stage,
						Status:    res.Status,
						Reason:    res.Reason,
					})
				}
			}(i, item)
			continue
		}
		break
	}

	wg.Wait()
}

func (p *Pipeline) markSkipped(results []ItemResult, items []manifest.Item, from int) {
	for j := from; j < len(items); j++ {
		results[j] = ItemResult{
			Item:   items[j],
			Status: audit.StatusSkipped,
			Reason: "cancelled",
			Stage:  audit.StageIntegrity,
		}
	}
}

func (p *Pipeline) runRetry(ctx context.Context) (*BatchResult, error) {
	item, ok := p.manifest.FindByID(p.retryItemID)
	if !ok {
		return nil, fmt.Errorf("retry: item %s not found in manifest", p.retryItemID)
	}

	res := p.processItem(ctx, *item)

	if ctx.Err() != nil {
		res.Status = audit.StatusSkipped
		res.Reason = "cancelled during retry"
	} else if res.Status == audit.StatusFailed {
		p.store.IncrementRetry(item.ID)
		p.store.MarkManualReview(item.ID, p.batchID)
		res.Status = audit.StatusManualReview
		res.Reason = "retry failed: " + res.Reason
	}

	if p.auditor != nil {
		_ = p.auditor.Log(audit.Entry{
			Timestamp: time.Now(),
			BatchID:   p.batchID,
			ItemID:    item.ID,
			Stage:     res.Stage,
			Status:    res.Status,
			Reason:    res.Reason,
		})
	}

	if err := p.store.Save(); err != nil {
		return nil, fmt.Errorf("save state: %w", err)
	}

	report := audit.NewReport(p.batchID, false)
	p.buildReport([]ItemResult{res}, report)
	if err := audit.WriteReport(report, p.cfg.ReportDir); err != nil {
		return &BatchResult{BatchID: p.batchID, Results: []ItemResult{res}, Report: report},
			fmt.Errorf("write report: %w", err)
	}

	return &BatchResult{BatchID: p.batchID, Results: []ItemResult{res}, Report: report}, nil
}

func (p *Pipeline) processItem(ctx context.Context, item manifest.Item) ItemResult {
	result := ItemResult{Item: item}

	integRes := p.checker.Check(ctx, item)
	result.Integrity = integRes

	if integRes.Status != integrity.StatusPassed {
		result.Status = audit.StatusFailed
		result.Reason = fmt.Sprintf("integrity: %s — %s", integRes.Status, integRes.Reason)
		result.Stage = audit.StageIntegrity
		if !p.dryRun {
			p.store.MarkFailed(item.ID, p.batchID)
		}
		return result
	}

	verifyRes := p.verifier.Verify(item)
	result.Verify = verifyRes

	if !verifyRes.Valid {
		result.Status = audit.StatusFailed
		result.Reason = formatVerifyErrors(verifyRes)
		result.Stage = audit.StageVerify
		if !p.dryRun {
			p.store.MarkFailed(item.ID, p.batchID)
		}
		return result
	}

	if p.store.IsArchived(item.ID, integRes.ActualHash) {
		result.Status = audit.StatusAlreadyArchived
		result.Reason = "already archived with identical content"
		result.Stage = audit.StageArchive
		return result
	}

	result.Status = audit.StatusPassed
	result.Stage = audit.StageArchive

	if !p.dryRun {
		if err := p.archiveArtwork(item, integRes.ActualHash); err != nil {
			result.Status = audit.StatusFailed
			result.Reason = fmt.Sprintf("archive error: %s", err)
			result.Stage = audit.StageArchive
			p.store.MarkFailed(item.ID, p.batchID)
			return result
		}
		result.Archived = true
		result.Status = audit.StatusArchived
		p.store.MarkArchived(item.ID, p.batchID, integRes.ActualHash)
	}

	return result
}

func (p *Pipeline) buildReport(results []ItemResult, report *audit.Report) {
	for _, r := range results {
		report.AddItem(audit.ReportItem{
			ItemID: r.Item.ID,
			Title:  r.Item.Title,
			Author: r.Item.Author,
			Status: string(r.Status),
			Stage:  string(r.Stage),
			Reason: r.Reason,
		})
	}
}

func formatVerifyErrors(r verify.Result) string {
	var parts []string
	for _, fe := range r.FieldErrors {
		parts = append(parts, fmt.Sprintf("%s: %s", fe.Field, fe.Message))
	}
	if r.IsDuplicate {
		parts = append(parts, fmt.Sprintf("duplicate of %s", r.DuplicateOf))
	}
	if len(parts) == 0 {
		return "verify: invalid metadata"
	}
	return "verify: " + strings.Join(parts, "; ")
}
