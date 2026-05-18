# Odyssey Version-Prioritized Todo Plan

Version: v0.3.3
Status: v0.3.x complete; v0.4.0 next
Last updated: 2026-05-17

## Purpose

This document reorganizes Odyssey's open work from a version-iteration view. It reconciles:

- Code review fix list: `docs/review/FIX_TASKS.md`
- Version roadmap: `docs/materials/00-governance/VERSION_EVOLUTION_ROADMAP.md`
- Platform backlog: `docs/materials/03-implementation-testing/PLATFORM_DEVELOPMENT_BACKLOG.md`
- Video orchestration request: `docs/features/video-task-orchestration.md`

The goal is to make the next planning discussion concrete: what blocks the next release, what should follow, and what should stay parked.

## Priority Rules

P0 means the release should not be called done without it.

P1 means the release is usable without it, but it is important enough to schedule in the same release train if capacity allows.

P2 means it should stay visible but should not interrupt P0/P1 work.

Deferred means the idea is valid, but it belongs to a later platform maturity stage.

## Current Baseline

Odyssey already has the core runtime shape: tasks, FSM, events, checkpoints, restore/resume, DLQ, idempotency, side effects, metrics, health, logging, audit, API key auth, RBAC, quality gates, CLI, and a basic console/server.

The main planning correction is that some older review tasks are now partially or fully implemented:

- Hook rollback exists in code and tests.
- Prometheus metrics endpoint exists.
- Console operator actions exist for run, restore, resume, retry, cancel, DLQ detail, and DLQ retry.
- Integrated runtime has been split into several files, but `internal/runtime/integrated.go` remains too large.
- Integrated runtime has broad tests. Reload-based process restart coverage exists through `FileStore`; conflicting run/restore operations now have focused state-pollution coverage.

## v0.2.x: Control Console and L1 Hardening

Goal: an operator can diagnose and act on failed work from the browser, while the runtime closes the remaining L1 confidence gaps.

### v0.2.1 P0: Operator Actions

Status: complete for local operator actions. True cancellation of an active worker remains deferred until worker context cancellation is introduced.

- [x] Add task resume HTTP endpoint.
- [x] Add task restore HTTP endpoint.
- [x] Add retry endpoint or DLQ retry action.
- [x] Add DLQ detail endpoint.
- [x] Add console buttons for resume, restore, and retry.
- [x] Add checkpoint picker in task detail view.
- [x] Add HTTP tests for resume, restore, DLQ detail, and DLQ retry flows.
- [x] Add task cancel action and confirmation state.

Acceptance:

- A failed or paused task can be inspected and acted on in the browser.
- Restore and resume paths are covered by automated HTTP tests.
- DLQ reason and context are visible enough for an operator to choose an action.
- Cancel rejects running and completed tasks, leaves canceled tasks non-runnable, and is covered by runtime and HTTP tests.

### v0.2.1 P0: Recovery and Restart Confidence

Status: mostly complete.

- [x] Add process-restart or reload-based recovery integration test using `FileStore`.
- [x] Verify checkpoint restore correctness after reopening the store.
- [x] Verify event replay consistency after restore.
- [x] Add state-pollution/concurrency test for conflicting task operations.
- [x] Document the supported local recovery procedure.

Acceptance:

- Checkpoint restore is covered by an automated integration test.
- Reopened persistent state produces the expected task, event, and checkpoint view.
- Concurrent task runs are guarded by the active lease, and restore is rejected while a task is running.
- Local recovery runbook documents inspect, restore, resume, run, and verification steps.
- A failed recovery test blocks the release.

### v0.2.1 P0: Runtime File Split Cleanup

- Status: complete.

- [x] Finish splitting `internal/runtime/integrated.go`.
- Target files:
  - `integrated.go`: constructor, config, primary orchestration only.
  - `integrated_checkpoint.go`: checkpoint helpers.
  - `integrated_sideeffect.go`: side-effect and envelope methods.
  - `integrated_run.go`: integrated run loop.
  - `integrated_transition.go`: guard, hook, and quality transition pipeline.
  - Existing guard, knowledge, metrics, quality, audit files stay focused.
- [x] Keep each integrated runtime file under roughly 200 lines where practical.
- [x] Run formatting and tests after the split.

Acceptance:

- No behavior change.
- Runtime responsibilities are easier to review.
- Existing integrated runtime tests still pass.

### v0.2.1 P1: API Security Hardening

