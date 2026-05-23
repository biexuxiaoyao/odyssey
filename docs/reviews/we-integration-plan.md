# World Engine × Odyssey 集成计划

> ⚠️ **此文档已过时（2026-05-22）**
> 请以 `~/Projects/TODO.md` 为当前进度追踪依据。
> WE-01 ~ WE-20、OD-00 ~ OD-04、XX-01 ~ XX-02 均已实现。
> 当前仅剩 P3 项：WE-21 ~ WE-24（干预模板、审计工具、健康监控、自愈建议）。
> — 最后更新: 2026-05-21（已归档）

---

> **生成日期**: 2026-05-21  
> **方法论**: 跨项目贪心三层分析法 — 将世界引擎 FEATURES.md 的 26 项功能纳入 Odyssey 视角  
> **状态**: 初版，待评审

---

## 项目架构

```
Odyssey (Go) — 编排层
  └── examples/plugins/novel/
        ├── plugin.go                     ← 主编排：WiredUp(), buildValidators(), enterChapterHook
        ├── world_engine.go               ← Go→Python 桥接（1616 行）
        │     ├── runNPCTimelineCLI()     ← calls npc_timeline_cli.py
        │     ├── commitEvents()           ← calls commit_events.py
        │     ├── queryWorldStateSnapshot() ← calls world_snapshot.py
        │     ├── queryForbiddenFacts()    ← calls epistemic CLI
        │     ├── epistemicValidator       ← quality.Validator 接口
        │     └── configureWorldEngineCommand()
        ├── quality_gates.go              ← 19 个 validators
        │     ├── chapterValidator, structuralComplianceValidator
        │     ├── characterConsistencyValidator, continuityValidator
        │     ├── epistemicValidator (WE 依赖)
        │     └── causalChainValidator (WE 依赖) ← calls causal_check.py
        └── llm.go / prompt.go            ← LLM 接口
                │
                ▼ (uv run python script.py)
World Engine (Python) — 模拟层
  ├── src/world_engine/
  │     ├── epistemic.py                  ← EpistemicModel
  │     ├── causal_graph.py               ← CausalGraph
  │     ├── commit.py                     ← EventCommitService
  │     ├── storage.py                    ← EventLogRepository
  │     └── ...
  ├── scripts/
  │     ├── npc_timeline_cli.py           ← NPCTimeline CLI
  │     ├── causal_check.py               ← 因果链验证 CLI
  │     ├── world_snapshot.py             ← 世界状态快照 CLI
  │     └── init_zhongyaowei.py           ← 世界初始化
  └── fixtures/zhongyaowei/              ← 故事数据
```

**桥接协议**: JSON stdout + exit code，通过 `exec.CommandContext` 调用  
**桥接开销**: 每次调用 ~0.5s 启动（`uv run python`）  
**条件激活**: `worldEngineDB != ""` 时才注册 WE 依赖的 validators

---

## 综合优先级 TOP 10（跨项目贪心排序）

> 排序公式：**跨项目贪心收益 = 原始贪心收益 × 跨项目系数**  
> 跨项目系数：🔵 纯 Python = 1.0 | 🟢 纯 Go = 0.9 | 🟡 双项目 = 0.6

| 排名 | 编号 | 功能 | 侧 | 原始收益 | 调整收益 | 原阶段 | 行数 |
|:----:|:----:|------|:--:|:--------:|:--------:|:------:|:----:|
| 1 | F-001 | EpistemicModel 增量 update | 🔵 | 9.5 | **9.50** | P0 | ~15 |
| 2 | F-010 | EpistemicModel 持久化 Checkpoint | 🔵 | 9.0 | **9.00** | P1 | ~150 |
| 3 | F-002 | idempotency_key 冲突仲裁 | 🔵 | 8.5 | **8.50** | P0 | ~20 |
| 4 | F-008 | 自动因果推断引擎 | 🔵 | 8.5 | **8.50** | P1 | ~120 |
| 5 | F-003 | causal_graph 回路检测 | 🔵 | 8.0 | **8.00** | P0 | ~25 |
| 6 | F-005 | Zone 空间感知认知过滤 | 🔵 | 8.0 | **8.00** | P0 | ~80 |
| 7 | F-004 | 幂等+冲突自动仲裁完整实现 | 🔵 | 7.5 | **7.50** | P0 | ~400 |
| 8 | F-011 | misbelieves 状态激活 | 🔵 | 7.5 | **7.50** | P1 | ~50 |
| 9 | F-021 | NPC 生命周期 | 🔵 | 7.0 | **7.00** | P2 | ~200 |
| 10 | F-006 | NPCTimeline daily_routines slot 健壮化 | 🔵 | 7.0 | **7.00** | P0 | ~30 |

> **关键发现**: TOP 10 全部为 🔵 纯 Python 侧工作。双项目功能（🟡 F-007/F-016/F-017/F-022/F-026）因跨项目系数 0.6 调整后排名靠后，但其中 F-016（RealLLM render, 调整后 4.20）和 F-007（超时配置, 调整后 4.20）因其快速修复性质仍应优先处理。

---

## P0：保活（7 项）

> 目标：修复致命缺陷，确保引擎在真实世界管线中不会崩溃或产生静默错误。

