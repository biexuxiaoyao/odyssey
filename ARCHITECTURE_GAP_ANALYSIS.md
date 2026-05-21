# Odyssey + World Engine 管线架构缺口分析

> 分析日期：2026-05-19（初版）
> 最后更新：2026-05-20 07:19（状态复核 → 当前实现已修复 9/13 缺口）
> 分析范围：examples/plugins/novel/ + internal/runtime/ + internal/quality/

### 📊 当前状态总览（2026-05-20 复核）

| 状态 | 数量 | 缺口编号 |
|:----|:----:|:---------|
| ✅ **已修复** | 9 | #1 #2 #3 #5 #7 #9 #10 #11 #12 |
| ⚠️ **部分修复** | 2 | #4 #13 |
| ❌ **未修复** | 2 | #6 #8 |
| **合计** | **13** | — |

> 以下为原始缺口分析正文（状态以复核结果为准，部分描述可能与当前代码不一致）

---

## 一、已知缺口修复方案

### 缺口 1：缺前文摘要（Q2）

**严重度：** P0
**影响：** 每章 LLM prompt 只包含本章结构化设定，LLM 完全不知道前几章"发生了什么"。对于 APILLM/ClaudeCodeLLM，每次 Generate 是独立调用无对话历史。

**修复方案：**

1. `plugin.go` — Plugin 结构体新增 `chapterSummaries []string`
2. `plugin.go:420 processChapterOutput` — 每章完成后用轻量 prompt 生成 150-200 字摘要
3. `plugin.go:257 buildPromptForChapter` — prompt 前注入最近 3 章摘要

```go
// plugin.go —— buildPromptForChapter 中新增
if n > 1 && len(p.chapterSummaries) > 0 {
    start := max(0, len(p.chapterSummaries)-3)
    prompt = "=== 前文提要（前几章发生了什么）===\n"
    for i := start; i < len(p.chapterSummaries); i++ {
        prompt += fmt.Sprintf("第%d章：%s\n", i+1, summarize(p.chapterSummaries[i], 200))
    }
    prompt += "\n"
}
```

4. `llm.go` — MockLLM 摘要直接从已生成的 chapterText 截取前 200 字符

**工作量：** 中（~80 行，3 文件）

---

### 缺口 2：质量门无重试/降级（Q4a）

**严重度：** P0
**影响：** 质量门失败直接 → DLQ + Halt。Gate 的 `FailureActions` 从未填充，`FailureAction` 从未设置。epistemicValidator 检测到因果违规本可重试，却被当作永久失败终止管线。

**修复方案：**

改 3 处：

**a) `quality.go:304 registerPredefinedGates`** — 为 post_transition 添加 FailureActions：

```go
r.gates["post_transition"] = QualityGate{
    // ...existing...
    FailureActions: []FailureAction{
        {OnSeverity: SeverityError, Action: ActionRetry, MaxRetries: 2, RetryDelay: 5 * time.Second},
        {OnSeverity: SeverityCritical, Action: ActionHalt},
        {OnSeverity: SeverityWarn, Action: ActionManualReview},
    },
}
```

**b) `integrated_run.go:170`** — 后置门失败时检查 FailureAction：

```go
if !postGateResult.Passed {
    if postGateResult.FailureAction != nil {
        switch postGateResult.FailureAction.Action {
        case quality.Retry:
            if retries < postGateResult.FailureAction.MaxRetries {
                retries++
                time.Sleep(postGateResult.FailureAction.RetryDelay)
                continue // 重新执行同一章
            }
        case quality.ManualReview:
            // 创建 review item，不终止任务
            task.Status = TaskStatusPaused
            break
        }
    }
    // fallback: DLQ + Halt (现有行为)
}
```

**c) `integrated_run.go`** — 新增 retry counter，track 重试次数避免死循环

**工作量：** 中（~60 行，3 文件）

---

### 缺口 3：无全量回检（Q4b）

**严重度：** P0
**影响：** `completedHook` 只处理最后一章 artifact。Foreshadowing 闭合、PlotThread resolved、NarrativeGoal.DriftStatus（永远是 "on_track"）、Object 轨迹、全局 forbidden 回扫——全部不做验证。

**修复方案：**

新增 `final_audit.go`，在 `completedHook` 中调用：

