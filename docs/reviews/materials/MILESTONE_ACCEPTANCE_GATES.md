# Milestone Acceptance Gates

Version: v0.1
Status: Draft

## Purpose

This document defines what must be true before Odyssey can claim each maturity level.

The gates are intentionally concrete. A capability is not accepted because it is documented; it is accepted when it is implemented, tested, observed, and recoverable.

## L0: Architecture Ready

Goal: the project is ready to create an engineering repository.

Required:

- Project charter exists.
- PRD for Core Runtime exists.
- System architecture exists.
- Idempotency and state consistency design exists.
- Plugin boundary is defined.
- Initial data model is sketched.
- Test strategy exists.
- Repository structure proposal exists.

Evidence:

- `PROJECT_CHARTER.md`
- `PRD_CORE_RUNTIME.md`
- `SYSTEM_ARCHITECTURE.md`
- `IDEMPOTENCY_AND_STATE_CONSISTENCY.md`
- `PLUGIN_SDK_DESIGN.md`
- `TEST_STRATEGY.md`

Exit criteria:

- Engineering team can create the repository and open initial epics without re-litigating product scope.

## L1: Production Ready, Single Domain

Goal: one domain plugin can run 7x24 for 30 days.

Required:

- Durable task lifecycle exists: create, start, pause, resume, cancel, retry, fail, archive.
- FSM state transitions are persisted with guard checks.
- Event store is append-only and queryable.
- Checkpoints include state, context, knowledge version, and output signatures.
- Recovery from process restart is tested.
- Idempotency envelope prevents duplicate side effects.
- DLQ records include reason, retry history, context snapshot, and available action.
- Basic observability exists: metrics, logs, traces, health checks.
- Basic API key auth and RBAC exist.
- At least one real plugin runs end-to-end.

Evidence:

- Unit and integration test report.
- E2E plugin run report.
- Fault injection report.
- 30-day stability report.
- Monitoring dashboard screenshots or exported JSON.
- Runbook for the top operational failures.

Exit criteria:

- One domain plugin runs continuously for 30 days with zero unrecoverable state drift.

## L2: Enterprise Ready

Goal: multiple domains and tenants can run safely.

Required:

- Three domain plugins run in parallel.
- Multi-tenant isolation exists for compute, data, API access, and audit logs.
- Resource quotas exist.
- Operator-facing dashboard exists.
- Disaster recovery plan exists and has been rehearsed.
- Security audit logs exist.
- Upgrade and migration procedure exists.
- Plugin compatibility rules are enforced.

Evidence:

- Multi-plugin compatibility report.
- Tenant isolation test report.
- Disaster recovery rehearsal report.
- Security testing report.
- Upgrade test report.

Exit criteria:

- Three materially different workflows can run concurrently without cross-tenant or cross-plugin state leakage.

## L3: Ecosystem Ready

Goal: third parties can build on Odyssey.

Required:

- Stable plugin SDK.
- API reference documentation.
- Plugin examples.
- Contribution guide.
- ADRs for foundational decisions.
- Versioning and compatibility policy.
- Public issue and release process.

Evidence:

- At least two plugins built by people outside the core runtime implementation.
- Public docs build succeeds.
- CI runs for core and plugin examples.

Exit criteria:

- A new contributor can build, test, and submit a plugin without private team knowledge.

## L4: Apache-Level Maturity

Goal: Odyssey can credibly enter Apache-style open-source governance.

Required:

- Apache License 2.0.
- NOTICE file.
- Dependency license audit.
- Provenance and IP review.
- Security disclosure process.
- Release signing and reproducible release process.
- Governance model.
- Diverse contributor base.
- Public roadmap and decision process.

Evidence:

- Apache incubation proposal draft.
- Initial committer list.
- License audit report.
- Security policy.
- Release checklist.

Exit criteria:

- The project is ready for formal incubation review or equivalent foundation-level governance review.

## Universal Blockers

Any of the following blocks milestone promotion:

- Unrecoverable state drift in a verified run.
- Missing audit trail for state-changing operations.
- Checkpoint restore not covered by automated tests.
- DLQ items cannot be inspected and resolved.
- Plugin can mutate core state outside the SDK contract.
- Critical security issue without mitigation.
- Public API break without migration path after API stability declaration.