### 🔵 纯 Python（5 项）

---

#### F-001: EpistemicModel 增量 update（性能抢救）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无（纯 WE 内部优化）
- **贪心收益**: 9.5/10（跨项目调整: 9.50）
- **类型**: 🔧 性能优化
- **现状**: `EpistemicModel.update()` 每次调用从 EventLog 拉取**所有**事件全量重建，无 `tick_from` 参数。25 章 × ~12 新事件 → O(n²) 性能退化。
- **验收标准**:
  - [ ] `EpistemicModel.update()` 增加 `tick_from: Optional[int]` 参数
  - [ ] 增量模式下仅拉取 `tick_from` 之后的事件
  - [ ] 全量模式（无 `tick_from`）行为不变，向后兼容
  - [ ] 性能测试：1000 事件 world 增量 update < 5ms（当前 ~50ms+）
- **工程量**: ~15 行（`epistemic.py` L82–86）
- **依赖**: 无
- **WE 文件**: `src/world_engine/epistemic.py`
- **状态**: [ ] 待实现

---

#### F-002: idempotency_key 冲突仲裁（静默数据丢失修复）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无（纯 WE 内部优化）。但 F-007 的 `--timeout` 若导致超时重试，此功能确保重试安全。
- **贪心收益**: 8.5/10（跨项目调整: 8.50）
- **类型**: 🐛 Bug 修复
- **现状**: 重复 idempotency_key → `sqlite3.IntegrityError` 被捕获 → 返回 `duplicate` 状态。但**不校验 payload 是否一致**。LLM 重试生成了不同 payload 的同 key 事件时，后者被静默丢弃。
- **验收标准**:
  - [ ] `detect_conflict()`: 同 key 不同 payload → 返回 `conflict` 状态而非 `duplicate`
  - [ ] `CommitResult.status` 增加 `conflict` 枚举值
  - [ ] CLI 输出明确显示冲突事件及其 payload hash 差异
- **工程量**: ~20 行（`commit.py` L115–124）
- **依赖**: 无
- **WE 文件**: `src/world_engine/commit.py`
- **状态**: [ ] 待实现

---

#### F-003: causal_graph 回路检测（无声错误修复）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 间接 — Odyssey `causalChainValidator` (`quality_gates.go:1968`) 调用 `causal_check.py` 进行因果链验证。回路检测的数据来自 WE 侧 `CausalGraph`，Go 侧无需代码变更。
- **贪心收益**: 8.0/10（跨项目调整: 8.00）
- **类型**: 🐛 Bug 修复
- **现状**: `CausalGraph` 不验证 DAG 无环。因果链出现循环仅靠 visited set 防无限循环，**但不报错**。
- **验收标准**:
  - [ ] `detect_cycles()` → 返回循环路径列表 `List[List[str]]`
  - [ ] `validate_causal_closure()` 输出包含 cycle 检测结果
  - [ ] CLI `causal check` 报告循环路径
  - [ ] 拓扑排序或 DFS 实现，与现有 BFS 兼容
- **工程量**: ~25 行（`causal_graph.py` ~L108）
- **依赖**: 无
- **WE 文件**: `src/world_engine/causal_graph.py`
- **状态**: [ ] 待实现

---

#### F-004: 幂等+冲突自动仲裁完整实现

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。但 Odyssey 的 `commitEvents()` (`world_engine.go:1077`) 是调用方，仲裁完成后可返回更丰富的状态信息。
- **贪心收益**: 7.5/10（跨项目调整: 7.50）
- **类型**: 🆕 新功能
- **现状**: 幂等碰撞只返回 `duplicate`。缺少位置互斥仲裁、状态优先级仲裁、并行 tick 执行协调。
- **验收标准**:
  - [ ] 位置互斥仲裁：同一 tick 内角色不能有两个不同位置事件
  - [ ] 状态优先级仲裁：后到 vs 前到可配置策略（覆盖/保留/合并）
  - [ ] `CommitResult.status` 增加 `conflict`、`merged` 枚举
  - [ ] 并行 tick 模式限制并行度到「同一 NPC 内串行」
  - [ ] CLI `--parallel N` 支持并保证因果安全性
- **工程量**: ~400 行（1-2 新文件 + 修改 4-5 文件）
- **依赖**: F-002（冲突仲裁的基础 payload 校验）
- **WE 文件**: `src/world_engine/commit.py` + 新仲裁文件
- **状态**: [ ] 待实现

---

#### F-005: Zone 空间感知认知过滤

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。Zone 数据已在 DB schema 中（`CanonicalEvent.zone_at_commit`），只需 WE 侧启用。
- **贪心收益**: 8.0/10（跨项目调整: 8.00）
- **类型**: 🐛 Bug 修复
- **现状**: `CanonicalEvent.zone_at_commit` 字段已定义、DB 有列、序列化已支持 — 但 `EpistemicModel._process_event()` 完全忽略 zone。
- **验收标准**:
  - [ ] `EpistemicModel._process_event()` 增加 `visible_to_zone` 过滤
  - [ ] Zone 同区/相邻区/远处 三级可见性约束
  - [ ] 暴露渠道增加 zone 限制
  - [ ] Zone 配置文件格式定义（`zones.yaml`）
  - [ ] 向后兼容：无 zone 字段的事件默认对所有角色可见