```go
// final_audit.go
type FinalAuditReport struct {
    UnresolvedForeshadowing []ForeshadowingGap
    UnresolvedThreads       []PlotThreadGap
    DriftedGoals            []GoalDrift
    OrphanedObjects         []ObjectGap
}

func (p *Plugin) runFinalAudit() FinalAuditReport {
    // a. 扫描所有 Foreshadowing：payoff_chapter ≤ chapterCount 且 status != "resolved"
    // b. 扫描所有 PlotThread：resolved_chapter ≤ chapterCount 且 status != "resolved"
    // c. 检查 NarrativeGoal：从 knowledge snapshot 读取实际 scentLevel 曲线 vs 预期
    // d. 检查 Object：trajectory_type="伏笔回收" 且 status != "resolved"
    // e. 全局 forbidden 回扫：用所有章节文本跑一次 epistemicValidator
}
```

`completedHook` 改为：

```go
func (p *Plugin) completedHook() fsm.Hook {
    return fsm.Hook{
        Execute: func(ctx context.Context, input fsm.HookInput) (fsm.HookOutput, error) {
            // 1. 最后一章 artifact（现有）
            // 2. 全量回检
            report := p.runFinalAudit()
            // 3. 将 report 写入 artifact
            // 4. 如有未闭合项，更新 NarrativeGoal.DriftStatus
        },
    }
}
```

**工作量：** 大（~200 行，新增 `final_audit.go`，改 `plugin.go`/`seeder.go`）

---

### 缺口 4：重复检查（auditCausalChain vs epistemicValidator）

**严重度：** P2
**影响：** 两个函数做几乎相同的事（查询 forbidden facts + 扫描正文），一个只打日志（SOFT），一个走质量门阻断（HARD）。代码重复，边界模糊。

**修复方案：**

`auditCausalChain` 改为 epistemicValidator 的薄包装：

```go
func (p *Plugin) auditCausalChain(ctx context.Context, chapterNum int, chapterText string) error {
    v := &epistemicValidator{p: p}
    result, _ := v.Validate(ctx, quality.ValidationInput{})
    if !result.Passed {
        fmt.Printf("  ⛔ ch%02d causal audit: %s\n", chapterNum, result.Message)
    }
    return nil // SOFT —— 不阻断
}
```

删除 `auditCausalChain` 中重复的 `queryForbiddenFacts` + `checkForbiddenInText` 逻辑。

**工作量：** 小（~15 行，1 文件）

---

## 二、新发现的额外缺口

### 缺口 5：227 条 KeyDetails 仅作软提示

**严重度：** P1
**发现方法：** 代码追踪 `BuildChapterPrompt` → `MockLLM.parseChapterPrompt` → `buildDetailSection`

**现状：**
- `BuildChapterPrompt` 将 KeyDetails 注入 prompt 的 `=== 关键内容 ===` 段
- MockLLM 的 `buildDetailSection`（`llm.go:259`）随机选 **2 条** KeyDetails 织入正文
- 每条用 `"那段时间，" + detail + "。"` 格式拼接，不验证真实性
- 真实 LLM（APILLM/ClaudeCodeLLM）收到完整 KeyDetails 列表，但 **无任何机制验证 LLM 输出是否覆盖了这些详情**

**影响：** 227 条精心设计的情节锚点中，MockLLM 只用 2/227（<1%），真实 LLM 无约束。章节定义中的 KeyDetails 本质上只是"建议"。

**修复方案：**
1. 在 `chapterValidator` 中新增 KeyDetails 覆盖检查：统计正文中出现的关键词/phrase
2. 对真实 LLM，在 prompt 中强化约束：`"以下关键内容必须全部在正文中出现"`
3. 对 MockLLM，`buildDetailSection` 使用全部 KeyDetails（而非随机 2 条）

**工作量：** 中（~50 行，2 文件）

---

### 缺口 6：无前文正文记忆

**严重度：** P1
**发现方法：** 检查 `llm_file.go`、`llm_api.go`、`llm_claude.go` 的 Generate 方法

**现状：**
- `FileLLM.Generate`：读单个文件 `chXX.txt`，对其它章节一无所知
- `APILLM.Generate`：发单条 user message，无 conversation history，无 multi-turn
- `ClaudeCodeLLM.Generate`：`claude -p` 单次调用，无上下文延续
- 三个后端都 **不接收任何前文正文作为输入**

**影响：** 即使加了前文摘要（缺口 1），LLM 仍然看不到前文的实际正文。摘要可能丢失细节（对话语气、场景氛围、伏笔措辞）。

