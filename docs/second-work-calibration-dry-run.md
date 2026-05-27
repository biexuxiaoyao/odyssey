# 第二作品跨题材校准 — Dry Run 文档

## 1. 什么时候运行 Dry Run

在以下时机执行 dry run：

- **第二作品完成全部 25 章初稿后**，正式运行 `-format calibration-report` 之前
- 需要验证章节文件路径、格式、quality report 可读性时
- 调整 `-reference-profile` 参数前，确认默认 profile 行为

Dry run 不会产出正式校准 artifact，仅验证流水线可跑通。

## 2. 需要准备什么输入

| 输入 | 说明 |
|------|------|
| 章节 `.txt` 文件目录 | 包含 `ch01.txt` 到 `ch25.txt`，UTF-8 编码 |
| quality report（可选） | 已有的 `novel_quality_report.json`，通过 `-quality-report` 传入 |

如果不提供 `-quality-report`，CLI 会现场读取章节文件并调用 `EvaluateLoadedNovelQuality` 生成报告。

## 3. 实际命令（以 zhongyaowei 为例）

### 从 quality report 文件校准

```bash
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format calibration-report \
  -reference-profile zhongyaowei \
  -quality-report .odyssey-data/zhongyaowei/novel_quality_report.json \
  -out /tmp/calibration-dry-run.json
```

### 现场评估章节并校准

```bash
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format calibration-report \
  -reference-profile zhongyaowei \
  -out /tmp/calibration-dry-run.json
```

### 同时写出校准 artifact 文件

```bash
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format calibration-report \
  -reference-profile zhongyaowei \
  -quality-report .odyssey-data/zhongyaowei/novel_quality_report.json \
  -calibration-artifact-dir /tmp/calibration-artifacts \
  -out /tmp/calibration-dry-run.json
```

## 4. 会产出哪些 Artifact

| Artifact | 路径 | 内容 |
|----------|------|------|
| Calibration Report JSON | `-out` 指定路径 | 完整校准报告，含 extracted_lexicon、lexicon_diff_vs_reference、recommended_thresholds、threshold_delta_vs_reference、score_distribution_input |
| Marker Lexicon | `<calibration-artifact-dir>/calibration.marker_lexicon.json` | 从章节文本提取的 marker 词表 |
| Thresholds | `<calibration-artifact-dir>/calibration.thresholds.json` | 从分数分布校准的推荐阈值 |
| Full Report | `<calibration-artifact-dir>/calibration.report.json` | 完整校准报告副本 |

`calibration-artifact-dir` 仅在指定 `-calibration-artifact-dir` 时写出。

## 5. 这一轮"不做什么"

- **不修改 `diagnostic_constants.go` 的默认值** — 校准报告是建议值，不覆盖源码常量
- **不改动 World Engine 仓库** — 校准流程完全在 Odyssey 仓库内完成
- **不自动应用校准结果** — 报告产出后由人工审核决定是否采纳
- **不修改已有作品的 quality gate 配置** — 中药味的 gate 参数保持不变
- **不做跨作品自动迁移** — 仅产出参考数据，迁移决策由 CLI 操作者执行
- **不执行 LLM 调用** — Dry run 阶段全部基于统计和启发式规则，无 LLM 参与
