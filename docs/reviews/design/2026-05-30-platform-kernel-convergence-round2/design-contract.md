# Design Contract

## Task

- task_id: 2026-05-30-platform-kernel-convergence-round2
- owner: codex
- date: 2026-05-30
- risk_level: high

## Goal

- user-visible outcome: make Odyssey core platform convergence Round 2 real in runtime behavior, not only in type definitions and CLI visibility
- non-goals: redesign the whole workflow status model; add pack loader/registry; add domain-specific validator logic; change novel-domain behavior

## Formal Path

- expected production path: workflow engine -> runtime -> plugin execution context -> review gate -> CLI visibility
- expected runtime entrypoint: `go test ./...` plus targeted `odysseyctl workflow ...` inspection behavior

## Test-only Path

- test-only entrypoints: unit tests under `internal/plugins`, `internal/runtime`, `internal/workflow`, and CLI tests if present
- explicit differences from production: tests may use memory/file stores and mocked review/artifact readers instead of a full long-running workflow

## Source of Truth

- critical state category: workflow gate state and plugin-visible execution context
- authority owner: Odyssey core runtime and workflow engine code under `internal/runtime`, `internal/workflow`, and `internal/plugins`
- allowed fallback: legacy behavior is allowed only when no review reader or workflow binding exists; new paths must prefer real runtime state over static edge-only interpretation

## Durable State

- must survive process restart: workflow records, task records, review records, artifact metadata, and any blocking status derived from persisted review state

## Non-durable State

- allowed to remain in memory only: transient execution objects, adapter wrappers, temporary CLI formatting structures

## Irreversible Operations

- operations that mutate durable state or external systems: workflow status updates, review resolution interpretation affecting unblock decisions, plugin-facing runtime contract changes that can alter plugin behavior

## Severity to Gate Mapping

- what is blocking: plugins still do not receive actual workflow-aware context; review_blocks still do not affect workflow state; a stale or unrelated review can incorrectly unblock a task
- what is advisory: CLI formatting limitations or follow-up cleanup that does not change gate behavior
- where severity is enforced: code review findings, workflow tests, runtime tests, and this review packet gate result

## Recovery Boundary

- what must be restorable: workflow/review/artifact state must continue to produce the same blocking interpretation after restart
- what can be recomputed: derived review block summaries and CLI JSON projections
- what must never be replayed: accidental unblock decisions caused by reading an irrelevant historical review as current approval

## Observability Signals

- success evidence: plugins receive non-empty workflow-aware context on real execution paths; workflow status reflects review-driven blocking; tests cover stale/no/approved/requested review cases
- failure evidence: new fields exist only in structs/tests; runtime still passes empty context; workflow status still ignores review gate semantics
- storage or output location: git diff, test output, and `odysseyctl workflow show/progress` JSON output

## Known Failure Hypotheses

- likely failure after short run: ExecutionContext fields are added but never populated in integrated/runtime paths
- likely failure after long run: a previously approved review on a task is treated as permanent approval for later revisions
- likely recovery failure: persisted workflow appears pending/running after restart even though review state should block it
- likely path divergence: CLI shows reviewBlocks while workflow status logic still ignores them
