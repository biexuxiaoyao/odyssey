# Acceptance Criteria

Version: v0.1
Status: Draft

## Purpose

This document converts Odyssey's goals into verifiable checks.

## Core Runtime Acceptance

| Capability | Acceptance |
|------------|------------|
| Task lifecycle | Create, start, pause, resume, cancel, retry, fail, archive all emit events |
| FSM runtime | Illegal transitions are rejected and recorded |
| Event store | Events are append-only and queryable by task ID |
| Checkpoint | Restore works after process termination |
| Idempotency | Duplicate invocation cannot double-commit side effects |
| Knowledge version | Writes are tied to a version and can be frozen |
| Quality gate | Validator result can change task route |
| Scheduler | Worker lease and heartbeat prevent concurrent ownership |
| DLQ | Failed item contains context and operator actions |
| Observability | Metrics, logs, traces, and health checks exist |
| Security | State-changing operations require authentication and are audited |

## 30-Day Stability Acceptance

Required:

- Continuous run duration: 30 days.
- Unrecoverable state drift: 0.
- Checkpoint restore test: daily pass.
- DLQ data loss: 0.
- Audit log gaps for state-changing operations: 0.
- Worker crash recovery: demonstrated.
- External invocation retry safety: demonstrated.

Report must include:

- Task count.
- State transitions.
- Retry count.
- DLQ count.
- Recovery count.
- Checkpoint count and size distribution.
- Invocation dedup hits.
- Knowledge conflicts.
- Incidents and resolutions.

## Plugin Acceptance

Each official plugin must provide:

- Plugin manifest.
- State definitions.
- Transition matrix.
- Schema version.
- Validator list if quality gates are used.
- Example task input.
- E2E test.
- Migration notes for breaking changes.

## Operational Acceptance

Required before L1:

- Deployment guide.
- Monitoring dashboard.
- Alert rules.
- Runbook for top 5 incidents.
- Backup and restore procedure.
- Security baseline checklist.

## Open-Source Acceptance

Required before public L3:

- Apache 2.0 license.
- NOTICE file.
- CONTRIBUTING.md.
- CODE_OF_CONDUCT.md.
- SECURITY.md.
- API docs.
- Plugin SDK docs.
- ADR index.
- Release checklist.

