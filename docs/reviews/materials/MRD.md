# MRD: Odyssey Market Requirements

Version: v0.1
Status: Draft

## Market Problem

AI agent systems are moving from short interactive sessions to long-running autonomous or semi-autonomous work. These workflows often run across many steps, call external tools, accumulate knowledge, and require quality checks.

Most teams can prototype these workflows quickly, but production operation remains hard:

- Task state drifts after retries or crashes.
- LLM calls are non-idempotent.
- Tool side effects are hard to deduplicate.
- Knowledge updates become inconsistent.
- Operators cannot inspect or safely resume failed tasks.
- Audit trails are incomplete.
- Existing DAG schedulers do not understand AI-specific state pollution.
- Prompt orchestration frameworks often lack production durability and operations surfaces.

## Target Market

Primary market:

- AI platform infrastructure.
- Enterprise agent workflow platforms.
- Internal automation platforms.
- Long-running research, engineering, and content workflows.

Secondary market:

- Open-source plugin ecosystem for vertical intelligent workflows.
- Enterprise support and managed deployment.

## Target Users

| User | Need |
|------|------|
| AI platform engineer | Durable agent workflow runtime with recovery and audit |
| Backend engineer | Clear APIs and SDKs for long-running task execution |
| SRE | Observability, runbooks, alerts, safe recovery |
| Security/compliance reviewer | Immutable audit logs and data retention controls |
| Plugin developer | Stable interfaces for domain FSM, validators, tools, knowledge schemas |
| Product owner | Confidence that long-running automation can run without silent corruption |

## Differentiation

Odyssey is not a generic scheduler. Its core differentiation is the combination of:

- Explicit FSM semantics.
- Idempotency envelope for LLM and tool calls.
- Event-sourced audit trail.
- Checkpoint recovery with state validation.
- Versioned knowledge layer.
- Quality gate runtime.
- Plugin model for domain adaptation.

## Competitor Boundary

| Category | Examples | Odyssey Boundary |
|----------|----------|------------------|
| DAG scheduler | Airflow, Dagster | Better for static data pipelines; Odyssey focuses on long-running AI task state |
| Durable workflow | Temporal | Strong durable execution; Odyssey adds AI-specific knowledge, validation, and plugin contracts |
| Agent graph framework | LangGraph | Strong graph/agent composition; Odyssey focuses on production runtime, audit, recovery, and ops |
| Prompt orchestration | Various LLM apps | Odyssey is lower-level durable infrastructure |

## Initial Market Wedge

Recommended first wedge:

- Internal AI platform users who already have agent prototypes and now need durable execution.

Candidate first verticals:

1. Code refactoring automation.
2. Game AI learning loop.
3. Research or long-form generation.

## Success Signals

Early:

- Users can migrate a fragile agent loop into Odyssey and gain recovery and audit.
- Teams can write plugins without modifying the core.
- Operators can resolve DLQ tasks from context snapshots.

Longer term:

- Multiple domain plugins exist.
- Third parties contribute plugins.
- Production users cite recoverability and auditability as the main value.

## Non-Goals

- Replace every workflow orchestrator.
- Build a generic visual workflow platform first.
- Optimize for simple cron tasks.
- Ship a large plugin marketplace before the core is stable.

## Open Market Questions

| Question | Research Needed |
|----------|-----------------|
| Which first vertical has the fastest proof of value? | Interview users across game AI, code refactoring, and research workflows |
| Should public launch happen before or after L1? | Compare community learning value vs support burden |
| What deployment model is most attractive? | Self-hosted first, managed service later, or hybrid |

