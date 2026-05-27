# v1.0.1 工程加固清单

> 版本：v1.0.1  
> 更新：2026-05-27  
> 定位：v1.0 方法验证完成后的工程加固规划，非功能扩展文档

---

## 1. 为什么现在要做"加固"而不是"扩功能"

v0.5.4 → v1.0 是一条完整的方法链：从 residual 收束到 reader hit map 到 embodiment diagnosis 到 inevitability map 到 method validation。29 天内 5 个版本，每条主线都有明确的上游问题，每个版本都交付了可验证的诊断能力。

但方法链跑通不意味着工程体系稳固。当前 7 个主要诊断文件（约 3,500 行 Go）依赖约 150 行硬编码标记列表、约 15 个散落阈值、约 3 个跨文件重复系数、约 10 个手动维护的注册表。它们能工作，但换一本书就会静默失效。

v1.0 方法验证的 6 项核心回答中最中肯的一条：

> "当前系统最缺的不是'更多诊断层'，而是'跨作品阈值校准工具'。"

换言之：下一轮目标不是让系统更聪明，而是让它更不漂移、更可追溯、更能复用。

### 当前工程债务总览

| 维度 | 严重度 | 影响范围 |
|------|--------|---------|
| 硬编码标记列表 | 高风险 | ~3,500 行诊断逻辑依赖 ~60 个硬编码词汇 |
| 散落阈值 | 中风险 | ~15 个阈值分散在 5 个文件中，跨文件不一致历史 |
| 重复系数 | 中风险 | volFactor 公式在三处代码中语义不同（0.12 vs 0.15） |
| 人工注册表 | 高风险 | intentional objects、认知闭环、反讽章号需手动维护 |
| 文档-代码鸿沟 | 低风险 | 三阶分类在 method_validation.go 有定义，但无运行时校验 |
| 跨作品校准 | 高风险 | 无任何工具支持为新作品校准阈值或提取词表 |

---

## 2. 六大加固方向

### 2.1 内容资产版本化（Content Asset Versioning）

**风险**：`.odyssey-data/zhongyaowei/chapters/` 下 25 章 prose 被 gitignored。质量基线手动归档到 `quality_baselines/` 但无自动版本对应。章节 prose 与对应诊断报告之间无显式版本链接——无法在浏览 git 历史时回退到某次修订前的诊断状态。

**目标**：让 prose 版本、诊断报告版本、阈值版本之间可追溯。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| A1 | 将 prose 正文迁入独立 git repo（或 submodule），与引擎代码分离但可版本对应 | 一级 |
| A2 | 建立 `version_manifest.json`，记录每轮诊断使用的 prose commit + 阈值版本 + diagnostic code version | 二级 |
| A3 | 将 quality baseline 归档自动化：每次 `-format baseline-diff` 自动写入带版本标签的归档目录 | 二级 |
| A4 | 让 CLI 的 `-format report` 输出包含运行时的代码版本和 prose 版本标签 | 二级 |

---

### 2.2 阈值与参数治理（Threshold & Parameter Governance）

**风险**：v1.0.1 已将 `gapThreshold`、`fatalismScoreThreshold`、`fatalismWeakThreshold` 集中到 `diagnostic_constants.go`，并去重了 `knownIronyChapters`。但更大量的参数仍然散落：

- `beatTypeWeight` 已在 `diagnostic_constants.go`（11 个节拍权重）
- `volFactor` 公式在 `reader_hit_map.go` 和 `inevitability_map.go` 语义不同（0.12 vs 0.15）
- `somaticWeakThreshold`、`actionWeakThreshold` 等 5 个体感阈值已全部集中到 `diagnostic_constants.go`
- `painSignalDensityThreshold` 等检测阈值已集中到 `diagnostic_constants.go`
- 所有 marker 列表（3 组 ~60 个词汇）已在 `diagnostic_constants.go`

