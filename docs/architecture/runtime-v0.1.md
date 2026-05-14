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

