# CC 架构评估剩余待办项

> 更新时间：2026-05-24
> 状态：旧版“9 项未解决”已与当前代码状态不一致；本文件改为按代码核验结果区分已完成、部分完成、仍待确认项。

---

## 当前结论

| 代码 | 描述 | 当前状态 | 证据 / 下一步 |
|:---:|---|:---:|---|
| B1 | 前文上下文注入 | [x] | 已有 `ChapterContext`、`previousChapterContextText`、`buildPreviousChapterContext`，LLM API 注入前 1-2 章文本。 |
| B2 | Plugin 状态序列化 / 恢复 chapters[] | [x] | `plugin.go` 已从 Metadata 恢复章节全文，标注为 B2 修复。 |
| D1 | 深层戏剧性反讽注入策略 | [~] | 已有 `ReaderKnowledgeCurve`、`reader_knowledge.go` 与 prompt section；仍需确认是否满足“高亮注入策略”的验收口径。 |
| A3 | KeyDetails 跨章累计覆盖率追踪 | [x] | 已有 `keydetail_tracker.go` 与 `staleDetailValidator`。 |
| A1 | 长章节分段衔接验证 | [x] | 已有 `segmentContinuityValidator`。 |
| C1 | 物哀规则 quality gate | [x] | 已有 `monoNoAwareValidator`。 |
| A2 | MockLLM minWords 绕过修复 | [?] | `BypassMinWords` 仍存在；需确认测试默认语义是否仍允许假阴性。 |
| C2 | 错位美学 near-miss 追踪 | [?] | 未在本轮轻量扫描中确认完成；依赖因果图数据质量。 |
| C3 | 回响结构跨书呼应 | [?] | 未在本轮轻量扫描中确认完成；应在基础生成质量稳定后再投入。 |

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

- 目标：形式化检查“正在消逝的美好瞬间”。
- 当前状态：已完成。
- 代码证据：`internal/domain/novel/quality_gates.go` 中的 `monoNoAwareValidator`。

---

## 部分完成 / 需验收口径确认

### D1 — 深层戏剧性反讽注入策略

- 当前已有：Reader knowledge snapshot、ReaderKnowledgeCurve prompt section、读者/POV 信息差数据。
- 仍需确认：是否已经把“读者知道但角色不知道”的信息以足够强的高亮策略注入生成提示词，而不只是结构化列出。
- 建议验收：抽查 2-3 个关键章节 prompt，确认高张力信息差被明确转化为写作指令。

---

## 仍待确认 / 后续候选

### A2 — MockLLM minWords 绕过修复

- 风险：`BypassMinWords` 仍存在，可能让测试绕过 minWords 检查。
- 建议下一步：确认 mock 模式下哪些测试允许 bypass，哪些测试必须覆盖 minWords 失败路径。

### C2 — 错位美学 near-miss 追踪

- 风险：依赖 World Engine 因果图数据与事件标注质量。
- 建议下一步：先确认 near-miss 事件是否已在因果图/章节定义中稳定建模，再设计 validator 或 review layer。

### C3 — 回响结构跨书呼应

- 风险：投入产出低于当前修订执行闭环。
- 建议下一步：等 P4 修订执行闭环稳定后，再基于首尾章节与 motif continuity 结果做跨书呼应检查。

---

## 推荐优先级

1. 先继续 `TODO.md` 的 P4 修订执行闭环：P4-03 弱章修订顺序。
2. 并行轻量确认 A2，避免测试假阴性。
3. D1 只做验收口径确认，不再扩大为新评估器。
4. C2/C3 暂缓，等修订闭环和基础质量提升后再投入。