- Status: rate limiting complete; broader auth/RBAC middleware enforcement remains a later security pass.

- [x] Add `RateLimiter` interface.
- [x] Add token-bucket implementation with default 100 requests per minute per API key or client identity.
- [x] Integrate rate limiting into auth or HTTP middleware.
- [x] Return HTTP 429 for rate-limited API calls.
- [x] Add rate-limit unit tests and HTTP middleware tests.

Acceptance:

- Brute-force API key attempts have a bounded request rate.
- Legitimate calls under the limit are unaffected.

### v0.2.1 P1: Audit Write Path

Status: complete.

- [x] Add async audit wrapper with bounded queue.
- [x] Fall back to synchronous write when the queue is full so logs are not silently dropped.
- [x] Add graceful shutdown or flush path.
- [x] Add tests for queue full behavior and flush behavior.

Acceptance:

- Audit logging does not unnecessarily block common flows.
- State-changing operations still have an audit trail under pressure.

### v0.2.2 P1: Console Completeness

Status: complete.

- [x] Add live updates through SSE or WebSocket.
- [x] Add invocation and side-effect panels in task detail.
- [x] Add runtime version badge.
- [x] Add release notes or build metadata surface.
- [x] Improve error states for failed API calls.

Acceptance:

- Console state updates without manual refresh for active tasks.
- Operators can inspect external side-effect history from the task view.

### v0.2.2 P2: Medium Runtime Improvements

Status: complete.

- [x] Add QualityGate history store with query by gate name and time range.
- [x] Add SideEffect TTL cleanup with Failed records retained for reconciliation.
- [x] Add RBAC policy decision cache with TTL and invalidation on policy changes.

Acceptance:

- These improvements have focused unit tests.
- None of them changes public behavior unexpectedly.

## v0.3.x: Workflow Kernel

Goal: Odyssey moves from durable single-task execution to multi-task workflows with dependencies, outputs, and human gates.

### v0.3.0 P0: Workflow and TaskGraph

- Define Workflow model.
- Define TaskGraph edge model.
- Add workflow store and graph store.
- Add workflow create/get/list APIs.
- Add dependency edge query API.
- Derive workflow progress from child task state.
- Add CLI workflow commands.

Acceptance:

- A workflow can contain multiple tasks.
- A dependency edge can block downstream execution.
- Workflow progress survives process restart.

### v0.3.1 P0: ArtifactStore

- Define Artifact model.
- Add ArtifactStore interface.
- Add file-backed artifact metadata store.
- Emit `artifact.created` event.
- Link artifacts to task and workflow.
- Add task detail API and console panel for artifacts.
- Add CLI list/show commands.

Acceptance:

- A plugin can record an artifact through runtime-facing APIs.
- Artifact metadata survives process restart.
- Console shows task artifacts and checksum.

### v0.3.2 P0: HumanReview

- Define HumanReview model.
- Add review store.
- Emit review requested, approved, and rejected events.
- Add request, approve, and reject APIs.
- Add console review queue.
- Add watcher integration for approved/rejected decisions.

Acceptance:

- A task can block on human review.
- Reviewer decision records actor, reason, target, and timestamp.
- Approval or rejection can drive the next runtime action.

### v0.3.3 P1: Watcher and Rule Engine

Status: complete.

- [x] Define watcher rule model (`internal/watcher/watcher.go`).
- [x] Support local YAML rules via `ParseRuleFile` (`internal/watcher/yaml.go`).
- [x] Match events by type (with `*` wildcard) and payload fields (equals, not_equals, contains, regex).
- [x] Support core actions: create_task, run_task, request_review, emit_notification.
- [x] Emit `watcher.triggered` event with rule metadata.
- [x] Add dry-run evaluator via engine and API.
- [x] Event-driven: watcher engine intercepts all AppendEvent calls via store wrapper.
- [x] Idempotency: each event+task+rule combination tracked; duplicate triggers skipped.
- [x] API endpoints: GET/POST /api/watchers/rules, GET/PUT/DELETE /api/watchers/rules/{id}, POST /api/watchers/rules/{id}/dry-run, GET /api/watchers/triggers.
- [x] CLI commands: watcher rules list|show|create, watcher triggers, watcher dry-run.
- [x] FileStore persistence with subdirectories for rules/ and triggers/.

Acceptance:

- Rule can create task B when task A completes.
- Rule execution is idempotent.
- Trigger history is visible.

## v0.4.x: Pack System and Runtime SDK

