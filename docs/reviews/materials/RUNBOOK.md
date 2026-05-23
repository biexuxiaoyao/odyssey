# Runbook

Version: v0.1
Status: Draft template

## Purpose

This runbook gives operators a starting point for handling common Odyssey incidents.

## Incident: Task Stuck

Symptoms:

- Task remains in same state longer than expected.
- No heartbeat update.
- Queue depth may grow.

Checks:

- Inspect task detail.
- Inspect worker lease.
- Inspect recent events.
- Inspect latest checkpoint.

Actions:

- If worker lease expired, requeue task.
- If active worker is healthy, wait or inspect plugin logs.
- If consistency uncertainty exists, move to DLQ and require operator review.

## Incident: DLQ Backlog Growing

Symptoms:

- DLQ depth alert.
- Oldest DLQ age increasing.

Checks:

- Group by error_type.
- Identify affected plugin.
- Inspect retry history.
- Inspect recent deployment changes.

Actions:

- Pause affected plugin if systemic.
- Retry safe transient errors.
- Downgrade or require human for quality failures.
- Open incident if state consistency errors appear.

## Incident: Checkpoint Restore Failure

Symptoms:

- Restore failure alert.

Checks:

- Check checkpoint checksum.
- Check last_event_id exists.
- Check plugin version compatibility.
- Check knowledge version exists.

Actions:

- Do not force resume.
- Restore from previous checkpoint if validated.
- Move task to DLQ if no safe checkpoint exists.
- File bug with event and checkpoint references.

## Incident: Illegal Transition

Symptoms:

- Illegal transition alert.

Checks:

- Inspect transition request.
- Inspect FSM plugin version.
- Inspect previous state.
- Inspect operator or plugin actor.

Actions:

- Reject transition.
- Pause task if repeated.
- Disable plugin version if systemic.

## Incident: Knowledge Conflict

Symptoms:

- Knowledge conflict alert.

Checks:

- Inspect conflicting versions.
- Inspect cross-references.
- Inspect task state that produced write.

Actions:

- Run rollback impact scan.
- Route to human if semantic conflict cannot be resolved.
- Resume from last stable frozen version.

## Incident: Worker Crash Loop

Symptoms:

- Worker restarts repeatedly.
- Leases expire.

Checks:

- Inspect worker logs.
- Inspect resource limits.
- Inspect plugin causing crash.

Actions:

- Pause affected tasks.
- Disable plugin if needed.
- Scale workers only after root cause is understood.

