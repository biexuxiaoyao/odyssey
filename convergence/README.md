# 收敛门工具链 — 《中药味》

## 概述

收敛门（Convergence Gate）是《中药味》的质量控制工具链，连接真实的 Odyssey 质量评估入口 `go run ./cmd/odyssey-novel-quality`。

## 目录结构

```
convergence/
├── convergence.yaml           # 收敛契约配置（核心）
├── state.json                 # 当前状态（运行 check 后自动更新）
├── README.md                  # 本文件
├── .cache/
│   └── quality_report.json    # 缓存的质量报告（避免重复 go run）
├── bin/
│   ├── convergence            # 主入口 CLI
│   └── dashboard.sh           # 状态仪表盘 Shell 脚本
├── scripts/
│   ├── quality_evaluator.py   # 核心：调用 go run，提取所有质量维度
│   ├── check_runner.py        # 检查执行器（被 convergence CLI 调用）
│   ├── aesthetic_wrapper.py   # [DEPRECATED] 委托到 quality_evaluator.py
│   └── motif_tracker.py       # 独立的物象关键词追踪（保留备用）
└── .github/workflows/
    └── convergence.yml        # CI 集成
```

## 三阶段收敛门

### 阶段一：技术收敛（stage_1_technical）

自动化质量评估，通过 `go run ./cmd/odyssey-novel-quality -format json` 获取真实数据。

| 检查项 | 阈值 | 类型 | 说明 |
|--------|------|------|------|
| aesthetic_quality | ≥ 90 | **hard gate** | 审美质量，完全自动化 |
| prose_grounded | ≥ 85 | **hard gate** | 散文质感，完全自动化 |
| motif_continuity | ≥ 88 | **hard gate** | 物象回声连续性，完全自动化 |
| closure | ≥ 70% | **hard gate** | 章节平均闭环率，完全自动化 |
| residual_debt | = 0 | **hard gate** | 残余债务，硬条件不可通融 |
| affective_quality | ≥ 40 | soft gate | 情感质量，自动评分不阻塞 |
| relationship_arc | ≥ 40 | soft gate | 关系弧线，自动评分不阻塞 |
| pacing | ≥ 40 | soft gate | 节奏，自动评分不阻塞 |
| release_readiness | ≥ 70 | soft gate | 发布就绪度，自动评分不阻塞 |

**hard gate 全部 PASS 才能进入阶段二。** soft gate 自动评分但不阻塞，结果带入后续阶段关注。

### 阶段二：体验收敛（stage_2_experience）

需要人类读者参与，程序提供工具支持。

| 检查项 | 类型 | 说明 |
|--------|------|------|
| emotional_sampling | **manual** | 3位读者阅读第9/20/24章，情感强度≥7/10 |
| relationship_arc_test | **manual** | 1位读者描述关系变化 |
| readability_first_8 | **manual** | 3位读者读前8章，≥66%愿继续 |

### 阶段三：发布确认（stage_3_release）

| 检查项 | 类型 | 说明 |
|--------|------|------|
| final_debt_audit | **automated** | 重新运行质量评估，确认残余债务=0 |
| final_read_ack | **manual signoff** | 作者全文终读并签核 |

## 快速开始

### 查看当前状态

```bash
cd /path/to/odyssey
./convergence/bin/convergence dashboard
```

或使用 Shell 脚本（无 Python 依赖）：

```bash
./convergence/bin/dashboard.sh
```

### 运行所有自动化检查

```bash
./convergence/bin/convergence check
```

这会运行 `go run ./cmd/odyssey-novel-quality -format json` 一次，提取所有维度，缓存到 `.cache/quality_report.json`。

### 运行单个检查

```bash
./convergence/bin/convergence check aesthetic_quality
./convergence/bin/convergence check closure
```

首次运行会触发完整的 `go run`，后续从缓存读取。

### 手动更新检查状态（阶段二/三的人工检查）

```bash
./convergence/bin/convergence update emotional_sampling PASS
./convergence/bin/convergence update final_read_ack PASS
```

### JSON 输出（供程序消费）

```bash
./convergence/bin/dashboard.sh --json
```

### Markdown 输出（供 GitHub Summary）

```bash
./convergence/bin/dashboard.sh --markdown
```

## 直接调用 Odyssey 质量入口

```bash
# 审美质量
env GOCACHE=.cache/go-build GOMODCACHE=.cache/gomod PATH=/usr/local/go/bin:$PATH \
  go run ./cmd/odyssey-novel-quality -chapters .odyssey-data/zhongyaowei/chapters -format aesthetic

# 完整摘要
env GOCACHE=.cache/go-build GOMODCACHE=.cache/gomod PATH=/usr/local/go/bin:$PATH \
  go run ./cmd/odyssey-novel-quality -chapters .odyssey-data/zhongyaowei/chapters -format summary

# JSON（程序消费）
env GOCACHE=.cache/go-build GOMODCACHE=.cache/gomod PATH=/usr/local/go/bin:$PATH \
  go run ./cmd/odyssey-novel-quality -chapters .odyssey-data/zhongyaowei/chapters -format json
```

## 当前质量现状

| 维度 | 分数 | 阈值 | 状态 |
|------|------|------|------|
| Aesthetic | 94.07 | 90 | ✅ PASS |
| Prose Grounded | 88.13 | 85 | ✅ PASS |
| Motif Continuity | 91.46 | 88 | ✅ PASS |
| Closure | 66.16% | 70% | ❌ FAIL |
| Residual Debt | 0 | 0 | ✅ PASS |
| Affective Quality | 17.28 | 40 | ❌ FAIL (soft) |
| Relationship Arc | 26.99 | 40 | ❌ FAIL (soft) |
| Pacing | 25.02 | 40 | ❌ FAIL (soft) |
| Release Readiness | 74.22 | 70 | ✅ PASS (soft) |
| **Overall** | **81.2** | — | rough_draft |

**Hard gates: 4/5 PASS** (closure FAIL). **Soft gates: 1/4 PASS**.

关键风险：closure(66.2%), affective(17.3), relationship(27.0), pacing(25.0) 均未达标。

## 收敛 ≠ 审美分高

**重要：审美分高不代表已收敛。** 当前 aesthetic=94.07 但 closure/affective/relationship/pacing 全部不达标，这是典型的"假阳性"。真正的收敛需要：

1. 所有 hard gate PASS（当前 closure 不通过）
2. soft gate 不再是 high risk（当前 3/4 是 high risk）
3. 阶段二人工验证完成
4. 阶段三签核完成

## CI 集成

### GitHub Actions

配置文件：`.github/workflows/convergence.yml`

触发条件：
- push 到 main/master/develop 分支
- pull request 到 main/master 分支

操作：
1. 运行 `convergence check`（所有阶段一自动检查）
2. 生成 Markdown 摘要到 Step Summary
3. 更新 `state.json`

## 开发

### 添加新检查项

1. 在 `convergence.yaml` 中添加定义（指定 stage、type、gate）
2. 在 `quality_evaluator.py` 的 `EXTRACTORS` 中添加提取函数
3. 在 `state.json` 的对应 stage 中添加初始状态

### 更新阈值

编辑 `convergence.yaml` 和 `quality_evaluator.py` 中的 `THRESHOLDS`。

## 依赖

- Python 3.10+
- Go (via `/usr/local/go/bin/go`)
- Odyssey 项目根目录（含 go.mod）
- 章节目录：`.odyssey-data/zhongyaowei/chapters/`
