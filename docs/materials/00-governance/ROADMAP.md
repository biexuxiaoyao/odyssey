# Odyssey Roadmap

Version: v0.1
Status: Draft

## Roadmap Principle

Odyssey should progress from one reliable runtime to many reliable plugins, not from many demos to one fragile platform.

## Phase 0: Pre-Engineering

Timeframe: now

Objectives:

- Freeze project scope.
- Create guiding material package.
- Decide initial tech stack.
- Choose first validation plugin.

Deliverables:

- Project charter.
- Core PRD.
- Architecture design.
- Idempotency and consistency design.
- Test strategy.
- Engineering repository plan.

Exit:

- Engineering repository can be created.

## Phase 1: Core Runtime v0.1

Timeframe: 0-3 months

Objectives:

- Implement task lifecycle.
- Implement FSM engine with persistent transitions.
- Implement append-only event store.
- Implement checkpoint creation and restore.
- Implement basic worker scheduler.
- Implement idempotency envelope.
- Implement basic API and CLI.

Non-goals:

- Multi-tenant production platform.
- Plugin marketplace.
- Full visual workflow editor.
- Complex billing.

Exit:

- Local or single-cluster runtime can execute one plugin end-to-end.

## Phase 2: Single Plugin Production Candidate

Timeframe: 3-6 months

Objectives:

- Validate one real domain plugin.
- Add DLQ UI or operator interface.
- Add OpenTelemetry traces.
- Add metrics dashboards and alerts.
- Add crash, retry, and recovery testing.
- Run 30-day stability test.

Exit:

- L1 Production Ready gate passes.

## Phase 3: Multi-Domain and Multi-Tenant Runtime

Timeframe: 6-12 months

Objectives:

- Support three materially different plugins.
- Define stable plugin SDK.
- Add tenant isolation.
- Add resource quota.
- Add operational runbooks.
- Add disaster recovery rehearsal.

Exit:

- L2 Enterprise Ready gate passes.

## Phase 4: Open Ecosystem

Timeframe: 12-18 months

Objectives:

- Publish documentation.
- Publish plugin examples.
- Stabilize API versioning.
- Prepare contributor workflow.
- Run public roadmap and ADR process.

Exit:

- L3 Ecosystem Ready gate passes.

## Phase 5: Apache-Level Maturity

Timeframe: 18-30 months

Objectives:

- Establish community governance.
- Complete legal and license hygiene.
- Build multi-organization contributor base.
- Prepare Apache incubation proposal or equivalent.

Exit:

- L4 Apache-Level Maturity gate passes.

## Candidate First Plugins

| Candidate | Why It Helps | Main Risk |
|-----------|--------------|-----------|
| Game AI learning | Already close to long-running feedback loop and visual validation | Environment control and reproducibility |
| Code refactoring | High-value enterprise use case and strong validation of auditability | Sandboxing and code mutation safety |
| Long-form writing | Matches original architecture and knowledge evolution | Easy to overfit platform to content generation |

Recommended default: choose one plugin with real operational pressure and observable failure modes, not the easiest demo.

