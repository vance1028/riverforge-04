# ingestqc — 数字美术馆藏品入库质检工具

面向中国美协数字美术馆的藏品入库质检自动化工具。对一批高清美术作品影像文件及其配套元数据清单，自动完成文件完整性校验、元数据核验、入库报告生成与审计日志写入，支持预演模式、幂等执行、失败重试与部分失败汇总。

## 功能概述

1. **文件完整性校验** — 比对 SHA-256/SHA-512 哈希与预期值，识别损坏、截断、超大文件及哈希计算超时。
2. **元数据核验** — 检查必填字段齐全性、作者与会员学术资料匹配、同批次内重复登记检测（含同名不同作者警告）。
3. **入库报告与审计日志** — 逐件记录通过 / 跳过 / 失败原因，输出 JSON + 文本报告，写入 JSON Lines 审计日志。

## 输入输出

- **输入**：元数据清单 JSON（含作者、作品名、创作年代、展览届次、版权状态、预期哈希）、美术作品影像目录、会员学术资料 JSON（可选）。
- **输出**：入库报告（`report.json` + `report.txt`）、审计日志（`audit.jsonl`）、幂等状态文件（`ingest_state.json`）、归档副本与归档注册表（`registry.json`）。

## 构建与运行

```bash
# 本地构建
go build -o ingestqc .

# 预演模式（仅检查，不写入归档/状态/审计）
./ingestqc -manifest manifest.json -artwork-dir ./artworks -member-db members.json -dry-run

# 正式运行
./ingestqc -manifest manifest.json -artwork-dir ./artworks -member-db members.json

# 使用配置文件
./ingestqc -config config.example.json

# 单件重试（失败件重试，仍失败则标记待人工复核）
./ingestqc -config config.example.json -retry ART-001
```

### 命令行参数

| 参数 | 说明 |
|------|------|
| `-config` | JSON 配置文件路径 |
| `-manifest` | 元数据清单 JSON 文件路径 |
| `-artwork-dir` | 美术作品影像文件目录 |
| `-member-db` | 会员学术资料 JSON 文件路径 |
| `-state-dir` | 幂等状态存储目录（默认 `./state`） |
| `-report-dir` | 报告输出目录（默认 `./reports`） |
| `-archive-dir` | 入库归档目录（默认 `./archive`） |
| `-batch-id` | 批次标识符（默认取自清单） |
| `-dry-run` | 预演模式 |
| `-retry` | 单件重试，指定作品 ID |
| `-concurrency` | 并发 worker 数（默认 4） |
| `-hash-timeout` | 哈希计算超时秒数（默认 120） |
| `-max-file-size` | 最大文件大小字节（默认 10GiB） |

## 状态流转

```
Pending → Checking → Passed → Archived（正式运行）
                   → Failed →（重试）→ Passed → Archived
                            → 仍失败 → ManualReview
                   → Skipped（取消或已归档）
```

- **幂等**：同一批次多次运行不产生重复归档，已归档件以 `AlreadyArchived` 状态跳过。
- **重试**：`-retry <ID>` 单独重处理失败件，仍失败标记 `manual_review`。

## 测试

```bash
go test -timeout=120s -count=1 ./...
```

测试覆盖：正常路径、错误路径（文件损坏 / 缺失 / 哈希不匹配 / 截断 / 超大 / 超时）、元数据缺漏与重复、状态迁移（通过 → 归档 → 幂等跳过、失败 → 重试 → 人工复核）、并发处理、上下文取消、会员匹配。

## Docker

```bash
# 构建（支持 amd64 与 arm64）
docker build -t ingestqc .

# 运行（挂载数据目录）
docker run --rm -v $(pwd)/data:/data ingestqc \
  -manifest /data/manifest.json -artwork-dir /data/artworks -dry-run
```

构建使用 `golang:1.26-bookworm`（非 latest）多阶段镜像，最终镜像仅包含静态二进制与最小运行时依赖，无端口映射（CLI 工具）。
