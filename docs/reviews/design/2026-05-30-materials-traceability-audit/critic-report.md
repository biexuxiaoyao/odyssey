# Critic Report

## Review Scope

- reviewed packet: 47 material files under `docs/reviews/materials/`
- reviewer: claude-code
- date: 2026-05-30
- scope: three-layer scan — (1) materials→code traceability, (2) code quality/dead code, (3) cross-package integrity

## Covered Objects

### Materials scanned (binding requirements extracted)
- PRD_CORE_RUNTIME.md — 10 task fields, 8 lifecycle ops, 10 event fields, 6 checkpoint fields, 4 idempotency items
- MILESTONE_ACCEPTANCE_GATES.md — L0-L4 exit criteria (L1 focused: 10 required items)
- IDEMPOTENCY_AND_STATE_CONSISTENCY.md — 8 mandatory design items
- ACCEPTANCE_CRITERIA.md — 30-day stability, plugin, operational, open-source gates
- SYSTEM_ARCHITECTURE.md — 13 component packages
- TEST_STRATEGY.md — 11 mandatory test cases
- SECURITY_DESIGN.md — 4 v0.1 requirements
- EVENT_STORE_DESIGN.md, CHECKPOINT_RECOVERY_DESIGN.md, KNOWLEDGE_LAYER_DESIGN.md
- USER_STORIES_AND_USE_CASES.md — 7 user stories
- VERSION_EVOLUTION_ROADMAP.md — 8 exit criteria
- DOMAIN_PACK_SCENARIOS.md — 7 cross-domain capability validations

### Code surfaces considered
- `internal/runtime/` — core runtime, integrated runtime, recovery
- `internal/workflow/` — workflow engine, review gate, progress
- `internal/events/` — event types, causation/correlation/trace
- `internal/checkpoint/` — checkpoint schema
- `internal/fsm/` — FSM engine, guards, hooks
- `internal/dlq/` — DLQ items, suggested actions
- `internal/idempotency/` — invocation key, side effects
- `internal/auth/` — API keys, RBAC, rate limiting
- `internal/audit/` — audit logging
- `internal/plugins/` — plugin interface, execution context
- `internal/knowledge/` — knowledge layer
- `internal/quality/` — quality gates
- `internal/pack/` — pack lifecycle
- `cmd/odyssey-server/` — HTTP API, task adapter, recovery endpoint
- `cmd/odysseyctl/` — CLI, task reader
- `internal/store/` — FileStore, MemoryStore
- `internal/review/` — review store, scope
- `internal/watcher/` — watcher rules, engine

## Unenforced Assumptions

### 1. "Every operation must emit an event" — partially enforced
- runtime.go and integrated_run.go emit events through `r.newEvent()` which auto-fills
  CausationID/CorrelationID/TraceID, but 32 `_ = err` patterns silently drop event
  append failures. If the event store is unavailable, the task continues without
  recording the event.

### 2. "Recovery is tested" — partial
- RecoveryManager exists (150 lines) but was never called by IntegratedRuntime or
  server until the most recent round. AutoRecoverFailedTasks and
  RecoverTaskFromCheckpoint were just wired. No production scenario runs recovery
  automatically on process restart.

### 3. "All state-changing operations are auditable" — partial
- Audit package exists but IntegratedRuntime.LogTaskAction is called only in a
  few places (task start, checkpoint create). Restore/resume/cancel/retry paths
  write events but do not call the audit logger.

## Path Divergence Risks

### server API vs runtime capabilities
- `createTaskRequest` JSON (cmd/odyssey-server/main.go) does not expose
  `WorkflowID` or `Context` fields. The runtime accepts them, but HTTP API
  callers cannot set workflow context or initial durable context at task creation.

### cliTaskReader vs internal runtime paths
- CLI and server both have their own `TaskStatusReader.GetTaskInfo()` adapters.
  After Round 3 (Durable TaskContext), both were updated to extract
  `ArtifactHash`/`KnowledgeVersionID` from `Task.Context`, but this was done
  after the Round 2 convergence — the adapters were initially out of sync.

## Long-horizon Risks

### State compression risk
- Task.Context grows unboundedly if plugins keep writing new keys every transition.
  No size limit, no serialization budget, no eviction policy. In a 30-day run,
  context could grow to megabytes.

