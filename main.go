package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"ingestqc/internal/config"
	"ingestqc/internal/pipeline"
)

const usage = `ingestqc — 数字美术馆藏品入库质检工具

用法:
  ingestqc [flags]

flags:
  -config         JSON 配置文件路径
  -manifest        元数据清单 JSON 文件路径
  -artwork-dir     美术作品影像文件目录
  -member-db       会员学术资料 JSON 文件路径
  -state-dir       幂等状态存储目录 (默认 ./state)
  -report-dir      报告输出目录 (默认 ./reports)
  -archive-dir     入库归档目录 (默认 ./archive)
  -batch-id        批次标识符 (默认取自清单)
  -dry-run         预演模式，仅输出检查清单与预计入库数量
  -retry           单件重试，指定作品 ID
  -concurrency     并发 worker 数 (默认 4)
  -hash-timeout    哈希计算超时秒数 (默认 120)
  -max-file-size   最大文件大小字节 (默认 10GiB)
`

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := parseFlags()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ingestqc: %s\n", err)
		fmt.Fprint(os.Stderr, usage)
		return 2
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	p, err := pipeline.New(ctx, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ingestqc: %s\n", err)
		return 1
	}

	result, err := p.Run(ctx)
	if result != nil {
		fmt.Println(result.Report.Text())
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ingestqc: %s\n", err)
		return 1
	}
	if result != nil && (result.Report.Failed > 0 || result.Report.ManualReview > 0) {
		return 1
	}
	return 0
}

func parseFlags() (*config.Config, error) {
	var (
		configPath   string
		manifestPath string
		artworkDir   string
		memberDB     string
		stateDir     string
		reportDir    string
		archiveDir   string
		batchID      string
		retryID      string
		dryRun       bool
		concurrency  int
		hashTimeout  int
		maxFileSize  int64
	)

	flag.StringVar(&configPath, "config", "", "JSON config file path")
	flag.StringVar(&manifestPath, "manifest", "", "manifest JSON file path")
	flag.StringVar(&artworkDir, "artwork-dir", "", "artwork files directory")
	flag.StringVar(&memberDB, "member-db", "", "member database JSON path")
	flag.StringVar(&stateDir, "state-dir", "", "state directory")
	flag.StringVar(&reportDir, "report-dir", "", "report output directory")
	flag.StringVar(&archiveDir, "archive-dir", "", "archive directory")
	flag.StringVar(&batchID, "batch-id", "", "batch identifier")
	flag.StringVar(&retryID, "retry", "", "retry single item by ID")
	flag.BoolVar(&dryRun, "dry-run", false, "dry-run mode")
	flag.IntVar(&concurrency, "concurrency", 0, "number of workers")
	flag.IntVar(&hashTimeout, "hash-timeout", 0, "hash timeout seconds")
	flag.Int64Var(&maxFileSize, "max-file-size", 0, "max file size bytes")
	flag.Parse()

	cfg := config.Default()
	if configPath != "" {
		loaded, err := config.Load(configPath)
		if err != nil {
			return nil, fmt.Errorf("load config: %w", err)
		}
		cfg = loaded
	}

	if manifestPath != "" {
		cfg.ManifestPath = manifestPath
	}
	if artworkDir != "" {
		cfg.ArtworkDir = artworkDir
	}
	if memberDB != "" {
		cfg.MemberDBPath = memberDB
	}
	if stateDir != "" {
		cfg.StateDir = stateDir
	}
	if reportDir != "" {
		cfg.ReportDir = reportDir
	}
	if archiveDir != "" {
		cfg.ArchiveDir = archiveDir
	}
	if batchID != "" {
		cfg.BatchID = batchID
	}
	if retryID != "" {
		cfg.RetryItemID = retryID
	}
	if dryRun {
		cfg.DryRun = true
	}
	if concurrency > 0 {
		cfg.Concurrency = concurrency
	}
	if hashTimeout > 0 {
		cfg.HashTimeoutSeconds = hashTimeout
	}
	if maxFileSize > 0 {
		cfg.MaxFileSizeBytes = maxFileSize
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}