**修复方案：**
1. 对 `APILLM`：将前 1-2 章正文作为 previous messages 注入（注意 token 限制）
2. 对 `ClaudeCodeLLM`：在 system prompt 中注入前文章节摘要（受 claude -p 单次调用的限制）
3. 对 `FileLLM`：无法注入（它本身就是读文件的），此模式不适用

**工作量：** 中（~40 行，1 文件 `llm_api.go`）

---

### 缺口 7：水下推演结果不直接注入正文 prompt

**严重度：** P1
**发现方法：** 追踪 `plugin.go:224 generatePreChapterUnderwater` → `plugin.go:235 getCognitiveContext`

**现状：**
- 水下推演生成的事件 commit 到 World Engine
- `getCognitiveContext` 查询 World Engine 获取 POV 角色的 **认知状态**（已知/禁止的事实列表）
- 但水下事件本身的 **叙事**（"江辞在教室外面站了十分钟"、"宋晚母亲在砂锅前发呆"）**从未进入 LLM 的正文 prompt**
- 正文 prompt 只得到结构化的事实列表，而非叙事上下文

**影响：** 水下世界和正文世界的信息不对称。LLM 写正文时不知道非 POV 角色"刚才发生了什么"，只知道"POV 角色不应该知道什么"。

**修复方案：**
在 `getCognitiveContext` 中额外查询最近的水下事件摘要（需要 World Engine 支持 `get_recent_events` API），将事件叙事注入 prompt 的"=== 水下世界（正文不会写但作者应该知道）==="段。

**工作量：** 中（~50 行，2 文件 + World Engine Python 侧新增 query）

---

### 缺口 8：Plugin 状态不在 checkpoint 中持久化

**严重度：** P1
**发现方法：** 检查 `integrated_run.go:96-100` checkpoint 创建 vs Plugin 字段

**现状：**
- 每个 transition 前创建 BeforeTransition checkpoint，后创建 AfterTransition checkpoint
- Checkpoint 记录 task state + last event ID
- **Plugin 的内存状态（chapterText, chapterNum, chapterSummaries, wordCount, chapters []string）完全不进入 checkpoint**
- `RecoveryManager.ReplayEvents` 只重建 Task 状态和 FSM 位置，不重建 Plugin 状态

**影响：** 如果 LLM 生成过程中发生 panic/OOM/kill，从 checkpoint 恢复后 Plugin 的 `chapters` slice 在 crash 后是空的，但 FSM 位置在 ch08 —— 前 7 章正文丢失。

**修复方案：**
1. 在 `exitChapterHook` 中将每章正文写入 artifact store（已有）
2. 恢复时从 artifact store 读取前 N-1 章正文重建 `p.chapters`
3. 在 `enterChapterHook` 中检查 `p.chapters` 是否与 FSM 位置一致，不一致则从 artifact store 恢复
4. 或者扩展 `Checkpoint` 结构，增加 `PluginState []byte` 字段供 plugin 自行序列化

**工作量：** 中（~60 行，2 文件）

---

### 缺口 9：Tier 2 LLM 语义分析未实现

**严重度：** P2
**发现方法：** `world_engine.go:206-207` 注释

**现状：**
```go
// ── Tier 2: LLM 语义分析（可选，当关键词未命中但需深度检查时） ──
// 当前 P0 跳过 LLM 层，由调用方根据 violations 数量决定是否启用。
```
`checkForbiddenInText` 只做关键词匹配（Tier 1）。当 forbidden fact 使用了同义词/隐喻表达时，关键词匹配漏检，epistemicValidator 返回通过。

**影响：** 认知越界检测的召回率低。LLM 可能用替代表述绕过关键词匹配（如 forbidden 是"江辞去了车站"，正文写"他站在候车室外面"——无关键词命中）。

**修复方案：**
新增 `checkForbiddenSemantic(ctx, text, forbidden)` 方法，用轻量 LLM 调用判断正文是否语义等价于 forbidden fact。仅在关键词匹配漏检时启用。需要 World Engine 侧有 LLM 调用能力或复用 `p.llm`。

**工作量：** 中（~60 行，1 文件 `world_engine.go`）

---

### 缺口 10：双 POV 章节的 forbidden 检查边界粗糙

**严重度：** P2
**发现方法：** `world_engine.go:523 povForChapter` + `checkForbiddenInText`