**目标**：所有可调参数集中到单一文件中，且已全部标注为 `zhongyaowei-specific`（所有阈值和参数均基于《中药味》分数分布校准，跨作品全部需替换）。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| B1 | [x] 完成：全部 17 个参数已集中到 `diagnostic_constants.go`，全部标注为 `zhongyaowei-specific` | 一级 |
| B2 | [x] 完成：0.12 和 0.15 确认为设计意图（情感权重递增 vs 结构权重递增），已提取为命名常量并注释差异原因 | 一级 |
| B3 | [x] 完成：3 组 marker 列表（bodyPain、abstractTragedy、embodimentSensory）已提取为 `diagnostic_constants.go` 的命名变量，标注为 `zhongyaowei-specific` | 一级 |
| B4 | [x] 完成：`diagnostic_constants_test.go` 已扩展为 7 个测试函数，覆盖全部 17 个参数的类型校验、范围校验、domain 标签校验、完整性校验和值格式校验 | 二级 |
| B5 | [x] 完成：`-format diagnostic-config` CLI 已实现，`GetDiagnosticConfig()` 返回全部 17 个参数的 name/value/domain 信息 | 二级 |

---

### 2.3 单一事实源（Source of Truth）

**风险**：关键数据存在多处定义或隐式引用：

- `intentionalObjects` 在 `chapters.go` 中手动维护，但 `method_validation.go` 的 hardcoded items 也列出了同样的数据——两者可能不同步
- `cognitiveClosureGaps` 在 `plugin.go` 的 `FinalAuditReport` 构建中硬编码
- `neverRevealFacts` 没有正式注册表，散落在 `chapters.go` 注释和 `method_validation.go` 中
- "known bugs"（黑色歪骨伞、米兰味道）只在测试注释中提及，无正式注册

**目标**：每一类注册数据（intentional objects、never-reveal facts、known bugs、cognitive gaps）有且只有一个定义点。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| C1 | [x] 完成：`intentional_registry.go` 已将 `intentionalObjects` / `intentionalPlotThreads` 提升为命名注册表类型并导出 | 一级 |
| C2 | [x] 完成：`never_reveal_facts.go` 已创建为正式注册表，`final_audit.go` 的 `inlineWEFinalAudit()` 已改为调用 `NeverRevealFactDescriptions()` | 一级 |
| C3 | 创建 `known_bugs_registry.go`，集中登记已知非问题（如黑色歪骨伞、米兰味道），供 E2E 测试和 intentional_choice 分类引用 | 二级 |
| C4 | 为 `cognitiveClosureGaps` 创建独立注册表，替代 `plugin.go` 中的硬编码 | 二级 |
| C5 | 新增编译期或测试期检查，确保注册表数据与 `method_validation.go` 的 hardcoded items 描述一致 | 二级 |

---

### 2.4 方法边界治理（Method Boundary Governance）

**风险**：v1.0 Method Validation 完成了三阶能力分类的文档化，但这个分类目前只是静态文档。编译器和运行时都不会阻止 zhongyaowei-specific 数据被误用于 domain-general 上下文。当前也没有能力（没有 marker lexicon extractor、没有 threshold calibrator）来为第二部作品做准备。

**目标**：把三阶分类从文档约束推进为可校验的边界约束，并为跨作品复用提供工具基础。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| D1 | [x] 完成：全部 17 个参数已添加 `// zhongyaowei-specific` 注释标签和 `GetDiagnosticConfig()` 的 Domain 字段 | 一级 |
| D2 | 新增 `-format boundary-check` CLI 命令，输出当前运行时使用了哪些 zhongyaowei-specific 数据的摘要 | 二级 |
| D3 | [x] 完成：`docs/跨作品复用检查单.md` 已创建，列出 P0/P1/P2 三级共 11 个替换项 | 二级 |
| D4 | 评估是否需要在导入时做 domain tag 的编译期校验（当前暂不需要，但应记录决策） | 二级 |

---

### 2.5 校准流程固化（Calibration Process Solidification）

**风险**：method validation 反复强调——所有阈值、权重、marker 列表都是基于《中药味》分数分布校准的。但没有工具能帮助自动完成新作品的校准。如果要跨题材验证（推荐方向），手动校准的成本大约是 5 天，其中 70% 是标记列表提取和阈值调参这种可自动化的工作。

**目标**：建立可重复的校准流程，减少人工交叉验证工作量。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| E1 | [x] 完成：`calibration_extractor.go` 实现了 `ExtractMarkerLexicon()`，支持从 prose 中自动提取三类标记词表 | 一级 |
| E2 | [x] 完成：`calibration_threshold.go` 实现了 `CalibrateThresholds()`，支持基于新作品分数分布推荐阈值初始值 | 一级 |
| E3 | [x] 完成：`calibration_report.go` 实现了 `GenerateCalibrationReport()`，输出完整校准报告 | 二级 |
| E4 | 将校准流程文档化为可重复的 SOP（包含提取→校验→微调→锁定的四步流程） | 二级 |

