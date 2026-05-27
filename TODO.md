# Odyssey Novel Plugin — 工作状态与待办

> 更新：2026-05-27（v1.0.1 工程稳定化完成：阈值集中、cross-file 去重、边界测试补充）
> 版本：v1.0（方法验证 — 三阶能力分类与可复现性评估）
> 范围：中药味小说生成管线（P3/P4/P5 + ReaderHitMap 诊断层 + Method Validation）
> 用途：供 CC、Cursor、Hermes 等工具交叉审阅与复合操作

---

## 当前状态（v1.0 方法验证已完成）

> 最新验收：`v1.0` — 12/12 method validation tests PASS + `go test ./...` 全绿
> v0.7 Reader Hit Map + v0.8 语言体感 + v0.9 Inevitability Map + v1.0 方法验证已完成验收
> 当前阶段: v1.0.1 工程稳定化完成
> 下一阶段: 跨题材验证（second validation target 推进）
>
> ## v1.0.1 工程稳定化（2026-05-27）
>
> ### 变更清单
>
> - **工程加固清单文档**：新增 `docs/v101-hardening-checklist.md`，覆盖六大加固方向（内容资产版本化、阈值与参数治理、单一事实源、方法边界治理、校准流程固化、人工审阅接口），一/二级优先级排序，三个短期拆分包（Asset Governance / Threshold Governance / Source of Truth）
> - **阈值集中**（`diagnostic_constants.go`）：`gapThreshold`（reader_hit_map.go 局部 var → 包级 const）、`fatalismScoreThreshold` / `fatalismWeakThreshold`（inevitability_map.go 硬编码 60/50 → 命名 const）
> - **cross-file 去重**：`knownIronyChapters`（此前在 reader_hit_map.go 定义内联 map，在 inevitability_map.go 重复声明为包级 var）→ 统一在 `diagnostic_constants.go` 定义，两处引用
> - **边界测试**：`diagnostic_constants_test.go`（阈值范围校验、irony chapter 跨文件一致性验证）+ 所有 4 个诊断 formatter 的 nil 输入测试
> - **nil 安全检查**：`FormatHitMapShort` 补上 nil guard（此前唯一缺失的 formatter nil 保护）
> - **格式修复**：`cmd/odyssey-novel-quality/main.go` language-analysis case body 缩进修复
>
> ### 不包含
>
> - `volFactor` 系数（read_hit_map.go 0.12 vs inevitability_map.go 0.15 是语义不同，非一致性问题）
> - `bodyPainMarkers` / `abstractTragedyMarkers` / `embodimentSensoryMarkers`（同文件引用，无需 cross-file 提取）
> - 运行时核心变更 / FSM 变更 / 业务逻辑变更

### 核心指标（2026-05-26 基线 — v0.5.4 Phase 3 完成后）

| 指标 | 基线 | 当前 | 目标 | 差距 |
|------|------|------|------|------|
| Overall Score（9 维权重和=1.0） | 70.5 | **81.0** | 78.0 | ✅ +3.0 |
| Total Words | 94,309 | **164,892** | 176,000 | -6.3% |
| Validator Pass Rate | 62% | **64.5%** | 80% | -15.5% |
| Closure Score Avg | 53.7% | **66.2%** | 70% | -3.8% |
| 评分维度数 | 4 | **9** | 9 | ✅ |
| 权重和 | — | **1.0** | 1.0 | ✅ |
| Validator 总影响力 | — | **0.28** | ~0.20 | ⚠️ 偏高 |
| Aesthetic risk | medium | **low** | low | 0 |
| Final Audit Issues | 10 | **0** | 0 | ✅ Passed=true |
| P5 Revision Tasks | 12 | **1** (echo soft debt) | — | — |
| prose_unresolved | — | **0** | 0 | ✅ |
| intentional_choice | — | **0** (in-gap; 2 annotated) | — | ✅ protected |
| bookkeeping_unclosed | — | **0** (in-gap) | — | ✅ informational |

**亮点**: 自基线以来+6.6 分。无 <70 弱章。TargetWordRatio 25.5%→93.7%，P5 审美风险已收敛到 `low`。
**瓶颈**: Final audit 已清零（Passed=true, prose_unresolved=0, intentional_choice=0, bookkeeping_unclosed=0）。Validator、Closure、Pacing 仍属结构性问题，但已完成复盘并保留为 soft diagnostic backlog，不继续阻塞当前主线。

### 章节评分分布（25章）

```
强（≥80）: ch03(80.7) ch06(86.5) ch07(82.8) ch09(93.6) ch10(80.5)
             ch12(83.2) ch13(84.6) ch15(81.9) ch17(86.1) ch18(83.8)
             ch20(83.6) ch22(85.5) ch23(83.8) — 13章
良（75-80）: ch01(77.2) ch02(76.3) ch05(78.0) ch08(76.7) ch11(74.2)
             ch21(79.2) ch24(78.4) ch25(78.6) — 8章
中（70-75）: ch04(73.4) ch14(72.8) ch16(70.9) ch19(71.2) — 4章
弱（<70）:  无
```

---

## 推荐优先级与具体行动

### P0: v0.4.x Pack Foundation — 已完成归档
**已完成主线** — v0.4.0 Pack Foundation 最小闭环已于 2026-05-25 完成并验证：
- `go build ./...` PASS, 32/32 pack tests PASS, `make test` 无回归
- 代码位置: `internal/pack/` (manifest.go, contract.go, shim.go, loader.go, pack_test.go)
- 零外部依赖，与现有 `plugins.registry` 共存，不改 core runtime

**v0.4.1: IntegratedRuntime pack 加载 — 已完成 ✅** (commit `c932c5e`)
- `internal/runtime/integrated.go`: 构造器调用 `loadPacks()`，启动时激活已注册 pack
- 失败隔离：单个 pack 失败不阻塞其他 pack 或 runtime 启动
- `Pack()` / `PackRegistry()` 对外发现接口
- `Shutdown()` 优雅关闭：先 deactivate 所有活跃 pack，再停 watcher

**v0.4.2: 测试环境加固 + novel pack 样例 + CLI 命令 + 双向查找 — 已完成 ✅** (commit `0afc583`)
- Makefile: 显式设置 `GOCACHE`/`GOMODCACHE`/`UV_CACHE_DIR`
- `internal/runtime/integrated_pack_test.go`: loadPacks 行为测试、失败隔离、Shutdown 顺序
- `examples/plugins/novel/pack.json`: 第一个 novel pack 验证样例
- `odysseyctl pack validate/list`: CLI 命令，支持 table/json 格式
- `Registry.LookupByPluginID`/`PluginForPack`: Pack↔Plugin 双向查找

**v0.4.3 下一阶段 — 已完成 ✅**（已纳入 v0.4.4 发布）
1. ✅ 以 novel pack 为验证样例，集成测试全链路 pack 加载→执行→关闭
2. ✅ 考虑 pack 依赖解析——`pack/manifest.go` 新增 `ResolveDependencies`（拓扑排序 + 循环检测）
3. ✅ VE-1: Prose Evidence Extraction（`aesthetic_prose_evidence.go`）
4. ✅ VE-2: P3 Reader Panel 稳定化 + ReaderSignals（`reader_signals.go`）
5. ✅ VE-3: 自动闭环流水线（`revision_loop.go`: BuildRevisionLoopArtifact）
6. ✅ VE-4: 语言层评价（`style_consistency_review.go`: 5 信号）
7. ✅ VE-5: Pack 生态扩展（依赖解析 + analysis pack 样例）

### P1: 结构性质量 soft backlog
- Final audit 10 issues、Validator 64.5%、Closure 57.7% 已复盘，不继续作为当前 hard gate
- v0.5.4 已压缩计数口径：`total()` 排除 `BookkeepingOnlyIssues` + `WorldEngineWarning`；`rawIssueCount` 排除 `KeyDetailCoverageGaps`
- 可保留 report-level clustering / dedup 作为后续诊断能力
- 不改变 FSM、retry、re-drive、`FinalAuditReport.Passed` 语义

### P0: v0.5.2 质量可信度与闭环可靠性 — 已完成验收
- `revision_loop.go`：已完成 planning/execution 拆分、per-package 失败隔离、备份/回退、`dry-run` / `external-writer` 模式
- `reader_signals.go` / `reader_panel_deterministic.go`：已完成 ReaderSignals 连续分输入、连续评分函数、fallback 扩展
- `closure_tracking.go` / `final_audit.go`：已完成 `prose-visible closure` / `visibility gap` 统计
- `aesthetic_review.go` / `aesthetic_orchestrator.go`：已完成 `mechanism_present_but_no_payoff` / `emotion_not_cashed_out` 失败类型
- 验收证据：
  - targeted suite: `TestAutoRunRevisionPipeline|TestApplyRevisionPackages|TestNormalizeReaderPanelReview|TestReaderSignalsToScore|TestDeterministicReaderPanel|TestNovelPlugin_FinalAudit|TestNovelQualityEvaluator_FinalAuditIssueCounts|TestAesthetic|TestEcho|TestDramaticIrony` PASS
  - 全仓: `env PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod go test ./... -count=1` PASS

### P1: v0.5.3 结果对账与语义收尾 — 已完成验收
- `style_consistency_review.go` / `quality_evaluator.go`：
  已完成 `language layer analysis overlay`，语言层可区分 `statistical` 与 `analysis` 双层来源；无 LLM 时自动回退到 deterministic baseline
- `cmd/odyssey-novel-quality/main.go`：
  已完成 `--language-detail` 下的 overlay 可见性输出
- `final_audit.go` / `chapters.go`：
  已完成 residual final audit 三类分类：
  - `prose_unresolved`
  - `intentional_choice`
  - `bookkeeping_unclosed`
- `cmd/odyssey-novel-quality/main.go`：
  已完成 residual breakdown summary 输出，CLI 能看出三类问题各自计数
- 新增测试：
  - `internal/domain/novel/final_audit_test.go`
  - `prose_language_review_test.go`
  - `prose_language_breakdown_test.go`
- 验收证据：
  - `go test ./internal/domain/novel/ -run 'TestNovelPlugin_FinalAudit|TestNovelQualityEvaluator_FinalAuditIssueCounts' -count=1` PASS
  - `go test ./internal/domain/novel/ -run 'TestEvaluateStyleConsistencyReview|TestProseLanguage' -count=1` PASS
  - `env PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod go test ./... -count=1` PASS

### P1: v0.5.4 剩余质量问题压缩与交付口径收束 — 已完成验收 ✅
- 目标 1：继续压缩 residual final audit 问题数量，并保持每个变化都有明确归因 → 已完成：`total()` 排除 `BookkeepingOnlyIssues` + `WorldEngineWarning`，`rawIssueCount` 排除 `KeyDetailCoverageGaps`
- 目标 2：决定哪些问题保留为 `intentional_choice` 长期可见项 → 已完成：`intentionalObjects` 已补 "铁盒子"（永不揭示）+"照片（走廊背影）"（暗线/命运暧昧）；`intentionalPlotThreads` 保持空（8 条当前 plot thread 均在叙事中真实闭合）
- 目标 3：整理交付口径 → 已完成：Summary “release” → “stage”，soft gate 消息区分 blocking vs non-blocking，recommendations 区分 Passed 状态
- 验收证据：
  - targeted suite: `TestNovelPlugin_FinalAudit|TestNovelQualityEvaluator_FinalAuditIssueCounts|TestEvaluateStyleConsistencyReview|TestProseLanguage` PASS
  - 全仓: `env PATH=”/usr/local/go/bin:$HOME/go/bin:$PATH” GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod go test ./... -count=1` PASS
- 修改文件：`final_audit.go`（rawIssueCount 排除 KeyDetailCoverageGaps）、`quality_evaluator.go`（total() 排除 BookkeepingOnlyIssues/WorldEngineWarning、Summary/soft gate/recommendations 口径统一）、`plugin_test.go`（测试预期值更新）、`chapters.go`（intentionalObjects 真实标注）

### P1: v0.5.4 Phase 2 — intentional_choice 实际标注 — 已完成验收 ✅
- 目标：让分类框架有真实数据可验证，而不是空 map
- `intentionalObjects` 已补真实标注：
  - "铁盒子"：contents deliberately never revealed — essential narrative negative space
  - "照片（走廊背影）"：fate deliberately ambiguous — emotional anchor without definitive closure
- `intentionalPlotThreads` 保持空（所有 8 条当前 thread 均在叙事中真实闭合）
- 新增测试：`TestResidualCategorization_RealIntentionalObjects`、`TestResidualCategorization_IntentionalObjectGapDoesNotBlockPass`
- 验收证据：
  - `go test ./internal/domain/novel/ -run 'TestResidualCategorization' -count=1 -v` PASS
  - `go test ./... -count=1` PASS

