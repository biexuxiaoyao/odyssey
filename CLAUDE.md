# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
go test ./...                          # run all tests
go test ./internal/fsm/ -run TestHook  # run a single test package/pattern
go run ./cmd/odyssey-worker            # demo end-to-end flow
go run ./cmd/odysseyctl --store .odyssey-data tasks          # list tasks
go run ./cmd/odysseyctl --store .odyssey-data restore <tid> <cid>
gofmt -w cmd internal examples         # format
```

The worker demo can use a file store instead of memory:
```bash
ODYSSEY_STORE_DIR=.odyssey-data go run ./cmd/odyssey-worker
```

## Architecture

**Module**: `github.com/odyssey-ai/odyssey` (Go 1.22, zero external dependencies)

Odyssey is a durable orchestration platform for AI agent and long-running intelligent tasks — a recoverable, auditable runtime with knowledge accumulation and quality gates.

### Core execution flow

```
CreateTask → [AcquireLease → Checkpoint(Before) → Guard → Hook chain → Plugin.Execute → State transition → Checkpoint(After)]* → ReleaseLease
```

- `Runtime` (`internal/runtime/runtime.go`): the base orchestrator — task lifecycle, lease fencing, idempotent plugin execution, checkpoint creation, DLQ routing.
- `IntegratedRuntime` (`internal/runtime/integrated.go`): extends Runtime with knowledge layer, guard evaluation, hook chains, quality gates, metrics, health, audit, and side-effect management. Each concern is split into its own file (`integrated_guard.go`, `integrated_knowledge.go`, etc.).

### FSM engine (`internal/fsm/`)

- `fsm.Definition` declares states, transitions, guards, and version.
- `fsm.Engine` drives execution via `Next(state)` to find valid transitions.
- `fsm.GuardRegistry` evaluates guard conditions before transitions proceed.
- `fsm.HookRegistry` runs enter/exit/transition hooks; failed hook chains roll back via `HookTransaction.Rollback()`.

### Plugin contract (`internal/plugins/`)

```go
type Plugin interface {
    Manifest() Manifest
    Definition() fsm.Definition
    Execute(ctx context.Context, ec ExecutionContext) error
}
```

Plugins are registered globally via `Register()` / `Lookup()`. They cannot mutate core state — only interact through `Plugin.Execute`. Compatibility is checked via SemVer.

### Event sourcing and recovery

- Events are append-only (`internal/events/`), 14 types covering lifecycle, state transitions, invocations, and leases.
- Checkpoints reference `LastEventID` for consistency verification.
- `RecoveryManager` (`internal/runtime/recovery.go`) replays events, validates consistency, and generates recovery plans (resume/restore/retry/manual).

### Idempotency

- Plugin invocations are deduplicated via SHA-256 key hashing.
- External side effects (`internal/idempotency/sideeffect.go`) go through an envelope that caches results and supports reconciliation with external systems.

### L1 feature toggle

`IntegratedRuntime` uses a `Config` struct to enable/disable each L1 feature independently: knowledge, guards, hooks, quality, metrics, health, audit, side effects.

## Design invariants (do not break)

- State transitions must be explicit and auditable; illegal transitions fail closed.
- Checkpoints must reference event history (by `LastEventID`).
- External side effects go through the idempotency envelope.
- Plugin code cannot mutate core state directly.
- DLQ items must contain enough context for operator action.
- Hook chain failures trigger reverse-order rollback of already-executed hooks.

## When changing runtime behavior

Read these first:
- `docs/materials/01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`
- `docs/materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`

Add or update an ADR when changing: public API, storage model, event schema, checkpoint format, plugin contract, security model, or recovery behavior.
