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

`odyssey-novel-quality` CLI 提供面向工程修订的视图：

- `-format summary`：概览质量状态。
- `-format revision` / `packages` / `weak-chapters` / `prompts`：进入 P4 修订闭环。
- `-format baseline-diff`：比较修订前后基线。
- `-format aesthetic`：查看 P5 summary、risks 和 top tasks。
- `-format reader-panel` / `reader-panel-llm`：P3 slow lane 读者评审，manual/nightly only，不进入 hard gate。

## 9. 当前状态

截至 2026-05-24，P5-MVP 已闭环：

- `TextIntentContract`、typed `SourceRef`、`StructuredEvidence`、`IntentFinding`、`IntentRevisionTask` 已实现。
- silence/object/motif/delta evaluator 已接入 novel quality runtime。
- P5 artifact 已持久化到 quality artifact 链路。
- `NovelQualityReport` 只保留轻量 `aesthetic_summary` 与 Top 10 task，避免主报告膨胀。
- CLI `-format aesthetic` 已输出 `summary`、`risks` 与 `top_tasks`。
- golden fixtures 与相关测试已覆盖 P5-MVP 行为。

最新已知基线显示，这部小说仍是可诊断结构稿，而不是发布稿：

- `overall_score=70.2/100`
- `readiness_score=54.4/100`
- `revision_task_count=114`
- 弱章集中在 `ch03`、`ch05`、`ch04`、`ch06`、`ch01`
- 下一阶段主线是筛选 P5 Top tasks，执行局部修订，再用 `baseline-diff` 验证收敛。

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

短期主线：

1. P5-R1：从 114 条 `IntentRevisionTask` 中筛选 Top 20，优先处理 object / silence / motif / correct-but-flat。
2. P5-R2：修订后重新运行 `-format aesthetic` 与 `baseline-diff`，记录 P5 风险是否收敛。
3. P3-03：用 LLM reader 输出校准 deterministic 审美阈值，但保持 manual/nightly。
4. WE-P3：把 World Engine 健康信号、P5 finding 和 Odyssey re-drive 连接成 intervention proposal。

中期目标：

- 把 P5 修订任务纳入更稳定的 revision queue。
- 增强 task selection：高置信、高风险、可局部修复优先。
- 将 reader panel 结果作为校准材料，不作为 hard gate。
- 形成“世界健康信号 / P5 意图兑现 finding → 干预模板 → re-drive → baseline diff”的完整闭环。

## 12. 验证命令

常规验证：

```bash
cd /Users/xuyao/Projects/active/ai/odyssey
GOCACHE=$PWD/.cache/go-build PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" go build ./...
make test
```

小说质量与 P5 输出：

```bash
GOCACHE=$PWD/.cache/go-build PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" \
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format aesthetic
```

修订后基线对比：

```bash
GOCACHE=$PWD/.cache/go-build PATH="/usr/local/go/bin:$HOME/go/bin:$PATH" \
go run ./cmd/odyssey-novel-quality \
  -chapters .odyssey-data/zhongyaowei/chapters \
  -format baseline-diff \
  -before <before-report.json> \
  -after <after-report.json>
```

## 13. 结论

Odyssey novel plugin 的核心贡献，是把长篇生成从“提示词驱动的文本生产”改造成“世界状态驱动的可审计创作运行时”。World Engine 负责事实自洽，Odyssey 负责生成与修订流程，P5 负责文本意图兑现诊断。三者合在一起，使小说生产不只是在生成更多文字，而是在不断回答：世界是否可信、章节是否完成、文本是否兑现它承诺的经验，以及下一轮修订应该在哪里动刀。