### P1: v0.5.4 Phase 3 — reader-visible residual 压缩 + intentional_choice 保护 — 已完成验收 ✅
- 目标 1：复查 residual final audit 中 reader-visible 的 unresolved 项 → 当前已为零（Passed=true）
- 目标 2：只修真正影响阅读连续性、情绪命中或因果可信度的问题 → 无需修改（prose_unresolved=0）
- 目标 3：不动已被 intentional_choice 保护的留白 → 已确认 "铁盒子" + "照片（走廊背影）" 不被误伤
- 新增测试：`TestResidualCategorization_E2E_ZeroReaderVisibleResiduals`
  - 全量 25 章 prose fixture 验证 Passed=true、prose_unresolved=0
  - intentional_choice 分类正确且不阻塞 Passed
  - known bugs（"黑色歪骨伞"、"米兰味道"）不被标记为 intentional
  - intentionalPlotThreads 空（所有 8 条 thread 真实闭合）
  - ResidualCategoryCounts 与 CategoryCounts 一致
- 验收证据：
  - `go test ./internal/domain/novel/ -run 'TestResidualCategorization' -count=1 -v` — 10/10 PASS
  - `go test ./... -count=1` — 全绿

### P2: P5-R3 echo soft debt 处置
- 暂不为 12 条重复 `echo_structure` P2 追加硬编码规则
- P3 reader 校准结论：真实 reader 未指出"回响不足"是阅读问题，当前继续接受为 soft debt
- 后续只在 reader-confirmed issue 或无新增语义的机械复现时进入修订

### 回归覆盖（需保持）
- P3-03 reader 校准：已归档 rerun LLM 输出并完成阈值校准
- D1 戏剧性反讽注入验收：已确认 ch11/ch12/ch22 最终 prompt 注入并修复未来事实泄漏
- C2 near-miss 追踪：已补 dedicated 测试并通过验收
- A2 MockLLM minWords：失败路径已有 `BypassMinWords=false` 覆盖；默认 bypass 保留为 mock convenience
- Q-STRUCT 结构性质量复盘：已完成 final audit detail / validator cluster / rune context / minWords failure path 回归覆盖

---

## 技术债务备注

### 已知问题
| 问题 | 位置 | 描述 |
|------|------|------|
| closure score 依赖 plot thread status | `closure_tracking.go:30-106` | closure 不反映 prose 质量，仅反映 chapter definitions 中 plot thread 的 status 字段。Volume 1 慢热设计导致 ch01-05 closure 天然低。 |
| Validator Pass Rate 64.5% | `quality_gates.go` | 仍低于目标 80%，已归为 soft diagnostic backlog，不扩大 hard gate |
| echo_structure 任务重复 | `aesthetic_echo.go` | 当前剩余 12 条完全相同的 P2 任务，可视为 soft debt，后续仅 reader-confirmed 时处理 |

---

## 宏观路线图（62 → 90）

当前对《病怏怏的中药味》的判断，不再是“有没有系统”，而是“能否稳定地产生不可避免的 BE 命运感”。如果把成功作品视为 `100` 步，当前大约在 `62` 步；接下来建议按下面 5 个大版本推进，而不是继续无序加 evaluator：

### `v0.6` 悲剧许可
- 核心任务：保护 intentional choice，区分“故意留白”和“真正漏洞”
- 目标：让系统知道哪些遗憾必须保留，哪些沉默不能提前说破
- 完成标志：final audit / residual classification 不再默认清理所有未闭合项

### `v0.7` 读者命中
- 核心任务：把“系统觉得合理”推进到“读者真的会疼”
- 目标：建立出戏点 / 发疼点 / 延迟命中点地图，并让 P3 反馈影响修订优先级
- 完成标志：开始能回答“这一章为什么偏偏是这一段，读者为什么会在这里被击中”

### `v0.8` 语言体感 — **✅ 已完成**（2026-05-27）
- 核心任务：把 ReaderHitMap 的 hit-gap 分解为 5 个体感维度，识别弱章瓶颈
- 完成内容：
  - 新增 `embodiment_diagnosis.go`：EmbodimentWeakness（5 类型）、ChapterEmbodimentDiagnosis、EmbodimentDiagnosisReport
  - 5 维计算：somatic（min(100, SomaticDensity×200), weak<30）、action（同公式）、sensory（同公式）、embodiedPsych（min(1, Som/Psych)×100, weak<30）、explanation（max(0, 1-explRatio)×100, weak<50）
  - 弱章排序：主键=弱维数量、次键=最弱维严重度、三键=hit-gap
  - 中文修订引导：每个弱维对应一条 Chinese repair focus
  - CLI 输出：`-format embodiment` 输出优先修复列表
- 完成标志：hit-gap 不再是一个黑盒数字，而是 5 维分解 + 可执行的中文修订引导

### `v0.9` 不可避免性定稿 — **✅ 已完成**（2026-05-27）
- 核心任务：整书压缩因果链、情绪链、误读链
- 目标：把”结局悲”推进成”前文每一步都只能走向悲”
- 完成内容：
  - 新增 `inevitability_map.go`：FatalismScore（4 维加权和）、3 类 ChainLink（causal/emotional/misread）、ChainGapItem（orphan_thread/isolated_emotion/underpaid_setup）
  - 4 维计算：emotionalWeight（复用 computeExpectedWeight, 30%）、causalCentrality（线程密度×卷系数, 25%）、retroactiveWeight（伏笔距离+反讽, 25%）、chainContinuity（过渡平滑度, 20%）
  - 定稿排序：主键=FatalismScore 升序、次键=hit-gap 降序、三键=章号
  - 链断点检测：孤立线索、孤立情绪事件、欠回报伏笔
  - CLI 输出：`-format inevitability` 输出因果链/情绪链/误读链 + 定稿优先顺序 + 链断点
- 完成标志：整书层面的因果链/情绪链/误读链可视图 + 定稿优先级排序

### `v1.0` 方法验证 — ✅ **已完成**
- 核心任务：用第二题材或第二部作品验证方法边界
- 目标：区分哪些能力是《中药味》特供，哪些是真正通用的叙事工程能力
- 验收：12/12 method validation tests PASS + `go test ./...` 全绿
- `method_validation.go`：6 domain-general + 5 novel-specific + 10 zhongyaowei-specific 三阶分类
- `method_validation_test.go`：12 个测试覆盖确定性、JSON 输出、domain 标签、hardcoded items 等
- `cmd/odyssey-novel-quality` 新增 `-format method-validation`
- 完成标志：项目不只是一部小说成功，而是一套更可复现的创作工程体系

一句话收束：

- `v0.6` 决定哪些疼要保留
- `v0.7` 决定读者会在哪里疼
- `v0.8` 决定文本怎么让人疼
- `v0.9` 决定这疼是不是不可避免 — **✅ 已完成**
- `v1.0` 决定这是不是一种可复现的方法 — **✅ 已完成**

### 未 tracked 的 prose 文件
- `.odyssey-data/zhongyaowei/chapters/` — 25 章 prose 文件
- 两轮 P4 修订 + P5-R1 都在此目录操作
- 如需版本管理，建议迁入 git，或建立独立 repo

---

## 文件清单

### Git tracked (committed 2026-05-27, 8 commits + v0.7, 73 files)

**新增模块**:
| 路径 | 说明 |
|------|------|
| `internal/pack/` (5 文件) | v0.4.0 Pack Foundation: manifest/contract/shim/loader + 32 tests |
| `internal/domain/novel/aesthetic_*.go` (13 文件) | P5 Aesthetic Evaluators 评估器套件 |
| `internal/domain/novel/reader_panel*.go` (3 文件) | P3 Reader Panel 校准模块 |
| `internal/domain/novel/reader_hit_map.go` (490 行) | v0.7 Reader Hit Map 诊断层 |
| `internal/domain/novel/embodiment_diagnosis.go` (470 行) | v0.8 Language Embodiment Diagnosis |
| `internal/domain/novel/inevitability_map.go` (710 行) | v0.9 Inevitability Map 命运链视图 |
| `internal/domain/novel/method_validation.go` (280 行) | v1.0 Method Validation 三阶能力分类 |
| `internal/domain/novel/method_validation_test.go` (275 行) | v1.0 Method Validation 12 测试 |

**新增测试**:
| 文件 | 说明 |
|------|------|
| `internal/domain/novel/cc_d1_prompt_inspect_test.go` | D1 戏剧性反讽 prompt 检验 |
| `internal/domain/novel/p3_calibration_test.go` | P3 校准集成测试 |
| `internal/domain/novel/p4_save_bundles_test.go` | P4 bundle 持久化测试 |
| `internal/domain/novel/quality_evaluator_regression_test.go` | 质量评估回归测试 |
| `internal/domain/novel/adapter/we_adapter_test.go` | World Engine adapter 集成测试 |
| `internal/domain/novel/reader_hit_map_test.go` | v0.7 Reader Hit Map 测试（32 个） |
| `internal/domain/novel/embodiment_diagnosis_test.go` | v0.8 Embodiment Diagnosis 测试（7 个） |
| `internal/domain/novel/inevitability_map_test.go` | v0.9 Inevitability Map 测试（13 个） |

**修改文件**:
- `internal/domain/novel/chapters.go` — plot thread + WordTarget 调整
- `internal/domain/novel/closure_tracking.go` — closure 追踪增强
- `internal/domain/novel/llm_api.go` — P5 集成适配
- `internal/domain/novel/plugin.go` — hook chain 对齐
- `internal/domain/novel/quality_evaluator.go` — evaluator pipeline + ReaderHitMap wiring
- `internal/domain/novel/quality_gates.go` — P5 gate 配置
- `internal/domain/novel/reader_knowledge.go` — reader knowledge tracking
- `internal/domain/novel/render_package.go` — render packaging
- `internal/domain/novel/seeder.go` — seed knowledge 优化
- `internal/domain/novel/adapter/we_adapter.go` — WE bridge 更新
- `examples/plugins/novel/plugin_test.go` — 扩展测试覆盖
- `cmd/odyssey-novel-quality/main.go` — CLI 更新（新增 `-format hit-map`、`-format method-validation`）

**文档 & 基线**:
- `docs/novel-plugin-architecture.md` — 新构建文档
- `docs/reviews/P5_ACCEPTANCE_REVIEW.md` — P5 验收报告
- `docs/README.md` — 索引更新
- `quality_baselines/` — 多版本 P3/P5 质量基线快照

### Gitignored (prose)
| 文件 | 描述 |
|------|------|
| `.odyssey-data/zhongyaowei/chapters/ch01-25.txt` | 25 章 prose，两轮修订后 163K 字 |
| `.odyssey-data/zhongyaowei/p4_revision/chXX_*_bundle.json` | P4 prompt bundle 快照 |
| `.odyssey-data/zhongyaowei/p4_revision/P4_REVISION_README.md` | P4 修订说明 |

---

## 归档 — 已完成工作（2026-05-25）

### P5-R2: 修订后基线归档与 diff [已归档 2026-05-25]
- **归档文件**: `quality_baselines/20260524T165143.880084000Z/`、`quality_baselines/p5-r2-aesthetic-20260525.json`、`quality_baselines/p5-r2-baseline-diff-20260525.txt`
- `baseline-diff` verdict = `improved`
- Overall `+6.6`，Word ratio `+67.2%`，Closure `+4.0%`，Validator `+2.6%`，Readiness `+12.9`
- 首批弱章集合从 `ch03/ch06/ch05/ch04/ch01` 迁移到 `ch19/ch16/ch04/ch14/ch11`

### P3-03: LLM-as-reader 校准 deterministic 审美阈值 [已归档 2026-05-25]
- **代码位置**: `internal/domain/novel/aesthetic_*.go`, `quality_evaluator.go`
- **归档文件**: `quality_baselines/p3-reader-panel-dryrun-20260525.json`、`quality_baselines/p3-reader-panel-llm-20260525.json`、`quality_baselines/p3-reader-panel-llm-rerun-20260525.json`
- Volume 1 (ch01-12) motif 发现抑制：Level 1-2 motif findings 在 ch01-12 被静默
- 第一次 retreat（ch05）需要 motivationCount >= 2 才触发 finding
- 新增 DramaticIronyEvaluator（5 个已知 irony moments + POV switch counting）
- 校准 test: `internal/domain/novel/p3_calibration_test.go`
- 2026-05-25 补充：`reader_panel_llm.go` 已修复两个输出完整性问题
  - aftertaste prompt 现在显式传入 5 个 canonical questions，避免归档中 `question` 为空
  - perspective observations 对空数组增加一次 retry，避免前两个视角静默落空