---

### 2.6 人工审阅接口（Human Review Interface）

**风险**：P3 Reader Panel 提供了 LLM-as-reader 视角，但没有任何结构化的人工审阅接口。当 P5 产生 finding 或 actor 想确认"这个修订是否保留了故意留白"时，没有正式渠道让人类决策被系统记录和追溯。当前 revision loop 的 apply 步骤是 no-op——系统知道要改什么，但不会真的改。

**目标**：建立人机协作的审阅接口，让人类决策可记录、可追溯、可回放。

**建议动作**：

| # | 动作 | 优先级 |
|---|------|--------|
| F1 | 定义 `ManualReviewTicket` 类型：包含 review target（finding / revision task / diagnostic result）、决策选项（approve / reject / revise）、human notes、timestamp | 二级 |
| F2 | 将 P5 revision tasks 的 apply 接口连接到 `ManualReviewTicket`：默认需要人工确认后才进入修订执行 | 二级 |
| F3 | 实现 ticket 的输出格式（CLI 或 JSON），actor 可以查看待审列表并逐一处理 | 二级 |
| F4 | 在 `FinalAuditReport` 中记录人工审阅决策的审计迹 | 二级 |

---

## 3. 优先级排序

### 一级优先（Tier 1 — 不加固则无法安全地进入下一作品）

| # | 方向 | 关键动作 | 为什么是一级 |
|---|------|---------|------------|
| B1 | [x] 阈值与参数治理 | 所有剩余参数集中到 `diagnostic_constants.go`，标记 domain | 已完成 |
| B3 | [x] 阈值与参数治理 | marker 列表提取为命名常量并标记 domain | 已完成 |
| C1 | [x] 单一事实源 | `intentionalObjects` / `intentionalPlotThreads` 升级为注册表类型 | 已完成 |
| C2 | [x] 单一事实源 | `never_reveal_facts.go` 正式注册表 | 已完成 |
| E1 | [x] 校准流程固化 | marker lexicon extractor | 已完成 |
| E2 | [x] 校准流程固化 | threshold calibrator | 已完成 |

### 二级优先（Tier 2 — 重要但不是跨作品的前提条件）

| # | 方向 | 关键动作 | 备注 |
|---|------|---------|------|
| A1-A4 | 内容资产版本化 | prose 版本化全方案 | 重要但 prose 不是代码的一部分，版本化方案需要额外基础设施决策 |
| B2 | [x] 阈值与参数治理 | volFactor 不一致确认与统一 | 已完成：0.12/0.15 确认为设计意图，已提取为命名常量 |
| B4-B5 | [x] 阈值与参数治理 | 全参数测试 + JSON export | 已完成：7 个测试函数 + CLI `-format diagnostic-config` |
| C3-C5 | 单一事实源 | known_bugs + cognitive gaps 注册表 | 提升可维护性但非关键路径 |
| D1 | [x] 方法边界治理 | domain 标签注释 | 已完成：全部 17 个参数已标注 zhongyaowei-specific |
| D3 | [x] 方法边界治理 | 跨作品复用 check-list | 已完成：`docs/跨作品复用检查单.md` |
| E3 | [x] 校准流程固化 | calibration report 格式 | 已完成：`GenerateCalibrationReport()` |
| F1-F4 | 人工审阅接口 | ManualReviewTicket 全链路 | 重要但需要 actor 确认优先级——当前是 no-op，不阻塞进度 |

---

## 4. 并行执行方案（3 包并行，~3 天）

### 依赖分析

```
P1 Asset Governance ──┬──→ P2b (参数校验, ～20% 等待 P1)
                      │
                P2a (CLI + volFactor, 完全独立, ～80%)
│
P3 Calibration Tools (完全独立, zero deps on P1/P2)
```

| 边 | 依赖 | 结论 |
|----|------|------|
| P2a CLI + volFactor | 不依赖 P1 | ✅ 已并行完成 |
| P2b 全参数校验 + domain tag 验证 | 依赖 P1 完成参数集中 | ✅ P1 完成后完成 |
| P3 校准工具 | 不依赖 P1/P2 | ✅ 完全独立并行完成 |

