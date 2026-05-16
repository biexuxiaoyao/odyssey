# Odyssey Version Evolution Roadmap

Version: v0.2 draft
Status: Planning material
Owner: Odyssey core team
Last updated: 2026-05-16

## Purpose

This document translates Odyssey's product direction into an engineering version path.

The roadmap assumes Odyssey should evolve from a reliable single-task runtime into a durable platform for multi-step, human-governed, plugin-extended long-running work. The core must remain domain-neutral. Domain-specific behavior belongs in plugin packs and domain packs.

## Product Thesis

Odyssey is the control plane for long-running intelligent work.

It does not replace LLM frameworks, media generators, trading systems, CI systems, or business applications. It coordinates them through durable tasks, checkpoints, events, artifacts, quality gates, human review, and side-effect governance.

## Evolution Principles

1. Build reliable platform primitives before broad demos.
2. Keep the core domain-neutral.
3. Treat external tools as adapters, not core dependencies.
4. Promote a capability into core only when at least three materially different domains need it.
5. Make every milestone testable through recovery, audit, and operator workflows.
6. Prefer local, file-backed, inspectable implementations before distributed infrastructure.

## Version Line

```text
v0.1 Core Runtime
  -> v0.2 Control Console
  -> v0.3 Workflow Kernel
  -> v0.4 Pack System
  -> v0.5 Domain Pack Validation
  -> v0.6 Operator-Grade Runtime
  -> v0.7 Multi-Domain Runtime
  -> v1.0 Stable Platform
```

## v0.1 Core Runtime

Goal: one task can run durably and recoverably.

Core capabilities:

- Task lifecycle.
- FSM execution.
- Event store.
- Checkpoints.
- Restore and resume.
- DLQ.
- Idempotent plugin execution.
- Side-effect recording.
- Metrics, health, logging, audit basics.
- Basic CLI.

Exit criteria:

- One plugin runs end to end.
- Checkpoint restore is covered by automated tests.
- Re-running a completed invocation does not duplicate side effects.
- A failed task can be inspected and routed through DLQ.

Known gaps:

- Real domain plugin is not yet validated.
- Process restart recovery needs stronger integration tests.
- Operator-facing controls are still thin.

## v0.2 Control Console

Goal: operators can see and act on tasks.

Core capabilities:

- Web console for task list, detail, FSM nodes, events, checkpoints, DLQ, and runtime health.
- Internationalization baseline.
- Run selected task.
- Platform positioning independent of a specific domain.
- Prometheus metrics endpoint.

Required next improvements:

- Pause, resume, restore, retry, and DLQ actions in the console.
- Human-review action surface.
- Live updates through SSE or WebSocket.
- Detail pages for artifacts, invocations, and side effects.
- Console version badge and release notes surface.

Exit criteria:

- An operator can diagnose a failed task from the browser.
- An operator can resume or restore a task without using the CLI.
- Console state matches API state after refresh and after live updates.

## v0.3 Workflow Kernel

Goal: Odyssey moves from single-task execution to multi-task orchestration.

Core capabilities:

- Workflow entity.
- TaskGraph with parent/child tasks.
- Dependency edges.
- Input/output mapping between tasks.
- Artifact references as task outputs.
- Workflow-level progress.
- Event watcher and rule engine.
- Human review as a first-class gate.

Non-goals:

- Visual workflow editor.
- Distributed queue infrastructure.
- Marketplace.

Exit criteria:

- A workflow can create multiple independent tasks.
- Task B can be automatically created or run when Task A completes.
- A task can block on human review and continue after approval.
- Workflow status can be reconstructed from events.

## v0.4 Pack System

Goal: domain capabilities can be installed without changing Odyssey core.

Core capabilities:

- `pack.yaml` format.
- Local pack loader.
- Pack registry.
- Enhanced plugin manifest.
- Workflow templates.
- Tool adapter declarations.
- Validator declarations.
- Knowledge schema declarations.
- UI panel declarations.
- Pack compatibility check.
- Pack validate and dry-run CLI.

