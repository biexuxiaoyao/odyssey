# Odyssey Novel Plugin：从世界状态到修订闭环

> 版本：2026-05-24  
> 范围：Odyssey novel domain plugin、World Engine 集成、P5 Intent-Condition Review Layer  
> 定位：补充 `world-engine/paper-codex.md` 的奥德赛侧说明文档，说明 Odyssey 如何把世界状态转化为章节生成、质量验收和修订闭环。

## 摘要

Odyssey 是长程智能任务的编排运行时；novel plugin 是当前最完整的验证 domain。它不把长篇小说写作理解为“连续调用 LLM 生成章节”，而是把创作过程拆成可恢复、可审计、可验证的运行时流程：章节结构由 `StoryContract` 和 `ChapterDefinition` 约束，世界事实由 World Engine 提供，章节提示词由 `ChapterRenderPackage` 组装，正文生成后进入多层质量评审，最后由修订计划、风险包、prompt bundle、baseline diff 和 P5 意图兑现诊断驱动下一轮局部修订。

在这套架构中，World Engine 是事实、认知与因果来源；Odyssey 是章节生成、artifact、质量门禁和修订循环的执行框架；P5 Intent-Condition Review Layer 是位于 Odyssey novel plugin 内部的中间诊断层，用 `TextIntentContract` 与结构化证据检查文本声明的意图是否被兑现。小说 domain 下它表现为 Aesthetic Evaluators；未来论文、新闻、报告等 domain 可以复用同一“意图—条件—证据—发现—受约束修订任务”骨架。

## 1. 问题背景

长篇小说生成的困难不是单章流畅，而是跨章节状态长期不漂移：

- 人物不能知道自己没有途径知道的事实。
- 物件、疾病、关系和伏笔需要在几十章后仍可追溯。
- 章节既要完成情节功能，又要积累情绪、母题和余味。
- 修订不能只靠“整体重写”，而应定位到弱章、弱物件、弱关系、弱意图兑现条件。

Odyssey novel plugin 的核心目标是把这些问题转成工程对象：状态、事件、artifact、validator、review、revision task 和 baseline diff。它不替代作者审美判断，而是保护审美发生所需的结构条件。

## 2. 职责边界

| 层 | 主要职责 | 不负责 |
|---|---|---|
| World Engine | 维护世界事实、事件日志、角色认知、因果链、水下事件和快照。 | 不决定章节生成流程，不拥有 Odyssey 任务状态，不直接评价文本审美。 |
| Odyssey Runtime | 维护任务 FSM、checkpoint、lease、idempotency、artifact、quality gate、manual review 和 re-drive。 | 不把具体小说规则写入 runtime core。 |
| Novel Plugin | 把小说写作建模为章节生成、质量验收、修订计划和 artifact 输出。 | 不把 World Engine 事实复制成第二套事实源。 |
| P5 Intent-Condition Review Layer | 基于 contract 与结构化证据诊断文本意图是否兑现，并输出受约束修订任务。 | 不维护意义世界，不做 hard gate，不用一个总分判断“美不美”。 |

因此，Odyssey 的论文/说明文档应强调：它是“创作运行时与修订闭环”，不是世界模拟器本身。World Engine 论文回答“世界如何自洽”；Odyssey 文档回答“自洽世界如何进入生成、验收与修订流程”。

## 3. 总体架构

```mermaid
flowchart TD
  A["StoryContract / ChapterDefinition"] --> B["World Engine Adapter"]
  B --> C["WorldStateSnapshot"]
  A --> D["ChapterRenderPackage"]
  C --> D
  D --> E["LLM / FileLLM / MockLLM"]
  E --> F["Chapter Draft"]
  F --> G["Quality Gates"]
  G --> H["NovelQualityReport"]
  H --> I["Revision Plan / Risk Packages"]
  H --> J["P5 Intent Review"]
  J --> K["IntentRevisionTasks"]
  I --> L["Prompt Bundles / Local Rewrite"]
  K --> L
  L --> M["Baseline Diff"]
  M --> H
```

该链路的关键不是“每一步都更聪明”，而是每一步都留下证据。章节生成不再是一次性文本输出，而是一个可恢复、可比较、可继续修订的工程循环。

补充设计见 [chapter-intent-plan.md](/Users/xuyao/Projects/active/ai/odyssey/docs/chapter-intent-plan.md:1)。它定义了 `WorldStateSnapshot` 与 `ChapterRenderPackage` 之间的中间对象，用来回答“这一章为什么偏偏是这一段”。

