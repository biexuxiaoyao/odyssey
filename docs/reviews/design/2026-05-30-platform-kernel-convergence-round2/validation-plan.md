# Validation Plan

## Validation Scope

- task_id: 2026-05-30-platform-kernel-convergence-round2
- risk_level: high

## S1 Path Divergence

- what must be compared: test-time ExecutionContext expectations versus real runtime construction paths in `runtime.go` and `integrated_run.go`
- pass condition: plugins observe populated workflow-aware fields on real execution paths, not only in direct unit construction
- failure signal: tests only assert struct shape while runtime still passes zero values

## S2 Long-horizon Obligation

- obligations to preserve: review remains a first-class workflow gate; plugin runtime contract remains domain-neutral; legacy paths still function when new context is unavailable
- pass condition: new interfaces improve core semantics without forcing novel/domain logic into core
- failure signal: task-only semantics remain dominant or domain-specific workaround leaks into core

## S3 Recovery Completeness

- restart and restore scenario: persisted review/workflow state is reloaded from file store and still yields the same blocked/unblocked interpretation
- pass condition: workflow gate behavior derived from persisted review records is stable after restart
- failure signal: restart changes workflow gate outcome or loses block interpretation

## S4 Severity-to-Gate Consistency

- semantic rule under test: `review_blocks` means “blocked until effective approval”, not merely “has a review edge” and not “historically approved once”
- pass condition: requested/no-review/rejected/needs_revision stay blocked; approved unblocks only under the intended current interpretation
- failure signal: workflow status ignores review gate, or stale approvals unblock later work

## S5 Source-of-Truth Boundary

- authority rule under test: workflow gate truth comes from persisted review state plus workflow graph semantics, not CLI-only summaries
- pass condition: workflow engine is the source of gate interpretation; CLI only reflects it
- failure signal: CLI appears correct while runtime/workflow state remains unchanged

## Cheapest Disproving Checks

- smallest test that could falsify the design: execute a plugin through the real runtime path and assert WorkflowID/TaskContext/Artifacts/Reviews are still empty or defaulted

## Deferred Validation

- what is intentionally postponed: artifact-version-scoped review authority and full workflow lifecycle redesign
- why: this round is constrained to minimal core convergence, not full platform re-architecture
