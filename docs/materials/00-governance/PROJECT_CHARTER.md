# Odyssey Project Charter

Version: v0.1
Status: Draft
Owner: Odyssey core team

## Mission

Odyssey builds a durable orchestration platform for long-running intelligent tasks.

It exists for workflows that cannot be treated as one-shot prompts or short-lived jobs: tasks that run for hours, days, or months; accumulate knowledge; pass through explicit states; require quality gates; and must survive crashes, retries, model variance, and human intervention.

## Product Positioning

Odyssey is:

- A long-horizon intelligent task runtime.
- A durable state machine and checkpoint recovery platform.
- A knowledge-versioned execution substrate.
- A plugin-based system for AI agent workflows.
- A production and open-source platform candidate.

Odyssey is not:

- A generic cron system.
- A batch-only DAG scheduler.
- A replacement for all of Airflow, Temporal, or LangGraph.
- A pure prompt orchestration library.
- A single vertical application such as a novel writer.

## Target Users

Primary users:

- AI platform engineers building agentic workflow infrastructure.
- Product engineering teams running long-horizon automation.
- Research and data teams running iterative intelligent workflows.
- Internal platform teams that need recoverable task execution with audit trails.

Secondary users:

- Plugin developers.
- SRE and platform operators.
- Security and compliance reviewers.
- Open-source contributors.

## First-Class Scenarios

The platform must be useful across multiple domains, but early validation should stay focused.

Priority validation candidates:

1. Game AI learning loop.
2. Large codebase refactoring.
3. Long-form content or research generation.

Later plugin scenarios:

- Quant research factory.
- Compliance audit automation.
- Patent drafting.
- MLOps workflow execution.
- Customer success automation.
- Penetration testing workflow.

## Strategic Wedge

The wedge is not "run any workflow." The wedge is "run long-running AI tasks without corrupting state."

Odyssey wins when:

- A task can be paused and resumed safely.
- A retry cannot double-write inconsistent knowledge.
- A checkpoint recovery does not drift from actual external side effects.
- Every important decision can be audited.
- Quality failure can route to retry, downgrade, or human review.

## Core Product Thesis

Long-running AI tasks need more than scheduling. They need a durable execution model that treats state, knowledge, model outputs, quality checks, and human decisions as first-class records.

## Platform Core Boundary

Core owns:

- Task lifecycle.
- FSM runtime.
- Event store.
- Checkpoint and recovery.
- Idempotency envelope.
- Knowledge version layer.
- Quality gate runtime.
- Worker scheduling.
- Dead letter handling.
- Observability.
- Security and audit foundations.
- Plugin lifecycle.

Core does not own:

- Domain-specific state names.
- Domain-specific knowledge schemas.
- Domain-specific validators.
- Domain-specific prompts.
- Domain-specific export formats.
- Business-specific UI beyond shared operational surfaces.

## Plugin Boundary

Plugins may provide:

- FSM definitions.
- Domain knowledge schemas.
- Validators.
- Tools and agent adapters.
- UI panels.
- Exporters.
- Domain examples and templates.

Plugins must follow:

- Runtime idempotency rules.
- Event emission contract.
- Checkpoint serialization contract.
- Version compatibility rules.
- Security sandbox restrictions.

## Success Metrics

L1 metrics:

- One plugin runs 30 consecutive days.
- Task recovery success rate >= 99%.
- Unrecoverable state drift count = 0.
- Event write success rate >= 99.9%.
- Checkpoint restore test passes daily.
- DLQ items have visible owner, reason, context snapshot, and next action.

L2 metrics:

- Three domain plugins run in parallel.
- Tenant isolation violations = 0.
- All critical alerts have runbooks.
- Disaster recovery rehearsal succeeds.

L3 metrics:

- Stable plugin SDK.
- Public API compatibility policy.
- Working third-party plugin examples.
- Public contribution and review workflow.

## Key Risks

| Risk | Severity | Required Mitigation |
|------|----------|---------------------|
| LLM non-idempotency pollutes state | Critical | Invocation key, input hash, output signature, transactional writes |
| Long-running task state drift | Critical | Event sourcing, double checkpoint, lease heartbeat, recovery validation |
| Knowledge version inconsistency | High | Aggregate version, frozen snapshots, cross-reference checks |
| DLQ becomes a task graveyard | High | DLQ UI, downgrade policy, timed retry, human decision record |
| Plugin logic corrupts core runtime | High | SDK contract, sandbox, capability permissions |
| Observability arrives too late | High | Metrics/logs/traces in v0.1 |
| Open-source project lacks governance | Medium | ADR, contribution docs, license and provenance early |

## Initial Milestone Strategy

1. v0.1 Core Prototype: local development runtime with durable task state.
2. v0.2 Single Plugin Validation: one realistic plugin end-to-end.
3. v0.3 Stability Baseline: crash/retry/recovery tests and basic ops UI.
4. v0.4 L1 Candidate: 30-day run readiness.
5. v1.0 L1 Production Ready: 30-day run completed and report published.

## Decision Rules

When tradeoffs are unclear:

1. Prefer correctness over throughput.
2. Prefer explicit state over implicit control flow.
3. Prefer recoverability over clever execution.
4. Prefer stable contracts over feature richness.
5. Prefer narrow core and powerful plugins.
6. Prefer observable behavior over hidden magic.

## Open Questions

| Question | Current Default | Decision Needed By |
|----------|-----------------|--------------------|
| Primary implementation language | Go for runtime core, Python SDK optional | Engineering repo creation |
| First plugin | Game AI or code refactoring | v0.1 planning |
| Storage baseline | PostgreSQL + Redis + object storage | v0.1 design freeze |
| Message bus | Start with Postgres/Redis queue, evolve to NATS/Kafka if needed | v0.2 |
| Open-source launch timing | Prepare from day one, public launch after v0.3 | v0.3 |

