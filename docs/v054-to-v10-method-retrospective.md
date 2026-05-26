# v0.5.4 → v1.0 方法演进总结

> 时间跨度：2026-05-24 ~ 2026-05-27  
> 适用范围：《病怏怏的中药味》全 25 章小说生成管线  
> 定位：阶段总结，不是继续开发的路线图

---

## 1. 为什么要做这一段

### 从"可诊断的结构稿"到"方法验证"的主线

截止到 v0.5.4，质量基线的关键指标如下：

| 指标 | 值 |
|---|---|
| Overall Score | 81.0/100 |
| Final Audit Passed | true |
| prose_unresolved | 0 |
| P5 Revision Tasks | 1（echo_structure soft debt） |
| Release Stage | rough_draft |

换句话说，项目已经完成了一部 16.5 万字、25 章、9 维评分的小说初稿。但这引发了一个更重要的问题：

**我们在追求的到底是什么？**

不是更高的分数。不是更多的 evaluator。而是一套能稳定地回答以下问题的能力：

- 世界是否自洽？
- 文本哪里不对？
- 哪些章节还没疼到读者？
- 为什么没形成身体记忆？
- 哪些桥段还没连成命运结构？

v0.5.4 → v1.0 的核心主线，就是从 "让分数变高" 转向 "让诊断变深"。我们不是在给小说叠评分维度，而是在为"不可避免的悲剧感"建立工程可回答的条件。

---

## 2. 版本演进概览

| 版本 | 主题 | 核心问题 | 核心文件 | 行数 |
|---|---|---|---|---|
| v0.5.4 | Residual 收束 | 哪些问题是真的，哪些是故意的？ | `final_audit.go`, `quality_evaluator.go` | ~300 |
| v0.7 | 读者命中 | 系统合理 = 读者会疼？ | `reader_hit_map.go` | 490 |
| v0.8 | 语言体感 | 文本完整 ≠ 有身体性 | `embodiment_diagnosis.go` | 470 |
| v0.9 | 不可避免性 | 结局悲 ≠ 只能走向悲 | `inevitability_map.go` | 710 |
| v1.0 | 方法验证 | 这是方法还是特例？ | `method_validation.go` | 280 + 275 测试 |

五个版本在三天内完成。不是追求速度，而是每一层都有明确的上游问题：

- v0.5.4 先收账——清理计数口径、保护 intentional choice，为后续诊断提供可信基线
- v0.7 问读者感受——从内部自洽跳转到外部效果
- v0.8 问语言兑现——把"效果不好"分解为具体的语言维度
- v0.9 问整书结构——从单章诊断升级为全书面命运链
- v1.0 问复用边界——这套方法还能用在别处吗？

---

## 3. 每个版本解决了什么问题

### v0.5.4：Residual 收束——把账算清楚

**卡在哪里**：v0.5.3 引入了三类 residual（prose_unresolved / intentional_choice / bookkeeping_unclosed），但分类框架没有真实数据验证，计数口径也不统一——BookkeepingOnlyIssues 和 WorldEngineWarning 被算入阻塞数，导致 Passed=false 但没有真正的 prose 问题。

**新增了什么**：

1. **计数口径压缩**（Phase 1）：`total()` 排除 BookkeepingOnlyIssues + WorldEngineWarning，让计数与 Passed 语义对齐。Summary "release" → "stage"。
2. **intentional_choice 真实标注**（Phase 2）："铁盒子"（永不揭示）+"照片（走廊背影）"（暗线）首次进入 intentionalObjects。分类框架有了真实数据。
3. **Reader-visible residual 清零**（Phase 3）：prose_unresolved=0，Passed=true。E2E 测试锁定基线。

**带来了什么**：交付口径不再说谎。从"十个问题"到"零个真正的问题"。为后续 v0.7-1.0 的所有诊断提供了可信基础。

---

### v0.7：Reader Hit Map——读者到底在哪里疼

**卡在哪里**：系统通过 validator、closure、aesthetic evaluator 知道"这章合理"，但完全不知道"读者会不会觉得疼"。"内部自洽"和"外部效果"之间没有桥。

**新增了什么**：

1. **三种 hit 类型**：`pain_point`（发疼点）、`delayed_hit`（延迟命中点）、`immersion_break`（出戏点）。不是新 evaluator，是诊断视图。
2. **ExpectedWeight**：由 BeatType 权重（meeting=30 → decisive_miss=80）+ VolumeNum 系数（×1.12/卷）+ resolved thread bonus 组合。回答"这一章应该有多重"。
3. **TragedyEmbodiment（0-100）**：somatic density（30%）+ sensory density（25%）+ action density（15%）+ embodied psychology（15%）- fatigue penalty - drift penalty。回答"这章实际做了多疼"。
4. **ReaderHitGap = max(0, ExpectedWeight - TragedyEmbodiment)**：最核心的单一指标——排序/优先级。

