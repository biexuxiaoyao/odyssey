# API Spec Draft

Version: v0.1
Status: Draft placeholder

## Purpose

This document defines the initial API surface. It is not yet a full OpenAPI document. When the engineering repository is created, this should become machine-readable OpenAPI or protobuf.

## API Principles

- All mutation requests require authentication.
- All mutation requests accept or generate idempotency keys.
- All operator actions require actor and reason.
- All responses include request ID and trace ID.

## Task APIs

```text
POST   /v1/tasks
GET    /v1/tasks
GET    /v1/tasks/{task_id}
POST   /v1/tasks/{task_id}:start
POST   /v1/tasks/{task_id}:pause
POST   /v1/tasks/{task_id}:resume
POST   /v1/tasks/{task_id}:cancel
POST   /v1/tasks/{task_id}:retry
POST   /v1/tasks/{task_id}:archive
```

## Event APIs

```text
GET /v1/tasks/{task_id}/events
GET /v1/events/{event_id}
```

## Checkpoint APIs

```text
GET  /v1/tasks/{task_id}/checkpoints
GET  /v1/checkpoints/{checkpoint_id}
POST /v1/tasks/{task_id}:restore
```

## DLQ APIs

```text
GET  /v1/dlq
GET  /v1/dlq/{dlq_id}
POST /v1/dlq/{dlq_id}:retry
POST /v1/dlq/{dlq_id}:pause
POST /v1/dlq/{dlq_id}:cancel
POST /v1/dlq/{dlq_id}:resolve
```

## Plugin APIs

```text
POST /v1/plugins
GET  /v1/plugins
GET  /v1/plugins/{plugin_id}
POST /v1/plugins/{plugin_id}:enable
POST /v1/plugins/{plugin_id}:disable
```

## Audit APIs

```text
GET /v1/audit/events
GET /v1/audit/actors/{actor_id}/events
```

## Health APIs

```text
GET /health/live
GET /health/ready
GET /health/startup
GET /health/detailed
```

## Required Headers

```text
Authorization: Bearer <token>
Idempotency-Key: <key>     # required for mutation
X-Request-ID: <id>         # optional client-provided
```

## To Do

- Convert to OpenAPI.
- Define request and response schemas.
- Define error model.
- Define pagination.
- Define RBAC permissions per endpoint.