- **工程量**: ~80 行
- **依赖**: 无
- **WE 文件**: `src/world_engine/epistemic.py`
- **状态**: [ ] 待实现

---

#### F-006: NPCTimeline daily_routines slot 健壮化

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。但 Odyssey 的 `generatePreChapterUnderwater()` 调用 `runNPCTimelineCLI()` 依赖此功能输出正确的数据。
- **贪心收益**: 7.0/10（跨项目调整: 7.00）
- **类型**: 🐛 Bug 修复
- **现状**: `CharacterProfile.daily_slot()` 同时处理 `dict` 和 `list` 格式，YAML 格式变更导致无声失败。
- **验收标准**:
  - [ ] 固定 `dict` 格式（拒绝 `list` 格式）
  - [ ] 类型验证 + Schema 校验
  - [ ] 格式错误时抛出明确异常
- **工程量**: ~30 行（`npc_timeline.py` L118–129）
- **依赖**: 无
- **WE 文件**: `src/world_engine/npc_timeline.py`
- **状态**: [ ] 待实现

---

### 🟡 双项目（1 项）

---

#### F-007: Go→Python 管道超时配置

- **侧**: 🟡 双项目
- **贪心收益**: 7.0/10（跨项目调整: 4.20）
- **类型**: 🐛 Bug 修复
- **现状**: `exec.CommandContext` 使用默认超时，Go 侧未暴露 `--timeout`。当 Python 脚本执行超过 60s，Go 侧 ctx 超时导致难以调试的失败。
- **衔接点**:
  - **Go 侧修改**: `examples/plugins/novel/world_engine.go`
    - `configureWorldEngineCommand()` (L462) — 增加 `--timeout` 参数传递
    - `runNPCTimelineCLI()` (L205) — 超时从 config 读取
    - `causalChainValidator.Validate()` — 超时可配置
    - `queryWorldStateSnapshot()` — 同
  - **Python 侧修改**: 各 CLI 脚本入口增加 `--timeout` 参数解析
  - **协议**: `exec.CommandContext` 的 `context.WithTimeout` 传到所有 WE 调用
- **验收标准**:
  - [ ] Go 侧 `world_engine.go` 增加 `--timeout` flag
  - [ ] 超时可配置传递给 `exec.CommandContext`
  - [ ] 超时失败时输出清晰的错误信息（含 Python 侧 partial output）
- **工程量**: ~10 行（`world_engine.go` L210–215 区域）
- **依赖**: 无
- **状态**: [ ] 待实现

---

## P1：自洽（8 项）

> 目标：确保叙事因果链完整、角色认知一致、记忆系统可用。

### 🔵 纯 Python（8 项）

---

#### F-008: 自动因果推断引擎

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。但推断结果可提升 Odyssey `causalChainValidator` 的检查质量（当前因果链覆盖率 ~40%）。
- **贪心收益**: 8.5/10（跨项目调整: 8.50）
- **类型**: 🆕 新功能
- **现状**: 所有 `causal_links` 硬编码。`CausalGraph` 只做检验不做推断。代码基础 50% 已存在。
- **验收标准**:
  - [ ] 基于事件时序聚类（时间窗 ±N tick）
  - [ ] 基于角色交集推断
  - [ ] 基于空间交集推断（需 F-005 Zone）
  - [ ] 因果强度评分 0~1 输出
  - [ ] 推断结果不修改已提交事件（append-only）
  - [ ] `use_auto_inference` flag 控制
- **工程量**: 1 新文件 + ~120 行
- **依赖**: F-005（Zone，非严格但大幅提升精度）/ F-001（增量 update 提升推演效率）
- **WE 文件**: `src/world_engine/causal_inference.py`（新文件）
- **状态**: [ ] 待实现

---

#### F-009: 因果强度 (0–1) 权重集成

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 间接 — `causalChainValidator` 的评分可升级为加权评分。
- **贪心收益**: 7.0/10（跨项目调整: 7.00）
- **类型**: 🔧 扩展
- **现状**: `CanonicalEvent.confidence` 字段存在但不被 `CausalGraph` 使用。边是二值的。
- **验收标准**:
  - [ ] `CausalGraph` 边支持 `weight: float`
  - [ ] `trace_causal_chain()` 返回加权路径
  - [ ] `causal_check.py` 评分集成权重
  - [ ] 自动推断引擎输出强度作为边权重
- **工程量**: ~80 行
- **依赖**: F-008（自动推断提供权重来源）
- **WE 文件**: `src/world_engine/causal_graph.py`, `scripts/causal_check.py`
- **状态**: [ ] 待实现

---

#### F-010: EpistemicModel 持久化 Checkpoint

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。但 Odyssey `queryWorldStateSnapshot()` 可未来利用 checkpoint 加速查询。
- **贪心收益**: 9.0/10（跨项目调整: 9.00）
- **类型**: 🆕 新功能
- **现状**: `EpistemicModel` 无 `save()`/`load()`。跨重启/跨进程共享认知状态不可能。
- **验收标准**:
  - [ ] `storage.py` 新增 `epistemic_checkpoint` 表
  - [ ] `EpistemicModel.save(world_id, tick)` 序列化 checkpoint
  - [ ] `EpistemicModel.load(world_id, tick)` 从 checkpoint 恢复
  - [ ] 增量 `update_from(tick_from)` 从 checkpoint 开始
  - [ ] checkpoint 版本号 + 哈希校验