## 4. 运行时与插件模型

Odyssey core 保持 domain-neutral。运行时负责：

- FSM 状态流转、非法转移 fail-closed。
- task event、checkpoint、restore/resume 和 DLQ。
- 外部调用 idempotency envelope，避免重试导致重复副作用。
- artifact store，用于保存章节正文、报告、审计结果和修订材料。
- quality gate 与 manual review，使失败、暂停、重试、re-drive 都可审计。

Novel plugin 在 domain 层扩展这些能力：

- 定义章节、人物、情节线、物件、禁忌动作、never-reveal facts 和章节目标。
- 生成章节提示词，注入前文摘要、世界快照、读者知识曲线、关系状态、戏剧性反讽和质量反馈。
- 调用 LLM/FileLLM/MockLLM 生成正文。
- 执行结构、连续性、角色、认知、因果、闭合度、节奏、情感、风格、伏笔回收等质量评审。
- 输出修订计划、风险包、弱章排序和 prompt bundle，进入下一轮修订。

这个边界保证 runtime core 不被小说逻辑污染，而小说 domain 可以快速演化。

## 5. World Engine 集成方式

Odyssey 通过 novel adapter 使用 World Engine，而不是内嵌它。当前集成模式包括：

1. 初始化故事世界：使用项目、章节和角色资料建立可查询的世界状态。
2. 章前水下推演：生成非 POV 角色在章节前后的水下事件。
3. 事件提交：把确定性事件或 LLM 填补的因果缝隙写入 World Engine EventLog。
4. 快照查询：拉取 `WorldStateSnapshot`，包含角色状态、认知边界、开放线索、相关物件和水下事件。
5. 提示词注入：把快照转成章节生成约束，而不是让 LLM 从摘要中猜状态。
6. 章后审计：检查 forbidden facts 泄露、认知边界、因果闭合和世界规则违反。

设计原则是：P5 和 Odyssey 可以引用 World Engine 的证据，但不重新拥有事实。若章节修订改变了事实，应通过事件或章节定义更新回事实源，而不是在 P5 artifact 中偷偷改世界。

## 6. 质量栈：从正确性到意图兑现

Novel plugin 的质量栈可以分成五层：

| 层 | 目标 | 典型产物 |
|---|---|---|
| Q0 叙事正确性 | 章节结构、字数、目标、格式和基本连续性不坏。 | validator result、chapter metrics |
| R0 运行时可靠性 | 生成、重试、artifact、checkpoint 和回放可恢复。 | task events、checkpoints、artifacts |
| P4 修订闭环 | 把质量报告转成修订计划、风险包、弱章排序和 prompt bundle。 | `revision_plan`、`top_risk_packages`、`baseline-diff` |
| P5 意图兑现诊断 | 检查文本声明的意图是否被结构化证据兑现。 | `aesthetic_summary`、`IntentFinding`、`IntentRevisionTask` |
| P3 slow lane | 让 LLM-as-reader 或人工读者评估余味、不可替代性和审美风险。 | reader panel observations、aftertaste questions |

Q0/R0 保证“没有坏掉”；P4 保证“知道怎么修”；P5 保证“修订方向服务作品意图”；P3 保留必须由读者判断的慢变量。

## 7. P5：Intent-Condition Review Layer

P5 的工程定义是：基于文本意图契约和结构化证据，检查声明过的意图是否持续兑现，并生成受约束、可排序、可测试的修订任务。

它的核心类型是通用命名，但当前实现保留在 novel domain：

- `TextIntentContract`：声明 domain、intent、reader contract、quality conditions、failure modes、preferred repairs 和 forbidden repairs。
- `StructuredEvidence`：运行态结构化证据，包括 scene events、motif mentions、object refs、relationship deltas、character constraints 和 knowledge state refs。
- `SourceRef`：强类型证据引用，标明 kind、id、chapter、span 和 source。
- `IntentFinding`：诊断发现，例如 silence evidence、object weight、motif progression、correct-but-flat。
- `IntentRevisionTask`：受约束修订任务，包含 priority、confidence、risk_if_unfixed、auto_repair_allowed、allowed_change、forbidden_change 和 preserve。

小说 profile 当前包括：