**带来了什么**：从"这章合理"推进到"这章合理但并不疼"。hit-gap 成为后续 v0.8、v0.9 的公共排序键。

**限定**：全部确定性计算，不依赖 LLM。是诊断视图，不是 hard gate。

---

### v0.8：Language Embodiment Diagnosis——为什么没疼到

**卡在哪里**：Reader Hit Map 告诉你"这章有 gap"，但不告诉你"为什么"。hit-gap 是一个黑盒数字。

**新增了什么**：

1. **5 维体感分解**：
   - `somatic`（身体感）：身体疼痛/接触/体温标记密度
   - `action`（动作密度）：人物在做还是仅在叙述
   - `sensory`（感官锚点）：气味/温度/光线/触觉
   - `embodied_psych`（具身心理）：心理活动是否绑定身体感受
   - `explanation`（解释 vs 感受）：展示 vs 讲述比
2. **弱维识别**：每个维度有独立阈值（somatic<30, action<30, sensory<30, embodied_psych<30, explanation<50）。
3. **排序策略**（不同于 hit-gap）：
   - 主键：弱维数量（更多 = 更差）
   - 次键：最弱维严重度（离阈值越远 = 越差）
   - 三键：hit-gap（平局决胜）
4. **中文修订引导**：每个弱维对应一条翻译过的 repair focus。

**带来了什么**：诊断从黑盒变成 5 维可执行。"这章不行"变成了"身体感不足/动作密度不够/解释过多"。

---

### v0.9：Inevitability Map——这条命是不是只能这样

**卡在哪里**：v0.7 和 v0.8 都是单章诊断。但悲剧感不是单章的事，而是"前文每一步都只能走向悲"——需要整书链式分析。

**新增了什么**：

1. **三种命运链**：`causal`（因果链——线索 A 的解决触发线索 B）、`emotional`（情绪链——前章情绪是后章前提）、`misread`（误读链——后文信息重新定义前文）。
2. **FatalismScore（0-100）**：4 维加权：
   - emotionalWeight（30%）：beat type weight × vol factor + resolved threads
   - causalCentrality（25%）：本章线索密度
   - retroactiveWeight（25%）：伏笔距+反讽
   - chainContinuity（20%）：线索过渡平滑度
3. **链断点检测**：`orphan_thread`（孤立线索）、`isolated_emotion`（孤立情绪事件）、`underpaid_setup`（欠回报伏笔）。
4. **定稿排序**：FatalismScore 升序（最低 = 最需要加强前文命运感）。

**带来了什么**：从"结局很悲"推进到"这悲是结构性的还是孤立的"。"最弱链"识别让修订可以定向到情绪链、因果链还是误读链。

---

### v1.0：Method Validation——这是不是一种可复现的方法

**卡在哪里**：从 v0.5.4 到 v0.9，所有诊断层都在《中药味》上验证通过。但这是方法能力还是特例适配？用户无法区分哪些是通用叙事工程能力，哪些是一次性调参。

**新增了什么**：

1. **三阶分类**：
   - 6 项 `domain_general`：residual classification、reader_hit_gap、embodiment dimension framework、fatalism score framework、chain gap detection patterns、revision priority sort
   - 5 项 `novel_specific`：beat type weight system、plot thread lifecycle、foreshadowing payoff model、tragedy embodiment formula、hit category detection
   - 10 项 `zhongyaowei_specific`：body pain markers、abstract markers、sensory markers、irony chapter map、intentional object registry、cognitive closure gap definitions、never-reveal facts、thresholds、volume coefficients、intentional plot threads
2. **7 项复用风险**：阈值泄露、标记列表固化、节拍权重偏置、卷系数锁死、反讽章号硬编码、语言层隐性依赖、认知闭环人物硬编码。
3. **3 个第二验证目标**：推荐跨题材中文小说（仙侠/悬疑），不推荐英文（成本太高）。
4. **6 项核心问题回答**：最中肯的结论——"当前系统最缺的不是更多诊断层，而是跨作品阈值校准工具"。

**验收**：12/12 method validation tests PASS + `go test ./...` 全绿。CLI 通过 `-format method-validation` 输出完整报告。

**带来了什么**：项目不再只是一部小说成功，而是一套能力边界被显式标注、复用风险被评估、下一验证方向被推荐的工程体系。

---

## 4. 这套体系现在能回答哪些问题