- **工程量**: 1 新文件 + ~150 行
- **依赖**: F-001（增量 update 让 checkpoint 恢复有意义）
- **WE 文件**: `src/world_engine/storage.py`（新 checkpoint 表 + 方法）
- **状态**: [ ] 待实现

---

#### F-011: misbelieves 状态激活（错误信念系统）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。但未来 Odyssey 的叙事节奏选择可考虑 misbelieves 作为戏剧反讽信号。
- **贪心收益**: 7.5/10（跨项目调整: 7.50）
- **类型**: 🐛 Bug 修复
- **现状**: `KnowledgeState.stance` 支持 4 种状态（`knows/suspects/unaware/misbelieves`）但 `_apply_exposure()` 中没有任何代码写 `misbelieves` — **Dead Code**。
- **验收标准**:
  - [ ] `_conflict_resolution()` 检查竞争性暴露来源
  - [ ] 矛盾信息 → 生成 `misbelieves` + 记录信息来源
  - [ ] `get_disclosed_facts()` 和 `get_forbidden_facts()` 处理 `misbelieves`
  - [ ] CLI `epistemic status` 展示 misbelieves
- **工程量**: ~50 行
- **依赖**: F-008（自动推断为错误信念提供依据，非严格）
- **WE 文件**: `src/world_engine/epistemic.py`
- **状态**: [ ] 待实现

---

#### F-012: 自动暴露渠道（空间/隐私/对话规则）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。但暴露推断结果可通过 `world_snapshot.py` 传递给 Odyssey。
- **贪心收益**: 7.0/10（跨项目调整: 7.00）
- **类型**: 🆕 新功能
- **现状**: 暴露推断依赖手动 `visible_to` 声明。缺少空间区域模型、对话上下文推理、自动 exposure 推断。
- **验收标准**:
  - [ ] 空间区域模型：位置/容器/场景三层次
  - [ ] 隐私计算规则：密闭空间 → 外界不可见
  - [ ] 对话上下文推理：多人同 zone → 共享对话可见性
  - [ ] 自动暴露推断引擎替代手写 `visible_to`
  - [ ] 严格遵守 sensitivity 传播顺序
- **工程量**: ~800 行（3-5 新文件 + 2-3 修改）
- **依赖**: F-005 (Zone) / F-008（因果图提供传播路径推断依据）
- **WE 文件**: 多个新文件
- **状态**: [ ] 待实现

---

#### F-013: 角色记忆存储 + 衰减算法（记忆子系统 Part 1）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。记忆数据未来可注入 LLM prompt。
- **贪心收益**: 6.0/10（跨项目调整: 6.00）
- **类型**: 🆕 新功能
- **现状**: 从零构建。`npc_timeline.py` 有 `memory_update` 事件类型但无记忆衰减/归档逻辑。
- **验收标准**:
  - [ ] 角色记忆存储（新数据表/数据结构）
  - [ ] 情绪权重分配算法
  - [ ] 时间衰减函数
  - [ ] 记忆归档：权重低于阈值 → 归档为"模糊记忆"
  - [ ] CLI `memory list <character>`
- **工程量**: ~1200 行（3-4 新文件 + 3-4 修改）
- **依赖**: F-010 (EpistemicModel checkpoint) / F-012 (自动暴露渠道)
- **WE 文件**: 多个新文件
- **状态**: [ ] 待实现

---

#### F-014: 闪回触发 + 记忆重构（记忆子系统 Part 2）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。闪回事件可被 Odyssey 作为特殊事件类型消费。
- **贪心收益**: 5.5/10（跨项目调整: 5.50）
- **类型**: 🆕 新功能
- **现状**: 记忆子系统 Part 2。场景匹配（触景生情）和记忆重构能力。
- **验收标准**:
  - [ ] 场景匹配引擎
  - [ ] 触发条件概率计算
  - [ ] 闪回事件生成
  - [ ] 记忆重构：情绪影响提取细节
  - [ ] CLI `memory flashbacks <character>`
- **工程量**: ~1000 行（3-4 新文件 + 2-3 修改）
- **依赖**: F-013 (记忆存储+衰减) / F-009 (因果强度)
- **WE 文件**: 多个新文件
- **状态**: [ ] 待实现

---

#### F-015: 快照 + 增量重放引擎

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 紧密相关。Odyssey `queryWorldStateSnapshot()` (`world_engine.go:1334`) 调用 `world_snapshot.py`。此功能改进后，快照查询更快、更可靠。
- **贪心收益**: 6.5/10（跨项目调整: 6.50）
- **类型**: 🆕 新功能
- **现状**: 代码基础 ~20%。`world_snapshot.py` 已构建只读快照，`cli.py` 有 `replay` 命令骨架。缺少完整序列化、增量重放引擎、自动快照调度、Merkle 哈希校验。
- **验收标准**:
  - [ ] `WorldSnapshot` 完整 `serialize()`/`deserialize()`
  - [ ] 增量重放引擎：`replay(world_id, from_tick, to_tick)`
  - [ ] 每 10 tick 自动快照（可配置）
  - [ ] Merkle 哈希链
  - [ ] CLI `replay --verify`
