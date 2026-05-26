# ChapterIntentPlan：从世界状态到“为什么偏偏是这一章这一段”

> 版本：2026-05-25  
> 状态：已实现（Phase 1-3 已落地，Phase 4-5 待继续扩展）  
> 范围：Odyssey novel plugin，面向《病怏怏的中药味》的第一版落地  
> 关联文档：`novel-plugin-architecture.md`、`/Users/xuyao/Projects/docs/creative/中药味/FRAMEWORK.md`

---

## 1. 问题定义

当前系统已经比较擅长回答两个问题：

1. `世界现在是什么？`
   World Engine 通过 `WorldStateSnapshot`、认知状态、物件与开放线索回答这个问题。
2. `这章哪里不对？`
   Odyssey 通过 quality gates、P5、P3 和 revision loop 回答这个问题。

但系统还不够稳定地回答第三个问题：

`这一章为什么偏偏应该写这一段，而不是另一段？`

这就是 `ChapterIntentPlan` 要解决的空层。

它是一个位于 `WorldStateSnapshot` 与 `ChapterRenderPackage` 之间的中间对象，用来把：

- 世界事实
- 章节职责
- 审美重点
- 读者应被延迟知道什么
- 本章严禁说破什么

压缩成一份可执行的“章级叙事意图”。

---

## 2. 设计目标

`ChapterIntentPlan` 的目标不是让系统更会“评审”，而是让系统在生成前就更清楚：

- 这章主写哪条线
- 这章为什么值得被写
- 这章要把什么从水下转成水面
- 这章的情绪兑现动作是什么
- 这章哪些东西必须保留沉默，不允许解释

它要减少的不是“错误总数”，而是“虽然没错，但这章为什么存在感这么弱”的章节。

---

## 3. 在整体链路中的位置

当前主链路可以抽象成：

```text
StoryContract + ChapterDefinition
  + WorldStateSnapshot
  -> ChapterRenderPackage
  -> Draft
  -> Quality / P5 / P3
  -> RevisionLoop
```

引入 `ChapterIntentPlan` 后，主链路变成：

```text
StoryContract + ChapterDefinition
  + WorldStateSnapshot
  + PreviousSummary
  + Optional Review Feedback
  -> ChapterIntentPlan
  -> ChapterRenderPackage
  -> Draft
  -> Quality / P5 / P3
  -> RevisionLoop
```

也就是说：

- `WorldStateSnapshot` 提供“能写什么”
- `ChapterIntentPlan` 决定“为什么这章写这个”
- `ChapterRenderPackage` 负责“把这个决定装进 prompt / renderer 输入”

---

## 4. 核心职责

`ChapterIntentPlan` 至少承担六个职责：

1. 选主线
   本章只能有一条主线程占主导，避免全写。

2. 定章责
   本章是建立、推进、错过、延迟、回响还是闭合。

3. 定信息差
   本章结束时，读者应新增知道什么，POV 仍不知道什么。

4. 定情绪兑现
   本章必须有哪个动作、停顿、回头、错位或物件触发，让结构落到感知层。

5. 定禁写区
   哪些东西不能解释、不能提前揭示、不能用对白说破。

6. 定修订边界
   如果后续重写，只允许修哪些层，不要把整章气质推翻。

---

## 5. 第一版对象草案

第一版不追求大而全，先服务《病怏怏的中药味》。

```go
type ChapterIntentPlan struct {
    ChapterID string
    ChapterNum int

    ChapterPurpose string
    PrimaryThread string
    SecondaryThread string

    SceneSelectionReason string

    ReaderDelta []string
    POVDelta []string
    ReaderShouldNotKnow []string

    EmotionalCashout []string
    RequiredActionEvidence []string

    ObjectAgenda []IntentObjectAgenda
    MotifAgenda []IntentMotifAgenda

    ForbiddenExplanations []string
    ForbiddenMoves []string

    RevisionFocus []string
    EvidenceRefs []SourceRef
}

type IntentObjectAgenda struct {
    Name string
    CurrentStage string
    TargetStage string
    WhyNow string
}

type IntentMotifAgenda struct {
    Motif string
    CurrentRole string
    TargetRole string
    WhyNow string
}
```

