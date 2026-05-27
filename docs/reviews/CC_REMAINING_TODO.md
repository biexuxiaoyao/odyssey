# CC 架构评估剩余待办项

> 更新时间：2026-05-27
> 状态：v1.0.1 工程稳定化完成后的剩余待办。A2/C2/D1 已完成验收并归档。

---

## 当前结论

| 代码 | 描述 | 当前状态 | 证据 / 下一步 |
|:---:|---|:---:|---|
| B1 | 前文上下文注入 | [x] | 已有 `ChapterContext`、`previousChapterContextText`、`buildPreviousChapterContext`，LLM API 注入前 1-2 章文本。 |
| B2 | Plugin 状态序列化 / 恢复 chapters[] | [x] | `plugin.go` 已从 Metadata 恢复章节全文，标注为 B2 修复。 |
| D1 | 深层戏剧性反讽注入策略 | [x] | 已完成验收。`ReaderKnowledgeCurve` 已实现，ch11/ch12/ch22 prompt 已确认含 DramaticIrony 注入，未来事实泄漏已修复。见 `cc_d1_prompt_inspect_test.go`。 |
| A3 | KeyDetails 跨章累计覆盖率追踪 | [x] | 已有 `keydetail_tracker.go` 与 `staleDetailValidator`。 |
| A1 | 长章节分段衔接验证 | [x] | 已有 `segmentContinuityValidator`。 |
| C1 | 物哀规则 quality gate | [x] | 已有 `monoNoAwareValidator`。 |
| A2 | MockLLM minWords 绕过修复 | [x] | 已完成验收。失败路径已有 `BypassMinWords=false` 覆盖；默认 bypass 保留为 mock convenience。见 TODO.md A2 归档。 |
| C2 | 错位美学 near-miss 追踪 | [x] | 已完成验收。near-miss validator 已实现并注册，dedicated 测试覆盖 ch12/ch24/ch13-23。见 `TestNearMissValidator`。 |
| C3 | known_bugs_registry.go 缺失 | [ ] | 已知非问题（"黑色歪骨伞"、"米兰味道"）散落在测试注释中，无正式注册表。需新建 `known_bugs_registry.go`。 |
| C4 | cognitiveClosureGaps 仍硬编码 | [ ] | `final_audit.go:checkCognitiveClosureGaps()` 内联维护 6 个 gap 定义。需提取为 `cognitive_closure_registry.go`。 |
| D2 | `-format boundary-check` 未实现 | [ ] | v1.0.1 加固清单 D2 项：需输出所有 zhongyaowei-specific 资产摘要。 |
| E4 | calibration SOP 仍偏文档碎片化 | [ ] | 校准流程已实现（extractor/threshold/report），但 SOP 未固化为可重复执行的单一文档。 |
| F1 | ManualReviewTicket 类型定义 | [ ] | 无结构化人工审阅接口。需定义最小对象模型（JSON artifact，不做 UI）。 |
| F2 | P5 revision tasks → ManualReviewTicket 桥接 | [ ] | apply 步骤需人工确认后才进入修订执行。 |
| F3 | ticket 列表输出（CLI/JSON） | [ ] | actor 可查看待审列表并逐一处理。 |
| F4 | FinalAuditReport 记录人工审阅决策 | [ ] | 审计迹需记录人工审阅决策。 |

---

## 已完成项

### B1 — 前文上下文注入

- 目标：生成第 N 章时注入前文上下文，降低后段风格和人物语气漂移。
- 当前状态：已完成。
- 代码证据：
  - `internal/domain/novel/llm_api.go` 定义 `ChapterContext` 与 `PreviousChapters`。
  - `internal/domain/novel/plugin.go` 构造前 1-2 章正文上下文。
  - `internal/domain/novel/render_package.go` 暴露 `previousChapterContextText`。

### B2 — Plugin 状态序列化 / 恢复 chapters[]

- 目标：checkpoint/restore 后章节正文不丢失。
- 当前状态：已完成。
- 代码证据：`internal/domain/novel/plugin.go` 已有从 Metadata 恢复章节全文的 B2 修复逻辑。

### A3 — KeyDetails 跨章累计覆盖率追踪

- 目标：发现跨章关键细节长时间未回收或未出现。
- 当前状态：已完成。
- 代码证据：
  - `internal/domain/novel/keydetail_tracker.go`
  - `internal/domain/novel/quality_gates.go` 中的 `staleDetailValidator`

### A1 — 长章节分段衔接验证

