# Validation Plan

## Validation Scope

- task_id: 2026-05-29-example-design-review
- risk_level: medium

## S1 Path Divergence

- what must be compared: Claude and Codex use the same packet structure
- pass condition: both can use the same required files and command
- failure signal: one tool bypasses the packet

## S2 Long-horizon Obligation

- obligations to preserve: required sections remain mandatory across future tasks
- pass condition: packet template remains stable
- failure signal: reviewers start omitting sections informally

## S3 Recovery Completeness

- restart and restore scenario: reopen repo and rerun gate check
- pass condition: packet remains valid from files alone
- failure signal: status depends on ephemeral chat context

## S4 Severity-to-Gate Consistency

- semantic rule under test: blocked findings should prevent implementation-ready status
- pass condition: blocked status returns non-zero from gate check
- failure signal: blocked packet still reports OK

## S5 Source-of-Truth Boundary

- authority rule under test: gate-result.json is the final machine-readable status
- pass condition: status is read from JSON, not inferred from prose
- failure signal: conflicting prose and JSON status passes unnoticed

## Cheapest Disproving Checks

- smallest test that could falsify the design: remove one required section and confirm the checker fails

## Deferred Validation

- what is intentionally postponed: semantic quality of the actual design review content
- why: first phase only enforces L1 structural protocol
