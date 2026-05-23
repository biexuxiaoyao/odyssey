# Test Strategy

Version: v0.1
Status: Draft

## Purpose

Testing must prove Odyssey can survive long-running failure modes without silent state corruption.

## Test Pyramid

### Unit Tests

Required for:

- FSM transition validation.
- Guard evaluation.
- Idempotency key generation.
- Input/output hashing.
- Event schema validation.
- Checkpoint serialization.
- Plugin manifest validation.
- Quality score aggregation.

### Integration Tests

Required for:

- Event append and query.
- Task lifecycle persistence.
- Checkpoint restore.
- Worker lease and heartbeat.
- DLQ enqueue and retry.
- Knowledge version write and rollback.
- Plugin execution through SDK.

### Fault Injection Tests

Required for:

- Worker killed during plugin hook.
- Worker killed after external side effect.
- Database connection interruption.
- Redis lease expiration.
- Duplicate worker commit attempt.
- LLM timeout and retry.
- Checkpoint payload corruption.

### E2E Tests

Required:

- One realistic plugin runs a full workflow.
- Operator pause/resume.
- Quality gate failure and retry.
- DLQ inspection and resolution.
- Restore from checkpoint.

### Long-Run Stability Tests

Required:

- Accelerated aging test.
- 7x24 soak test.
- 30-day L1 validation run.

## Mandatory Test Cases

| Area | Test |
|------|------|
| FSM | Illegal transition rejected |
| FSM | Transition commit emits event |
| Idempotency | Same invocation key deduplicates |
| Idempotency | Different input hash creates new invocation |
| Checkpoint | Restore latest checkpoint |
| Checkpoint | Restore fails on checksum mismatch |
| Lease | Stale worker commit rejected |
| DLQ | Failed task includes context snapshot |
| Knowledge | Frozen version cannot be mutated |
| Plugin | Plugin cannot bypass SDK state mutation |
| Audit | Operator action includes actor and reason |

## Test Reports

Reports to produce:

- Unit and integration coverage report.
- E2E plugin run report.
- Fault injection report.
- 30-day stability report.
- Security test report.
- Performance baseline report.

## Coverage Expectations

Before L1:

- Core state and recovery logic: high coverage, target >= 90%.
- Overall project: target >= 80%.

Coverage alone is insufficient; fault injection is required.

