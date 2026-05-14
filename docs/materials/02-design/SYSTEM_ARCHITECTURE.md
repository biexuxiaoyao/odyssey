# System Architecture

Version: v0.1
Status: Draft

## Architecture Goal

Odyssey architecture must make long-running intelligent tasks durable, recoverable, auditable, and extensible through plugins.

## High-Level Layers

```text
Clients / Operators / Plugins
          |
API Gateway / CLI / SDK
          |
Control Plane
  - Auth and RBAC
  - Task management
  - Plugin registry
  - Operator actions
          |
Runtime Plane
  - FSM engine
  - Scheduler
  - Worker lease manager
  - Idempotency envelope
  - Quality gate runtime
  - Checkpoint manager
          |
Data Plane
  - Event store
  - Task state store
  - Checkpoint store
  - Knowledge version store
  - DLQ store
          |
Observability and Security Plane
  - Metrics
  - Logs
  - Traces
  - Audit
  - Secrets
```

## Core Components

### API Gateway

Responsibilities:

- Expose REST/gRPC APIs.
- Authenticate requests.
- Enforce RBAC.
- Attach request ID and trace ID.
- Accept idempotency keys for client-originated mutations.

### Task Manager

Responsibilities:

- Own task lifecycle.
- Validate task input.
- Create initial task records.
- Emit lifecycle events.
- Coordinate operator actions.

### Plugin Registry

Responsibilities:

- Register plugin manifests.
- Validate plugin compatibility.
- Pin plugin version per task.
- Load plugin-defined FSM, validators, knowledge schema, and tools.

### FSM Engine

Responsibilities:

- Load state machine definition from plugin.
- Enforce legal transitions.
- Evaluate guards.
- Execute hooks through runtime-managed envelopes.
- Persist transitions.

### Scheduler

Responsibilities:

- Pick runnable tasks.
- Apply priority and fairness.
- Assign tasks to workers.
- Handle deadlines, timeouts, and retry schedules.

### Worker Runtime

Responsibilities:

- Acquire task lease.
- Execute FSM state.
- Send heartbeat.
- Create checkpoints.
- Commit events and state transitions.
- Release lease.

### Idempotency Service

Responsibilities:

- Generate and validate invocation keys.
- Store input and output hashes.
- Deduplicate retries.
- Record external side effects.
- Provide replay/reuse decisions during recovery.

### Event Store

Responsibilities:

- Append immutable events.
- Provide task history queries.
- Support recovery replay.
- Provide audit trail.

### Checkpoint Manager

Responsibilities:

- Create before/after checkpoints.
- Store serialized runtime and plugin context.
- Validate checkpoint against event history.
- Restore checkpoint safely.

### Knowledge Layer

Responsibilities:

- Store versioned domain knowledge.
- Provide snapshots to plugins and validators.
- Enforce frozen versions.
- Validate cross-reference consistency.

### Quality Gate Runtime

Responsibilities:

- Execute validators.
- Aggregate scores.
- Decide next action.
- Emit validation events.

### DLQ Manager

Responsibilities:

- Store failed task context.
- Surface retry history.
- Provide operator actions.
- Schedule timed retry or auto-pause.

## Storage Baseline

v0.1 default:

- PostgreSQL for task metadata, event store, checkpoints metadata, DLQ, plugin registry.
- Object storage or filesystem-compatible blob store for large checkpoint payloads.
- Redis for leases, hot task cache, and short-lived coordination.

Future:

- ClickHouse or analytical store for high-volume audit analytics.
- S3/MinIO for cold checkpoint archive.
- NATS/Kafka for high-throughput event streaming if needed.

## Deployment Baseline

v0.1:

- Single cluster.
- API service.
- Worker deployment.
- PostgreSQL.
- Redis.
- Optional object storage.

L2:

- Multi-tenant namespace isolation.
- Horizontal worker scaling.
- HA PostgreSQL.
- Backup/restore automation.

## Communication

Initial:

- API to control plane: REST.
- Runtime internal calls: in-process interfaces or gRPC depending on implementation.
- Worker coordination: database leases plus Redis acceleration.

Rule:

- Architecture must not assume a specific message bus for correctness. Correctness lives in persisted state, leases, and events.

## Consistency Model

Required:

- State transitions are transactional with event append.
- Knowledge writes tied to transition must commit atomically or be rolled back.
- Checkpoint must reference event position.
- Worker commits require current lease token.

## Failure Model

Odyssey assumes:

- Workers can die at any point.
- LLM calls can timeout or return inconsistent outputs.
- External tools can succeed when Odyssey does not receive response.
- Network partitions can delay heartbeat.
- Plugin code can fail.
- Operators can make mistakes.

Architecture must fail closed when state safety is unclear.

## Security Model

Required:

- All external mutations authenticated.
- All operator actions audited.
- Plugin capabilities declared.
- Secrets redacted from logs.
- Tenant/workspace ID included in data access checks.

## Open Design Questions

| Question | Default |
|----------|---------|
| REST vs gRPC public API | REST first, gRPC later if needed |
| Queue backend | DB/Redis initially with replaceable interface |
| Checkpoint payload location | DB for small payloads, object storage for large payloads |
| Plugin sandbox | Process boundary by L2, contract tests in v0.1 |

