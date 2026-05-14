# Idempotency and State Consistency

Version: v0.1
Status: Mandatory draft

## Purpose

This document defines the consistency contract that keeps Odyssey safe for long-running AI tasks.

If this design is not implemented and tested, Odyssey cannot claim production readiness.

## Core Rule

No external model call, tool call, knowledge write, or state transition may be committed without an idempotency and audit envelope.

## Invocation Key

Invocation key should be derived from:

```text
task_id
plugin_id
plugin_version
fsm_state
transition_attempt
operation_type
operation_name
normalized_input_hash
model_or_tool_identity
model_parameters_hash
knowledge_version
```

Client-originated mutation APIs must also accept a client idempotency key.

## Input Hash

Input hash must include:

- Prompt template version if LLM call.
- Normalized input variables.
- Tool arguments.
- Relevant knowledge version.
- Relevant task context version.
- Model or tool configuration.

Input hash must not include:

- Non-deterministic timestamps unless semantically part of input.
- Secret values in plaintext.

## Output Signature

Output signature includes:

- output_hash
- output_schema_version
- generated_at
- model_or_tool_response_metadata
- persisted_blob_ref if output is large

## Commit Protocol

Recommended state transition protocol:

1. Worker acquires lease.
2. Runtime creates `before_transition` checkpoint.
3. Runtime appends `transition_started` event.
4. Plugin hook executes through invocation envelope.
5. Runtime records invocation result.
6. Quality gate executes if configured.
7. Runtime stages knowledge writes.
8. Runtime validates staged writes.
9. Runtime commits event, state transition, and knowledge version atomically where possible.
10. Runtime creates `after_transition` checkpoint.
11. Worker releases or renews lease.

## Recovery Protocol

On recovery:

1. Load task state.
2. Load latest checkpoint.
3. Verify checkpoint last_event_id is present in event store.
4. Replay events after checkpoint if any.
5. Validate lease is expired or owned by current worker.
6. Validate plugin version compatibility.
7. Validate knowledge version references.
8. Inspect in-flight invocation records.
9. Reuse committed output if input hash matches.
10. Reconcile external side effects if needed.
11. Resume from safe state or move to DLQ if uncertain.

## External Side Effects

External side effects include:

- LLM calls whose outputs are used for state or knowledge.
- Tool calls that mutate files, databases, tickets, cloud resources, repositories, or external APIs.
- Human decisions that change route or state.

Each side effect should have:

- side_effect_key
- provider
- request hash
- response hash or external reference
- status
- reconciliation strategy

## Knowledge Consistency

Rules:

- A task reads from a declared knowledge snapshot.
- Writes create a new knowledge version.
- Frozen versions are immutable.
- Cross-version references must be validated.
- Rollback requires impact scan.

## State/Event/Checkpoint Invariant

Required invariant:

```text
Task.current_state
  must be derivable from EventStore(task_id)
  and must be compatible with latest valid Checkpoint(task_id)
```

If the invariant fails:

- Stop execution.
- Emit consistency_error event if possible.
- Move task to DLQ or waiting_operator.
- Do not guess.

## Lease Fencing Invariant

Required invariant:

```text
Only the worker with the current lease_token may commit a state transition.
```

If a stale worker attempts commit:

- Reject commit.
- Emit stale_worker_commit_rejected event.

## Plugin Contract

Plugins must:

- Use SDK for state mutation.
- Use SDK for external invocations.
- Declare knowledge writes.
- Declare validator outputs.
- Serialize plugin context for checkpoint.

Plugins must not:

- Mutate core tables directly.
- Write events directly.
- Store hidden task progress outside runtime.
- Perform side effects without runtime wrapper.

## Required Tests

- Same invocation retried returns cached committed output.
- Same invocation with different input hash is treated as new invocation.
- Worker crash before transition commit.
- Worker crash after external side effect but before event append.
- Stale worker commit rejected by lease token.
- Checkpoint references missing event and restore fails closed.
- Plugin version incompatibility blocks resume.
- Knowledge rollback detects cross-reference impact.

## Open Questions

| Question | Default |
|----------|---------|
| Should invocation cache TTL be configurable per operation? | Yes |
| Should every LLM output be stored forever? | Store signed reference; retention policy decides payload |
| Should side effect reconciliation be plugin-specific? | Yes, but core defines required interface |