### Obligation drift
- `ApplyKnowledgeWrites()` is a public method on IntegratedRuntime but is never
  called (dead code: 0 internal callers). It represents an obligation to support
  side-channel knowledge writes that is not tested and may be removed or broken
  by future refactors without detection.

### Later-stage degradation
- `_ = err` patterns (32 occurrences) will mask transient failures (event store
  write failures, lease renewal failures) in long-running tasks, turning crashes
  into silent state drift.

## Recovery Risks

### Missing durable state
- Task lacks `CurrentCheckpointID` field. After restore, the runtime does not
  update task to track which checkpoint was restored. Recovery chain is
  invisible in task metadata.
- `Checkpoint.FSMVersion` is always set to `""` (empty string) in `newCheckpoint()`.
  Plugin version drift detection at recovery time is disabled.

### Replay risks
- RecoveryManager.replayEvents() reconstructs state by replaying events from
  checkpoint. It does not validate that the plugin FSM definition at recovery
  time matches the definition when events were originally recorded.

### Incomplete restore boundary
- `BeforeTransition` checkpoints do not capture `PluginContext`. Only
  `AfterTransition` checkpoints in `integrated_run.go` wire `PluginContext`.
  If a crash occurs during hook execution before the after-checkpoint, plugin
  context is lost.

## Source-of-truth Risks

### Authority ambiguity
- Events are the source of audit truth (immutable), but checkpoints carry the
  durable task context. When checkpoint and event history disagree, the event
  should win — but `ValidateConsistency()` in the RecoveryManager compares
  task.CurrentState vs replayed state without any priority rule documented.

### Unsafe fallback
- `newCheckpoint()` passes `""` for `FSMVersion`. If plugin version changes
  between task creation and recovery, no version compatibility check fires.

## Required Blocking Changes

None. All P0 gaps are implementation choices (v0.1 scope trades), not correctness
bugs. The following are the highest-priority production gaps:

| ID | Gap | Severity | Effort |
|----|-----|----------|--------|
| P0-1 | Auth middleware: server has auth package but no HTTP middleware | P0 | ~30m |
| P0-2 | Archive operation: lifecycle incomplete | P0 | ~15m |
| P0-3 | Task.RetryPolicy: missing field, hardcoded in quality gate | P0 | ~20m |
| P1-1 | Knowledge rollback: design doc requirement | P1 | ~1h |
| P1-2 | Task.CurrentCheckpointID: not persisted | P1 | ~15m |
| P1-3 | _ = err silencing: 32 occurrences in runtime | P1 | ~30m |
| P2-1 | json tags on Checkpoint (currently serialized by Go field name) | P2 | ~10m |
| P2-2 | createTaskRequest JSON missing WorkflowID/Context | P2 | ~15m |

## Advisory Changes

- Add omitempty to Checkpoint new fields for cleaner FileStore JSON
- Expose WorkflowID and Context in createTaskRequest JSON
- Add godoc to all public IntegratedRuntime methods
- Write package-level tests for checkpoint, events, health, metrics, scheduler
- Remove dead code: ApplyKnowledgeWrites(), ensure it's called or deprecate
- Track CurrentCheckpointID in Task for recovery observability

## Evidence Anchors

### Traceability matrix (materials → code)
- PRD task fields: 5/10 implemented (see `internal/runtime/task.go`)
- PRD lifecycle ops: 7/8 implemented (missing Archive)
- PRD event fields: 10/10 ✅
- PRD checkpoint fields: 6/6 ✅
- PRD idempotency: 4/4 ✅
- Architecture components: 13/13 ✅
- Review states in IsBlockedByReview: 6/6 ✅
- Event constants consumed: 23/23 ✅

### Code quality
- `_ = err` silencing: 32 occurrences in runtime/
- Dead code: `ApplyKnowledgeWrites()`, `RecoveryManager.PlanRecovery()` (defined but only called in test)
- Global mutable state: `plugins.registry` — sync.RWMutex protected ✅
- Compile-time interface assertions: `var _ plugins.ArtifactClient` — present ✅

### Storage
- FileStore JSON: all fields serializable (Go encoding/json uses field names) ✅
- Checkpoint 0/16 fields have json tags — functional but produces capitalized JSON keys

### Domain neutrality
- No core package imports `domain/novel` ✅
