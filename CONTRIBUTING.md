# Contributing to Odyssey

Odyssey is in early engineering setup.

Before changing runtime behavior, read:

- `docs/materials/00-governance/PROJECT_CHARTER.md`
- `docs/materials/01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`
- `docs/materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`

Runtime changes must consider:

- State consistency.
- Idempotency.
- Checkpoint recovery.
- Event auditability.
- Plugin boundary safety.
- Observability.

## Local Validation

```bash
go test ./...
go run ./cmd/odyssey-worker
```

## ADR Requirement

Add or update an ADR when changing:

- Public API.
- Storage model.
- Event schema.
- Checkpoint format.
- Plugin contract.
- Security model.
- Recovery behavior.

