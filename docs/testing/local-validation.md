# Local Validation

## Commands

```bash
go test ./...
go run ./cmd/odyssey-worker
```

Expected worker output:

```text
task=<id> status=done state=completed events=<n> checkpoints=<n> dlq=0
```

To validate the local durable file store:

```bash
ODYSSEY_STORE_DIR=.odyssey-data go run ./cmd/odyssey-worker
cat .odyssey-data/odyssey-store.json
```

To inspect local task state:

```bash
go run ./cmd/odysseyctl --store .odyssey-data tasks
go run ./cmd/odysseyctl --store .odyssey-data events <task_id>
go run ./cmd/odysseyctl --store .odyssey-data checkpoints <task_id>
go run ./cmd/odysseyctl --store .odyssey-data invocations <task_id>
go run ./cmd/odysseyctl --store .odyssey-data restore <task_id> <checkpoint_id>
go run ./cmd/odysseyctl --store .odyssey-data resume <task_id>
```

## Required Before v0.1

- `go test ./...` passes.
- Worker demo completes.
- Failure path creates a DLQ item.
- Restore path writes a `task.restored` event and pauses the task.
- Resume path writes a `task.resumed` event and returns a paused task to pending.
- Restore fails closed when checkpoint event history is missing.
- Repeated completed plugin invocation emits `invocation.deduped`.
- Worker state updates require the active lease token.
- Worker lease renewals emit `lease.renewed` and reject stale/expired tokens.
- Runtime docs stay aligned with code.
