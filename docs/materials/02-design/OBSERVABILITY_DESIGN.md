# Observability Design

Version: v0.1
Status: Draft

## Purpose

Odyssey cannot be production-ready without visibility into task progress, state drift, retries, checkpoints, DLQ, and worker health.

## Standards

- OpenTelemetry for traces and metrics where possible.
- Structured JSON logs.
- Stable metric names.
- Trace ID propagated into events and logs.

## Required Metrics

### Task Runtime

- odyssey_tasks_total
- odyssey_active_tasks
- odyssey_task_duration_seconds
- odyssey_task_failures_total

### FSM

- odyssey_fsm_transitions_total
- odyssey_fsm_transition_errors_total
- odyssey_fsm_transition_duration_seconds
- odyssey_fsm_illegal_transition_total

### Scheduler and Worker

- odyssey_queue_depth
- odyssey_worker_active
- odyssey_worker_heartbeat_missed_total
- odyssey_worker_lease_conflicts_total

### Checkpoint

- odyssey_checkpoints_created_total
- odyssey_checkpoint_restore_total
- odyssey_checkpoint_restore_failed_total
- odyssey_checkpoint_size_bytes

### Idempotency

- odyssey_invocations_total
- odyssey_invocation_dedup_hits_total
- odyssey_invocation_conflicts_total

### Knowledge

- odyssey_knowledge_writes_total
- odyssey_knowledge_conflicts_total
- odyssey_knowledge_rollback_total

### DLQ

- odyssey_dlq_depth
- odyssey_dlq_oldest_age_seconds
- odyssey_dlq_retries_total

## Required Logs

Log fields:

- timestamp
- level
- service
- task_id
- tenant_id
- plugin_id
- state
- event_id
- trace_id
- message
- error_type

## Required Traces

Minimum spans:

- task.create
- task.schedule
- worker.acquire_lease
- fsm.transition
- plugin.execute_hook
- invocation.execute
- quality_gate.validate
- checkpoint.create
- checkpoint.restore
- dlq.enqueue

## Health Checks

Endpoints:

- `/health/live`
- `/health/ready`
- `/health/startup`
- `/health/detailed`

Detailed checks:

- Database connectivity.
- Redis connectivity.
- Event store append.
- Worker heartbeat.
- Queue access.
- Plugin registry access.

## Alerts

Required:

- DLQ depth above threshold.
- Oldest DLQ age above threshold.
- Restore failures.
- Illegal transition rate.
- Worker heartbeat missed.
- Queue backlog growing.
- Knowledge conflict spike.
- Event store write failures.

## To Do

- Define Grafana dashboard JSON.
- Define Prometheus alert rules.
- Define log retention policy.
- Define trace sampling policy.