- 目标：检查多 segment 章节的边界衔接，避免对话/动作/悬念断裂。
- 当前状态：已完成。
- 代码证据：`internal/domain/novel/quality_gates.go` 中的 `segmentContinuityValidator`。

### C1 — 物哀规则 quality gate

- 目标：形式化检查"正在消逝的美好瞬间"。
- 当前状态：已完成。
- 代码证据：`internal/domain/novel/quality_gates.go` 中的 `monoNoAwareValidator`。

### D1 — 深层戏剧性反讽注入策略

- 目标：把"读者知道但角色不知道"的信息以足够强的高亮策略注入生成提示词。
- 当前状态：已完成验收。
- 代码证据：
  - `internal/domain/novel/reader_knowledge.go` — ReaderKnowledgeCurve
  - `internal/domain/novel/render_package.go` — prompt 注入
  - `internal/domain/novel/cc_d1_prompt_inspect_test.go` — 回归测试
- 验收结论：ch11/ch12/ch22 最终 prompt 已确认含 DramaticIrony 注入；未来事实泄漏已修复。

### A2 — MockLLM minWords 绕过修复

- 目标：确认 mock 模式下哪些测试允许 bypass，哪些必须覆盖 minWords 失败路径。
- 当前状态：已完成验收。
- 结论：失败路径已有 `BypassMinWords=false` 覆盖；默认 bypass 保留为 mock convenience。不需继续代码修复。

### C2 — 错位美学 near-miss 追踪

- 目标：追踪"几乎命中但未命中"的错位美学事件。
- 当前状态：已完成验收。
- 代码证据：near-miss validator 已实现并注册，dedicated 测试覆盖 ch12 path A/B、ch24 path A/B、ch13-ch23 cross-chapter leak protection。
- 验收命令：`go test -v ./internal/domain/novel -run 'TestNearMissValidator|TestNovelPlugin_ValidatorRegistration'`

---

## 剩余待办（C3 / C4 / D2 / E4 / F1-F4）

### C3 — known_bugs_registry.go（P1）

- 风险：已知非问题（"黑色歪骨伞"、"米兰味道"）散落在测试注释和 `intentional_registry.go` 注释中，无正式注册表。
- 建议：新建 `internal/domain/novel/known_bugs_registry.go`，定义 `KnownBug` 结构体（ID/Label/Description/Keywords），至少覆盖 "黑色歪骨伞" 和 "米兰味道"。测试和分类逻辑改为消费 registry。

### C4 — cognitive_closure_registry.go（P1）

- 风险：`final_audit.go:checkCognitiveClosureGaps()` 内联维护 6 个 gap 定义（cg_song_letter ~ cg_jiang_medicine_box），`isCognitiveGapClosedInline()` 内联维护 closureKeywords map。
- 建议：新建 `internal/domain/novel/cognitive_closure_registry.go`，提取 `CognitiveClosureExpectation` 结构体。审计逻辑只消费 registry。

### D2 — `-format boundary-check` CLI（P2）

- 风险：无工具能输出当前运行时使用了哪些 zhongyaowei-specific 数据的摘要。
- 建议：在 `cmd/odyssey-novel-quality/main.go` 中接入 `-format boundary-check`，输出所有 zhongyaowei-specific 资产摘要（diagnostic constants、marker lists、known irony chapters、intentional registry、never reveal facts、cognitive closure registry、known bugs registry）。

### E4 — calibration SOP 固化（P3）

- 风险：校准流程（提取→校验→试跑→锁定）分散在 `docs/跨作品复用检查单.md` 和 `docs/v101-hardening-checklist.md` 中，无单一可重复执行的 SOP 文档。
- 建议：将四步流程固化为单一文档，并在 `docs/跨作品复用检查单.md` 中串起来。

### F1-F4 — ManualReviewTicket（P3）

- 风险：无结构化人工审阅接口。P5 revision tasks 的 apply 步骤是 no-op。
- 建议：
  - F1: 定义 `ManualReviewTicket` 类型（JSON artifact，不做 UI）
  - F2: P5 revision tasks → ManualReviewTicket 桥接
  - F3: ticket 列表输出（CLI/JSON）
  - F4: FinalAuditReport 记录人工审阅决策

---

## 推荐优先级

1. **P1**: C3 (known_bugs_registry.go) + C4 (cognitive_closure_registry.go) — 单一事实源收口
2. **P2**: D2 (`-format boundary-check`) — 方法边界可见性
3. **P3**: E4 (calibration SOP) + F1-F4 (ManualReviewTicket) — 时间允许再做
