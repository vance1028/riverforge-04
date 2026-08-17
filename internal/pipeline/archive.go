package pipeline

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"ingestqc/internal/manifest"
)

type registryEntry struct {
	ItemID      string    `json:"item_id"`
	BatchID     string    `json:"batch_id"`
	Author      string    `json:"author"`
	Title       string    `json:"title"`
	ContentHash string    `json:"content_hash"`
	ArchivePath string    `json:"archive_path"`
	ArchivedAt  time.Time `json:"archived_at"`
}

type registry struct {
	Entries []registryEntry `json:"entries"`
}

func copyFile(src, dst string) error {
	srcF, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcF.Close()

	dstF, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstF.Close()

	_, err = io.Copy(dstF, srcF)
	return err
}

func (p *Pipeline) archiveArtwork(item manifest.Item, contentHash string) error {
	src := filepath.Join(p.cfg.ArtworkDir, item.FilePath)
	dstDir := filepath.Join(p.cfg.ArchiveDir, p.batchID)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("create archive dir: %w", err)
	}
	dst := filepath.Join(dstDir, item.ID+filepath.Ext(item.FilePath))

	if err := copyFile(src, dst); err != nil {
		return fmt.Errorf("copy file: %w", err)
	}
	return p.updateRegistry(item, contentHash, dst)
}

func (p *Pipeline) updateRegistry(item manifest.Item, contentHash, archivePath string) error {
	p.regMu.Lock()
	defer p.regMu.Unlock()

	regPath := p.cfg.ArchiveRegistryPath()
	var reg registry
	if data, err := os.ReadFile(regPath); err == nil {
		if err := json.Unmarshal(data, &reg); err != nil {
			return fmt.Errorf("parse registry: %w", err)
		}
	}
	for _, e := range reg.Entries {
		if e.ItemID == item.ID {
			return nil
		}
	}
	reg.Entries = append(reg.Entries, registryEntry{
		ItemID:      item.ID,
		BatchID:     p.batchID,
		Author:      item.Author,
		Title:       item.Title,
		ContentHash: contentHash,
		ArchivePath: archivePath,
		ArchivedAt:  time.Now(),
	})
	out, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal registry: %w", err)
	}
	return os.WriteFile(regPath, out, 0o644)
}