### Package 1: Asset Governance（≈1 天，独立并行）✅

聚焦"数据在哪里"的问题。不改变业务逻辑，只重构注册表和参数的位置。

**范围**：
- [x] B1：全部阈值迁移到 `diagnostic_constants.go` + domain 标签
- [x] B3：全部 marker 列表提取为命名常量
- [x] C1：intentionalObjectRegistry / intentionalPlotThreadRegistry 独立为注册表类型
- [x] C2：`never_reveal_facts.go` 独立注册表

**输出**：
- `diagnostic_constants.go` 扩展为完整参数集合
- `intentional_registry.go`（新建）
- `never_reveal_facts.go`（新建）
- 对应的测试更新

**验收**：已通过。

---

### Package 2a: Threshold Governance — CLI & volFactor（≈1 天，独立并行）✅

聚焦"参数的可观测性和一致性分析"。这部分不与 P1 冲突，立即开始。

**范围**：
- [x] B2：volFactor 不一致分析（0.12 vs 0.15）——确认为设计意图并提取为命名常量
- [x] B5：`-format diagnostic-config` CLI 输出
- [x] B4（part 1）：已有常量的类型校验测试

**输出**：
- `cmd/odyssey-novel-quality/main.go` 新增 `-format diagnostic-config`
- volFactor 命名常量
- `diagnostic_constants_test.go` 扩展

**验收**：已通过。

**建议回避的文件冲突**（历史参考）：

| 文件 | P2a 改 | P1 改 |
|------|--------|-------|
| `cmd/odyssey-novel-quality/main.go` | 新增 `-format diagnostic-config` | 不动 |
| `reader_hit_map.go` | volFactor 分析 | 移除 marker 列表 |
| `inevitability_map.go` | volFactor 分析 | 不动 |
| `diagnostic_constants_test.go` | 已有常量测试 | 新增参数测试 |
| `diagnostic_constants.go` | 不动（只读） | 全部阈值集中 |

---

### Package 2b: Threshold Governance — 全参数校验（P1 完成后, ≈0.5 天）✅

**范围**：
- [x] B4（part 2）：全参数类型校验 + 跨文件一致性 test（依赖 P1 集中完所有参数）
- [x] D1：所有参数 domain 标签验证逻辑

---

### Package 3: Calibration Tools（≈2 天，完全独立并行）✅

聚焦"校准能力的建立"。这是跨作品验证的前提——没有校准工具，第二题材验证就是每次手动两天。

**范围**：
- [x] E1：marker lexicon extractor 实现
- [x] E2：threshold calibrator 实现
- [x] E3：calibration report 格式
- [x] D3：跨作品复用的 check-list 文档

**输出**：
- `calibration_extractor.go`（新建）— 从 prose 中提取 marker 词表
- `calibration_threshold.go`（新建）— 自动推荐阈值初始值
- `跨作品复用检查单.md`（新建文档）
- calibration 测试

**验收**：已通过。

**冲突预测**：零冲突。所有文件是新建的，不修改任何现有代码。

---

## 5. 总结

### 核心结论

Odyssey 当前最缺的不是新诊断层，而是两样东西：

1. **工程治理**：让现有参数和注册表有单一事实源、有 domain 边界标注、有版本追溯能力
2. **校准工具**：让跨作品迁移从 5 天手动变成 1 天工具辅助

### 并行路线

```
Day 1 ─────────── Day 2 ─────────── Day 3
P1 ───────────►   P2b (0.5d, 接 P1) ──► ✅ 全部完成
P2a ──────────────────────────────► ✅
P3 ────────────────────────────────► ✅
```

三路并行。P1 和 P2a/P3 互不依赖；P2b（占 P2 的工作量 ~20%）等 P1 完成后收尾。

### 工作原则

- 不改变任何 FSM、retry、re-drive、FinalAuditReport.Passed 语义
- 不改变 existing CLI 的输出格式（`-format diagnostic-config` 除外，这是新能力）
- 不改变 P5 评估器的判定逻辑
- 每轮通过 `go test ./... -count=1` 验证回归

---

*本文档作为 v1.0.1 工程加固的规划输入。当三个包全部完成后，系统将具备安全进入跨题材验证的条件。*