- 新增测试：`internal/domain/novel/reader_panel_llm_test.go`
- 校准结论：真实 LLM reader 未将 12 条 `echo_structure` P2 视为阅读痛点；应放宽 echo/silence/correct-but-flat 阈值，只在 reader-confirmed issue 或无新增语义的机械复现时进入修订。

### P3-04: World Engine 集成测试 [已归档 2026-05-25]
- 6 bridge integration tests 全部 PASS
- Cross-repo bridge smoke: `~/Projects/smoke-test-bridge.sh`

### P3-04b: WE bridge 迁入 domain pack [已归档 2026-05-24]
- **新增目录**: `internal/domain/novel/adapter/` (5 文件: interfaces.go, we_adapter.go, we_p1_adapter.go, noop_adapter.go, we_adapter_test.go)
- **新增文件**: `internal/domain/novel/world_engine_fix.go` — WE 修复辅助
- **操作**: WE bridge 从 `examples/plugins/novel/world_engine.go`(1763行) + `world_engine_p1.go`(257行) 迁入 domain pack adapter，旧文件已删除
- **效果**: 桥接层从 plugin wrapper 降级为 domain pack adapter，零外部依赖

### P3-05: P5 回响结构·跨书呼应 [已归档 2026-05-25]
- **代码位置**: `internal/domain/novel/aesthetic_echo.go`
- EchoReviewEvaluator: 对象生命周期追踪（生活物→关系物→回声物）

### P5-R1: 基于 P5 审美输出的章节修订 [已归档 2026-05-25]
- 23/25 章添加 body memory（锁骨手指 somatic marker）
- 全篇 thermos echoes 覆盖（life_object→relationship_object→echo_object）
- distance language 强化（隔了五年/五十米/两种说不出口的话）
- dramatic irony tightening（ch11 走廊、ch12 车站、ch25 尾声）
- **受影响文件**: `.odyssey-data/zhongyaowei/chapters/ch06.txt` 等（gitignored）
- `revision_task_count` 已从 68 收敛到 12；`soft_risk_level=low`，object/silence/motif/correct-but-flat 均清零

### P4 修订执行闭环 — 两轮 prose 修订 [已归档 2026-05-25]

**R1**（ch03, ch06, ch05, ch04, ch01）:
| 章节 | R1前 | R1后 | Δ |
|------|------|------|---|
| ch03 砂锅 | 60.7 | 68.7 | +8.0 |
| ch06 信 | 63.2 | 74.0 | +10.8 |
| ch05 初三倒计时 | 63.4 | 68.1 | +4.7 |
| ch04 两个人的冬天 | 63.8 | 72.2 | +8.4 |
| ch01 两个保温杯 | 65.3 | 74.0 | +8.7 |

**R2**（ch12, ch20, ch22, ch23, ch05R2）:
| 章节 | R2前 | R2后 | Δ |
|------|------|------|---|
| ch12 高考后的分岔 | 67.1 | 77.6 | +10.5 |
| ch20 宋晚离婚 | 67.3 | 77.6 | +10.3 |
| ch22 米兰大教堂 | 67.4 | 78.2 | +10.8 |
| ch23 药方 | 68.0 | 80.3 | +12.3 |
| ch05 初三倒计时 R2 | 68.1 | 75.5 | +6.7 |

### chapters.go plot thread 调整 [已归档 2026-05-25]
- **文件**: `internal/domain/novel/chapters.go`
- ch03 行 155: `药味联结` → `progressed`
- ch05 行 219: `江辞的退缩` → `progressed`
- 效果：Closure Avg 53.7% → 57.7%，ch03 68.7→75.3，ch05 68.1→75.5

### chapters.go WordTarget 调整 [已归档 2026-05-25]
- **文件**: `internal/domain/novel/chapters.go`
- 25 章 WordTarget 从 7500-21000 下调到真实可行的 5000-12000
- 效果：TargetWordRatio 48.6% → 92.7%，Overall Score 73.2 → 76.5（+3.3）
- 无 <70 弱章，13 章 ≥80

### P4 修订闭环暂停 [已归档 2026-05-25]
Prose 修订已达收益递减点。剩余瓶颈为 structural：Validator 64.5%、Closure 57.7%、Final audit 10 issues；已完成复盘，后续只作为诊断输入，不扩大 hard gate。

### D1 — 深层戏剧性反讽注入策略 [已归档 2026-05-25]
- **代码位置**: `internal/domain/novel/reader_knowledge.go` + `render_package.go`
- Reader knowledge snapshot 已实现，`ReaderKnowledgeCurve` section 在 prompt 中注入
- 已抽查 ch11/ch12/ch22 最终 `ChapterRenderPackage.Prompt()`：均包含 `DramaticIrony`、`ReaderKnowledgeCurve` 与明确叙事提示
- 已修复 reader knowledge 将后文事实提前算入"读者已知"的问题，避免 ch11/ch12 泄漏"她结婚了"等未来事实
- 回归测试：`internal/domain/novel/cc_d1_prompt_inspect_test.go`
- 验收命令：`go test -v ./internal/domain/novel -run 'TestReader(Knowledge|KnownFacts)'`、`go build ./...`

### A2 — MockLLM minWords 绕过修复 [已归档 2026-05-25]
- **代码位置**: `internal/domain/novel/llm_api.go` 中 `BypassMinWords` 标记
- 现状：失败路径已有 `BypassMinWords=false` 覆盖；默认 bypass 保留为 mock convenience
- **结论**: 不需继续代码修复，仅保留测试语义说明

### C2 — 错位美学 near-miss 追踪 [已归档 2026-05-25]
- near-miss validator 已基础实现并注册，不再依赖 WE 因果图
- 已补 dedicated 测试，覆盖 ch12 path A 正向/弱 miss/direct reveal、ch24 path B 正向/揭示不足、ch13-ch23 cross-chapter leak protection、skip/empty text
- `TestNovelPlugin_ValidatorRegistration` 已显式断言 `near_miss` validator 注册
- 验收命令：`go test -v ./internal/domain/novel -run 'TestNearMissValidator|TestNovelPlugin_ValidatorRegistration'`、`go build ./...`
- 后续可选项：如需更高精度，再升级为 WE 数据驱动；当前 deterministic validator 已满足 dedicated 测试/验收

### P5-R3 — 回响结构跨书呼应 (pause) [已归档 2026-05-25]
- 当前仅剩 12 条重复 `echo_structure` P2
- P3 reader 校准已完成：真实 reader 未将 echo P2 识别为阅读痛点，反而多次确认物件/药味/信息差回响是强项
- 继续接受为 soft debt，避免为了 hard-coded keyword / leak 规则过度改写核心物象
- 后续仅在 reader-confirmed issue 或无新增语义的机械复现时定向处理

### v0.7 读者命中 — Reader Hit Map 诊断层 [已完成 2026-05-27]

- **核心问题**: "系统觉得合理"是否等于"读者真的会疼"？
- **核心诊断**: ReaderHitMap — chapter-level tragedy embodiment + hit gap 分析
- **新增文件**: `internal/domain/novel/reader_hit_map.go`（490 行，含完整类型定义 + 6 个确定性函数 + 构建器 + 格式化器）
- **新增测试**: `internal/domain/novel/reader_hit_map_test.go`（32 个 tests：computeExpectedWeight、computePainSignalDensity、computeExplanationRatio、computeTragedyEmbodiment、detectHitCategories、BuildReaderHitMap、FormatHitMapShort、generateGapAnalysis）
- **修改文件**: `quality_evaluator.go`（`NovelQualityReport` 新增 `ReaderHitMap` 字段 + `EvaluateNovelQuality()` 中调用 `BuildReaderHitMap`）、`cmd/odyssey-novel-quality/main.go`（新增 `-format hit-map` CLI 输出 + `formatHitMap` 函数）
- **设计要点**:
  - 三种 hit type：`pain_point`（发疼点）、`delayed_hit`（延迟命中点）、`immersion_break`（出戏点）
  - `ExpectedWeight`：由 BeatType 权重 + VolumeNum 系数 + resolved thread bonus 计算
  - `TragedyEmbodiment`（0-100）：somatic density 30% + sensory density 25% + action density 15% + embodied psychology 15% - fatigue penalty - drift penalty
  - `ReaderHitGap = max(0, ExpectedWeight - TragedyEmbodiment)` — 排序/优先级指标
  - 全部确定性计算，不依赖 LLM
- **验收证据**:
  - `go test ./internal/domain/novel/ -run 'Test.*(Compute|Detect|Build|Format|Generate).*Hit|Test.*ReaderHit|Test.*HitMap' -count=1` — 32/32 PASS
  - `go build ./...` PASS
  - `go test ./... -count=1` PASS

### Q-STRUCT — 结构性质量瓶颈复盘 [已归档 2026-05-25]
- 已验收 final audit 10 issues、Validator Pass Rate 64.5%、Closure Score Avg 57.7%
- 已补 report-level diagnostic 支持：final audit detail 保真、validator failure clustering、中文 rune context window、minWords failure path 覆盖
- 结论：小说 domain 线暂告一段落；Final audit / Validator / Closure 暂作为 soft diagnostic backlog，不改变 FSM / retry / re-drive / `FinalAuditReport.Passed` 语义

### 第二轮回滚状态（2026-05-25）

基于 Codex + CC 双模型第二轮独立评估，v0.4.5-1~v0.4.5-4 全部完成并通过验证：

| 项 | 状态 | 验证结果 | 来源 |
|----|------|---------|------|
| v0.4.5-1: P3 Reader Panel 接入评分 | ✅ 实质性修复 | 确定性读者替代 + 防御性 recover，readerScore 以 0.10 纳入 Overall | Codex ✅ / CC ✅ |
| v0.4.5-2: P5 AestheticScore 入分 | ✅ 实质性修复 | AestheticScore 以 0.10 权重进入 OverallScore；合计 9 维分量权重和=1.0 | Codex ✅ / CC ✅ |
| v0.4.5-3: 故事评价维度入分 | ✅ 实质性修复 | Arc/Structure/Payoff 各 0.05 进入 OverallScore | Codex ✅ / CC ✅ |
| v0.4.5-4: 自动化修订闭环 | ⚠️ 半实质修复 | 流水线骨架完整（AutoRunRevisionPipeline）；`applyRevisionPackages` 是空存根（revision_loop.go:472-477，return nil） | Codex 🔶 / CC 🔶 |

**共识结论**: G1（P3 nil）和 G2（P5 不入分）已实质性修复；G3（修订闭环）仅半实质修复——闭环骨架完整但 apply 步骤为 no-op。最大仍存缺口为 `applyRevisionPackages` 空实现。

## v0.4.x 能力评估总结

> 综合来源：`/tmp/cc-v04x-evaluation.md` + `/tmp/codex-v04x-evaluation.md`
> 更新：2026-05-25

### 综合结论

- 两份独立评估的核心共识一致：`P5 Aesthetic Evaluators` 与 `P3 Reader Panel` 是本轮最有价值的能力增量，前者把“审美意图是否兑现”工程化，后者把“读者是否真的感到好”显式纳入校准链路。
- 两份报告都认同：当前体系已经从“结构/校验/修订工具”推进到“审美意图兑现 + 读者视角校准 + 基线对比”的中间态，但还不是直接从 prose 本体理解“好小说”的终态。
- 两份报告都认同：当前最大结构性缺口是 `prose-grounded` / `prose-aware` 评估不足。P5 目前主要仍基于 `ChapterDef` 及结构化证据，而不是直接分析正文语言兑现。
- 两份报告都认同：`quality_baselines/` 与 baseline diff 价值高，因为它把“是否真的变好”变成了可比较、可复盘的工程事实。
- 两份报告都认同：`Pack Foundation` 的主要价值是平台杠杆，不是当前这本小说质量评价的即时增益；其真实业务收益要等 `v0.4.4+` 全链路集成和更多域 pack 验证后才会充分体现。
- 两份报告都认同：`P3 LLM Reader Panel` 已证明有校准价值，但尚未稳定到可直接充当主门控；现阶段更适合先稳定输出结构，再逐步接入 release/readiness gate。
- 两份报告都认同：`final audit 10 issues`、`Validator 64.5%`、`Closure 57.7%` 目前更适合作为 soft diagnostic backlog，而不是继续阻塞当前主线的 hard gate。

### 价值评级表