- `SilenceQualityEvaluator`：保护“好沉默”，只要求证据弱的沉默补动作证据，不要求角色提前解释。
- `ObjectWeightEvaluator`：检查保温杯、药方、信、砂锅等物件是否从生活物推进到关系物、误读物、回声物。
- `MotifProgressionEvaluator`：检查“中药味”等母题是否从氛围、身体事实推进到关系机制，整书层再允许记忆触发器和命运象征。
- `AestheticDeltaDetector`：识别结构和因果通过但没有审美资产变化的 correct-but-flat 章节。
- `IntentRevisionTaskBuilder`：把 finding 转成局部、克制、可排序的修订任务。

P5 不输出“文学性总分”。它只回答三个更可执行的问题：

1. 哪些地方正确但无味？
2. 哪些地方应补动作证据，而不是补解释？
3. 哪些物件、气味、沉默还没有真正参与人物命运？

## 8. Artifact 与 CLI

Odyssey 的价值很大一部分来自 artifact 化。novel plugin 关键产物包括：

- `novel_quality_report.json`：主质量报告，包含质量分、弱章、release readiness、revision plan、P5 摘要和 Top N 修订任务。
- `final_audit_report.json`：整书最终审计，记录开放问题和发布阻塞项。
- `audit_rewrite_plan.json`：最终审计后的改写计划。
- `quality/aesthetic_contract.json`：P5 contract。
- `quality/aesthetic_reviews.json`：章节/整书 P5 review。
- `quality/aesthetic_revision_tasks.json`：完整 P5 修订任务。
- `quality/aesthetic_evidence_refs.json`：P5 使用的证据引用。
- `quality/method_validation.json`：v1.0 方法验证报告（三阶能力分类、可复用风险评估、第二验证目标推荐）。

`odyssey-novel-quality` CLI 提供面向工程修订的视图：

- `-format summary`：概览质量状态。
- `-format revision` / `packages` / `weak-chapters` / `prompts`：进入 P4 修订闭环。
- `-format baseline-diff`：比较修订前后基线。
- `-format aesthetic`：查看 P5 summary、risks 和 top tasks。
- `-format reader-panel` / `reader-panel-llm`：P3 slow lane 读者评审，manual/nightly only，不进入 hard gate。
- `-format method-validation`：v1.0 方法验证报告（三阶能力分类、reuse risks、second validation targets）。

## 9. 当前状态

截至 2026-05-27，Odyssey novel plugin 已完成 v1.0 方法验证：

- `v0.7` Reader Hit Map：ExpectedWeight vs TragedyEmbodiment → ReaderHitGap 三部图分析。三类 hit 类型（pain_point / delayed_hit / immersion_break），body/abstract 标记列表，按 hit-gap 降序的弱章排序。 → **✅ 已完成**
- `v0.8` Embodiment Diagnosis：5 维分解（somatic / action / sensory / embodied_psych / explanation），pain signal density 量化 prose 的"体感密度"，passive/anthropomorphic/explanation 合计告警。 → **✅ 已完成**
- `v0.9` Inevitability Map：4 维 FatalismScore（emotionalWeight / causalCentrality / retroactiveWeight / chainContinuity），三类 ChainLink（causal / emotional / misread），链断点检测（orphan_thread / isolated_emotion / underpaid_setup）。 → **✅ 已完成**
- `v1.0` Method Validation：三阶能力分类（6 domain-general + 5 novel-specific + 10 zhongyaowei-specific），7 项 reuse risk，3 个 second validation target，6 项 core question 回答。 → **✅ 已完成**

v0.5.4 收尾状态：

- `TextIntentContract`、typed `SourceRef`、`StructuredEvidence`、`IntentFinding`、`IntentRevisionTask` 已稳定接入 novel quality runtime。
- P5 artifact 已持久化到 quality artifact 链路，`NovelQualityReport` 保持轻量 `aesthetic_summary` 与 Top 10 task。
- `v0.5.2` 已完成 revision loop 失败隔离与回退、ReaderSignals 连续分、prose-visible closure / visibility gap、P5 机制失效失败类型。
- `v0.5.3` 已完成 `language layer analysis overlay` 与 `residual final audit cleanup`，并形成三类 residual 分类：`prose_unresolved`、`intentional_choice`、`bookkeeping_unclosed`。
- `v0.5.4` 已完成 issue count 压缩与交付口径收束。`intentionalObjects` 已补真实标注：”铁盒子”（永不揭示）+”照片（走廊背影）”（暗线），`intentionalPlotThreads` 保持空（所有当前 thread 已在叙事中真实闭合）。分类框架已有真实数据可验证。
- `v0.5.4` Phase 3 reader-visible residual 压缩已完成：`final_audit_open_issues=0`，`prose_unresolved=0`，`FinalAuditReport.Passed=true`。E2E 测试 `TestResidualCategorization_E2E_ZeroReaderVisibleResiduals` 覆盖 baseline 保护：prose 完整时所有 category 归零、intentional_choice 不被误伤、known bugs 不被标记为 intentional。
- 相关 targeted suite 与 `go test ./... -count=1` 已通过。