- **工程量**: ~1000 行（3-4 新文件 + 4-5 修改）
- **依赖**: F-004（幂等保证 — 重放不产生重复事件）
- **WE 文件**: `scripts/world_snapshot.py` + 新重放引擎
- **状态**: [ ] 待实现

---

## P2：可用（11 项）

> 目标：创作者工具、监控、生命周期管理。

### 🔵 纯 Python（7 项）

---

#### F-018: 干预模板 + 目标漂移提醒

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。干预事件可被 Odyssey 作为 `source=intervention` 事件提交。
- **贪心收益**: 4.5/10（跨项目调整: 4.50）
- **类型**: 🆕 新功能
- **现状**: 四种干预模板从零构建。目标漂移缺少可计算定义。
- **验收标准**:
  - [ ] 4 种干预模板引擎 + DSL 定义
  - [ ] `commit.py` 接受干预来源事件
  - [ ] 目标漂移可计算定义
  - [ ] CLI `intervention apply <type>` + `intervention list`
  - [ ] 目标漂移报告 `inspect drift <chapter>`
- **工程量**: ~900 行（3-4 新文件 + 2-3 修改）
- **依赖**: F-008 + F-010 + F-012
- **状态**: [ ] 待实现

---

#### F-019: 事件粒度自动分类（审计模式）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。纯审计工具，不进入生成管线。
- **贪心收益**: 5.0/10（跨项目调整: 5.00）
- **类型**: 🆕 新功能
- **现状**: `VALID_EVENT_TYPES` 有 9 种类型。缺少从水面文本自动分类事件粒度的审计能力。
- **验收标准**:
  - [ ] 审计模式分类器
  - [ ] 输出：未覆盖文本片段 → 建议补充事件
  - [ ] CLI `audit granulate <text> <world_id>`
  - [ ] 明确标记为审计工具
  - [ ] 设计原则合规检查
- **工程量**: ~600 行（3-4 新文件 + 2-3 修改）
- **依赖**: 无
- **状态**: [!] 阻塞中（设计原则冲突已解决）

---

#### F-020: event_log 查询暴露 idempotency 验证 CLI

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。CLI 工具，供调试使用。
- **贪心收益**: 6.0/10（跨项目调整: 6.00）
- **类型**: 🆕 新功能
- **现状**: `find_by_idempotency_key()` 存在但 CLI 未暴露。
- **验收标准**:
  - [ ] CLI `world-engine inspect idempotency <key>`
  - [ ] 输出：事件 ID、状态、payload hash
  - [ ] JSON 和 text 双输出
- **工程量**: ~40 行
- **依赖**: F-002（提供 `conflict` 状态）
- **WE 文件**: `cli.py` inspect_app
- **状态**: [ ] 待实现

---

#### F-021: NPC 生命周期（种子→生长→衰减→回收）

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。但 NPC 状态变化可通过 `world_snapshot.py` 传递给 Odyssey。
- **贪心收益**: 7.0/10（跨项目调整: 7.00）
- **类型**: 🆕 新功能
- **现状**: 所有角色从 `character_profiles.yaml` 静态加载 — 不生不死不成长。
- **验收标准**:
  - [ ] `npc_lifecycle.py` 定义 4 阶段
  - [ ] 核心信念演变规则
  - [ ] 角色退出后不生成新事件但保留历史
  - [ ] 角色信条版本历史
  - [ ] CLI `lifecycle status <character>`
- **工程量**: ~200 行（1-2 新文件）
- **依赖**: F-013（记忆为信念演变提供情绪累积数据）
- **WE 文件**: `src/world_engine/npc_lifecycle.py`（新文件）
- **状态**: [ ] 待实现

---

#### F-023: 自愈建议 + 完整审计

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无直接衔接。审计报告可未来集成到 Odyssey console。
- **贪心收益**: 3.5/10（跨项目调整: 3.50）
- **类型**: 🆕 新功能
- **现状**: 健康监控的深化。生成自愈建议。覆盖已知 gap「No full-audit」。
- **验收标准**:
  - [ ] 自愈建议生成器
  - [ ] 完整审计报告：因果完备性+认知一致性+记忆一致性+KeyDetails 覆盖
  - [ ] 审计输出标准化（Markdown + JSON）
  - [ ] 已知 gap「No full-audit」正式关闭
- **工程量**: ~800 行（2-3 新文件 + 2-3 修改）
- **依赖**: F-022（健康监控提供预警数据）
- **状态**: [ ] 待实现

---

#### F-024: 修复 APILLM 层透明重试（已完成）

