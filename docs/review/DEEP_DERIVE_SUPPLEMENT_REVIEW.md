# 补充架构评估 — 子 Agent 深度推理域（CC 分析师版）

> 评估日期：2026-05-21
> 来源：CC 分析师基于子 agent 深度推理文档评估
> 原文：`~/.claude/projects/.../memory/deep-derive-*.md`

---

## Q1: 哪个域影响最大？为什么？

**双向关系感知（Bidirectional Relationship）影响最大。**

文档明确指出"小说的整个戏剧机制由 misperception cascades 驱动"，它不是边缘案例而是"情节引擎（IS the plot engine）"，缺少它则系统生成文本时"对其自身戏剧机制在结构上是盲的（structurally blind to its own dramatic mechanism）。"

## Q2: 各域修复工程量

| 域 | 工程量 | 依据 |
|---|--------|------|
| Reader Knowledge Curve | **中** | 新增 1 个数据结构 + 1 个追踪器 + 集成到 final_audit，单一实体（读者）范围可控 |
| Bidirectional Relationship | **重** | 新增 MetaBelief + CharacterPair 两个结构体、YAML seeding、质量门 validator、BidirectionalAffectionScoring、prompt injection，横跨数据层→验证层→注入层 |
| Somatic Marker | **中** | 新增 SomaticMarker 结构体 + per-character per-marker 追踪 + consistencyValidator + prompt injection，主要是叠加性字段，不改变核心架构 |

## Q3: 实施顺序？能否合并？

**顺序：Relationship 先行 → Reader Knowledge + Somatic Marker 并行跟进。**

三个域数据模型独立，不可直接合并为一个 sprint；但 Reader Knowledge 可消费 Relationship 的 metaBelief 数据（读者"知道"角色间的互相误解），Somatic Marker 可成为 Reader Knowledge 表面叙事层的输入，因此后两者在最终审计阶段有汇合点，可安排在同一迭代并行开发。

## Q4: 与现有缺口 #6 #8 有无交集？

**有显著交集。**

三者都直接投喂 `final_audit` 的质量门体系，与缺口 #3（全量回检）高度重叠——Relationship 提供 metaBeliefValidator、Reader Knowledge 提供 dramatic irony scoring、Somatic Marker 提供 sensory consistency validator。

与缺口 #8（角色一致性/深度建模）的交集主要体现在 Relationship 域（角色间感知建模加深了角色刻画维度），以及 Somatic Marker 域（将角色状态从抽象事实下钻到具身感官层面）。

## Q5: 是否建议下个迭代开始实施？

**建议启动，但分阶段。**

下个迭代先落地 **Relationship 域**（结构性缺陷，非锦上添花）。Reader Knowledge 和 Somatic Marker 可在同一迭代后期或下下个迭代跟进。

三个域一次性全做工程量过重（Relationship 本身已是"重"量级），且后两者依赖 Relationship 的 metaBelief 基础设施就位后才能发挥最大价值。
