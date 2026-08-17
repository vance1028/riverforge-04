package integrity

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"

	"ingestqc/internal/manifest"
)

// Status represents the outcome of an integrity check.
type Status string

const (
	StatusPassed       Status = "passed"
	StatusMissing      Status = "missing"
	StatusTruncated    Status = "truncated"
	StatusHashMismatch Status = "hash_mismatch"
	StatusTimeout      Status = "timeout"
	StatusOversized    Status = "oversized"
	StatusReadError    Status = "read_error"
)

// Result holds the outcome of a single file integrity check.
type Result struct {
	ItemID       string
	Status       Status
	ActualHash   string
	ActualSize   int64
	ExpectedHash string
	ExpectedSize int64
	Reason       string
	Elapsed      time.Duration
}

// Checker performs file integrity checks against expected hashes and sizes.
type Checker struct {
	artworkDir       string
	hashAlgorithm    string
	maxFileSizeBytes int64
	hashTimeout      time.Duration
}

// NewChecker creates a new integrity checker.
func NewChecker(artworkDir, algo string, maxFileSize int64, timeout time.Duration) *Checker {
	return &Checker{
		artworkDir:       artworkDir,
		hashAlgorithm:    algo,
		maxFileSizeBytes: maxFileSize,
		hashTimeout:      timeout,
	}
}

// Check performs the full integrity check for a single item.
func (c *Checker) Check(ctx context.Context, item manifest.Item) Result {
	start := time.Now()
	res := Result{
		ItemID:       item.ID,
		ExpectedHash: manifest.NormalizeHash(item.ExpectedHash),
		ExpectedSize: item.ExpectedSizeBytes,
	}

	fullPath := filepath.Join(c.artworkDir, item.FilePath)
	fi, err := os.Stat(fullPath)
	if err != nil {
		res.Status = StatusMissing
		res.Reason = fmt.Sprintf("file not accessible: %s", item.FilePath)
		res.Elapsed = time.Since(start)
		return res
	}

	res.ActualSize = fi.Size()

	if c.maxFileSizeBytes > 0 && fi.Size() > c.maxFileSizeBytes {
		res.Status = StatusOversized
		res.Reason = fmt.Sprintf("file size %d exceeds maximum %d", fi.Size(), c.maxFileSizeBytes)
		res.Elapsed = time.Since(start)
		return res
	}

	if item.ExpectedSizeBytes > 0 && fi.Size() < item.ExpectedSizeBytes {
		res.Status = StatusTruncated
		res.Reason = fmt.Sprintf("file size %d < expected %d (truncated)", fi.Size(), item.ExpectedSizeBytes)
		res.Elapsed = time.Since(start)
		return res
	}

	hashCtx, cancel := context.WithTimeout(ctx, c.hashTimeout)
	defer cancel()

	actualHash, err := computeHash(hashCtx, fullPath, c.hashAlgorithm)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			res.Status = StatusTimeout
			res.Reason = fmt.Sprintf("hash computation timed out after %s", c.hashTimeout)
		} else {
			res.Status = StatusReadError
			res.Reason = fmt.Sprintf("hash computation failed: %s", err)
		}
		res.Elapsed = time.Since(start)
		return res
	}

	res.ActualHash = actualHash

	if item.ExpectedHash != "" && actualHash != res.ExpectedHash {
		res.Status = StatusHashMismatch
		res.Reason = fmt.Sprintf("actual %s != expected %s", actualHash[:12]+"...", res.ExpectedHash[:12]+"...")
		res.Elapsed = time.Since(start)
		return res
	}

	res.Status = StatusPassed
	res.Elapsed = time.Since(start)
	return res
}

func computeHash(ctx context.Context, path, algo string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var h hash.Hash
	switch algo {
	case "sha512":
		h = sha512.New()
	default:
		h = sha256.New()
	}

	buf := make([]byte, 64*1024)
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}
		n, err := f.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