- **侧**: 🔵 World Engine (Python) + **新增 APILLM (Go)**
- **Odyssey 衔接点**: ✅ 已修复 — 在 `APILLM.Generate()` 层实现透明重试，所有调用方自动受益
- **贪心收益**: 5.5/10（跨项目调整: 5.50）
- **类型**: 🐛 Bug 修复
- **现状**: `APILLM.Generate()` 无重试逻辑。修复方案：提取 `doGenerate()` + `Generate()` 包装重试（最多 2 次 + 指数退避 + context 感知）。
- **改动文件**: `examples/plugins/novel/llm_api.go` — +32/-2
- **验收标准**:
  - [x] `go vet` 通过
  - [x] 所有 mock 测试通过
  - [ ] 真实 API 测试通过
- **依赖**: 无
- **状态**: [x] 已完成 — 2026-05-21

---

#### F-025: 修复 Duplicate causal checking

- **侧**: 🔵 World Engine (Python)
- **Odyssey 衔接点**: 无。但 `causalChainValidator` 间接受益。
- **贪心收益**: 5.0/10（跨项目调整: 5.00）
- **类型**: 🔧 性能优化
- **现状**: 因果检查可能对同一事件对执行重复验证。缺少去重缓存。
- **验收标准**:
  - [ ] `(cause_id, effect_id)` 对上缓存已检查结果
  - [ ] CLI `causal check --dedup`
  - [ ] 性能提升 30%+
- **工程量**: ~40 行
- **依赖**: 无
- **WE 文件**: `scripts/causal_check.py`
- **状态**: [ ] 待实现

---

### 🟡 双项目（4 项）

---

#### F-016: RealLLMProvider render 生成

- **侧**: 🟡 双项目
- **贪心收益**: 7.0/10（跨项目调整: 4.20）
- **类型**: 🆕 新功能
- **现状**: `RealLLMProvider` 只实现了 `generate_npc_decision()` — 没有 `generate_render()`。P0-L 模式下 render 仍使用 `StubLLMProvider/MockLLM`。
- **衔接点**:
  - **Python 侧**: `src/world_engine/llm_real.py` ~L70
    - 新增 `generate_render(tick, events, context)` 方法
    - RENDER_SYSTEM_PROMPT 设计
    - LLM 输出解析为结构化章节文本
  - **Go 侧**: `examples/plugins/novel/plugin.go` + `examples/plugins/novel/llm.go`
    - `Config.LLM` 字段当前使用 `MockLLM`/`FileLLM`
    - 需支持 `APILLM` 作为 render 管线 LLM
    - 在 `enterChapterHook` 或 `executeEnhanced` 中切换 LLM 策略
    - ⚠️ 需要评估：当前 `generateChapterWithRetry()` 使用的是 `p.llm` — 需判断是否统一 LLM 还是双 LLM（推演用 RealLLM, render 用 APILLM）
  - **协议**: Python 输出 JSON 结构化文本，Go 侧接收后直接使用
- **验收标准**:
  - [ ] `RealLLMProvider.generate_render()` 方法实现
  - [ ] RENDER_SYSTEM_PROMPT 设计
  - [ ] LLM 输出解析为结构化章节文本
  - [ ] 与现有 `NovelRenderer.render()` 管线集成
  - [ ] P0-L 测试覆盖真实 LLM render 管线
- **工程量**: ~80 行（Python）+ Odyssey 架构评审
- **依赖**: 无
- **状态**: [ ] 待实现  
  ⚠️ **需要 Odyssey 架构评审** — LLM 管线重构涉及 plugin.go 执行路径

---

#### F-017: 叙事节奏自动选择

- **侧**: 🟡 双项目
- **贪心收益**: 5.0/10（跨项目调整: 3.00）
- **类型**: 🆕 新功能
- **现状**: Go 侧 quality gates 有章节结构检查（`structuralComplianceValidator`）。Python 侧有戏剧反讽峰值量化。但缺少紧张度评分模型、冷点检测算法。
- **衔接点**:
  - **Python 侧**: `AutoBeatRenderer` 或 `render --auto-beat` 模式
    - 紧张度/舒缓度/高潮评分模型
    - 冷点检测算法
    - 高因果压力片段优先选择
  - **Go 侧**: `examples/plugins/novel/plugin.go`
    - 可能需要在 Config 中增加 `AutoBeat` flag
    - `render` 命令参数扩展（`tick_from`/`tick_to`/`focus_on` 兼容性）
  - **协议**: Go 传递参数给 Python render 命令
- **验收标准**:
  - [ ] 紧张度/舒缓度/高潮评分模型
  - [ ] 冷点检测算法
  - [ ] `AutoBeatRenderer` 或 `render --auto-beat` 模式
  - [ ] 高因果压力片段优先被选择
  - [ ] 结构节点(KeyDetails)不可跳过
- **工程量**: ~800 行（Python）+ ~50 行（Go 参数扩展）
- **依赖**: F-008 + F-009
- **状态**: [ ] 待实现

---

#### F-022: 健康监控（索引+预警）

- **侧**: 🟡 双项目
- **贪心收益**: 4.0/10（跨项目调整: 2.40）
- **类型**: 🆕 新功能
- **现状**: 从零构建。`find_unclosed_consequences()` 和 `event_log_audit.py` 做时间点审计。缺少连续监控引擎。
- **衔接点**:
  - **Python 侧**: 新监控引擎
    - 叙事停滞检测
    - 后果过载量化
    - 因果链指数级膨胀检测
    - CLI `health check` + `health watch`
  - **Go 侧**: `examples/plugins/novel/plugin.go`
    - 可考虑 "ODYSSEY hook 触发" 模式而非守护进程
    - 每章完成后触发 WE 健康检查
    - 健康检查结果可写入 Odyssey quality gate 历史
  - **协议**: Go 在每章 exitHook 调用 WE health check CLI，获取 JSON 报告
