# Odyssey Project Materials

Version: v0.1
Status: Guiding draft before engineering repository creation
Owner: Odyssey core team
Last updated: 2026-05-14

## Purpose

This package is the guiding material set for Odyssey before the engineering project is created.

Odyssey is a long-running intelligent task runtime: long-horizon, recoverable, auditable, knowledge-accumulating, and quality-gated. It is not positioned as a generic Airflow, Temporal, or LangGraph replacement. The product center is durable orchestration for AI agents and long-running intelligent workflows.

The package has two jobs:

1. Freeze the project direction before code is generated.
2. Make later engineering decisions testable against production and open-source goals.

Some materials are intentionally blank templates at this stage. They still exist because they define future obligations for production readiness, open-source readiness, and eventual Apache-level maturity.

## Non-Negotiable Principles

1. Durable state is the product core.
2. Idempotency and state consistency are survival requirements, not optimization.
3. Event history is the source of audit truth.
4. Checkpoint recovery must be tested, not merely designed.
5. The platform core must not contain domain-specific business logic.
6. Plugins extend the platform; they must not fork the runtime model.
7. Observability, security, and operability start at v0.1.
8. Open-source governance is prepared early, even if full community operation comes later.

## Material Map

| Stage | Directory | Purpose |
|-------|-----------|---------|
| Governance | `00-governance/` | Project charter, roadmap, decision log, milestone gates |
| Requirements | `01-requirements/` | MRD, PRD, use cases, acceptance criteria, pollution risk list |
| Design | `02-design/` | Architecture, component design, API/data/security/observability/plugin design |
| Implementation & Testing | `03-implementation-testing/` | Engineering standards, CI/CD, test strategy, stability reports |
| Operations | `04-operations/` | Deployment, monitoring, runbooks, disaster recovery, training |
| Open Source | `05-open-source/` | Contribution, governance, license, Apache incubation templates |

## Critical v0.1 Reading Order

1. `00-governance/PROJECT_CHARTER.md`
2. `01-requirements/PRD_CORE_RUNTIME.md`
3. `01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`
4. `02-design/SYSTEM_ARCHITECTURE.md`
5. `02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`
6. `02-design/PLUGIN_SDK_DESIGN.md`
7. `03-implementation-testing/TEST_STRATEGY.md`
8. `00-governance/MILESTONE_ACCEPTANCE_GATES.md`

## Current Stage

Current stage: pre-engineering, PoC-to-L1 planning.

Primary near-term target:

- Build Odyssey Core Runtime v0.1.
- Validate one production-like domain plugin.
- Run a 7x24 workload for 30 consecutive days without unrecoverable state drift.

## Platform Evolution Addendum

The v0.2 planning addendum prepares Odyssey for the next development wave: control console, workflow kernel, plugin packs, domain packs, and operator-grade runtime.

Read these documents after the critical v0.1 set:

1. `00-governance/VERSION_EVOLUTION_ROADMAP.md`
2. `02-design/WORKFLOW_KERNEL_AND_PACK_SYSTEM.md`
3. `01-requirements/DOMAIN_PACK_SCENARIOS.md`
4. `03-implementation-testing/PLATFORM_DEVELOPMENT_BACKLOG.md`

These materials define how Odyssey evolves from a single-task runtime into a domain-neutral long-running task platform with Workflow, TaskGraph, ArtifactStore, HumanReview, Watcher rules, and Pack loading.

## L1 Definition

L1 Production Ready means:

- One domain plugin runs continuously for 30 days.
- All task state transitions are persisted and auditable.
- Recovery from process crash, worker restart, and transient external failure is demonstrated.
- Dead letter tasks can be inspected, retried, downgraded, or paused.
- Metrics, logs, traces, health checks, and basic alerts exist.
- Basic authentication and authorization exist.

## L2 Definition

L2 Enterprise Ready means:

- Three materially different domain plugins run in parallel.
- Multi-tenant isolation exists.
- Operational dashboards and runbooks are complete.
- Disaster recovery has been rehearsed.
- Security audit logs and retention policy are implemented.

## L3 Definition

L3 Ecosystem Ready means:

- Stable plugin SDK.
- Versioned API reference.
- Public contribution workflow.
- Third-party plugin examples.
- Public roadmap and decision records.

## L4 Definition

L4 Apache-Level Maturity means:

- Community governance is active.
- License, NOTICE, dependency, and provenance reviews are clean.
- Release process is reproducible.
- Public security process exists.
- Multiple organizations can independently contribute and maintain parts of the project.

## How To Use This Package

Before generating the engineering repository:

1. Review `PROJECT_CHARTER.md` and update any strategy changes.
2. Convert `PRD_CORE_RUNTIME.md` into initial issues or epics.
3. Treat `IDEMPOTENCY_AND_STATE_CONSISTENCY.md` as mandatory architecture scope.
4. Use `MILESTONE_ACCEPTANCE_GATES.md` as the release gate checklist.

During implementation:

1. Update ADRs whenever a foundational design decision changes.
2. Attach test reports to the implementation-testing directory.
3. Keep open-source templates alive even before the public launch.

## Relation To Existing Odyssey Documents

This material package summarizes and operationalizes the existing Odyssey analysis documents:

- `README.md`
- `SUMMARY.md`
- `THIRD_PARTY_REVIEW.md`
- `ODYSSEY_CROSS_TRACK_ANALYSIS.md`
- `ODYSSEY_12_TRACKS_ANALYSIS.md`
- `ODYSSEY_SUPPORTED_BUSINESS_LIST.md`
- `ODYSSEY_MONETIZATION_ANALYSIS.md`
- `ODYSSEY_EVOLUTION_ROADMAP.md`
- `ODYSSEY_DOCUMENT_INDEX.md`

Those documents remain the background research base. This package is the execution guide.