**现状：**
- 双 POV 章节（如"宋晚+江辞"）中，`povForChapter` 返回两个角色 ID
- `queryForbiddenFacts` 收集两个角色的所有 forbidden facts
- `checkForbiddenInText` 用 **整章文本** 去匹配每个角色的 forbidden facts
- 但双 POV 章节通常有明确的视角切换段落。在 宋晚 的段落中提及江辞的秘密是越界，但在江辞的段落中提及自己的秘密不是越界。

**影响：** 可能产生 false positive：江辞的 POV 段中写了江辞自己的秘密（对宋晚是 forbidden），被标记为违规。

**修复方案：**
1. 在 prompt 构建时要求 LLM 用 `【宋晚视角】` / `【江辞视角】` 标记视角切换
2. `checkForbiddenInText` 支持分段检查：按视角标记切分文本，只检查非该角色 POV 段是否包含该角色的 forbidden facts
3. 短期：在 `checkForbiddenInText` 输出中加入角色标注，降低 severity 为 Warn

**工作量：** 中（~50 行，2 文件）

---

### 缺口 11：NarrativeGoal.DriftStatus 永远 "on_track"

**严重度：** P1
**发现方法：** `seeder.go:361-392 seedNarrativeGoals` + 全文搜索 `DriftStatus`

**现状：**
- 5 个 NarrativeGoal 在 seed 时 `DriftStatus: "on_track"` 写入 knowledge
- 代码中 **没有任何地方更新 DriftStatus**
- `UpdateKnowledgeFromChapter` 不更新 NarrativeGoal
- 不存在 drift 检测逻辑

**影响：** DriftStatus 是一个"死字段"。如果 LLM 生成的内容偏离了叙事目标（如 scentLevel 曲线不对），管线完全不知情。

**修复方案：**
在 `runFinalAudit`（缺口 3）中实现 drift 检测：
1. 从 knowledge snapshot 读取实际每章的 scentLevel（ChapterDef 中已有）
2. 与 NarrativeGoal 声明的目标曲线对比
3. 更新 DriftStatus 和 DriftDetail

**工作量：** 包含在缺口 3 中

---

### 缺口 12：测试未覆盖 25 章全量场景

**严重度：** P2
**发现方法：** `plugin_test.go` 全文 + 搜索 `AllChapters`

**现状：**
- 所有测试使用 3-5 章（`BatchCount: 3/5`）
- 无测试使用 `AllChapters`（25 章完整定义）
- `TestNovelPlugin_EnhancedKnowledgeConsistency` 只验证 knowledge records 数量，不验证内容正确性
- 无测试调用 `epistemicValidator` 直接
- 无测试验证 Foreshadowing/PlotThread 状态更新
- 无 World Engine 集成测试
- `TestNovelPlugin_EnhancedQualityGateRejection` 预期 `TaskStatusDone`，注释写"quality gate might warn but not block"——确认了缺口 2

**修复方案：**
1. 新增 `TestNovelPlugin_Full25Chapters`：使用 AllChapters + MockLLM，验证 25 章完整走完
2. 新增 `TestNovelPlugin_ForeshadowingResolution`：验证 seeder 中声明的 payoff 在对应章节后被标记 resolved
3. 新增 `TestNovelPlugin_EpistemicValidator`：构造含 forbidden 内容的文本，验证 validator 返回 false
4. 新增 `TestNovelPlugin_DualPOV_ForbiddenCheck`：双 POV 文本不应跨角色误报

**工作量：** 中（~150 行，1 文件）

---

### 缺口 13：软约束与硬约束不一致

**严重度：** P2
**发现方法：** 对比 `auditCausalChain`（fmt.Printf）vs `epistemicValidator`（quality gate block）

**现状汇总：**

| 约束类型 | 实现位置 | 执行方式 |
|---------|---------|---------|
| 因果链违规检测 | auditCausalChain | fmt.Printf（SOFT） |
| 因果链违规检测 | epistemicValidator | quality gate → DLQ + Halt（HARD） |
| 水下推演失败 | generatePreChapterUnderwater | fmt.Printf（SOFT） |
| 字数不达标 | chapterValidator | quality gate → DLQ + Halt（HARD） |
| KeyDetails 覆盖 | （无） | （无约束） |
| Constraints 违反 | （在 prompt 中声明但无验证） | SOFT（prompt 中建议） |

**影响：** 同一类问题在不同路径下有不同后果，行为不一致让管线行为难以预测。

