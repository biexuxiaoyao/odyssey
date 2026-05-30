# Validation Plan

## Validation Scope

- task_id: 2026-05-30-materials-traceability-audit
- risk_level: medium

## S1 Path Divergence

- what must be compared: each binding "Required" or "Acceptance" item from
  PRD_CORE_RUNTIME.md, IDEMPOTENCY_AND_STATE_CONSISTENCY.md,
  MILESTONE_ACCEPTANCE_GATES.md vs actual code paths in internal/runtime/,
  internal/workflow/, internal/checkpoint/, internal/events/, internal/auth/
- pass condition: all items map to at least one code path
- failure signal: items found in materials that cannot be traced to any code
- result: 2 untraced items found — Task fields TenantID/Priority/Deadline/RetryPolicy/CurrentCheckpointID
  are declared as PRD requirements but not implemented; Archive operation missing.
  All other ~35 binding items traced successfully.

## S2 Long-horizon Obligation

- obligations to preserve: knowledge rollback, plugin version drift detection,
  audit completeness, event immutability, checkpoint-restore semantics
- pass condition: each obligation has a structural placeholder (interface, type,
  or documented gap)
- failure signal: obligation exists in materials but has no code placeholder and
  no documented gap acknowledgment
- result: Knowledge rollback has partial implementation (frozen versions exist,
  no rollback impact scan); plugin version drift detection lacks FSMVersion
  wiring; all others have code paths ✅

## S3 Recovery Completeness

- restart and restore scenario: process crash → FileStore reopen → task recovery
- pass condition: RecoveryManager can find safe checkpoint, validate integrity,
  restore task state, and replay events
- failure signal: any of these steps fails or returns wrong state
- result: Full integrated recovery tested via IntegratedRuntime.RecoverTaskFromCheckpoint()
  and AutoRecoverFailedTasks() ✅. RecoveryManager.ReplayEvents() covers all
  event types. ValidateConsistency() checks state vs event replay.

## S4 Severity-to-Gate Consistency

- semantic rule under test: L1 Production Ready gate requires 10 items
  (MILESTONE_ACCEPTANCE_GATES.md)
- pass condition: ≥8 of 10 items have implementation coverage
- failure signal: <6 items covered
- result: 8/10 items covered (missing Archive + Auth HTTP middleware) ✅

## S5 Source-of-Truth Boundary

- authority rule under test: events are the source of audit truth (immutable append-only)
- pass condition: no code path mutates or deletes events after creation
- failure signal: event store supports update/delete operations
- result: EventStore interface only exposes AppendEvent and ListEvents. Events are
  created once and never updated. FileStore append-only by construction ✅

## Cheapest Disproving Checks

1. `grep -rn "Archive" internal/runtime/` — proves Archive operation absent (confirmed)
2. `grep -rn "authMiddleware\|Bearer.*validate" cmd/odyssey-server/main.go` —
   proves auth middleware absent (confirmed: only rate limiting exists)
3. `grep -rn "Rollback\|rollback" internal/knowledge/` — proves knowledge rollback
   absent at behavior layer (confirmed: FrozenVersion exists, no Rollback function)
4. `grep -rn "FSMVersion\|\.Version" internal/runtime/runtime.go | grep -i fsm` —
   proves FSMVersion always set to empty string (confirmed)

## Deferred Validation

- what is intentionally postponed: production deployment testing, 30-day stability
  run, multi-tenant isolation testing, disaster recovery rehearsal
- why: these require deployment infrastructure not yet built (L2+ targets)
