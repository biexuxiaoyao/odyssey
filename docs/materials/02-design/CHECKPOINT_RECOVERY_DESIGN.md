# Checkpoint and Recovery Design

Version: v0.1
Status: Draft

## Purpose

Checkpoint and recovery make long-running tasks resilient to worker crashes, restarts, timeouts, and transient infrastructure failure.

## Checkpoint Types

| Type | Purpose |
|------|---------|
| before_transition | Safe point before state-changing work |
| after_transition | Safe point after committed transition |
| scheduled | Periodic durability point |
| manual | Operator-requested save point |
| recovery_test | Synthetic restore validation |

## Checkpoint Contents

Required:

- checkpoint_id
- task_id
- tenant_id
- checkpoint_type
- fsm_state
- fsm_definition_version
- plugin_id
- plugin_version
- task_context_ref
- plugin_context_ref
- knowledge_version
- last_event_id
- last_sequence_no
- invocation_refs
- created_by
- created_at
- checksum

## Payload Storage

Small payload:

- Store inline in DB.

Large payload:

- Store in blob/object storage.
- Store reference and checksum in DB.

## Restore Validation

Before restore:

- Check payload checksum.
- Validate event continuity.
- Validate plugin compatibility.
- Validate knowledge version exists.
- Validate no active lease conflict.
- Validate external dependency freshness if plugin requires it.

## Restore Outcomes

| Condition | Outcome |
|-----------|---------|
| Valid checkpoint and events | Resume |
| Checkpoint valid but plugin incompatible | Waiting for migration or DLQ |
| Checkpoint/event mismatch | DLQ consistency_error |
| Knowledge version missing | DLQ knowledge_missing |
| Active lease conflict | Do not restore |

## Recovery Tests

Required automated tests:

- Restore latest checkpoint.
- Restore from before_transition after crash.
- Restore from after_transition after crash.
- Restore fails closed on checksum mismatch.
- Restore fails closed on event mismatch.
- Restore after worker lease expiration.

## Operational Requirements

- Daily automated restore test in production-like environment.
- Operator can list checkpoints.
- Operator can request restore to a checkpoint when safe.
- Restore action is audited.

