# Platform Development Backlog

Version: v0.2 draft
Status: Planning material
Owner: Odyssey core team
Last updated: 2026-05-16

## Purpose

This document breaks the version roadmap into implementation epics. It should be converted into issues when active development begins.

## Backlog Principles

1. Each epic must deliver a platform primitive, not a domain-specific shortcut.
2. Each epic must include API, store, event, CLI or console visibility, and tests.
3. Each domain pack should use only public platform interfaces.
4. Recovery and idempotency tests are required for high-risk primitives.

## Epic 1: Operator Actions in Console

Target release: v0.2.1

Problem:

The console can inspect and run tasks but cannot yet perform the full operator loop.

Scope:

- Add task resume endpoint.
- Add task restore endpoint.
- Add retry endpoint or DLQ retry action.
- Add DLQ detail endpoint.
- Add console buttons and confirmation states.
- Show checkpoint picker.

Acceptance:

- Operator can restore a failed task from a checkpoint in the browser.
- Operator can resume a paused task in the browser.
- DLQ item can be inspected with reason and context.
- Tests cover restore and resume HTTP flows.

## Epic 2: ArtifactStore

Target release: v0.3.1

Problem:

Tasks produce outputs that need durable references. Today outputs are hidden inside plugin-specific files, event payloads, or task input.

Scope:

- Define Artifact model.
- Add ArtifactStore interface.
- Add file-backed metadata store.
- Add `artifact.created` event.
- Link artifacts to task and workflow.
- Add task detail API and console panel for artifacts.
- Add CLI list/show commands.

Acceptance:

- A plugin can record an artifact through the runtime SDK.
- Artifact metadata survives process restart.
- Console shows task artifacts.
- Artifact checksum is stored.

## Epic 3: Workflow and TaskGraph

Target release: v0.3.0

Problem:

Complex work needs multiple independent tasks with dependencies.

Scope:

- Define Workflow model.
- Define TaskGraph edge model.
- Add workflow store.
- Add graph store.
- Add workflow create/get/list APIs.
- Add graph query API.
- Add workflow progress calculation.
- Add CLI workflow commands.

Acceptance:

- A workflow can contain multiple tasks.
- A dependency edge can block downstream execution.
- Workflow progress is derived from child task status.
- Graph survives process restart.

## Epic 4: HumanReview

Target release: v0.3.2

Problem:

Many workflows require human approval before continuing.

Scope:

- Define HumanReview model.
- Add review store.
- Add review requested/approved/rejected events.
- Add API for request, approve, reject.
- Add console review queue.
- Add watcher integration for approved/rejected decisions.

Acceptance:

- A task can block on a review.
- Reviewer decision records actor, reason, target, and timestamp.
- Approval can trigger a downstream action.
- Rejection can route to retry, revision, or failure.

## Epic 5: Watcher and Rule Engine

Target release: v0.3.3

Problem:

There is no platform mechanism to react to task completion, artifact creation, review decisions, or failures.

Scope:

- Define watcher rule model.
- Support local YAML rules.
- Support event matching by type and payload fields.
- Support core actions: create task, run task, request review, emit notification.
- Add watcher.triggered event.
- Add dry-run evaluator.

Acceptance:

- Rule can create task B when task A completes.
- Rule can request review when artifact kind matches policy.
- Rule execution is idempotent.
- Rule trigger history is visible.

## Epic 6: Enhanced ExecutionContext

Target release: v0.4.1

Problem:

Plugins need structured runtime services without direct core mutation access.

Scope:

- Extend ExecutionContext with workflow ID and task context.
- Add progress emitter.
- Add artifact client.
- Add domain event emitter.
- Add review client.
- Add side-effect client.
- Add knowledge snapshot handle.
- Preserve backward compatibility for existing plugins.

Acceptance:

- Old plugins still compile or run through compatibility shim.
- New plugins can emit progress and create artifacts.
- Plugins cannot directly mutate core task state.
- Tests cover progress, artifact, and side-effect operations.

## Epic 7: Pack Manifest and Local Loader

Target release: v0.4.0

Problem:

Plugin capabilities are registered in code and cannot be packaged as a domain solution.

Scope:

- Define `pack.yaml` schema.
- Implement manifest parser.
- Implement local pack loader.
- Implement pack registry.
- Add compatibility check.
- Add `odysseyctl pack validate`.
- Add `odysseyctl pack list`.

Acceptance:

- A pack can register workflow templates and metadata.
- Invalid pack manifests fail with useful errors.
- Pack runtime API version is checked.
- Pack list is visible through API and CLI.

## Epic 8: QualityGate Integration

Target release: v0.4.x

Problem:

Quality gate runtime exists, but domain packs need a standard way to attach validators to workflow stages.

Scope:

- Define validator registration in pack manifest.
- Map validator outputs to runtime actions.
- Emit validation events.
- Show validation results in console.
- Add retry/rewrite/require_human route integration.

Acceptance:

- Domain pack can attach a validator to a task state.
- Failed validation can request human review.
- Validation event history is queryable.
- Console shows validation results.

## Epic 9: Domain Pack Demos

Target release: v0.5.0

Scope:

- Content Studio Pack minimal demo.
- Quant Ops Pack minimal demo.
- CodeDev Pack minimal demo.

Acceptance:

- Each pack runs at least one workflow template.
- Each pack creates artifacts.
- Each pack uses one human review gate.
- Each pack uses one quality gate.
- Each pack demonstrates one failure recovery path.

## Epic 10: Operator-Grade Runtime

Target release: v0.6.0

Scope:

- Schedule triggers.
- Timeout policies.
- Retry policies.
- Resource quotas.
- Alert hooks.
- Fault injection scenarios.
- Stability report generation.

Acceptance:

- One domain workflow runs continuously for 30 days.
- Recovery report shows no unrecoverable state drift.
- Top operational failures have runbooks.

## Epic Dependencies

```text
Operator Actions
  -> HumanReview

ArtifactStore
  -> Workflow and TaskGraph
  -> Enhanced ExecutionContext
  -> Domain Pack Demos

Workflow and TaskGraph
  -> Watcher and Rule Engine
  -> Domain Pack Demos

Pack Manifest and Loader
  -> QualityGate Integration
  -> Domain Pack Demos

Enhanced ExecutionContext
  -> QualityGate Integration
  -> Domain Pack Demos
```

## Test Requirements by Primitive

| Primitive | Required tests |
|-----------|----------------|
| ArtifactStore | create, list, checksum, restart persistence |
| Workflow | create, list, graph reconstruction, progress |
| TaskGraph | dependency blocking, downstream unblocking |
| HumanReview | request, approve, reject, audit event |
| Watcher | match, no-match, idempotent trigger, dry run |
| Pack Loader | valid manifest, invalid manifest, version mismatch |
| ExecutionContext | progress event, artifact create, side-effect record |
| QualityGate | pass, retry, require_human, fail route |

## Risks

- Too much domain logic may leak into core.
- Event payload migration may break existing stored tasks.
- Watcher rules may accidentally trigger duplicate tasks if idempotency is weak.
- Human review may become a UI-only feature if not modeled in runtime.
- Pack loader may become unsafe if it executes arbitrary code too early.

## Risk Controls

- Keep pack loading declarative first.
- Require idempotency keys for watcher actions.
- Version every new event payload.
- Keep review decisions event-sourced.
- Add compatibility shims for old plugin interface.
- Add architecture tests that prevent core importing domain pack packages.