| 问题 | 回答层 | 能力来源 |
|---|---|---|
| 世界是否自洽？ | Final Audit Passed=true, prose_unresolved=0 | v0.5.4 Residual 收束 |
| 文本哪里不对？ | 5 维体感分解 + 中文修订引导 | v0.8 Embodiment Diagnosis |
| 哪些章节还没疼到读者？ | ReaderHitGap 排序 + hit 类型缺失 | v0.7 Reader Hit Map |
| 为什么没形成身体记忆？ | 最弱维因果链 | v0.7 + v0.8 联合诊断 |
| 哪些桥段还没连成命运结构？ | FatalismScore + 链断点 | v0.9 Inevitability Map |
| 哪些能力可跨作品复用？ | 三阶分类 + 复用风险评估 | v1.0 Method Validation |

---

## 5. 这套体系仍然不能回答什么

1. **真正的读者余味还不能完全由内部诊断替代**。P3 Reader Panel 已证明有校准价值，但 LLM 输出结构稳定性仍不足以充当主门控。

2. **跨题材阈值校准工具还缺**。所有 threshold（gapThreshold=15, somaticWeak=30, fatalismThreshold=60 等）都基于《中药味》分数分布校准。没有第二题材验证，就没有跨作品基线。

3. **第二题材验证还没做**。v1.0 Method Validation 识别了可复用的能力，但没有实际验证。推荐方向是跨题材中文小说（仙侠/悬疑），估计 5 天。

4. **仍然不能把"分数高"直接等价成"文学成功"**。81.0/100 说明工程基线可信，但不说明这是一部"好小说"。文学价值的判断最终在读者手里，不在 evaluator 的输出里。

---

## 6. 三层方法边界

> 与 `method_validation.go` 的三阶分类保持一致，但用更可读的语言表达。

### Domain-General（6 项，真正可复用的叙事工程能力）

| 能力 | 一句话 | 复用风险 |
|---|---|---|
| residual_classification | 三分类框架：prose_unresolved / intentional_choice / bookkeeping_unclosed | 低，模式通用 |
| reader_hit_gap | "期待 vs 实际"差距度量——最具复用价值的洞见 | 中，beat 权重需校准 |
| embodiment_dimension_framework | 5 维分解——不止说"这章不行"，而是说"身体感不足/动作不够/解释过多" | 低，维度通用 |
| fatalism_score_framework | 4 维加权命运感评分——可迁移的整书结构度量 | 中，权重反映 BE 悲剧偏置 |
| chain_gap_detection_patterns | 三种断点类型——通用叙事失败模式 | 低，分类通用 |
| revision_priority_sort | 多键排序——无需硬阈值即可排序修订优先级 | 低，排序逻辑参数无关 |

### Novel-Specific（5 项，适用于任何小说但不出域）

| 能力 | 一句话 | 适用边界 |
|---|---|---|
| beat_type_weight_system | meeting/resonance/decisive_miss 等 11 种节拍 | 浪漫/BE 叙事结构 |
| plot_thread_lifecycle | introduced → active → progressed → resolved | 线性目标驱动叙事，不适用于选集 |
| foreshadowing_payoff_model | planted → reinforced → payoff | 有 setup-payoff 结构的小说 |
| tragedy_embodiment_formula | 30% somatic + 25% sensory + 15% action - penalties | BE 悲剧调参，浪漫喜剧权重相反 |
| hit_category_detection | pain_point / delayed_hit / immersion_break | 情感驱动小说通用 |

### Zhongyaowei-Specific（10 项，只对《中药味》有效）

**标记列表（4 项，高风险）**：
- bodyPainMarkers：23 个词汇（疼/痛/按/胸口...）——换一本中文小说就必须重算
- abstractTragedyMarkers：21 个词汇（其实/虽然/命运/遗憾...）——同上
- embodimentSensoryMarkers：18 个词汇（看/见/听/闻/冷/热...）——同上
- 已知反讽章号（ch05/11/12/19/24）——基于本小说情节结构

**注册表（3 项，非常高风险）**：
- intentional_object_registry：铁盒子 + 照片（走廊背影）
- cognitive_closure_gap_definitions：6 对角色误解关系
- never_reveal_fact_list：3 个永不揭示的秘密

**调参（3 项，高风险）**：
- thresholds：所有硬阈值（gap=15, somatic=30, explanation=50 等）
- volume_coefficients：volFactor = 1.0 + (volNum-1)*0.12
- intentional_plot_threads_empty：8 条线索全部真实闭合（本小说事实，非方法）

---

## 7. 项目价值判断

### 这套系统的价值不在自动生产文学

