# Event Store Design

Version: v0.1
Status: Draft

## Purpose

The event store is Odyssey's immutable audit and recovery backbone.

## Event Requirements

Every important task operation must emit an event:

- Task created.
- Task scheduled.
- Worker lease acquired.
- State transition started.
- State transition committed.
- State transition rejected.
- Invocation started.
- Invocation completed.
- Invocation deduplicated.
- Checkpoint created.
- Checkpoint restored.
- Quality validation completed.
- Knowledge version written.
- DLQ enqueued.
- Operator decision recorded.

## Event Schema

```text
event_id
task_id
tenant_id
event_type
event_version
sequence_no
correlation_id
causation_id
trace_id
actor_type
actor_id
idempotency_key
payload_hash
payload
redaction_policy
created_at
```

## Ordering

Required:

- Strict sequence per task.
- Globally unique event ID.
- Checkpoint references last applied event ID.

## Storage

v0.1:

- PostgreSQL table with task_id and sequence_no indexes.
- Payload can be JSONB for early development.

Future:

- Event streaming projection.
- Analytical replica.
- Cold archive.

## Append Rules

- Events are append-only.
- Corrections are new events, not updates.
- Redaction must preserve event metadata and audit chain.
- Payload schema version must be explicit.

## Query Requirements

Required:

- Get events by task ID.
- Get events after sequence number.
- Get event by ID.
- Get audit events by actor.
- Get DLQ-related events.

## Recovery Use

Recovery process uses events to:

- Validate checkpoint.
- Replay post-checkpoint changes.
- Explain task route.
- Reconstruct operator decisions.

## Open Questions

| Question | Default |
|----------|---------|
| Should event payloads be encrypted field-level? | For sensitive fields, yes |
| Should events be exported to object storage? | L2 |
| Should event store be multi-tenant table or schema-separated? | Start with tenant_id, evolve as needed |

