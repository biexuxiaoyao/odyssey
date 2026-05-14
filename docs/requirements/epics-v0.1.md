# v0.1 Engineering Epics

## Epic 1: Task Lifecycle

- Create task.
- Query task.
- Start task.
- Complete task.
- Fail task.

## Epic 2: Persistent FSM Engine

- Define states and transitions.
- Validate illegal transitions.
- Persist state changes.

## Epic 3: Event Store

- Append events.
- Query by task.
- Use event history for audit.

## Epic 4: Checkpoint and Recovery

- Create before/after checkpoints.
- Restore from latest checkpoint.
- Fail closed on invalid checkpoint.

## Epic 5: Idempotency Envelope

- Generate invocation key.
- Record input/output hash.
- Deduplicate retry.

## Epic 6: Worker Scheduler

- Worker lease.
- Heartbeat.
- Stale worker fencing.

## Epic 7: DLQ and Operator Action

- Route failed task to DLQ.
- Store context.
- Retry/pause/cancel actions.

## Epic 8: Plugin SDK

- FSM plugin interface.
- Validator interface.
- Knowledge schema interface.

## Epic 9: Observability

- Structured logs.
- Metrics.
- Trace IDs.
- Health endpoints.

## Epic 10: First Real Plugin

- Game AI or code refactoring plugin.
- E2E task.
- Fault injection test.

