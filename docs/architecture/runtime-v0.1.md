# Runtime v0.1 Architecture

Odyssey v0.1 starts with a small local runtime loop:

1. Create task.
2. Validate plugin FSM definition.
3. Persist task.
4. Append task event.
5. Worker loads task.
6. Worker acquires a task lease with a fencing token.
7. Worker creates before-transition checkpoint.
8. Plugin executes state hook.
9. Runtime records invocation completion, failure, or deduplication.
10. Runtime commits state transition event through the active lease token.
11. Worker creates after-transition checkpoint.
12. Runtime marks task complete or sends failures to DLQ.
13. Worker releases the task lease.

This is intentionally narrow. The first engineering milestone is correctness of state progression and audit, not distributed scale.

## Checkpoint Restore

The v0.1 restore path is intentionally conservative:

1. Operator or test calls `RestoreTask` with task ID and checkpoint ID.
2. Runtime loads the task.
3. Runtime loads the checkpoint and verifies it belongs to the task.
4. Runtime verifies the checkpoint references an existing event ID.
5. Runtime sets task state to the checkpoint state.
6. Runtime moves the task to `paused` so an operator can inspect before continuing.
7. Runtime appends a `task.restored` event with previous state, target state, reason, and checkpoint event reference.

Restore fails closed if the checkpoint does not reference a valid event.

## Resume After Restore

Resume is a separate operator action:

1. Operator inspects the restored paused task.
2. Operator calls `ResumeTask` with task ID and reason.
3. Runtime verifies the task is paused.
4. Runtime verifies the task plugin is registered and the current state still exists in the plugin FSM.
5. Runtime moves the task back to `pending`.
6. Runtime appends a `task.resumed` event.
7. A worker can then acquire a lease and continue from the current state.

Workers refuse to run paused tasks. This keeps restore and resume as two explicit audit points instead of allowing a restored task to continue before inspection.

## Invocation Idempotency

Plugin execution is wrapped in an invocation envelope:

1. Runtime derives an invocation key from task ID, plugin ID, plugin version, state, and normalized input hash.
2. Runtime checks whether the same invocation already completed.
3. If completed, runtime emits `invocation.deduped` and skips plugin execution.
4. If not completed, runtime records `invocation.started`.
5. Runtime executes the plugin.
6. Runtime records `invocation.completed` or `invocation.failed`.

This is the first step toward retry-safe LLM and tool execution.

## Worker Lease and Fencing

`RunTask` acquires a lease before mutating task state. The store rejects task updates unless the caller provides the active lease token.

This prevents a stale worker from committing a state transition after another worker has taken over the task.

Current v0.1 lease behavior:

1. Runtime creates a lease token and worker ID.
2. Store accepts the lease if no active unexpired lease exists.
3. Store rejects competing active leases.
4. Store allows takeover after lease expiration.
5. Task state updates from worker execution must pass `UpdateTaskWithLease`.
6. Runtime renews the lease at loop and commit boundaries.
7. Runtime emits `lease.acquired`, `lease.renewed`, `lease.rejected`, and `lease.released` events.

The current implementation uses explicit renewal points rather than a background ticker. A later worker runtime can add periodic heartbeat while long-running plugin calls are in flight.