它不会让一个 LLM 突然写出堪比余华的文本。它的价值在于：

**为文学留下更可靠的生成条件。**

更具体地说：

1. **保护 intentional choice**：铁盒子的内容不揭示、照片的命运不留定论——这些不是 bug，而是设计。系统学会了区分"需要修的问题"和"必须保护的留白"。

2. **把模糊判断变为可执行的诊断**："这章不好" → "身体感不足/动作密度不够/解释过多/因果中心度低/回溯权重弱"。修订不再靠感觉，而可以定向到具体维度。

3. **不让分数说谎**：81.0 分不是"小说好"的证据，而是"工程基线可信"的证据。FinalAuditPassed=true 说明没有 reader-visible 的问题，不是说明文学价值高。交付口径的一致性比分数高更重要。

4. **显式标注能力边界**：v1.0 Method Validation 不是为了自夸，而是为了回答"哪些能力是按《中药味》调出来的，换一本书需要换什么"。这个边界标注本身就是有价值的工程产出。

### 为什么不是"为了复杂而复杂"

每一层都有明确的上游问题：

- Residual 不清 → 后续所有诊断都不可信（v0.5.4）
- 内部自洽 ≠ 读者感受 → 需要外部效果桥（v0.7）
- 黑盒 gap → 需要可执行分解（v0.8）
- 单章诊断 → 需要整书链分析（v0.9）
- 方法边界模糊 → 需要显式分类（v1.0）

没有一层是"为了复杂而复杂"。每一层都是在回答上一阶段暴露出的"为什么还不够"。

---

## 8. 下一阶段建议

### 不直接展开新开发

**最值得做的不是加新诊断层。而是做以下两件事之一：**

### 选项 A：第二题材验证（推荐）

> 估计工作量：约 5 天

选择一部跨题材中文小说（仙侠或悬疑），实际验证 v1.0 识别的 6 项 domain-general 能力：

- residual_classification 可以直接复用
- reader_hit_gap 需要重建 beatTypeWeight
- embodiment_dimension_framework 需要替换 marker 词表 + 校准阈值
- chain_gap_detection 可以直接复用
- 最大瓶颈：没有 "marker lexicon extractor" 来自动提取新小说的 marker 词表

如果做，产出的不仅是一部新小说的基线，而是一份 "跨题材校准工具" 的需求文档——这比任何新的诊断层都更有价值。

### 选项 B：对外总结/汇报材料

当前文档体系完整但仍偏工程。如有需要，可以产出一份面向读者的版本，回答：
- 这套系统到底对写小说有什么用？
- 它产生了什么结果？
- 它和直接用 Claude/DeepSeek 写一章有什么不同？

---

## 附录 A：基线数据快照（v0.5.4 Phase 3 完成后）

### 核心指标

| 指标 | 值 |
|---|---|
| Overall Score（9 维权重和=1.0） | 81.0/100 |
| Total Words | 164,892 / 176,000（93.7%） |
| Validator Pass Rate | 64.5% |
| Closure Score Avg | 66.2% |
| Final Audit Passed | true |
| prose_unresolved | 0 |
| intentional_choice | 0（in-gap; 2 annotated） |
| bookkeeping_unclosed | 0（in-gap） |
| P5 Revision Tasks | 1（echo_structure soft debt） |
| Soft Gate Status | warn |
| Release Stage | rough_draft |
| Readiness Score | 74.4/100 |

### 章节分布

```
强（≥80）: 13 章
良（75-80）: 8 章
中（70-75）: 4 章
弱（<70）: 0 章
```

### P5 审美风险

| 风险组 | 状态 |
|---|---|
| silence | 空 |
| object | 空 |
| motif | 空 |
| correct_but_flat | 空 |
| echo | 1 条 P2 soft debt |
| soft_risk_level | low |

---

## 附录 B：版本间依赖关系

```
v0.5.4（收账 → 可信基线）
  ↓ 可信基线为前提
v0.7（读者命中 → 外部效果桥）
  ↓ hit-gap 为公共排序键
v0.8（语言体感 → 可执行分解）
  ↓ 单章诊断 → 需要整书
v0.9（命运链 → 整书结构）
  ↓ 都是《中药味》数据 → 需要边界
v1.0（方法验证 → 复用边界）
```

这个依赖链说明：如果跳过 v0.5.4，后续所有诊断都会因为"计数口径不一致"而不可信。如果跳过 v0.7，v0.8 的弱章排序就没有优先键。这不是随机序列，而是工程上必须遵循的递进。

---

*文档结束：`v0.5.4 → v1.0` 阶段总结，2026-05-27。*