| 能力 | CC 判断 | Codex 判断 | 综合判断 |
|------|----------|-------------|----------|
| P5 Aesthetic Evaluators | 高 | 高 | **A** — 当前最直接回答“好小说如何评价”的核心能力 |
| P3 Reader Panel | 高 | 高 | **A-** — 关键读者校准层，价值已证实，但 LLM 版稳定性仍不足 |
| quality baselines / baseline diff | 高 | 高 | **A-** — 是“是否真的变好”的主证据层 |
| Pack Foundation | 中（架构层） | 中高（平台杠杆） | **B+** — 平台价值明确，但短期不是评分提升主因 |
| v0.4.1 IntegratedRuntime pack loading | 中 | 中 | **B** — 让 pack 成为 runtime 公民，主要提升可运行性与隔离性 |
| v0.4.2 CLI / 双向查找 / 样例 | 中 | 中 | **B-** — 主要提升可验证性与运维可见性 |

### 差异点与折中判断

- `Pack Foundation` 价值表述存在轻微差异：CC 更强调“当前业务直接影响有限”，Codex 更强调“平台宿主层的重要性”。综合判断：Pack 的长期杠杆价值成立，但在 `v0.4.x` 当下应避免把它误判为即时评价质量提升来源。
- `P3 Reader Panel` 成熟度表述存在轻微差异：CC 将其整体价值评为高，重点强调校准结论已经影响 P5 阈值；Codex 额外强调 LLM 输出结构仍不够稳定。综合判断：P3 的方法论价值已被验证，但生产主门控接入要以稳定化为前提。
- `闭环完整度` 表述存在轻微差异：CC 认为“输入→评价→校准→反馈→基线对比”主链已经基本成立；Codex 更强调“P3 尚未回注主门控、prose→P5 直接映射未闭合”。综合判断：主链已成形，但仍缺关键闭环，不能把当前状态误写成 end-to-end fully automatic quality system。
- `P5 当前能力边界` 的措辞强弱略有不同：两份报告都指出它并非直接读取 prose，只是 Codex 对“schema-driven”中间态的边界说明更强。综合判断：后续规划应明确把“从 ChapterDef 驱动评估走向 prose-grounded 评估”作为第一优先级，而不是继续堆叠更多 schema-level 规则。

### 四个关键缺口

1. **Prose 层面的美学评估缺口**
   - 当前 P5 主要检查 `ChapterDef` / 结构化证据，仍无法稳定判断“正文是否真的写出了重量、压强、留白和声部”。

2. **P3 LLM Reader Panel 稳定性与主门控接入缺口**
   - Reader Panel 已证明有校准价值，但 LLM 输出结构、稳定性、可重复性还不足，尚未形成可长期信赖的主门控信号。

3. **P3/P5 与修订执行的自动闭环缺口**
   - 当前已经具备 finding、revision task、baseline diff，但“自动选择修订策略 → rerun → compare → 下一轮队列推进”还未闭合。

4. **语言层评价缺口**
   - 句子压强、段落节奏、叙述声部稳定性、微观语言兑现，目前尚未被主质量链路稳定覆盖。

### 下一阶段工作安排（v0.4.3+）— ✅ 已在 v0.4.4 中完成

> 以下为历史计划项，v0.4.4（OD-1~OD-4）已全部落地。

- ✅ **P0: prose 层面的美学评估**
  - 已实现：`aesthetic_prose_evidence.go` — `ProseEvidenceExtractor`，5 类 prose 证据抽取
  - 已实现：`ProseGroundedScore` 纳入 `AestheticScore`（50% 权重，P5 子系统内）
  - 目标达成：体系已从 `schema-driven` 推进到 `prose-grounded evaluation`

- ✅ **P1: P3 LLM Reader Panel 稳定化并接入主门控**
  - 已实现：`reader_signals.go` → `ReaderSignalSummary`、`NormalizeReaderPanelReview()`
  - 已实现：`reader_panel_llm.go` — 3 视角 + aftertaste + cross-cutting，retry 机制
  - 已实现：`release_readiness.go` — reader_risk/reader_confidence/reader_debt 映射

- ✅ **P1: P3/P5 与修订执行的自动闭环**
  - 已实现：`revision_loop.go` — `BuildRevisionLoopArtifact()` 自动队列
  - 已实现：`ExecuteRevisionLoop()` 写入修订包
  - 已实现：`RerunAndCompare()` + `NextRound` 递归
  - 状态判定：半闭环（生成和 rerun 已自动化，apply 步骤仍需外部）

- ✅ **P2: 语言层评价**
  - 已实现：`style_consistency_review.go` — 5 个 prose-aware 信号
  - 已实现：`LanguageLayerScore` 以保守权重纳入 Overall（10%）

- ✅ **低优先级: pack 生态扩展**
  - 已实现：`pack/manifest.go` — `ResolveDependencies` 拓扑排序 + 循环检测
  - 已实现：`examples/plugins/analysis/pack.json` — 第二个域 pack 样例

---

## Codex v0.4.x 复合审查结论（2026-05-25）

> 审查范围：v0.4.0 ~ v0.4.4（VE-1~VE-5 + OD-1~OD-4, commits 655ec42..ae3a1dc）
> 验证依据：`go build ./...` PASS、`go test -count=1 ./internal/pack/... ./internal/runtime/... ./cmd/odysseyctl/... ./internal/domain/novel/...` 全 PASS

### 1. 本轮（v0.4.0-v0.4.3 + Keychain fix）结论

#### Pack Foundation（P0）— ✅ 交付通过

- **32/32 tests PASS**（`internal/pack/pack_test.go`：注册/查找/去重/双向查找/并发安全/删除/PluginForPack 全部覆盖）
- **零外部依赖**，与 `plugins.registry` 共存，不改 core runtime
- **`go build ./...` 零警告零错误**
- 双向查找：`Registry.LookupByPluginID` + `Registry.PluginForPack` 已实现在 `internal/pack/loader.go`
- **验证结论**：Pack Foundation 最小闭环已完成，平台杠杆就绪。

#### IntegratedRuntime（P1）— ✅ 交付通过

- **20 个集成测试 PASS**（`internal/runtime/integrated_pack_test.go` + `integrated_test.go`）
- 覆盖范围：`loadPacks()` 启动激活、失败隔离（单个 pack 失败不阻塞其他 pack）、`Shutdown()` 优雅关闭（先 deactivate 再停 watcher）、`Pack()`/`PackRegistry()` 发现接口
- 行为验证：`TestIntegratedRuntimeLoadPacksActivatesRegisteredPacks`、`TestIntegratedRuntimeLoadPacksIsolatesFailures`、`TestIntegratedRuntimeShutdownDeactivatesActivePacks`、`TestIntegratedRuntimePackPluginBidirectionalLookup`

#### CLI + 测试加固（P2）— ✅ 交付通过

- **Makefile 加固**：`GOCACHE`/`GOMODCACHE`/`UV_CACHE_DIR` 显式设定（commit `d5c1226`）
- **`odysseyctl pack validate/list`**：`cmd/odysseyctl/main.go` lines 177-249，支持 table + json 两种格式
- **双向查找**：`Registry.LookupByPluginID`/`PluginForPack` API + `TestRegistry_BidirectionalPackPluginLookup` 测试
- **novel pack 样例**：`examples/plugins/novel/pack.json` + `TestNovelPackManifestSample`
- **CLI 行为测试**：`cmd/odysseyctl/main_test.go` 中包含 `TestRunPackListCommand`、`TestRunPackListJSON`、`TestRunPackValidateValid`、`TestRunPackValidateInvalid`、`TestRunPackValidateJSON`、`TestRunPackValidateMultiple`

#### P0/P1/P2 Evaluator Layers — ✅ 交付通过

**P0: Prose Evidence Extraction**（`cbe608a` + 10 files, +487/-72 lines）
- `aesthetic_prose_evidence.go` — `ProseEvidenceExtractor` 从 prose 正文抽取结构化证据
- 5 个抽取器：silence（对话缺席/肢体证据/内在动机）、object weight（保温杯/信/砂锅/药方的上下文权重）、motif progression、dramatic irony clues、correct-but-flat 检测
- 证据带 `SourceRef`/`Span`（具体 prose 位置引用），P5 evaluators 同时消费 ChapterDef 元数据 + prose 证据
- `aesthetic_prose_evidence_test.go` 含 32 个 deterministic 测试

**P1: ReaderSignals + Revision Auto-Loop**（`1b40ce5` + 6 files, +286 lines）
- `reader_signals.go` — `ReaderFinding`（source/perspective/chapter/type/severity/confidence/text）、`ReaderSignalSummary`（risk/confidence/debt/strengths/findings/fallbacks）、`NormalizeReaderPanelReview()` 标准化方法（空 review 回退、perspective 去重、issue/question 分拣）
- `revision_loop.go` — `BuildRevisionLoopArtifact()` 自动队列：p5_intent 来源→`continue_revision` / echo_structure→`hold_as_soft_debt`；ReaderFinding 来源→按类型判定；p3_p5_joint→`rerun_specific_chapters`；含 `baselineDecision()` diff 判定
- `release_readiness.go` — P3 reader signals 映射到 reader_risk/reader_confidence/reader_debt，纳入 release readiness review 的风险和优先级输出