---

## 6. 字段解释

### `ChapterPurpose`

说明这章的核心叙事职责，不是主题词，而是结构动作。

对《病怏怏的中药味》第一版可限定在：

- `establish_bond`
- `deepen_bond`
- `start_retreat`
- `confirm_retreat`
- `separate_lives`
- `delayed_receipt`
- `echo_payoff`
- `recognition_closure`
- `release_without_resolution`

### `PrimaryThread`

本章只能有一个最重要的主线程，例如：

- `药味联结`
- `江辞的退缩`
- `宋晚的不追问`
- `迟到回执链`

### `SecondaryThread`

允许一条陪跑线，但不许和主线争夺中心。

### `SceneSelectionReason`

回答“为什么这章偏偏是这一段”的一句工程化说明。

例：

- `这是第一次让药味从共同身体事实转成关系联结的场景。`
- `这是江辞第一次把"退缩"落到具体动作而非内心判断的场景。`
- `这是迟到回执链第一次在正文层对前文形成明确照应。`

### `ReaderDelta`

这一章结束后，读者新增知道什么。

### `POVDelta`

这一章结束后，POV 角色新增知道什么。

### `ReaderShouldNotKnow`

不是所有信息差都该在本章释放。这里记录“这章也不能提前给读者”的内容，防止反讽泄漏过头。

### `EmotionalCashout`

这一章必须至少有一个能让结构变成感知的兑现动作。

例：

- `递伞后不回头`
- `关窗但不解释`
- `闻到药味先按胸口，再意识到是谁`
- `看到未拆药盒时先停住，不立刻回忆`

### `RequiredActionEvidence`

给 prose 层的最低动作证据要求，用于防止章节只剩摘要和设定。

### `ObjectAgenda`

规定本章哪个物件要完成哪种阶段变化。

例：

- `保温杯: life_object -> relationship_object`
- `药盒: life_object -> misread_object`
- `药盒: misread_object -> echo_object`

### `MotifAgenda`

规定本章母题的角色变化。

例：

- `中药味: atmosphere -> body_memory`
- `中药味: body_memory -> relation_proxy`
- `中药味: relation_proxy -> delayed_echo`

### `ForbiddenExplanations`

本章绝不能出现的解释性说破。

例：

- `不能直接写江辞因为怕拖慢她所以沉默`
- `不能直接写宋晚意识到自己一直在等他`
- `不能把车站错过写成全知解释`

### `RevisionFocus`

如果进入 revision，不是“重写整章”，而是只修哪一类问题。

例：

- `strengthen_action_evidence`
- `tighten_reader_visible_closure`
- `cash_out_motif`
- `reduce_explanation`

---

## 7. 第一版输入

第一版 `ChapterIntentPlan` 应该坚持 deterministic-first，不先把它做成另一个自由生成 LLM 层。

建议输入：

- `StoryContract`
- `ChapterDefinition`
- `WorldStateSnapshot`
- `PreviousSummary`
- `PreviousText`（可选）
- `LatestReaderSignals`（可选）
- `LatestAestheticTopTasks`（可选）

输入原则：

- 主输入仍是 `StoryContract + WorldStateSnapshot`
- P3/P5 只作为“加权修正”，不是主事实源
- 不允许 plan 自己发明新世界事实

---

## 8. 第一版输出约束

第一版只做“收敛”，不做“创作”。

也就是说：

- 它不负责写 prose
- 它不负责新增事件
- 它不负责重排整书大纲
- 它只负责把本章该做的事压缩成有限、可执行的意图

第一版硬约束：

- 一个 `PrimaryThread`
- 最多一个 `SecondaryThread`
- 1-3 条 `ReaderDelta`
- 1-2 条 `EmotionalCashout`
- 1-2 个 `ObjectAgenda` / `MotifAgenda`
- 最多 3 条 `ForbiddenExplanations`

这是为了防止 plan 自己膨胀成另一份散文型大纲。

---

## 9. 对《病怏怏的中药味》的专门映射