**修复方案：**
统一约束等级：
- **硬约束（阻断）**：字数不达标、Critical 级认知越界
- **软约束（警告）**：Warn 级认知越界、Constraints 违规
- **信息（日志）**：水下推演失败、KeyDetails 覆盖率低

在 `epistemicValidator` 中统一所有因果检测逻辑（缺口 4），由 gate 的 `FailureAction` 配置决定是 SOFT 还是 HARD。

---

## 三、优先级排序与实施路线图

### 排序维度

| 编号 | 缺口 | 生成质量影响 | 实现成本 | 管线完整性影响 | 优先级 |
|------|------|:----------:|:------:|:------------:|:------:|
| 1 | 缺前文摘要 | ★★★★★ | 中 | ★★★★★ | **P0** |
| 2 | 质量门无重试/降级 | ★★★★ | 中 | ★★★★★ | **P0** |
| 3 | 无全量回检 | ★★★★★ | 大 | ★★★★★ | **P0** |
| 4 | auditCausalChain/epistemicValidator 重复 | ★★ | 小 | ★★★ | P2 |
| 5 | KeyDetails 仅软提示 | ★★★★ | 中 | ★★★ | P1 |
| 6 | 无前文正文记忆 | ★★★★ | 中 | ★★★ | P1 |
| 7 | 水下推演结果不注入 prompt | ★★★ | 中 | ★★★ | P1 |
| 8 | Plugin 状态不持久化 | ★★★ | 中 | ★★★★ | P1 |
| 9 | Tier 2 LLM 语义分析未实现 | ★★★ | 中 | ★★ | P2 |
| 10 | 双 POV forbidden 检查粗糙 | ★★ | 中 | ★★ | P2 |
| 11 | NarrativeGoal.DriftStatus 死字段 | ★★★ | 含于#3 | ★★★ | P1 |
| 12 | 测试未覆盖 25 章 | ★★ | 中 | ★★★ | P2 |
| 13 | 软/硬约束不一致 | ★★ | 含于#4 | ★★★ | P2 |

### 推荐实施路线图

```
Phase 1 (必做) ─────────────────────────────────────
│
├── [P0] #1 缺前文摘要          ← 直接影响 LLM 输出质量
├── [P0] #2 质量门无重试/降级    ← 避免可恢复失败终止管线
├── [P0] #3 无全量回检           ← 完成 ≠ 完成得好
│
Phase 2 (选做) ─────────────────────────────────────
│
├── [P1] #8 Plugin 状态持久化    ← crash 恢复不丢数据
├── [P1] #5 KeyDetails 覆盖验证  ← 227 条锚点不浪费
│
Phase 3 (远期) ─────────────────────────────────────
│
└── [P1/P2] #6 前文正文记忆      ← 受 token 限制，先做摘要再做正文
```

### 3 条最重要的建议（必做）

1. **前文摘要 + 全量回检一起做**：摘要让 LLM 知道"前文发生了什么"，回检让管线验证"该发生的都发生了"。两者互补，共同解决 LLM 的上下文盲区和质量盲区。

2. **质量门 FailureAction 机制补全**：当前 `FailureAction` 的类型定义、匹配逻辑（`matchFailureAction`）、gate 字段都已就绪——只差两步：gate 的 `FailureActions` 列表填充 + 调用方（`integrated_run.go`）真正读取并执行。这是代码已准备好但从未连上的"最后一公里"。

3. **KeyDetails 从软建议升级为硬约束**：227 条 KeyDetails 是整个 25 章小说的结构脊梁。当前 MockLLM 只用 2 条，真实 LLM 无约束，等于脊梁存在但从未承重。在 `chapterValidator` 中加覆盖检查是最小成本的提升。

### 2 条中期建议（选做）

1. **Plugin 状态 checkpoint 持久化**：当前 crash 恢复只恢复 FSM 位置，不恢复已生成内容。在所有章节正文已写入 artifact store 的前提下，恢复时从 artifact 重建是最小改动的方案。

2. **水下推演叙事注入正文 prompt**：当前水下事件只影响 World Engine 状态，正文 LLM 看不到。将水下事件摘要注入 prompt 能让 LLM 写出更自洽的正文。

### 1 条远期建议

1. **Tier 2 LLM 语义分析**：当关键词匹配漏检时，用轻量 LLM 调用做语义等价判断。这是 P2 因为 Tier 1 关键词匹配已覆盖大部分场景，且语义分析的每次额外 LLM 调用增加成本。建议在管线稳定运行、有足够日志数据后再决定是否必要。
