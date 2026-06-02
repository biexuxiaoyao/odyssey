# Handoff Note

## Task

- task_id: 2026-05-30-materials-traceability-audit
- from: claude-code (session end)
- to: next executor (claude or human)
- date: 2026-05-30

## Current Status

- phase: all P0/P1/P2 gaps closed, Novel Domain Pack architecture review completed
- risk_level: low
- gate_status: PASS — 0 blocking findings
- git HEAD: 7517ec0 (clean, no uncommitted changes)

## What Was Completed (this session)

### Round 3–7: 物料追溯与缺口关闭

Materials traceability audit (47 份设计文档 vs 代码), 三层扫描全覆盖。
所有 P0/P1 缺口关闭：

| 缺口 | 内容 | 涉及文件 |
|------|------|----------|
| P0-1 | Auth middleware (Bearer token) | cmd/odyssey-server/main.go |
| P0-2 | Archive operation | runtime/task.go, runtime.go, events.go |
| P0-3 | Task.RetryPolicy | runtime/task.go, runtime.go, integrated_run.go |
| P1-1 | Knowledge rollback | knowledge/knowledge.go + tests |
| P1-2 | Task.CurrentCheckpointID | runtime/task.go, runtime.go, integrated_run.go |
| P1-3 | Checkpoint _=err 关键路径修复 | integrated_run.go |

### Round 3–7 新增能力

- Durable TaskContext (Task.Context 持久化 → checkpoint → restore)
- Review Authority Scoping (IsBlockedByReview 由时间戳 → artifact-hash 精确比对)
- Checkpoint Schema 扩展 (LastSequenceNo, FSMVersion, PluginID, PluginVersion, PluginContext, InvocationRefs, Checksum, CreatedBy)
- Event Schema 升级 (CausationID, CorrelationID, TraceID, ActorType, ActorID)
- RecoveryManager 集成进 IntegratedRuntime
- DLQ SuggestedActions (5 种 action type)
- 全链路集成测试 (context → checkpoint → review gate → workflow)

### P2 补完

- createTaskRequest JSON 暴露 workflowId/context 字段
- Checkpoint 全部 16 字段 json tag 补齐
- 5 个包新增测试文件 (checkpoint, events, health, metrics, scheduler)
- ArtifactWriter 接口扩展 (CreateArtifact 方法)

### Novel Domain Pack 架构修复

经第二轮 Review，发现并修复一个红线问题：

| 问题 | 修复 |
|------|------|
| Plugin 持有 `artifact.Store` 绕过 ExecutionContext | 移除 `p.artifactStore` 字段，所有 artifact 操作改走 `p.rt.CreateArtifact()` |
| `NovelRuntime` 暴露 `GetArtifactStore()` | 替换为 `CreateArtifact()`, `ListArtifactsForTask()`, `GetArtifactByID()` |
| `IntegratedRuntime` 缺少 `GetArtifactByID()` | 已新增 |
| 测试缺 mock | 新增 `testArtifactRuntime` mock |
| Plugin struct 31 字段无分组 | 添加注释标记 Persist/Transient 边界 |

提交: `7517ec0` — 5 files changed, +147/−127

## 当前项目状态

```
全仓测试: 35 包全部通过  ✅
编译: cmd/* internal/* 全部通过  ✅
物料追溯: 34/35 binding requirements (97%)
代码量: core ~19k, domain/novel ~34k
```

## Evidence Anchors

- **设计审核包**: `docs/reviews/design/2026-05-30-materials-traceability-audit/`
- **项目架构文档**: `docs/architecture/runtime-v0.1.md`
- **物料文档**: `docs/reviews/materials/` (47 files)

## 遗留缺口 (不影响 L1 门禁，设计文档标记为 v0.1 later)

| 缺口 | 说明 |
|------|------|
| Task.TenantID | 多租户隔离 L2 目标 |
| Task.Priority | 调度优先级 |
| Task.Deadline | 超时控制 |
| Knowledge rollback 完整 UI | 基础函数已实现，缺少 operator 触发路径 |
| Plugin capability declaration | SDK 功能增强 |
| second domain pack | 唯一验证过的领域是 novel，平台中立性待检验 |

## 本轮改动文件清单

```
cmd/odyssey-server/main.go           +auth middleware +archive route +recover route +JSON context
cmd/odysseyctl/main.go               +cliTaskReader scope extraction
internal/checkpoint/checkpoint.go    +json tags for all 16 fields +chain methods
internal/dlq/dlq.go                  +SuggestedAction +ActionType +chain methods
internal/dlq/dlq_test.go             NEW
internal/events/events.go            +CausationID/CorrelationID/TraceID/Actor +TaskArchived
internal/events/events_test.go       NEW
internal/health/health_test.go       NEW
internal/metrics/metrics_test.go     NEW
internal/scheduler/scheduler_test.go NEW
internal/plugins/plugins.go          +ArtifactWriter interface
internal/plugins/plugins_test.go     NEW
internal/runtime/runtime.go          +buildExecutionContext +newEvent +checksumCheckpoint
                                    +ValidateCheckpointIntegrity +ArchiveTask +RetryPolicy
                                    +DLQ suggestions +context sync-back +checksum computation
internal/runtime/integrated_recovery.go  NEW
internal/runtime/integrated_run.go    +RetryPolicy priority +PluginContext checkpoint
                                    +checkpoint _=err fix +context sync
internal/runtime/task.go             +RetryPolicy +CurrentCheckpointID +TaskStatusArchived
internal/runtime/integrated_artifact.go +GetArtifactByID
internal/runtime/integrated.go       +recoveryManager/planner
internal/runtime/integrated_review.go +RequestReview scope auto-population
internal/runtime/recovery_test.go    +IntegratedRuntime recovery tests
internal/runtime/runtime_test.go     +5 durable context tests +checksum/event chain tests
internal/domain/novel/plugin.go      -artifactStore +storeArtifact +restore/save state
internal/domain/novel/closure_tracking.go -artifactStore +storeArtifact calls
internal/domain/novel/redrive.go     -artifactStore +listArtifacts/getArtifactByID
internal/domain/novel/plugin_test.go +testArtifactRuntime mock
internal/workflow/engine.go          +scope-based IsBlockedByReview
internal/workflow/workflow.go        +ReviewScope +scope-aware IsBlockedByReview
```

## Log of All Commands

- 物料扫描: 三层 (materials→code, code quality, cross-package)
- 构建: `go build ./cmd/... ./internal/...`
- 测试: `go test ./...` (35 包全通)
- 架构验证: `docs/architecture/` 5 份文档 × 21 检查点全部对齐

## What Not To Re-read

- 不要重播 47 份物料文档的全文扫描过程
- 不要重读未成功的子结构体重构尝试 (PersistState/State split，已回退)
- 依赖 `<task-dir>/critic-report.md` 和 `gate-result.json` 获取缺口清单
- 依赖 git log 获取精确提交信息