Non-goals:

- Remote marketplace.
- Untrusted third-party execution.
- Dynamic native-code plugin loading.

Exit criteria:

- A local domain pack can register workflow templates, validators, adapters, and UI metadata.
- Odyssey can reject incompatible packs before task execution.
- Pack-defined capabilities are inspectable through API and CLI.

## v0.5 Domain Pack Validation

Goal: prove Odyssey is not overfit to one domain.

Required domain packs:

1. Content Studio Pack.
2. Quant Ops Pack.
3. CodeDev Pack.

Validation scenarios:

- Content Studio: novel or source material -> script -> storyboard -> media generation -> publishing draft.
- Quant Ops: market data -> factor calculation -> signal generation -> risk gate -> human approval -> paper trade -> reconciliation report.
- CodeDev: requirement -> design -> implementation -> tests -> review -> PR summary.

Exit criteria:

- Three materially different workflows run on the same core primitives.
- Each pack uses artifacts, quality gates, human review, and side-effect governance.
- No domain-specific business logic enters Odyssey core.

## v0.6 Operator-Grade Runtime

Goal: one or more real workflows can be operated for weeks.

Core capabilities:

- Schedules and calendar windows.
- Retry policies and timeout policies.
- Resource quotas.
- Operator runbooks.
- Alert rules.
- Operational dashboards.
- Fault injection suite.
- 30-day stability report template filled by at least one domain.

Exit criteria:

- A domain workflow runs for 30 days without unrecoverable state drift.
- Operational failures are visible, actionable, and auditable.
- Recovery procedures are rehearsed.

## v0.7 Multi-Domain Runtime

Goal: multiple domains and tenants can safely share a runtime.

Core capabilities:

- Tenant isolation.
- Pack permission sandbox.
- Secret scope.
- Per-tenant audit views.
- Resource isolation.
- Upgrade and migration procedure.
- Plugin compatibility enforcement during create, resume, and restore.

Exit criteria:

- Three domain workflows run concurrently.
- No cross-tenant or cross-plugin state leakage.
- Pack upgrades are tested against existing tasks.

## v1.0 Stable Platform

Goal: Odyssey's public contracts are stable enough for external builders.

Stable contracts:

- Core API.
- Event schema.
- Artifact schema.
- TaskGraph schema.
- Pack manifest schema.
- Plugin SDK.
- Compatibility policy.
- Migration policy.
- Security and disclosure policy.

Exit criteria:

- A new contributor can build, test, and submit a pack from public docs.
- A customer can run a production-like deployment from documented steps.
- Breaking changes require migration paths.

## Near-Term Release Plan

| Release | Theme | Must ship |
|---------|-------|-----------|
| v0.2.1 | Operator actions | Console/API support for resume, restore, retry, DLQ inspection |
| v0.3.0 | Workflow kernel | Workflow, TaskGraph, dependencies, workflow progress |
| v0.3.1 | Artifacts | ArtifactStore, artifact events, artifact console panel |
| v0.3.2 | Human gate | HumanReview model, approval/rejection APIs, review events |
| v0.3.3 | Watchers | Rule engine for event-driven task creation and auto-run |
| v0.4.0 | Pack foundation | `pack.yaml`, local loader, registry, pack validate CLI |
| v0.4.1 | Runtime SDK context | progress, artifacts, knowledge snapshot, emit event, side effects |
| v0.5.0 | Domain validation | Content Studio, Quant Ops, CodeDev demo packs |

## Release Gate Rule

A release should not be considered complete until:

- There is an automated test for the main happy path.
- There is a recovery or retry test for the riskiest failure mode.
- There is an operator-facing view or CLI command for diagnosis.
- New events and artifacts are documented.
- The change does not introduce domain-specific logic into core.
