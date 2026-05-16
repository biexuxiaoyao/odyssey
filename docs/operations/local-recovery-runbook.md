# Local Recovery Runbook

Status: v0.2.1 local procedure
Last updated: 2026-05-16

## Scope

This runbook covers local recovery for the file-backed Odyssey runtime. It is intended for development and smoke validation with `.odyssey-data`, not production disaster recovery.

Use this procedure when a task is failed, paused, or needs to be restored after a local server or worker restart.

## Preconditions

- Use the repository Makefile so the local Go binary and build cache are consistent.
- Stop active local workers before restoring a task from a checkpoint.
- Do not restore a task while it is `running`; runtime restore rejects this state to avoid state pollution.
- A checkpoint is restorable only when it references an event that still exists in the event store.

## Inspect State

Start the local API server:

```bash
make restart-server
```

Check server health:

```bash
make smoke
```

List tasks from the durable file store:

```bash
make ctl
```

Inspect a specific task:

```bash
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data show <task_id>
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data events <task_id>
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data checkpoints <task_id>
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data dlq <task_id>
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data invocations <task_id>
```

## Restore From Checkpoint

Choose a checkpoint for the target task. Prefer the latest checkpoint whose `lastEventId` is present in the task event log.

Restore the task:

```bash
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data restore <task_id> <checkpoint_id>
```

Expected result:

- Task `Status` becomes `paused`.
- Task `CurrentState` becomes the checkpoint state.
- A `task.restored` event is appended with the checkpoint and event reference.

The restored task intentionally does not auto-run. This leaves an explicit operator inspection point before execution continues.

## Resume And Run

Resume the paused task:

```bash
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data resume <task_id>
```

Expected result:

- Task `Status` becomes `pending`.
- A `task.resumed` event is appended.

Run the task from the API or console:

```bash
curl -fsS -X POST http://127.0.0.1:8088/api/tasks/<task_id>/run
```

Verify the final state:

```bash
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data show <task_id>
GOCACHE=.cache/go-build /Users/xuyao/.local/go/bin/go run ./cmd/odysseyctl --store .odyssey-data events <task_id>
```

## Operator Actions

The browser console and HTTP API support local operator actions:

- `POST /api/tasks/<task_id>/restore`
- `POST /api/tasks/<task_id>/resume`
- `POST /api/tasks/<task_id>/retry`
- `POST /api/tasks/<task_id>/cancel`
- `GET /api/tasks/<task_id>/dlq/<item_id>`
- `POST /api/tasks/<task_id>/dlq/<item_id>`

Current cancel behavior:

- `pending`, `paused`, and `failed` tasks can be canceled.
- `running` tasks are rejected until worker context cancellation support exists.
- `done` and already `canceled` tasks are rejected.
- A canceled task cannot be run.

## Required Verification

Run these commands after recovery-related code changes:

```bash
make fmt
make test
make restart-server
make smoke
make stop-server
```

The automated suite includes:

- Restore fails closed when a checkpoint has no event reference.
- Restore and resume survive reopening the `FileStore`.
- Event replay consistency validates after restore and resume.
- Concurrent runs are guarded by the active lease.
- Restore is rejected while a task is running.