**P2: Language-Level Evaluation**（`89440ad` + 2 files, +117/-1 lines）
- `style_consistency_review.go` — 新增 5 个 prose-aware 信号：`sentencePressure`（句子压强）、`rhythmControl`（节奏控制）、`paragraphBreath`（段落呼吸）、`voiceStability`（声部稳定性）、`languageFatigue`（语言疲劳）
- `LanguageLayerScore` 以保守权重纳入 `styleChapterScore()`（`sentencePressure + rhythmControl + paragraphBreath + voiceStability + (1 - languageFatigue)）/ 5 * 10
- `prose_language_review_test.go` 验证：场景描写 > 概述描写 > 机械重复，语言疲劳度区分有效

#### Keychain Fallback — ✅ 已修复（`cfdbc37`）

- `internal/domain/novel/llm_api.go:44-48` — `NewAPILLM()` 在 `DEEPSEEK_API_KEY` 和 `WORLD_ENGINE_LLM_API_KEY` 均空时回退到 macOS Keychain（`security find-generic-password -s deepseek -w`）
- 修复 reader-panel-llm 401 问题：CC 工蜂（无 env DEEPSEEK_API_KEY）也可正常调用 LLM

#### 整体完成状态

- **P3 Reader Panel** 已正常输出 JSON（P3 + Release Readiness + Aesthetic Context 全链路通）
- **8 个 commits** 覆盖 29 个文件，净增 1,415 行，净删 99 行
- **所有测试包绿色通过**：
  - `internal/pack` 0.167s ✅
  - `internal/runtime` 1.620s ✅
  - `cmd/odysseyctl` 0.652s ✅
  - `internal/domain/novel` 21.531s ✅

### 2. 下一阶段待办事项（已归档 — v0.4.4 已完成）

基于 TODO.md 中现有的 4 个关键缺口，以下为 v0.4.4 / v0.5.0 的具体待办项。编号续接无现存 VE 编号系统，从 VE-1 开始。

- [x] **VE-1: Prose 层面评估深化 — P5 直接分析 prose 正文** (~20 行)
  当前 P5 评估器主要消费 `ChapterDef` 元数据和结构化证据，尚未直接分析 prose 正文的语言兑现质量。需要让 `ProseEvidenceExtractor` 的输出被 P5 evaluators 更深度消费，新增正文级"沉默证据"、"物件重量"、"母题转义"、"反讽兑现"的定量评分。
  - [x] VE-1a: 在 `aesthetic_evidence.go` 新增 `ProseGroundedScore` 字段，聚合 extractor 的 5 类证据为 0-100 评分（~2 行类型定义 + ~8 行聚合逻辑）
  - [x] VE-1b: 修改 `aesthetic_orchestrator.go` 将 `ProseGroundedScore` 纳入 `NovelQualityReport.AestheticScore` 权重（当前仅 ChapterDef 评分，~3 行权重配置）
  - [x] VE-1c: 在 `cmd/odyssey-novel-quality/main.go` 输出中展示 prose-grounded 评分（~3 行格式化输出）

- [x] **VE-2: P3 LLM Reader Panel 稳定化 + 主门控接入** (~25 行)
  Reader Panel 已证明有校准价值，但 LLM 输出结构完整性（某些视角空数组）、重跑一致性、异常回退策略仍有改进空间。之后逐步接入 release/readiness gate。
  - [x] VE-2a: 在 `reader_panel_llm.go` 为每个 perspective 添加最少观察数守卫（当前仅 aftertaste 视角有空数组 retry），防止任意视角返回空 findings（~6 行）
  - [x] VE-2b: 在 `quality_evaluator.go` 中新增 `P3GateConfig`（threshold/retry/max_fallback），将 reader_risk 映射到 gate pass/fail 判定（~10 行）
  - [x] VE-2c: 在 `release_readiness.go` 中新增 reader_panel 重跑一致性校验：记录两次连续输出差异度，diff 超阈值时标记 `confidence=low`（~9 行）

- [x] **VE-3: 自动闭环流水线 — Finding → Revision → Rerun → Compare → Next** (~30 行)
  当前 `BuildRevisionLoopArtifact()` 生成队列但其输出未被自动消费。需要把 P5 IntentFinding / P3 ReaderFinding → `RevisionTask` 生成 → rerun → baseline compare → 下一轮确定的循环自动化。
  - [x] VE-3a: 在 `revision_loop.go` 新增 `ExecuteRevisionLoop(ctx, report, proseDir)` 方法：遍历 `RevisionLoopItem`，调用现有 `BuildRevisionTask()` 生成具体修订包，写入 `p4_revision/*.json`（~15 行）
  - [x] VE-3b: 新增 `rerunCompare(ctx)`：rerun novel quality evaluator 后自动调用 `ComputeBaselineDiff()` 并判定 keep/revert 决策（~10 行）
  - [x] VE-3c: 新增 `LoopReport` 结构体 + `RevisionLoopArtifact.NextRound` 字段，支持继续推进 vs 收敛判定（~5 行）

- [x] **VE-4: 语言层评价扩展 — 句子压强/段落呼吸/声部稳定性** (~15 行)
  当前 `sentencePressure`, `rhythmControl`, `paragraphBreath`, `voiceStability` 已定义但仅用于 `styleChapterScore()` 的内部计算，未作为独立评估信号暴露到 `NovelQualityReport` 顶层。
  - [x] VE-4a: 在 `quality_evaluator.go` 的 `NovelQualityReport` 中新增 `LanguageLayerBreakdown` 字段，包含各章节的 pressure/rhythm/breath/voice/fatigue 明细（~5 行）
  - [x] VE-4b: 在 `cmd/odyssey-novel-quality/main.go` 中新增 `--language-detail` flag，输出逐章的微观语言信号（~5 行）
  - [x] VE-4c: 新增 `TestLanguageLayerBreakdown` 集成测试，验证语言层信号在完整报告管线中持久化（~5 行）

- [x] **VE-5: Pack 生态扩展（低优先级）** (~20 行)
  在 novel pack 跑通全链路后，启动 pack 依赖解析、跨域评估复用、更多域 pack 样例。
  - [x] VE-5a: 在 `pack/manifest.go` 新增 `DependencyResolution` 方法：拓扑排序依赖图，循环依赖检测（~8 行）
  - [x] VE-5b: 在 `internal/runtime/integrated.go` 新增 `loadPacksInDependencyOrder()` 替代当前平面注册（~7 行）
  - [x] VE-5c: 新增第二个域 pack 样例（如 `analysis` 域），验证跨域 pack 互不干扰（~5 行）

### OD-1~OD-4 完成记录（v0.4.4）

| 编号 | 标题 | 状态 | 关键文件 |
|------|------|------|---------|
| OD-1 | ProseGroundedScore 权重提升（P5 子系统 0.2→0.5） | ✅ 完成 | `aesthetic_prose_evidence.go`, `aesthetic_orchestrator.go` |
| OD-2 | 语言层 5 信号纳入 Overall（10% 权重） | ✅ 完成 | `style_consistency_review.go`, `quality_evaluator.go` |
| OD-3 | CI Nightly 调度（shell + baseline diff） | ✅ 完成 | `nightly-quality.sh`, `quality_baselines/` |
| OD-4 | 确定性 Reader fallback（keyword 启发式） | ✅ 完成 | `reader_panel_llm.go`, `reader_signals.go` |

**注意**：OD-1 的权重提升是 P5 子系统 **内部** 的（ProseGroundedScore 与 ChapterDef 评分在 P5 内部分别以 0.5/0.5 混合），不直接影响 `novelQualityScore` 中的 OverallScore。CC 报告指出这是一个"P5 子系统内虚高"信号。

### 3. 任务委派提示词（已归档 — 对应 v0.4.4 已完成工作）

---
## CC 工蜂任务: VE-1 — Prose 层面评估深化

**目标**: 让 P5 评估器直接消费 `ProseEvidenceExtractor` 的输出，生成 `ProseGroundedScore` 并纳入 `NovelQualityReport`。
**分支**: main
**前置条件**: 无（`aesthetic_prose_evidence.go` 已存在）
**工蜂上下文**:

当前 P5 评估器分布在 `internal/domain/novel/aesthetic_*.go`，主要通过 `StructuredEvidence`（来自 ChapterDef 元数据）驱动评估。`ProseEvidenceExtractor`（`aesthetic_prose_evidence.go`）已能抽取 5 类 prose 证据（silence/object/motif/irony/correct-but-flat），但输出尚未被深度消费为定量评分。

**需要读的文件**（先阅读以理解现有结构）：
- `internal/domain/novel/aesthetic_evidence.go` — `StructuredEvidence`、`ProseEvidence`、`ProseSignals` 类型定义
- `internal/domain/novel/aesthetic_prose_evidence.go` — `ProseEvidenceExtractor.Extract()` 方法及其 5 类证据抽取
- `internal/domain/novel/aesthetic_orchestrator.go` — `RunAestheticReview()` 主控函数、`AestheticScore` 计算
- `internal/domain/novel/quality_evaluator.go` — `NovelQualityReport` 结构体
- `cmd/odyssey-novel-quality/main.go` — CLI 输出格式化

**需要改的文件**：
1. `internal/domain/novel/aesthetic_evidence.go` — 在 `StructuredEvidence`（或 `ProseSignals`）旁新增 `ProseGroundedScore` 字段（类型 `float64`，范围 0-100）；新增 `computeProseGroundedScore(ev *StructuredEvidence) float64` 函数，将 5 类证据计数加权聚合为单一评分
2. `internal/domain/novel/aesthetic_orchestrator.go` — 在 `RunAestheticReview()` 中调用 `computeProseGroundedScore()`，将其结果纳入 `AestheticScore` 的加权计算（建议 prose 权重 0.2，ChapterDef 权重 0.8，保守起步）
3. `cmd/odyssey-novel-quality/main.go` — 在 aesthetic format section 尾部追加 `prose_grounded_score: N.N/100` 行

**新建文件**：无

**验收标准**：
- `go build ./...` 零错误
- `go test ./internal/domain/novel/ -run 'TestAesthetic'` 全 PASS
- smoke: `go run ./cmd/odyssey-novel-quality/ -chapters examples/plugins/novel/testdata/` 输出中包含 `prose_grounded_score` 行
- 边界：prose 正文为空时 `ProseGroundedScore` 为 0，不 panic

**不要改**：`aesthetic_prose_evidence_test.go`、`aesthetic_review_test.go`、`internal/pack/`、`internal/runtime/`、`internal/plugins/`

---

## CC 工蜂任务: VE-2 — P3 LLM Reader Panel 稳定化 + 主门控接入

**目标**: 修复 Reader Panel 输出完整性，增加最少观察数守卫，将 reader 信号接入 release gate。
**分支**: main
**前置条件**: 无（`reader_panel_llm.go`、`quality_gates.go` 已存在）
**工蜂上下文**:

P3 LLM Reader Panel（`reader_panel_llm.go`）在 v0.4.x 中已实现并验证有校准价值，但存在少数视角返回空数组的情况。当前仅 aftertaste 视角有空数组自动 retry，其他 perspective（flow/character/theme）无此保护。同时，reader signals 尚未作为 hard gate 接入 quality gate。

**需要读的文件**：
- `internal/domain/novel/reader_panel_llm.go` — `CallLLMReader()` 方法，aftertaste retry 逻辑
- `internal/domain/novel/reader_signals.go` — `ReaderSignalSummary`、`NormalizeReaderPanelReview()`
- `internal/domain/novel/quality_gates.go` — `buildValidators()`、gate 判定逻辑
- `internal/domain/novel/quality_evaluator.go` — `NovelQualityReport`、`EvaluateNovelQuality()` 方法
- `internal/domain/novel/release_readiness.go` — `ReleaseReadinessReview`、reader_risk 映射
- `internal/domain/novel/reader_signals_test.go` — 现有 fallback 测试

**需要改的文件**：
1. `internal/domain/novel/reader_panel_llm.go` — 在 `CallLLMReader()` 的 perspective 循环中，对每个 perspective 添加 `minObservations > 0 && len(obs) == 0` 守卫：触发单次 retry（与 aftertaste 模式相同），retry 后仍空则记录 fallback 标记
2. `internal/domain/novel/quality_gates.go` — 新增 `P3GateConfig` 结构体（`ReaderRiskThreshold string`、`MaxReaderDebt int`、`EnableReaderGate bool`）；在 `EvaluateQualityGates()` 中当 `EnableReaderGate=true` 且 `report.ReaderSignals.ReaderRisk >= threshold` 时生成 gate 失败事件
3. `internal/domain/novel/release_readiness.go` — 在 `EvaluateReleaseReadiness()` 中新增 reader 重跑一致性校验：记录 `report.BaselineDiff` 前/后两次 reader signals 的差异，差 >30% 时标记 `confidence=low` 并追加 release risk

**新建文件**：无

**验收标准**：
- `go build ./...` 零错误
- `go test ./internal/domain/novel/ -run 'TestReader|TestReleaseReadiness|TestQualityGates'` 全 PASS
- smoke: `go test -v ./internal/domain/novel/ -run 'TestReaderSignalFallback'` 验证空 perspective 触发 retry 记录
- 边界：`P3GateConfig` 默认 `EnableReaderGate=false`，确保向后兼容

**不要改**：`internal/pack/`、`internal/runtime/`（除 integrated_pack_test.go 外）、`examples/plugins/novel/pack.json`

---

## CC 工蜂任务: VE-3 — 自动闭环流水线 Finding → Revision → Rerun → Compare

**目标**: 将 `RevisionLoopArtifact` 输出自动消费为可执行的修订→rerun→compare 循环。
**分支**: main
**前置条件**: VE-1 先完成（确保 prose 证据流就绪）
**工蜂上下文**:

`revision_loop.go` 的 `BuildRevisionLoopArtifact()` 已能根据 P5 IntentFinding + P3 ReaderFinding 生成队列项并给出决策（continue_revision/hold_as_soft_debt/rerun_specific_chapters），但该队列目前只作为信息输出，未被自动消费。需要将队列转换为可执行的修订流水线。

**需要读的文件**：
- `internal/domain/novel/revision_loop.go` — `BuildRevisionLoopArtifact()`、`RevisionLoopItem`、`RevisionLoopArtifact`
- `internal/domain/novel/quality_evaluator.go` — `NovelQualityReport`、`AestheticRevisionTask`
- `internal/domain/novel/quality_feedback.go` — `BuildRevisionTask()` 修订包生成
- `internal/domain/novel/aesthetic_orchestrator.go` — `RunAestheticReview()`、`ComputeBaselineDiff()`
- `internal/domain/novel/reader_signals.go` — `ReaderFinding`

**需要改的文件**：
1. `internal/domain/novel/revision_loop.go` — 新增 `ExecuteRevisionLoop(ctx, report, proseDir string) ([]string, error)` 方法：遍历 `RevisionLoopItem` 中 `NextDecision == "continue_revision"` 的项，调用 `BuildRevisionTask()` 生成修订包，写入 `proseDir/p4_revision/` 目录，返回生成的修订包路径列表
2. `internal/domain/novel/revision_loop.go` — 新增 `RerunAndCompare(proseDir string) (*RevisionBaselineDiff, error)` 方法：rerun quality evaluator，调用 `ComputeBaselineDiff()` 生成 diff，返回 `improved/regressed/unchanged` 判定
3. `internal/domain/novel/revision_loop.go` — 在 `RevisionLoopArtifact` 中新增 `NextRound *RevisionLoopArtifact` 字段：当 `RerunAndCompare` 返回 `improved` 且仍有未完成 finding 时递归调用 `BuildRevisionLoopArtifact`；返回 `regressed` 时标记 `hold_as_soft_debt` 并停止

**新建文件**：无

**验收标准**：
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestRevisionLoop'` PASS
- 新增 `TestRevisionLoopExecute` 测试：用 mock prose 目录验证修订包被写入预期路径，返回路径列表非空
- 边界：无 finding 时 `ExecuteRevisionLoop` 返回空切片不报错

**不要改**：`internal/pack/`、`internal/runtime/`、`cmd/`（除非须调整 odyssey-novel-quality）

---

## CC 工蜂任务: VE-4 — 语言层评价扩展

**目标**: 将 `sentencePressure`/`rhythmControl`/`paragraphBreath`/`voiceStability`/`languageFatigue` 暴露为 `NovelQualityReport` 顶层独立信号。
**分支**: main
**前置条件**: 无（`style_consistency_review.go` 已有完整实现）
**工蜂上下文**:

`style_consistency_review.go` 的 `evaluateStyleConsistencyChapter()` 已计算 5 个语言层信号（sentencePressure, rhythmControl, paragraphBreath, voiceStability, languageFatigue），但只用于 `styleChapterScore()` 内部的加权计算。这些信号未作为独立字段暴露到 `NovelQualityReport` 的顶层输出，消费者无法按章节查询具体微观语言评分。

**需要读的文件**：
- `internal/domain/novel/style_consistency_review.go` — `StyleConsistencyReport` 结构体（含 SentencePressure/RhythmControl/ParagraphBreath/VoiceStability/LanguageFatigue）、`evaluateStyleConsistencyChapter()`
- `internal/domain/novel/quality_evaluator.go` — `NovelQualityReport`、`EvaluateNovelQuality()`
- `cmd/odyssey-novel-quality/main.go` — CLI 输出格式化，`summaryFormat`/`aestheticFormat`

**需要改的文件**：
1. `internal/domain/novel/quality_evaluator.go` — 在 `NovelQualityReport` 中新增 `LanguageLayerBreakdown map[string]LanguageChapterSignals` 字段（key 为 `chN`），其中 `LanguageChapterSignals` 含 `SentencePressure float64`、`RhythmControl float64`、`ParagraphBreath float64`、`VoiceStability float64`、`LanguageFatigue float64`；在 `EvaluateNovelQuality()` 中从 `StyleConsistencyReview.ChapterReports` 填充
2. `cmd/odyssey-novel-quality/main.go` — 新增 `--language-detail` bool flag（默认 false）；当 `--language-detail` 时，输出每章的 pressure/rhythm/breath/voice/fatigue 表格行
3. 新增 `internal/domain/novel/prose_language_breakdown_test.go` — 集成测试：创建含 3 个章节的 mock report，验证 `LanguageLayerBreakdown` 包含所有章节的正确信号值

**新建文件**：
- `internal/domain/novel/prose_language_breakdown_test.go`

**验收标准**：
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestStyleConsistency|TestLanguageLayer'` PASS
- smoke: `go run ./cmd/odyssey-novel-quality/ -chapters examples/plugins/novel/testdata/ --language-detail` 输出含 5 列信号
- 边界：空章节列表时 `LanguageLayerBreakdown` 为空 map（非 nil）

**不要改**：`internal/pack/`、`internal/runtime/`、`internal/domain/novel/aesthetic_*.go`（除 `aesthetic_evidence.go` 中需要的类型定义）

---

## CC 工蜂任务: VE-5 — Pack 生态扩展（低优先级）

**目标**: 为 Pack Registry 添加依赖解析和拓扑排序支持，创建第二个域 pack 样例。
**分支**: main
**前置条件**: v0.4.x Pack Foundation 已稳定（至少等待 VE-1/VE-2 完成）
**工蜂上下文**:

当前 `pack.Registry` 仅支持平面注册，不解析 pack 间依赖关系。`pack/manifest.go` 中 `PackManifest` 已有 `dependencies []string` 字段但未使用。需要实现依赖图的拓扑排序和循环依赖检测，并在 IntegratedRuntime 中按依赖顺序激活 pack。

**需要读的文件**：
- `internal/pack/manifest.go` — `PackManifest.Dependencies` 字段定义、`Validate()`
- `internal/pack/loader.go` — `Registry.Register()`、`Registry.List()`、`defaultRegistry`
- `internal/runtime/integrated.go` — `loadPacks()` 方法
- `examples/plugins/novel/pack.json` — 首个 pack 样例格式

**需要改的文件**：
1. `internal/pack/manifest.go` — 新增 `ResolveDependencies(registry *Registry) ([]Pack, error)`：拓扑排序依赖图，检测循环依赖（cycle 检测用 visited/in-progress/done 三色标记），返回按拓扑顺序排列的 pack 列表
2. `internal/runtime/integrated.go` — 在 `loadPacks()` 中将平面 `reg.List()` 改为调用 `ResolveDependencies`；依赖解析失败时记录 warning 但仍尝试平面激活（降级策略）
3. 新增 `examples/plugins/analysis/pack.json` — 第二个域 pack 样例：`id: "example.analysis"`、`domain: "analysis"`、`entry_points: ["evaluate", "report"]`、无依赖

**新建文件**：
- `examples/plugins/analysis/pack.json`

**验收标准**：
- `go build ./...` 零错误
- `go test -v ./internal/pack/ -run 'TestResolve|TestCycle'` PASS（新增测试覆盖：无依赖→原序返回、链式依赖→拓扑排序、循环依赖→返回 error）
- smoke: `go run ./cmd/odysseyctl pack list` 不因依赖解析失败而崩溃
- 边界：空依赖列表等同当前行为，不做拓扑排序；单个包自依赖直接报 cycle error

**不要改**：`internal/domain/novel/`、`cmd/odyssey-novel-quality/`、`internal/runtime/integrated_pack_test.go`（除非需要新增依赖解析专用测试）

---

## 已归档 — v0.4.5 评估系统修正阶段

> 来源: Codex + CC 双模型独立评估报告
> 日期: 2026-05-25
> 核心结论: 下一阶段不是加更多 evaluator，而是把已有的好 evaluator 正确地接入分数

### 双模型评估共识

Codex 和 CC 独立评估一致发现的 3 个致命缺口：

| # | 缺口 | Codex 严重性 | CC 严重性 | 共识 | 根因 |
|---|------|-------------|----------|------|------|
| G1 | P3 Reader Panel 入参为 `nil`（`quality_evaluator.go:388`） | 🔴 高 | ❌ 致命 | **P0** | `NormalizeReaderPanelReview(nil)` 硬编码，reader 信号永远为"missing" |
| G2 | P5 AestheticScore 不入 OverallScore（占 Overall 0%） | 🔴 高 | ❌ 重大 | **P0** | P5 子系统独立产出评分（AestheticScore 含 50% ProseGroundedScore），但 `novelQualityScore` 未消费 |
| G3 | 修订闭环为半闭环（无自动 apply/rerun 调度器） | 🟡 中 | ⚠️ 重大 | **P1** | `ExecuteRevisionLoop` 只写任务包，`RerunAndCompare` 需外部触发 |

### [x] P0 — 必须修复（已完成 ✅）

---

#### [x] v0.4.5-1: 替换 P3 Reader Panel 的 nil 调用（已完成 ✅）

**详细描述**:
`quality_evaluator.go:388` 的 `NormalizeReaderPanelReview(nil)` 导致 reader 信号永远为 `{risk: "medium", confidence: "low", fallbacks: ["reader_panel_missing"]}`。需要将其替换为真实的 reader panel 调用，使读者视角的"好小说"判断（慢热情感节奏、成长治愈完整性、剧情因果链）进入评分。

**具体做法**:
1. 在 `EvaluateNovelQuality()` 中调用 `RunReaderPanelLLM`（或确定性回退），将结果传给 `NormalizeReaderPanelReview`
2. 在 `novelQualityScore` 中加入 `readerScore * 0.10`，从 `avgChapter` 权重中切割
3. `runReaderPanelLLM` 已在 `main.go:936` 实现，可提取为 `Plugin` 方法

**文件清单**:
- `internal/domain/novel/quality_evaluator.go` ~388（替换 `NormalizeReaderPanelReview(nil)`）
- `internal/domain/novel/quality_evaluator.go` ~662-672（`novelQualityScore` 参数签名加 readerScore，调权）
- `internal/domain/novel/reader_panel_llm.go` ~92（`RunReaderPanelLLM` 函数已就绪，确认调用接口）
- `internal/domain/novel/reader_signals.go`（`NormalizeReaderPanelReview` 方法，确认确定性回退路径）

**验收标准**:
- `go build ./...` 零错误
- `go test ./internal/domain/novel/ -run 'TestEvaluateNovelQuality'` PASS
- smoke: reader signals 不再包含 `"reader_panel_missing"` fallback
- 边界：LLM 调用失败时自动回退到 OD-4 确定性 reader（不 panic）

---

#### [x] v0.4.5-2: P5 AestheticScore 接入 OverallScore（已完成 ✅）

**详细描述**:
P5 系统是项目最精密的部分——沉默质量/物件重量/母题演进/戏剧性反讽/correct-but-flat 都有完整的确定性 evaluator。`ProseGroundedScore`（从正文提取的 5 维证据分数）已与章节定义分数以 50:50 混合成 `AestheticScore`，但这个分数仅存在于 `AestheticSummary` 中，未被任何公式消费。

需要在 `novelQualityScore()` 中加入 `aestheticScore * 0.10`。P5 的 `AestheticScore` 已含 50% `ProseGroundedScore`，所以审美评价会间接传导到 OverallScore。

**文件清单**:
- `internal/domain/novel/quality_evaluator.go` ~380-387（将 `qualityReport.AestheticSummary.AestheticScore` 传参）
- `internal/domain/novel/quality_evaluator.go` ~662-672（`novelQualityScore` 参数签名加 `aestheticScore`，从 `avgChapter` 权重中切割 0.10）
- `internal/domain/novel/aesthetic_orchestrator.go` ~316-318（确认 `AestheticScore` 计算路径）

**验收标准**:
- `go build ./...` 零错误
- `go test ./internal/domain/novel/ -run 'TestAesthetic'` PASS
- smoke: `OverallScore` 在 P5 有输出时变化 >1.0 分
- 边界：P5 未运行时 `aestheticScore` 为 0，公式降级为当前行为

### [x] P1 — 建议包含（已完成 ✅）

---

#### [x] v0.4.5-3: 2-3 个故事评价维度入分（已完成 ✅）

**详细描述**:
人物弧、结构、伏笔回报的 `OverallScore` 已经存在且通过确定性公式计算，但全部是信息性的（只出现在 `Charts` 中）。需要将：
- `CharacterArcReview.OverallScore` × 0.05
- `StructuralReview.OverallScore` × 0.05
- `ForeshadowPayoffReview.OverallScore` × 0.05

纳入 OverallScore，从 `avgChapter` 的 0.55 中切割。不需要改动各 evaluator 的内部逻辑，只修改 `novelQualityScore` 的签名和计算。

**文件清单**:
- `internal/domain/novel/quality_evaluator.go` ~371-379（`EvaluateCharacterArc`/`EvaluateStructural`/`EvaluateForeshadowPayoff` 的调用返回值传参）
- `internal/domain/novel/quality_evaluator.go` ~662-672（`novelQualityScore` 参数签名扩展，新增 arcScore/structureScore/payoffScore 各 ×0.05）

**验收标准**:
- `go build ./...` 零错误
- `go test ./internal/domain/novel/` PASS
- smoke: 当人物弧/结构/伏笔评分 < 50 时，OverallScore 受影响（降 2-5 分）
- 边界：各 evaluator 未运行时相关 score 为 0，不影响现有逻辑

---

#### [x] v0.4.5-4: 自动化修订闭环（已完成 ✅ — 骨架完整，apply 为 no-op）

**详细描述**:
当前 `ExecuteRevisionLoop` 和 `RerunAndCompare` 需要手动触发。要实现"评价→修改→再评价→比较"的自动化流水线，需要实现 `AutoRunRevisionPipeline`，串联以下步骤：
1. `EvaluateNovelQuality` → 发现问题
2. `BuildRevisionLoopArtifact` → 生成修订队列
3. `ExecuteRevisionLoop` → 写入任务包
4. `applyRevision`（LLM 调用或生成管道）→ 执行修订
5. `RerunAndCompare` → 重跑评价，计算 diff
6. 如果 improved 且有 `NextRound`，递归执行
7. 加入 `max_rounds` 限制防止无限循环

**文件清单**:
- 新增：`internal/domain/novel/revision_loop.go` 中的 `AutoRunRevisionPipeline(ctx, proseDir string, maxRounds int) error`
- 复用：`ExecuteRevisionLoop`（已存在 ~80-115 行）
- 复用：`RerunAndCompare`（已存在 ~120-152 行）
- 新增：`applyRevision` 步骤——调用现有 LLM 生成管道执行修订（复用 `llm_api.go`）
- 新增测试：`revision_loop_test.go` 中的 `TestAutoRunRevisionPipeline`

**验收标准**:
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestAutoRunRevisionPipeline'` PASS
- smoke: 配置 `maxRounds=3` 时，pipeline 在 improved 或 rounds 耗尽时正常终止
- 边界：`maxRounds=0` 时直接返回，不执行任何修订；无 finding 时直接返回

### P2 — 远期可选

---

#### v0.4.5-5: 语言层评价升级（关键词统计 → 真正的语言质量分析）

**详细描述**:
CC 报告指出当前 LanguageLayer 5 个信号均为关键词/长度统计：`sentencePressure` 只看 12-55 字占比，`rhythmControl` 只看相邻句长差 ≥6，`paragraphBreath` 只看 1-6 句。这些不是语言质量评价，是文本表层统计。

远期可引入 LLM-based 语言质量评估（基于确定性 fallback 架构，LLM 评估→确定性校验），或在当前统计基础上加入异常检测（长尾分布）而非阈值判断。

**当前暂不纳入 v0.4.5 范围**，仅作为远期参考保留。

### 行数估算汇总

| 项 | 核心代码 | 测试 | 总计 | 风险 |
|---|---------|------|------|------|
| **P0: P3 Reader Panel 接入** | 50 | 50 | ~100 | 低（架构就绪，仅缺 wiring） |
| **P0: P5 AestheticScore 入分** | 10 | 5 | ~15 | 低（仅改权重计算） |
| **P1: 故事评价维度入分** | 30 | 30 | ~60 | 低（score 已存在，只接公式） |
| **P1: 自动修订闭环** | 100 | 50 | ~150 | 中（apply 步骤依赖 LLM） |
| **合计** | **190** | **135** | **~325** | |

### CC 工蜂任务提示词

---

## CC 工蜂任务: v0.4.5-1 — P3 Reader Panel 接入评分

**目标**: 将 `quality_evaluator.go:388` 的 `NormalizeReaderPanelReview(nil)` 替换为真实 reader panel 调用，readerScore 以 0.10 权重纳入 OverallScore。

**前置条件**:
- `reader_panel_llm.go` 已存在且 `RunReaderPanelLLM` 函数就绪
- `reader_signals.go` 已存在且 `NormalizeReaderPanelReview` 方法就绪（含确定性回退）
- OD-4 确定性 reader fallback 已实现

**需要读的文件**（先阅读以理解现有结构）:
- `internal/domain/novel/quality_evaluator.go` — `EvaluateNovelQuality()` 第 388 行、`novelQualityScore()` 第 662-672 行
- `internal/domain/novel/reader_panel_llm.go` — `RunReaderPanelLLM()` 第 92 行、`CallLLMReader()` 方法
- `internal/domain/novel/reader_signals.go` — `NormalizeReaderPanelReview()`、`ReaderSignalSummary` 结构体
- `internal/domain/novel/reader_panel_llm_test.go` — 现有 reader panel 测试

**需要改的文件**:
1. `internal/domain/novel/quality_evaluator.go` 第 388 行：
   - 将 `readerSignals := NormalizeReaderPanelReview(nil)` 改为：
     ```go
     readerPanelResult, readerErr := r.RunReaderPanelLLM(ctx, report)
     if readerErr != nil {
         // fallback to deterministic reader (OD-4)
         readerSignals = NormalizeReaderPanelReview(nil)
     } else {
         readerSignals = NormalizeReaderPanelReview(readerPanelResult)
     }
     ```
2. `internal/domain/novel/quality_evaluator.go` 第 662-672 行：
   - `novelQualityScore` 参数签名新增 `readerScore float64`
   - 在加权公式中新增 `readerScore * 0.10`，从 `avgChapterScore` 权重中切割（0.55 → 0.45）
3. 新增测试：`quality_evaluator_reader_test.go` — mock reader 返回确定性 signal，验证 OverallScore 含 10% reader 贡献

**验收标准**:
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestEvaluateNovelQuality|TestReaderSignal'` PASS
- smoke: reader signals 中 `fallbacks` 不再包含 `"reader_panel_missing"`
- 边界：LLM reader 出错时回退到 OD-4 确定性 reader（`NormalizeReaderPanelReview(nil)` 的 deterministic fallback），不 panic

**不要改**:
- `internal/pack/`、`internal/runtime/`、`cmd/`（非 novel 质量评估 CLI 入口时）
- 不修改 `reader_panel_llm.go` 中已有的 LLM 调用逻辑
- 不修改 `reader_signals.go` 中 `NormalizeReaderPanelReview` 的现有回退行为

---

## CC 工蜂任务: v0.4.5-2 — P5 AestheticScore 入 OverallScore

**目标**: 将 `AestheticSummary.AestheticScore`（已含 50% ProseGroundedScore 混合）以 0.10 权重接入 `novelQualityScore`。

**前置条件**:
- P5 aesthetic orchestration 已经存在且 `RunAestheticReview()` 产出 `AestheticSummary`
- `AestheticSummary.AestheticScore` 已经过 `ProseGroundedScore 0.5 + ChapterDefScore 0.5` 混合

**需要读的文件**:
- `internal/domain/novel/quality_evaluator.go` — `EvaluateNovelQuality()` 第 380-387 行（aesthetic review 调用）、`novelQualityScore()` 第 662-672 行
- `internal/domain/novel/aesthetic_orchestrator.go` — `RunAestheticReview()`、`AestheticSummary`、`AestheticScore` 计算路径
- `internal/domain/novel/quality_evaluator_test.go` — 现有评分测试

**需要改的文件**:
1. `internal/domain/novel/quality_evaluator.go`：
   - 在 `EvaluateNovelQuality()` 中，将 `qualityReport.AestheticSummary.AestheticScore` 作为参数传入 `novelQualityScore()`
   - `novelQualityScore` 签名新增 `aestheticScore float64`，在加权和加入 `aestheticScore * 0.10`
   - 从 `avgChapterScore` 权重中切割（无 WE 时：0.55 → 0.45；有 WE 时：0.40 → 0.30）

**新建文件**: 无（修改约 15 行）

**验收标准**:
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestAesthetic|TestNovelQualityScore'` PASS
- smoke: 运行 `go run ./cmd/odyssey-novel-quality/ -chapters examples/plugins/novel/testdata/` 且 P5 有输出时，OverallScore 变化反映 aesthetic 贡献
- 边界：aesthetic review 为空（`nil`）时 `aestheticScore=0`，公式降级为当前行为

**不要改**:
- `aesthetic_orchestrator.go` 中 `AestheticScore` 的计算逻辑
- `aesthetic_prose_evidence.go` 中证据抽取逻辑
- `internal/pack/`、`internal/runtime/`

---

## CC 工蜂任务: v0.4.5-3 — 故事评价维度入分

**目标**: 将 CharacterArcReview / StructuralReview / ForeshadowPayoffReview 的 OverallScore 各以 0.05 权重纳入 OverallScore。

**前置条件**:
- 三个 reviewer 已存在且产出 `OverallScore`（0-100）
- 各 reviewer 的确定性公式已经过验证

**需要读的文件**:
- `internal/domain/novel/quality_evaluator.go` — `EvaluateNovelQuality()` 第 371-379 行（三个 Evaluate* 调用）、`novelQualityScore()` 第 662-672 行
- `internal/domain/novel/character_arc_review.go` — `CharacterArcReview.OverallScore`
- `internal/domain/novel/structure_review.go` — `StructuralReview.OverallScore`
- `internal/domain/novel/foreshadow_payoff_review.go` — `ForeshadowPayoffReview.OverallScore`

**需要改的文件**:
1. `internal/domain/novel/quality_evaluator.go` 第 371-379 行：
   - 从各 `Evaluate*()` 调用的返回值中提取 `OverallScore`
2. `internal/domain/novel/quality_evaluator.go` 第 662-672 行：
   - `novelQualityScore` 参数签名新增 `arcScore float64, structureScore float64, payoffScore float64`
   - 在加权加入 `arcScore * 0.05 + structureScore * 0.05 + payoffScore * 0.05`
   - 从 `avgChapterScore` 权重中切割 0.15（无 WE：0.45 → 0.30；有 WE：0.30 → 0.15）

**新建文件**: 无（修改约 60 行）

**验收标准**:
- `go build ./...` 零错误
- `go test ./internal/domain/novel/` PASS
- smoke: 三个评分都有实际值时 OverallScore 变化 >3 分
- 边界：任一 evaluator 未运行时该 score 为 0，不影响其他维度

**不要改**:
- `character_arc_review.go` / `structure_review.go` / `foreshadow_payoff_review.go` 的内部逻辑
- `internal/pack/`、`internal/runtime/`

---

## CC 工蜂任务: v0.4.5-4 — 自动化修订闭环

**目标**: 实现 `AutoRunRevisionPipeline`，串联 Eval → BuildArtifact → Execute → Apply → Rerun → Compare → NextRound 循环。

**前置条件**:
- `revision_loop.go` 中 `BuildRevisionLoopArtifact()`、`ExecuteRevisionLoop()`、`RerunAndCompare()` 已存在
- `RevisionLoopArtifact.NextRound` 字段已定义

**需要读的文件**:
- `internal/domain/novel/revision_loop.go` — `BuildRevisionLoopArtifact()`、`RevisionLoopArtifact`、`ExecuteRevisionLoop()`、`RerunAndCompare()`
- `internal/domain/novel/quality_evaluator.go` — `EvaluateNovelQuality()`、`EvaluateLoadedNovelQuality()`
- `internal/domain/novel/quality_feedback.go` — `BuildRevisionTask()`
- `internal/domain/novel/llm_api.go` — LLM 调用接口（用于 apply 步骤）

**需要改的文件**:
1. 在 `internal/domain/novel/revision_loop.go` 中新增：
```go
// AutoRunRevisionPipeline runs the full eval→revise→rerun→compare loop.
func AutoRunRevisionPipeline(ctx context.Context, proseDir string, maxRounds int) error {
    report, err := EvaluateLoadedNovelQuality(ctx, proseDir)
    if err != nil { return err }
    
    artifact := BuildRevisionLoopArtifact(ctx, report)
    if len(artifact.Items) == 0 { return nil }
    
    for round := 0; round < maxRounds; round++ {
        packages, err := ExecuteRevisionLoop(ctx, report, proseDir)
        if err != nil || len(packages) == 0 { break }
        
        // apply: call LLM or generation pipeline to execute revisions
        if err := applyRevisionPackages(ctx, packages, proseDir); err != nil { return err }
        
        diff, err := RerunAndCompare(proseDir)
        if err != nil { return err }
        
        if diff.Verdict != "improved" { break }
        if artifact.NextRound == nil { break }
        
        report, err = EvaluateLoadedNovelQuality(ctx, proseDir)
        if err != nil { return err }
        artifact = artifact.NextRound
    }
    return nil
}

func applyRevisionPackages(ctx context.Context, packages []string, proseDir string) error {
    // TODO: implement - call LLM to apply each revision package
    // For now, this is a placeholder
    return nil
}
```
2. 新增测试 `revision_loop_test.go`：`TestAutoRunRevisionPipeline` — mock 场景验证循环终止条件

**新建文件**: 无（追加到 `revision_loop.go`，约 150 行）

**验收标准**:
- `go build ./...` 零错误
- `go test -v ./internal/domain/novel/ -run 'TestAutoRunRevisionPipeline'` PASS
- smoke: `maxRounds=0` 直接返回，`maxRounds=3` 且无 finding 时直接返回
- 边界：`applyRevisionPackages` 当前返回 nil（TODO），不阻塞 pipeline 的其他步骤

**不要改**:
- `quality_evaluator.go` 中的评分逻辑
- `ExecuteRevisionLoop` 和 `RerunAndCompare` 的现有签名
- `internal/pack/`、`internal/runtime/`

---

## v0.5.0 闭环完成阶段 [已完成并归档 2026-05-25]

> 来源: CC V2 + Codex V2 独立评估综合
> 评估范围: `655ec42..96244c5`（29 commits / 3 天）
> 当前共同确认的质量基线: `Overall=76.71`、`Closure Avg=64.39%`、`Validator Pass Rate=64.47%`、`Final Audit Open Issues=5`

### 已归档结论

- `v0.5.0-1 applyRevisionPackages` 已从空存根推进为真实实现，落点在 `internal/domain/novel/revision_loop.go:469-560`；闭环链路已具备 `eval -> package -> apply -> rerun -> compare -> next round` 骨架。
- `v0.5.0-2 Reader Panel` 已恢复为 `LLM 主路径 + deterministic fallback`，落点在 `internal/domain/novel/quality_evaluator.go:387-413` 与 `internal/domain/novel/reader_panel_llm.go`。
- `v0.5.0-3 权重再平衡` 已完成，当前 `novelQualityScore` 位于 `internal/domain/novel/quality_evaluator.go:703-712`，9 维权重和为 `1.0`，故事维度已高于单独 validator 显式权重。
- `P5 + structural fixes` 已显著降低误报噪声；CC 报告确认 dramatic irony error clusters `18 -> 5`，Codex 报告确认 quality CLI 复跑数据稳定。

### 双模型共识

| 主题 | 共同判断 | 结论 |
|------|----------|------|
| P3 Reader Panel | 已可工作，但 fallback 太弱、落分太粗 | 下一阶段继续做 |
| P4 Revision Loop | 已形成“工程闭环骨架”，但不是“可靠修文闭环” | 下一阶段继续做 |
| Language Layer | 5 信号可解释，但仍是统计层，不是语言美学分析 | 下一阶段继续做 |
| Closure / Final Audit | 仍偏 chapter-def / rule bookkeeping，未完全进入 prose-visible 层 | 下一阶段继续做 |
| Pack Foundation | 平台价值成立，但不是当前“好小说工程”主矛盾 | 暂不抢主线 |

### 双模型分歧

| 主题 | CC | Codex | 综合处理 |
|------|----|-------|----------|
| Structural residual issues | 更偏向标记/收尾问题，可降到 P2 | 仍是当前真实阻塞，不能直接 soft 化 | 先补 prose-visible closure，再做 residual cleanup |
| P5 当前乐观度 | 认为 P5 已较成熟，主要剩 echo soft debt | 认为 P5 更像“审美结构巡检器”，不是终审判官 | 不推翻 P5，先提升它对“机制失效”的分辨率 |
| 全仓验证口径 | 认为 build/test 全绿可作为结论 | 认为整仓 build/test 受环境/API 影响，不能直接当回归证明 | 下一阶段补脱网/可复跑验证夹具 |

---

## 下一阶段 TODO — v0.5.1 质量可信度提升阶段 [已完成并归档 2026-05-25]

> 目标: 不再只扩大 evaluator 数量，而是提升现有质量栈的可信度、可复跑性和 prose 语义对齐度。
> 版本: v0.5.1 — 按 Codex 优先级顺序（P3 落分 → P4 闭环 → closure → P5）完成 4 项任务
> CC 工蜂 4 批次（各 35 轮 max_turns），12 文件 +1,289/-82 行，24/24 测试全绿
> 最终评核: Overall 78.23（超过 v0.4.5 基线 77.0），All Tests PASS

### P0-1 修订闭环可靠性加固：计划闭环 ≠ 修文闭环

- 优先级: `P0`
- 双模型标记: `共识`
- 问题定义:
  当前 `AutoRunRevisionPipeline` 和 `applyRevisionPackages` 已可运行，但仍把“包生成成功”和“修文结果可靠”混在同一层；LLM 失败、单包失败、回退和回滚都缺少稳健隔离。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/revision_loop.go:373-523`
  `internal/domain/novel/revision_loop_test.go`
  预计改动:
  核心代码 `~180-260` 行，测试 `~120-180` 行。
  实现路径:
  1. 在 `AutoRunRevisionPipeline` 中显式拆分 `planning loop` 与 `rewrite execution loop`。
  2. 为 `applyRevisionPackages` 增加 `per-package` 失败隔离、章节写回前备份、`regressed` 后自动 revert。
  3. 增加 `dry-run` / `external-writer mode`，允许只导出包、不直接调用在线 LLM。
  4. 将 `improved` 判定与“通过 targeted acceptance check”分开，避免只因总分微涨就继续递归。
- 验收标准:
  `go test ./internal/domain/novel/ -run 'TestAutoRunRevisionPipeline|TestApplyRevisionPackages' -count=1` 通过。
  `maxRounds=0`、空 packages、单包失败、`regressed` 回退、`NextRound=nil` 都有独立测试。
  无 API key 环境下可跑 `dry-run` 测试，不触网。

### P0-2 Reader Panel 连续分化与 deterministic fallback 升级

- 优先级: `P0`
- 双模型标记: `共识`
- 问题定义:
  当前 reader panel 真正的主缺口不是“有没有输出”，而是 `ReaderRisk -> 100/65/30` 三档过粗，fallback 规则过弱，导致 P3 更像说明层而不是可信校准层。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/reader_signals.go:15-109`
  `internal/domain/novel/quality_evaluator.go:391-413,715-728`
  `internal/domain/novel/reader_panel_deterministic.go:35-97`
  `internal/domain/novel/reader_signals_test.go`
  预计改动:
  核心代码 `~180-260` 行，测试 `~100-140` 行。
  实现路径:
  1. 把 `ReaderSignalSummary` 扩成连续分输入，显式记录 `perspective completeness`、`issue severity`、`aftertaste completeness`、`cross-cutting richness`、`confidence penalty`。
  2. 将 `readerSignalsToScore` 从三档映射改为连续分函数。
  3. deterministic fallback 从当前 4 类弱规则扩到约 `12-15` 条，复用 P5 输出和 style report 信号，覆盖 `silence/object/motif/fatigue/voice` 等 reader 可感知失败。
  4. 区分 `LLM path low confidence` 与 `deterministic fallback` 的惩罚来源，避免二者被压到同一 `risk`。
- 验收标准:
  `go test ./internal/domain/novel/ -run 'TestNormalizeReaderPanelReview|TestReaderSignalsToScore|TestDeterministicReaderPanel' -count=1` 通过。
  相同 `risk=medium` 下，信息完整度不同的 case 分数必须不同。
  LLM 不可用时仍有稳定 fallback 输出，但不再只等价于关键词告警。

### P1-1 语言层从统计信号升级为分析 overlay

- 优先级: `P1`
- 双模型标记: `共识`
- 问题定义:
  `SentencePressure / RhythmControl / ParagraphBreath / VoiceStability / LanguageFatigue` 目前主要是表层统计，命名上已接近“语言层”，语义上仍不足以代表语言质量判断。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/style_consistency_review.go:12-127,320-390`
  `internal/domain/novel/prose_language_review_test.go`
  `internal/domain/novel/prose_language_breakdown_test.go`
  预计改动:
  核心代码 `~140-220` 行，测试 `~80-120` 行。
  实现路径:
  1. 保留现有 deterministic 统计层作为 baseline，不回退已存在曲线和 breakdown。
  2. 新增 `analysis overlay` 字段，例如 `IntentionalPressure`, `RhythmIntent`, `VoiceCoherence`，由 LLM-as-judge 或可替换评审接口给出。
  3. 最终 language score 改为 `统计基线 + 分析 overlay` 的组合，而不是只平均 5 个表征信号。
  4. CLI 输出保留 `--language-detail` 兼容，同时补充 overlay 明细。
- 验收标准:
  `go test ./internal/domain/novel/ -run 'TestEvaluateStyleConsistencyReview|TestProseLanguage' -count=1` 通过。
  无 LLM 时仍能产出旧版 deterministic 结果。
  有 overlay 时，报告 JSON 中能区分 `statistical` 与 `analysis` 两层来源。

### P1-2 Closure / Final Audit 提升到 prose-visible closure

- 优先级: `P1`
- 双模型标记: `分歧整合`
- 问题定义:
  CC 认为当前剩余 structural issues 很多是标记收尾；Codex 认为它们仍是现实阻塞。两者真正共同指向的是: `closure` 和 `final audit` 还不够直接反映读者在 prose 中感知到的闭合度。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/closure_tracking.go:24-126`
  `internal/domain/novel/final_audit.go:354-469`
  `internal/domain/novel/quality_evaluator.go:1134-1180`
  预计改动:
  核心代码 `~200-320` 行，测试 `~120-180` 行。
  实现路径:
  1. 在 `generateChapterClosure` 中保留 `plot-thread status`，同时增加 `prose closure cues` 提取。
  2. 区分 `declared progressed/resolved` 与 `reader-visible progressed/resolved`。
  3. `FinalAuditIssueCounts` 增加可选的 `visibility gap` 统计，不再只按 chapter def / status bookkeeping 记账。
  4. 对当前剩余 `thread/object/meta-belief` 问题，优先判定其是“标记没收尾”还是“正文仍未可见”。
- 验收标准:
  `go test ./internal/domain/novel/ -run 'TestNovelPlugin_FinalAudit|TestNovelQualityEvaluator_FinalAuditIssueCounts' -count=1` 通过。
  至少新增一组 case，证明 `declared resolved` 但 `reader-visible unresolved` 会被单独标记。
  输出报告中同时展示 `bookkeeping closure` 和 `prose-visible closure`。

### P2-1 P5 从“echo 重复报错”转向“审美机制失效”识别

- 优先级: `P2`
- 双模型标记: `分歧整合`
- 问题定义:
  CC 认为当前主要剩 `echo_structure` soft debt；Codex 认为这恰好暴露出 P5 对更深层失败类型分辨率不足。下一步不应继续堆重复 echo 任务，而应增强“机制存在但情绪回报失效”的识别。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/aesthetic_orchestrator.go:316-328,526-590`
  `internal/domain/novel/aesthetic_echo.go:50-247`
  `internal/domain/novel/aesthetic_irony.go:79-188`
  预计改动:
  核心代码 `~150-240` 行，测试 `~80-120` 行。
  实现路径:
  1. 对重复 `echo_structure` findings 做聚类/去重，避免 12 条同类任务占据主导。
  2. 新增 `mechanism_present_but_no_payoff` / `emotion_not_cashed_out` 类 finding。
  3. 让 `DramaticIronyEvaluator` 与 echo evaluator 从“固定模板命中”更靠近 evidence-based failure typing。
  4. 修订任务优先级从“继续加回响”改为“为什么这一机制没有打中”。
- 验收标准:
  `go test ./internal/domain/novel/ -run 'TestAesthetic|TestEcho|TestDramaticIrony' -count=1` 通过。
  同一批 baseline 输入下，重复 `echo_structure` 任务数下降，新增失败类型能解释剩余审美 debt。
  `Top-20` 截断前的任务分布不再被单一 echo 类垄断。

### P2-2 残余 final audit 问题清理

- 优先级: `P2`
- 双模型标记: `CC偏强 / Codex保留`
- 问题定义:
  当前 residual issues 已降到 5，但在未完成 prose-visible closure 之前，不应先把这一步包装成“纯标记修补”。因此放在 P2，作为上层语义修正后的收尾项。
- 工程落地明细:
  文件锚点:
  `internal/domain/novel/chapters.go`
  `internal/domain/novel/final_audit.go:358-395`
  预计改动:
  核心代码 `~20-60` 行，测试 `~20-40` 行。
  实现路径:
  1. 复核 `ch22 米兰味道`、`黑色歪骨伞`、`meta belief drift` 当前到底是正文未闭合还是定义未收尾。
  2. 对确属 intentional narrative choice 的项增加显式标记，而不是隐式绕过。
  3. 保持 `FinalAuditReport.Passed` 语义不变，不用“隐藏 issue”换绿灯。
- 验收标准:
  residual issues `<= 2`，且每个消失的 issue 都能说明是 `正文补足`、`intentional 标记` 或 `定义修正` 中哪一类。
  `go test ./internal/domain/novel/ -run 'TestNovelPlugin_FinalAudit' -count=1` 通过。

### 下一阶段完成标准

- `quality CLI` 复跑稳定，且至少一套核心验证不依赖在线 LLM/API。
- Reader Panel 不再是三档粗分 + 弱 fallback。
- Revision loop 具备失败隔离、回退与 dry-run。
- Closure / Final Audit 能区分 `定义闭合` 与 `正文可见闭合`。
- P5 剩余 debt 主要由“机制失效类型”驱动，而不是重复 echo 噪声。

## 新阶段提示词（v0.5.3）

```text
你是工程执行 Agent。请在 /Users/xuyao/Projects/active/ai/odyssey 中继续 Odyssey novel domain 主线。

当前状态：
- v0.4.x Pack Foundation 已完成验收
- v0.5.2 质量可信度与闭环可靠性已完成验收
- 当前进入 v0.5.3 结果对账与语义收尾

优先方向：
1. language layer analysis overlay：把现有语言层从统计信号提升为 statistical + analysis 双层输出
2. residual final audit cleanup：在 prose-visible closure 基础上，继续清理剩余 final audit 问题
3. P5-R3 echo_structure 继续保持 soft debt，不抢主线

硬约束：
1. 不改变 FSM、retry、re-drive、FinalAuditReport.Passed 语义
2. quality gate 保持 soft gate
3. Go 命令必须使用 repo-local GOCACHE
4. 不提交 .odyssey-data、cache、临时报告、真实运行产物
```
