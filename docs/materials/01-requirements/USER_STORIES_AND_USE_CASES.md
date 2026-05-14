# User Stories and Use Cases

Version: v0.1
Status: Draft

## Persona: AI Platform Engineer

### Story: Define a Long-Running Task

As an AI platform engineer, I want to define a domain workflow as an FSM plugin so that business logic stays outside the runtime core.

Acceptance:

- Plugin declares states, transitions, guards, and hooks.
- Runtime validates plugin definition at registration time.
- Runtime rejects illegal transitions at execution time.

### Story: Migrate a Fragile Agent Loop

As an AI platform engineer, I want to wrap an existing agent loop with Odyssey's task runtime so that retries and crashes no longer corrupt the workflow.

Acceptance:

- Each external invocation is wrapped with idempotency metadata.
- Task can resume from checkpoint.
- Event history shows each step.

## Persona: Operator / SRE

### Story: Recover From Worker Crash

As an operator, I want a task to recover after a worker crash so that long-running work is not lost.

Acceptance:

- Worker lease expires.
- New worker picks up the task.
- Runtime restores latest safe checkpoint.
- No duplicated committed side effects occur.

### Story: Inspect DLQ Item

As an operator, I want to inspect a dead letter task so that I can make a safe decision.

Acceptance:

- DLQ item shows error type, retry history, context snapshot, checkpoint, recent events, and suggested actions.
- Operator can retry, downgrade, pause, cancel, or mark for human decision.
- Operator decision is written to audit log.

## Persona: Plugin Developer

### Story: Add a Validator

As a plugin developer, I want to add a validator so that a domain-specific quality gate can influence task progression.

Acceptance:

- Validator receives a consistent task and knowledge snapshot.
- Validator returns score, severity, explanation, and suggested action.
- Runtime records validation result.

### Story: Version Plugin Schema

As a plugin developer, I want to version my plugin's state and knowledge schema so that running tasks can migrate safely.

Acceptance:

- Plugin declares schema version.
- Runtime detects incompatible changes.
- Migration hook can be registered.

## Persona: Security Reviewer

### Story: Audit Task Change

As a security reviewer, I want to see who changed task state and why so that I can verify compliance.

Acceptance:

- Audit event includes actor, action, target, timestamp, trace ID, previous value, new value, and reason.
- Sensitive payloads are redacted or encrypted according to policy.

## Primary Use Cases

### Use Case 1: Start and Run a Task

Flow:

1. User creates a task with plugin ID and input.
2. Runtime validates plugin compatibility.
3. Runtime writes task created event.
4. Scheduler enqueues task.
5. Worker acquires lease.
6. FSM enters initial state.
7. Runtime creates checkpoint.
8. Plugin executes state hook through idempotency envelope.
9. Quality gate validates output if configured.
10. Runtime commits state transition and event.

### Use Case 2: Pause and Resume

Flow:

1. Operator requests pause.
2. Runtime writes pause requested event.
3. Worker reaches safe checkpoint.
4. Task status becomes paused.
5. Operator requests resume.
6. Runtime validates checkpoint.
7. Scheduler re-enqueues task.

### Use Case 3: Retry After LLM Failure

Flow:

1. LLM call times out.
2. Invocation record is marked failed.
3. Retry policy schedules retry.
4. Runtime reuses invocation key.
5. If previous output was committed, runtime reuses it.
6. If no output was committed, runtime calls model again.
7. Result is validated before state commit.

### Use Case 4: Knowledge Version Rollback

Flow:

1. Validator detects inconsistency.
2. Runtime blocks state transition.
3. Knowledge layer identifies latest stable frozen version.
4. Runtime creates rollback event.
5. Task resumes from safe checkpoint.

### Use Case 5: Human Intervention

Flow:

1. Quality gate returns require_human.
2. Task moves to waiting_human status.
3. Operator reviews context, event history, and suggested actions.
4. Operator chooses resolution.
5. Runtime records decision and resumes or ends task.

## Edge Cases To Preserve

- Worker dies after tool side effect but before state commit.
- Worker dies after checkpoint but before event write.
- LLM returns different output on retry.
- Plugin version changes while task is running.
- Knowledge version is rolled back while another task references it.
- DLQ retry succeeds after downgrade.
- Operator cancels task while worker is executing state hook.

