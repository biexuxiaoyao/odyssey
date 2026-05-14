# Runtime v0.1 Architecture

Odyssey v0.1 starts with a small local runtime loop:

1. Create task.
2. Validate plugin FSM definition.
3. Persist task.
4. Append task event.
5. Worker loads task.
6. Worker creates before-transition checkpoint.
7. Plugin executes state hook.
8. Runtime commits state transition event.
9. Worker creates after-transition checkpoint.
10. Runtime marks task complete or sends failures to DLQ.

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
