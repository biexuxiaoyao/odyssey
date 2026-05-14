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

## Required Before v0.1

- `go test ./...` passes.
- Worker demo completes.
- Failure path creates a DLQ item.
- Runtime docs stay aligned with code.

