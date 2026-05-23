# Long-Running State Pollution Risks

Version: v0.1
Status: Draft

## Purpose

This is a required Odyssey product and architecture artifact.

Long-running AI tasks fail differently from ordinary jobs. They can silently corrupt state through retries, model variance, partial writes, stale checkpoints, and human decisions that are not recorded. This document lists the pollution scenarios Odyssey must defend against.

## Risk Model

A state pollution incident occurs when the task appears to continue, but its state, knowledge, external side effects, or audit history no longer match reality.

Unrecoverable state pollution is an L1 blocker.

## Risk 1: LLM Non-Idempotency

Scenario:

- Same input is sent twice after retry.
- Model returns different output.
- Both outputs influence knowledge or task state.

Required controls:

- Invocation key.
- Input hash.
- Output signature.
- Dedup lookup.
- Write-before/after validation.
- Transactional commit.

Acceptance:

- Retrying the same invocation cannot commit two conflicting outputs.

## Risk 2: Partial Tool Side Effect

Scenario:

- Tool call succeeds externally.
- Worker dies before event or state commit.
- Retry repeats external action.

Required controls:

- Side effect record.
- Idempotency key forwarded to tools when possible.
- External result reconciliation.
- Recovery hook.

Acceptance:

- Recovery can identify whether the external action happened.

## Risk 3: Checkpoint/Event Divergence

Scenario:

- Checkpoint says state is B.
- Event log only committed transition to A.
- Runtime resumes from B incorrectly.

Required controls:

- Checkpoint references last event ID.
- Restore validates event continuity.
- Transition commit order is defined.

Acceptance:

- Restore fails closed if checkpoint and event history disagree.

## Risk 4: Knowledge Ghost Reference

Scenario:

- Knowledge version v10 references entity from v11.
- v11 is rolled back.
- v10 now contains a ghost reference.

Required controls:

- Aggregate versioning.
- Frozen knowledge snapshots.
- Cross-reference validation.
- Rollback impact scan.

Acceptance:

- Knowledge rollback detects affected references before resume.

## Risk 5: Plugin Bypasses Runtime Contract

Scenario:

- Plugin writes directly to storage or external tool.
- Runtime cannot audit or deduplicate the effect.

Required controls:

- Plugin capability system.
- SDK-only state mutation.
- Sandbox.
- Contract tests.

Acceptance:

- Official plugins cannot mutate core-owned state except through SDK.

## Risk 6: DLQ Becomes Silent Graveyard

Scenario:

- Failed tasks accumulate.
- No owner or next action exists.
- Long-running business process appears alive but is blocked.

Required controls:

- DLQ owner.
- Context snapshot.
- Retry history.
- Suggested actions.
- Timed retry or auto-pause.
- Alert.

Acceptance:

- Every DLQ item has an actionable status and audit trail.

## Risk 7: Human Decision Not Audited

Scenario:

- Operator manually changes task or knowledge state.
- Future recovery cannot explain why.

Required controls:

- Human decision event.
- Required reason.
- Actor identity.
- Before/after snapshot.

Acceptance:

- All manual interventions are queryable in event history.

## Risk 8: Plugin Version Drift

Scenario:

- Running task uses plugin v1.
- Plugin v2 changes state schema.
- Task resumes with incompatible assumptions.

Required controls:

- Plugin version pinning.
- Compatibility declaration.
- Migration hook.
- Fail-closed on incompatible version.

Acceptance:

- Runtime refuses unsafe resume after incompatible plugin upgrade.

## Risk 9: Lease Split Brain

Scenario:

- Two workers believe they own the same task.
- Both attempt state transitions.

Required controls:

- Lease token.
- Compare-and-swap transition commit.
- Heartbeat timeout.
- Fencing token.

Acceptance:

- Only current lease holder can commit a transition.

## Risk 10: Stale Context Recovery

Scenario:

- Checkpoint restores old context.
- External data has changed.
- Task continues with invalid assumptions.

Required controls:

- Context version stamps.
- Recovery validation hooks.
- External dependency freshness policy.

Acceptance:

- Recovery can require revalidation before continuing.

## Required Test Matrix

| Pollution Scenario | Unit Test | Integration Test | Fault Injection | 30-Day Signal |
|--------------------|-----------|------------------|-----------------|---------------|
| LLM non-idempotency | Required | Required | Required | Dedup hit rate |
| Partial side effect | Required | Required | Required | Recovery incidents |
| Checkpoint divergence | Required | Required | Required | Restore failures |
| Knowledge ghost reference | Required | Required | Optional | Conflict count |
| Plugin bypass | Required | Required | Optional | Contract violations |
| DLQ graveyard | Optional | Required | Required | DLQ age |
| Human decision missing | Required | Required | Optional | Audit gaps |
| Plugin version drift | Required | Required | Optional | Migration failures |
| Lease split brain | Required | Required | Required | Lease conflicts |
| Stale context | Optional | Required | Optional | Revalidation count |

