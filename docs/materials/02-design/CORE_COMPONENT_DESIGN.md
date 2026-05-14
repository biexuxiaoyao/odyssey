# Core Component Design

Version: v0.1
Status: Draft

## Purpose

This document decomposes Odyssey Core Runtime into implementable components.

## Component: Task Manager

Inputs:

- CreateTask request.
- Operator actions.
- Scheduler callbacks.

Outputs:

- Task state records.
- Lifecycle events.
- Scheduler enqueue requests.

Key rules:

- All task lifecycle changes emit events.
- Client-provided idempotency key is required for mutating API calls.
- Operator action must include actor and reason.

## Component: FSM Engine

Inputs:

- Plugin FSM definition.
- Current task state.
- Event trigger.
- Runtime context.

Outputs:

- Proposed transition.
- Transition event.
- Updated task state.

Key rules:

- Illegal transition fails closed.
- Guard evaluation must be side-effect free.
- Enter/exit hooks run inside runtime-managed execution envelope.
- Transition commit requires current lease token.

Minimal transition schema:

```text
from_state
to_state
trigger
guard_ref
action_ref
failure_policy
schema_version
```

## Component: Worker Lease Manager

Responsibilities:

- Acquire lease.
- Renew heartbeat.
- Expire stale lease.
- Fence stale worker from commit.

Lease fields:

- task_id
- lease_token
- worker_id
- acquired_at
- expires_at
- heartbeat_at

Commit rule:

- Every state transition commit must compare lease_token.

## Component: Idempotency Service

Responsibilities:

- Build invocation key.
- Persist invocation start.
- Persist invocation result.
- Deduplicate matching retries.
- Detect conflicting retry.

Invocation fields:

- invocation_id
- task_id
- state
- plugin_id
- tool_or_model
- input_hash
- output_hash
- side_effect_key
- status
- created_at
- completed_at

## Component: Event Store

Responsibilities:

- Append event.
- Query by task.
- Query by correlation ID.
- Support recovery replay.

Event order:

- Monotonic per task.
- Globally timestamped.
- Event ID referenced by checkpoint.

## Component: Checkpoint Manager

Checkpoint types:

- before_transition
- after_transition
- manual
- scheduled
- recovery_test

Checkpoint contents:

- FSM state.
- Task metadata.
- Plugin context.
- Knowledge version.
- Last event ID.
- Invocation output references.
- Recovery validation metadata.

## Component: Quality Gate Runtime

Responsibilities:

- Load validators from plugin.
- Execute validators.
- Aggregate results.
- Emit validation event.
- Return route decision.

Result fields:

- validator_id
- score
- threshold
- severity
- passed
- explanation
- suggested_action

## Component: Knowledge Layer

Responsibilities:

- Apply versioned writes.
- Freeze stable versions.
- Provide consistent snapshots.
- Run cross-reference validation.

Knowledge write rule:

- Knowledge writes participating in state transition must be committed atomically with the transition or explicitly staged and finalized.

## Component: DLQ Manager

Responsibilities:

- Create DLQ record.
- Store failure context.
- Expose operator actions.
- Schedule timed retry.

DLQ record fields:

- task_id
- failed_state
- error_type
- error_message
- retry_count
- last_checkpoint_id
- recent_event_ids
- context_snapshot_ref
- suggested_actions
- owner
- status

## Component: Plugin Runtime

Responsibilities:

- Load plugin manifest.
- Validate required interfaces.
- Enforce capability permissions.
- Provide SDK context.

Plugin cannot:

- Directly mutate task state.
- Directly commit events.
- Bypass invocation envelope for external side effects.

## Component: Observability

Responsibilities:

- Create trace per task execution.
- Propagate trace ID through events and logs.
- Expose runtime metrics.
- Redact secrets.

Minimum spans:

- task.create
- task.schedule
- worker.acquire_lease
- fsm.transition
- plugin.hook
- invocation.execute
- quality_gate.validate
- checkpoint.create
- checkpoint.restore
- dlq.enqueue

