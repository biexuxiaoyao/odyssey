# Odyssey

Odyssey is a durable orchestration platform for long-running intelligent tasks.

It is designed for AI agent workflows that need explicit state, recoverable checkpoints, audit events, idempotent external invocations, quality gates, and plugin-based domain adaptation.

## Current Status

Status: v0.1 engineering skeleton.

This repository currently contains:

- Go Core Runtime skeleton.
- In-memory store for local development.
- Minimal FSM execution loop.
- Event recording.
- Checkpoint creation.
- DLQ routing on execution failure.
- Hello-world plugin example.
- Project guidance materials under `docs/materials/`.

## Non-Goals For v0.1

- Production database implementation.
- Multi-tenant SaaS.
- Plugin marketplace.
- Visual workflow builder.
- Full AI model integration.

## Repository Layout

```text
cmd/
  odyssey-server/      API/control-plane entry point placeholder
  odyssey-worker/      Worker entry point placeholder
internal/
  checkpoint/          Checkpoint models
  dlq/                 Dead letter models
  events/              Event model
  fsm/                 Finite state machine engine
  idempotency/         Invocation key and record models
  plugins/             Plugin contracts
  runtime/             Runtime orchestration
  scheduler/           Scheduler/worker lease models
  store/               In-memory store
examples/
  plugins/hello-world/ Minimal plugin example
docs/
  materials/           Project guiding documents
```

## Quick Start

Go is required to build and test the project.

```bash
go test ./...
go run ./cmd/odyssey-worker
go run ./cmd/odysseyctl --store .odyssey-data tasks
go run ./cmd/odysseyctl --store .odyssey-data restore <task_id> <checkpoint_id>
go run ./cmd/odysseyctl --store .odyssey-data resume <task_id>
```

## Design Commitments

Odyssey's runtime must preserve these invariants:

- State transitions are explicit and auditable.
- Illegal transitions fail closed.
- Checkpoints reference event history.
- External side effects go through an idempotency envelope.
- Plugin code cannot mutate core state directly.
- DLQ items must contain enough context for operator action.

Read the guiding materials first:

- `docs/materials/总领说明.md`
- `docs/materials/00-governance/PROJECT_CHARTER.md`
- `docs/materials/01-requirements/PRD_CORE_RUNTIME.md`
- `docs/materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`