和创作框架文档 [/Users/xuyao/Projects/docs/creative/中药味/FRAMEWORK.md](/Users/xuyao/Projects/docs/creative/中药味/FRAMEWORK.md:1) 对齐，第一版 plan 应默认围绕以下四条主线：

- `药味联结`
- `江辞的退缩`
- `宋晚的不追问`
- `迟到回执链`

以及以下五类关键资产：

- 气味母题
- 回声物
- 沉默动作
- 认知鸿沟
- 回响场景

所以对《病怏怏的中药味》来说，`ChapterIntentPlan` 不是通用“章节摘要器”，而是把小说框架转成章级执行器。

---

## 10. 与 P5 / P3 / RevisionLoop 的关系

### 与 P5 的关系

P5 回答：

- 哪里的沉默不成立
- 哪个物件还没变重
- 哪个母题只停留在结构层

`ChapterIntentPlan` 应把这些发现前置到下一轮生成前，而不是只留在事后修订。

关系是：

```text
P5 finding
  -> next round ChapterIntentPlan adjustment
  -> next round generation
```

### 与 P3 的关系

P3 回答：

- 哪一章读者真被击中
- 哪一章只是结构上对但情绪没兑现

这些信号应进入：

- `EmotionalCashout`
- `ReaderDelta`
- `RevisionFocus`

### 与 RevisionLoop 的关系

`RevisionLoop` 现在偏向“发现问题后出任务包”。  
引入 `ChapterIntentPlan` 后，可以多一层：

```text
revision finding
  -> plan correction
  -> targeted rewrite
  -> rerun compare
```

这比直接整章改写更稳。

---

## 11. 为什么它优先于 P5 -> WE 自动回写

`P5 -> WE` 是有价值的，但它不应先于 `ChapterIntentPlan`。

原因：

1. 很多“审美不足”不是世界里缺事件，而是这章选错了切面。
2. 很多“动作证据不足”不是 WE 没事实，而是 Odyssey 没把事实转成正确场景。
3. 如果没有 `ChapterIntentPlan`，系统会过度依赖事后补救，变成“先写，再批，再返工”。

更稳的顺序是：

1. 先有 `ChapterIntentPlan`
2. 再让 P5/P3 反哺 plan
3. 最后才考虑把部分高置信发现变成 `WE hint`，而不是直接自动 commit event

---

## 12. 最小实施顺序

### Phase 1：对象落地

- 在 novel domain 新增 `ChapterIntentPlan` struct
- 新增 deterministic builder
- 从 `StoryContract + WorldStateSnapshot` 生成 plan

### Phase 2：接入 render package

- `ChapterRenderPackage` 增加 `IntentPlan`
- prompt 生成时显式渲染：
  - 本章职责
  - 主线程
  - 必须兑现动作
  - 禁止解释项

### Phase 3：接入 revision loop

- `RevisionLoop` 失败后不只生成 prose task
- 同时生成下一轮 `plan correction`

### Phase 4：接入 P3 / P5

- P5 finding -> plan adjustment hints
- P3 reader signal -> emotional cashout adjustment

### Phase 5：再评估 WE 反向桥

- 只做 `hint` / `suggestion`
- 不直接自动写 canonical event

---

## 13. 第一版验收标准

第一版不看“文学是否立刻变神”，只看它是否成功成为中间对象。

验收标准：

1. 每章都能 deterministic 产出 plan。
2. 同一输入多次生成 plan 结果稳定。
3. `PrimaryThread` 与 `ChapterDefinition` / 创作框架一致。
4. `ForbiddenExplanations` 能减少明显的说明性写法。
5. `EmotionalCashout` 能把至少一部分“结构对但不动人”的章拉回具体动作层。
6. plan 可以被 revision loop 和 render package 同时消费。

---

## 14. 一句话总结

`WorldStateSnapshot` 解决“世界里有什么”，  
`P5/P3` 解决“写出来以后哪里不对”，  
`ChapterIntentPlan` 解决“在写之前，为什么这一章偏偏要写这一段”。  

它是 Odyssey 从“有世界、有评审”走向“有章级叙事决策”的关键中间层。