- **验收标准**:
  - [ ] 监控引擎架构设计
  - [ ] 叙事停滞检测
  - [ ] 后果过载量化
  - [ ] 因果链膨胀检测
  - [ ] CLI `health check` + `health watch`
- **工程量**: ~1200 行（Python）+ ~100 行（Go hook 集成）
- **依赖**: 所有前序阶段基础能力
- **状态**: [ ] 待实现

---

#### F-026: No pre-chapter summary injection

- **侧**: 🟡 双项目
- **贪心收益**: 4.0/10（跨项目调整: 2.40）
- **类型**: 🆕 新功能
- **现状**: 章节开始前缺少摘要注入。跨章节创作时 LLM 可能丢失上文背景。
- **衔接点**:
  - **Python 侧**: 章节摘要自动生成（基于当前世界状态 snapshot）
    - 利用 F-015 快照数据生成摘要
    - `render --inject-summary` flag
  - **Go 侧**: `examples/plugins/novel/plugin.go`
    - `chapterSummaries` 字段已存在 (L99)
    - 需在 `buildPreChapterUnderwaterPrompt()` 中注入摘要
    - 或在新 `prompt.go` 函数中作为 system prompt 部分
  - **协议**: Python 输出摘要字符串，Go 侧注入 LLM 上下文
- **验收标准**:
  - [ ] 章节摘要自动生成
  - [ ] 摘要注入 LLM 上下文
  - [ ] CLI `render --inject-summary`
- **工程量**: ~100 行（Python）+ ~30 行（Go prompt 修改）
- **依赖**: F-015（快照提供摘要基础）
- **状态**: [ ] 待实现

---

## 「差一点就完美」快速修复（跨项目版本）

> 15–80 行代码就能搞定的修复，按跨项目贪心调整后的收益排序。

| # | 项目 | 侧 | 行数 | 调整收益 | WE 位置 | Go 位置 | 解锁能力 |
|:-:|------|:--:|:----:|:--------:|---------|---------|---------|
| Q1 | EpistemicModel 增量 update | 🔵 | ~15 | **9.50** | `epistemic.py` L82-86 | — | 消除性能天花板 |
| Q2 | idempotency_key 冲突仲裁 | 🔵 | ~20 | **8.50** | `commit.py` L115-124 | — | LLM 重试安全 |
| Q4 | causal_graph 回路检测 | 🔵 | ~25 | **8.00** | `causal_graph.py` L108 | — | 因果完整性验证 |
| Q6 | NPCTimeline daily slot 健壮化 | 🔵 | ~30 | **7.00** | `npc_timeline.py` L118-129 | — | 配置错误不静默 |
| Q9 | misbelieves 状态激活 | 🔵 | ~50 | **7.50** | `epistemic.py` | — | 错误信念叙事设备 |
| Q3 | Go→Python 管道超时配置 | 🟡 | ~10 | **4.20** | 各 CLI 入口 | `world_engine.go` L210-215 | 降低集成调试成本 |
| Q8 | RealLLMProvider render 生成 | 🟡 | ~80 | **4.20** | `llm_real.py` L70+ | `plugin.go` LLM 管线 | 真实 LLM 端到端 |
| Q5 | event_log 查询 idempotency CLI | 🔵 | ~40 | **6.00** | `cli.py` | — | 调试/审计能力 |
| Q7 | causal_check 去重缓存 | 🔵 | ~40 | **5.00** | `causal_check.py` | — | 检查性能 +30% |
| Q10 | No retry 机制 | 🔵 | ~80 | **5.50** | `commit.py` | — | 管线稳定性 |

**建议执行顺序（跨项目版本）**: Q1 → Q2 → Q4 → Q6 → Q9 → Q3 → Q5 → Q7 → Q10 → Q8

> 注意：Q8 (RealLLM render) 虽然收益高但涉及 Go 侧架构评审，放在最后。Q3 (超时配置) 虽行数最少但需双项目改动，顺序适当提前。

---

## 依赖关系全景图（跨项目版本）

```
                     🔵 F-001 (增量 update) ───────────────────────────────┐
                     🔵    │                                               │
                     🔵    ├──→ F-010 (checkpoint)                        │
                     🔵    │       │                                       │
                     🔵    │       └──→ F-013 (记忆存储) ←── F-012 (暴露)  │
                     🔵    │               │                       │       │
                     🔵    │               └──→ F-014 (闪回)        │       │
                     🔵    │                       │               │       │
                     🔵 F-005 (Zone) ──────────────┼───────────────┘       │
                     🔵    │                       │                       │
                     🔵    └──→ F-008 (因果推断)    │                       │
                     🔵            │               │                       │
                     🔵            ├──→ F-009 (强度)                       │
                     🟡            ├──→ F-017 (叙事节奏) 🟡                │
                     🔵            └──→ F-018 (干预模板) ←── F-010 + F-012 │
                     
                     🔵 F-002 (冲突仲裁) ─→ F-004 (完整幂等) ─→ F-015 (快照)
                     🔵        │                      │
                     🔵        └──────────────────────┴──→ F-024 (重试)
                     
                     🔵 F-020 ← F-002
                     🟡 F-026 ← F-015 🟡
                     🟡 F-022 ← 所有前序 🟡
                     🔵 F-023 ← F-022
                     🟡 F-007 ← 无（独立）
                     🟡 F-016 ← 无（独立）
                     
                     F-019 ← 无（独立审计工具）
                     F-021 ← F-013
                     F-025 ← 无
```