最新已知基线：

- `overall_score=81.0/100`
- `readiness_score=74.4/100`
- `revision_task_count=1`（P5 echo_structure soft debt）
- `final_audit_open_issues=0`（Passed=true，prose_unresolved=0，intentional_choice=0，bookkeeping_unclosed=0）
- 弱章集中在 `ch19`、`ch16`、`ch14`、`ch11`、`ch08`
- v0.5.4 Phase 3 已验收，下一阶段待定。

## 10. 通用性：从小说美感到文本意图兑现

P5 的长期价值不在“审美层”这个名字，而在 Intent-Condition Review Layer 这个抽象：

```text
contract + structured evidence
  → condition evaluation
  → finding
  → constrained revision task
  → baseline comparison
```

小说 domain 的 evaluator 是：

- silence quality
- object weight
- motif progression
- delayed recognition / aftertaste questions

论文 domain 可以替换为：

- claim-evidence alignment
- method-fit
- limitation honesty
- contribution clarity

新闻 domain 可以替换为：

- attribution quality
- fact/opinion separation
- 5W1H coverage
- source balance

但当前不应提前抽出 `core/textreview` 平台层。更稳的工程路线是：先在 novel plugin 中保留通用类型命名和清晰边界，等第二个 domain 出现并验证相同骨架后再抽 core。

## 11. 下一阶段工程路线

短期主线（v1.0 方法验证已完成，跨题材验证为下一方向）：

1. `v0.5.4`：[x] 已完成验收。`total()` 排除 `BookkeepingOnlyIssues` + `WorldEngineWarning`，`rawIssueCount` 排除 `KeyDetailCoverageGaps`；交付口径统一为 “stage” 语义 + blocking/non-blocking 区分。
2. `v1.0`：[x] 方法验证已完成。三阶能力分类（6 domain-general / 5 novel-specific / 10 zhongyaowei-specific），推荐第二验证目标：跨题材中文小说（xianxia / suspense）。
3. 后续方向：用第二题材验证方法边界，区分哪些能力是《中药味》特供，哪些是真正通用的叙事工程能力。
4. P3 slow lane：继续把 reader panel 作为校准材料，而不是新的 hard gate。
5. WE-P3：保留 World Engine 健康信号与 Odyssey 干预提案的连接方向。

中期目标：

- 跨题材验证：在 xianxia / suspense 等题材上复用 domain-general 能力，识别 novel-specific 的适配需求。
- 把 P5 修订任务纳入更稳定的 revision queue。
- 增强 task selection：高置信、高风险、可局部修复优先。
- 将 reader panel 结果作为校准材料，不作为 hard gate。
- 形成”世界健康信号 / P5 意图兑现 finding → 干预模板 → re-drive → baseline diff”的完整闭环。

## 12. 验证命令

常规验证：

```bash
cd /Users/xuyao/Projects/active/ai/odyssey
GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" go build ./...
make test
```

小说质量与 P5 输出：

```bash
GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" \
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format aesthetic
```

修订后基线对比：

```bash
GOCACHE=$PWD/.cache/go-build GOMODCACHE=$PWD/.cache/gomod PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" \
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format baseline-diff \
  -before <before-report.json> \
  -after <after-report.json>
```

## 13. 结论

Odyssey novel plugin 的核心贡献，是把长篇生成从“提示词驱动的文本生产”改造成“世界状态驱动的可审计创作运行时”。World Engine 负责事实自洽，Odyssey 负责生成与修订流程，P5 负责文本意图兑现诊断。三者合在一起，使小说生产不只是在生成更多文字，而是在不断回答：世界是否可信、章节是否完成、文本是否兑现它承诺的经验，以及下一轮修订应该在哪里动刀。
