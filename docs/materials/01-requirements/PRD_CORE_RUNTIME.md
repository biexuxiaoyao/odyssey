# PRD: Odyssey Core Runtime

Version: v0.1
Status: Draft

## Product Summary

Odyssey Core Runtime provides durable orchestration for long-running intelligent tasks. It lets a task move through explicit states, record every important event, checkpoint recoverable state, guard against duplicate external effects, accumulate versioned knowledge, and route quality failures to retry, downgrade, or human review.

## Goals

1. Run one long-running domain workflow continuously for 30 days.
2. Prevent unrecoverable state drift.
3. Make every state-changing operation auditable.
4. Allow failed tasks to be inspected and resumed safely.
5. Provide stable plugin boundaries for domain logic.
6. Provide enough observability for production operation.

## Non-Goals

1. Full multi-tenant SaaS in v0.1.
2. Visual workflow builder in v0.1.
3. Plugin marketplace in v0.1.
4. Billing system in v0.1.
5. Replacing all DAG and durable workflow engines.

## Core Capabilities

### Durable Task Runtime

Required:

- Create task.
- Start task.
- Pause task.
- Resume task.
- Cancel task.
- Retry task.
- Fail task.
- Archive task.
- Query task state.
- Query task event history.

Task must include:

- Task ID.
- Plugin ID and version.
- Tenant or workspace ID.
- Current FSM state.
- Status.
- Priority.
- Deadline or timeout if provided.
- Retry policy.
- Created/updated timestamps.
- Current checkpoint ID.

### FSM Engine

Required:

- Explicit finite states.
- Explicit transition matrix.
- Guard conditions.
- Enter/exit/transition hooks.
- Runtime rejection of illegal transitions.
- State definition version.
- State transition persistence.

Acceptance:

- Illegal transition is rejected and recorded.
- Every accepted transition emits an event.
- Recovery resumes from a valid FSM state.

### Event Store

Required:

- Append-only event records.
- Event type and schema version.
- Causation ID and correlation ID.
- Actor identity.
- Idempotency key.
- Payload hash.
- Timestamp.
- Trace ID.

Acceptance:

- Task history can be reconstructed from events.
- Operator can query all events for a task.
- Security-sensitive events are auditable.

### Checkpoint and Recovery

Required:

- Checkpoint before and after critical state transitions.
- Checkpoint includes FSM state, task context, plugin context, knowledge version, invocation output signatures, and recovery metadata.
- Restore from checkpoint.
- Validate restored state against latest event log.

Acceptance:

- Process kill during state execution can recover without duplicate side effects.
- Checkpoint restore test is automated.

### Idempotency Envelope

Required:

- Invocation key generation.
- Input hash.
- Output hash.
- External side effect record.
- Deduplication lookup.
- Retry-safe execution wrapper.

Acceptance:

- Retried LLM/tool invocation cannot commit duplicate conflicting writes.
- Recovered task can reuse previously completed invocation output when input hash matches.

### Knowledge Layer

Required:

- Domain plugin provides knowledge schema.
- Knowledge version is associated with task progress.
- Writes are transactional relative to task state transition.
- Frozen knowledge versions can be read but not mutated.
- Cross-reference validation hook exists.

Acceptance:

- Knowledge rollback does not leave ghost references.
- Quality gate can validate against a consistent knowledge snapshot.

### Quality Gate Runtime

Required:

- Validator plugin interface.
- Parallel or sequential validator execution.
- Weighted scoring.
- Thresholds.
- Failure actions: retry, downgrade, require human, fail, skip if allowed.
- Validation result audit.

Acceptance:

- Failed validation can route to a deterministic next action.
- Validation result is queryable and tied to task event history.

### Worker and Scheduler

Required:

- Task queue.
- Worker lease.
- Heartbeat.
- Timeout.
- Retry policy.
- Dead letter queue.
- Priority handling.

Acceptance:

- Worker crash releases or expires lease.
- Another worker can resume safely from checkpoint.
- DLQ item has enough context for operator action.

### Operator Interface

v0.1 minimum:

- Task list.
- Task detail.
- Event history.
- Checkpoint list.
- DLQ list.
- Retry/pause/resume/cancel controls.

This can start as CLI/API and later become Web UI.

### Observability

Required:

- Structured logs.
- Metrics.
- Trace IDs.
- Health endpoints.

Minimum metrics:

- Active tasks.
- State transitions total.
- State transition errors.
- Queue depth.
- Worker heartbeat misses.
- Checkpoint creation count.
- Checkpoint restore count.
- DLQ depth.
- Invocation dedup hits.
- Knowledge write conflicts.

### Security

v0.1 required:

- API key authentication.
- Basic RBAC.
- Audit log for state-changing operations.
- Secret redaction in logs.

Later:

- OAuth2/OIDC.
- mTLS.
- Fine-grained tenant isolation.
- Encryption policy.

## User Stories

1. As a platform engineer, I can define a domain task as an FSM plugin and run it without changing the runtime core.
2. As an operator, I can inspect a failed long-running task and decide whether to retry, downgrade, pause, or cancel.
3. As an SRE, I can kill a worker and verify the task recovers without duplicate side effects.
4. As a security reviewer, I can trace who changed a task state and why.
5. As a plugin developer, I can define validators that influence the next task action.
6. As a product owner, I can verify that a 30-day run had no unrecoverable state drift.

## Acceptance Criteria

L1 Core Runtime passes when:

- One domain plugin completes or continuously runs a 30-day validation.
- Recovery tests pass after worker kill, process restart, transient model failure, and DB reconnect.
- All state-changing operations are auditable.
- DLQ items are actionable.
- Idempotency tests prove duplicate invocation protection.
- Basic dashboards and alerts exist.

## Open Product Questions

| Question | Default |
|----------|---------|
| Should v0.1 include Web UI? | CLI/API first, thin Web UI if time allows |
| Should knowledge layer be mandatory for every plugin? | Optional interface, mandatory if plugin declares persistent knowledge |
| Should scheduler use external queue first? | Start simple, keep queue abstraction replaceable |