**图例**: 🔵 纯 Python 依赖 | 🟡 跨项目依赖 | 🟢 纯 Go 依赖

---

## 架构硬限制

以下限制在当前架构下无法突破。两个项目的硬限制合并如下：

| 编号 | 硬限制 | 项目侧 | 影响 | 替代方案 |
|:----:|--------|:------:|------|---------|
| H-01 | SQLite 单写者瓶颈 | 🔵 WE | 并发写入 → `SQLITE_BUSY` | 使用 `PostgresEventLogStore` |
| H-02 | 无分布式事件日志 | 🔵 WE | world 不能跨机器分片 | 多实例（world_id 隔离） |
| H-03 | EpistemicModel/CausalGraph 全量重建 | 🔵 WE | 10K+ 事件性能瓶颈 | F-001 + F-010 渐进改善 |
| H-04 | 无 tick 级并行/异步 I/O | 🔵 WE | LLM 调用阻塞进程 | F-004 `--parallel` 模式 |
| H-05 | 无守护进程模式 | 🔵 WE | CLI 执行→退出 | F-022 "ODYSSEY hook 触发" |
| H-06 | 事件类型冻结集合 | 🔵 WE | 增加新类型需代码变更 | 插件系统（当前不做） |
| H-07 | 关系维度名称字符串常量 | 🔵 WE | 拼写错误静默失败 | F-006 一并做类型化 |
| **H-08** | **Go→Python 进程级桥接** | **🟡 双项目** | 每次调用 ~0.5s 启动开销 | F-007 超时配置降低调试痛苦 |
| H-09 | CausalGraph 无增量构建 | 🔵 WE | 每次重建整个 DAG | F-008 引入增量更新策略 |

---

## 已知 Gaps 覆盖情况

Odyssey 的 `version-prioritized-todo.md` 中提到的已知 gaps，在世界引擎侧如何解决：

| 已知 Gap | Odyssey 侧来源 | World Engine 侧解决方案 | 状态 |
|----------|---------------|----------------------|:----:|
| No retry (P1) | 已知 Gap | F-024: `EventCommitService` 重试装饰器（3次+指数退避） | P2 |
| No full-audit at completion (P1) | 已知 Gap | F-023: 自愈建议+完整审计报告 | P2 |
| Duplicate causal checking (P2) | 已知 Gap | F-025: `(cause_id, effect_id)` LRU 缓存 | P2 |
| No pre-chapter summary injection (P2) | 已知 Gap | F-026: 基于快照的摘要生成+LLM 上下文注入 | P2 🟡 |

---

## 执行建议

### 优先执行的快速修复（跨项目高 ROI）

1. **Q1 (F-001)** 增量 update + **Q2 (F-002)** 冲突仲裁 — 两个加起来 ~35 行，消除性能天花板和静默数据丢失
2. **Q3 (F-007)** 超时配置 — 10 行 Go 代码，降低所有集成调试成本
3. **Q4 (F-003)** 回路检测 — 25 行，升级因果验证
4. **Q9 (F-011)** misbelieves — 50 行，错误信念叙事设备上线

### 双项目协作策略

| 功能 | 建议先做侧 | 理由 | 对方配合时机 |
|------|:----------:|------|------------|
| F-007 超时配置 | 🟡 并行 | 两边独立修改，无需协调 | 同步修改即可 |
| F-016 RealLLM render | 🔵 Python 先 | Prompt 和 parsing 独立可测 | Go 侧在 Python 稳定后修改 plugin.go |
| F-017 叙事节奏 | 🔵 Python 先 | 评分模型可独立验证 | Go 侧在模型定型后加 flag |
| F-022 健康监控 | 待架构评审 | 需要确定 hook vs 守护进程模式 | ⚠️ 先评审架构 |
| F-026 摘要注入 | 🔵 Python 先 | 摘要生成可独立测试 | Go 侧在 prompt 模板中加占位符 |

### 被 FEATURES.md 标记为「推迟/不解决」的 Roadmap 事项

| Roadmap 事项 | 最终结论 |
|-------------|---------|
| W1 事件生成管线 | 重定位为审计工具 (F-019) |
| W6 记忆系统 | 确认 0% 代码基础，拆分为 F-013 + F-014 |
| No retry 机制 | P2 (F-024) |
| No full-audit | P2 (F-023) |
| Duplicate causal checking | P2 (F-025) |
| No pre-chapter summary | P2 (F-026 🟡) |

---

*文档结束 — 最后更新: 2026-05-21*
*下一更新建议：在完成任一 P0 项目后同步更新状态标记*