Goal: domain capabilities can be installed locally without changing core code.

### v0.4.0 P0: Pack Foundation

- Define `pack.yaml` schema.
- Implement manifest parser.
- Implement local pack loader.
- Implement pack registry.
- Add compatibility check.
- Add `odysseyctl pack validate`.
- Add `odysseyctl pack list`.

Acceptance:

- A pack can register workflow templates and metadata.
- Invalid manifests fail with actionable errors.
- Pack runtime API version is checked before execution.

### v0.4.1 P0: Enhanced ExecutionContext

- Add workflow ID and task context.
- Add progress emitter.
- Add artifact client.
- Add domain event emitter.
- Add review client.
- Add side-effect client.
- Add knowledge snapshot handle.
- Preserve compatibility for existing plugins.

Acceptance:

- Old plugins continue to work or run through a compatibility shim.
- New plugins can emit progress and create artifacts.
- Plugins still cannot mutate core task state directly.

### v0.4.x P1: QualityGate Pack Integration

- Allow packs to declare validators.
- Map validation outputs to runtime actions.
- Emit validation events.
- Show validation results in console.
- Add retry, rewrite, and human-review route integration.

Acceptance:

- A domain pack can attach a validator to a task state.
- Failed validation can request human review.
- Validation event history is queryable.

## v0.5.x: Domain Pack Validation

Goal: prove Odyssey is not overfit to one use case.

### v0.5.0 P0: Three Demo Packs

- Content Studio Pack minimal demo.
- Quant Ops Pack minimal demo.
- CodeDev Pack minimal demo.

Acceptance:

- Each pack runs at least one workflow template.
- Each pack creates artifacts.
- Each pack uses one human review gate.
- Each pack uses one quality gate.
- Each pack demonstrates one failure recovery path.

### v0.5.x P1: Video Task Orchestration as Content Studio Candidate

- Define generic video task FSM: `scripted -> voiced -> visual_rendered -> assembled -> published`.
- Map each state to plugin execution.
- Track rendering progress in task context.
- Store video engine checkpoints.
- Ensure completed phases are not re-executed.
- Start with one plugin candidate, preferably `video-tech-intro`, before adding novel/manhua or remix variants.

Acceptance:

- One video workflow can produce an MP4 path as an artifact.
- A failed render can resume from a checkpoint or enter DLQ with useful context.
- Quality gates validate duration, resolution, frame rate, and audio/video sync at stage boundaries.

## v0.6.x: Operator-Grade Runtime

Goal: one or more real workflows can run for weeks with operational discipline.

### v0.6.0 P0: Operational Policies

- Schedule triggers.
- Timeout policies.
- Retry policies.
- Resource quotas.
- Alert hooks.
- Operator runbooks.
- Fault injection scenarios.
- Stability report generation.

Acceptance:

- One domain workflow runs continuously for 30 days.
- Recovery report shows no unrecoverable state drift.
- Top operational failures have runbooks.

## Deferred Beyond v0.6

- Multi-tenant isolation.
- Pack permission sandbox.
- Secret scopes per tenant or pack.
- Distributed queue infrastructure.
- Remote marketplace.
- Full visual workflow editor.
- Untrusted third-party native plugin execution.

## Recommended Immediate Sequence

1. v0.4.0 Pack Foundation.
2. v0.4.1 Enhanced ExecutionContext.
3. v0.5.0 Domain Pack Validation.
4. v0.6.0 Operational Policies.

## Items Marked As Done In Older Lists

The following items are now confirmed complete as of v0.3.3:

- [x] Hook transaction rollback.
- [x] Prometheus metrics exporter and `/metrics` endpoint.
- [x] Integrated runtime integration test coverage baseline.
- [x] Async audit wrapper with bounded queue and sync fallback.
- [x] QualityGate history store.
- [x] SideEffect TTL cleanup.
- [x] RBAC policy decision cache.
- [x] SSE real-time event streaming.
- [x] Invocation and SideEffect API panels.
- [x] Runtime version endpoint and structured API errors.
- [x] Workflow model, TaskGraph, Engine, API, and CLI.
- [x] ArtifactStore with model, stores, runtime integration, API, and CLI.
- [x] HumanReview with model, stores, runtime integration, API, and CLI.
- [x] Watcher and Rule Engine with model, YAML parser, engine, store wrapper, API, and CLI.
- [x] Event-driven watcher with idempotent rule execution, dry-run evaluator, and trigger history.
