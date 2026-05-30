# Critic Report

## Review Scope

- reviewed packet: 2026-05-30-platform-kernel-convergence-round2
- reviewer: codex
- date: 2026-05-30

## Covered Objects

- design sections reviewed: workflow gate semantics, plugin runtime contract, review-source interpretation, CLI visibility contract
- code or runtime surfaces considered: `internal/plugins/plugins.go`, `internal/runtime/runtime.go`, `internal/runtime/integrated_run.go`, `internal/workflow/engine.go`, `cmd/odysseyctl/main.go`, `internal/review/store.go`

## Unenforced Assumptions

- assumptions present in prose but not enforced: adding fields to ExecutionContext is enough to make plugins workflow-aware; latest review by task is always the effective approval to unblock downstream work

## Path Divergence Risks

- test vs production path mismatches: tests can pass because they inspect struct fields directly, while real runtime paths still construct empty ExecutionContext values

## Long-horizon Risks

- state compression: workflow status may keep compressing review gate semantics into plain task status and lose gate meaning over time
- obligation drift: platform contract says review is a first-class gate, but core status logic still treats it as an auxiliary summary
- later-stage degradation: once multiple review rounds exist per task, latest-by-task may silently unblock the wrong generation/revision output

## Recovery Risks

- missing durable state: no dedicated persisted notion of the effective review gate means restart logic may recompute a misleading unblock view
- replay risks: old approved review records can be interpreted as current approval without artifact/version scoping
- incomplete restore boundary: workflow status restoration may not incorporate persisted review blocking meaning

## Source-of-truth Risks

- authority ambiguity: workflow state is currently split between task status aggregation and separate review-block summaries
- unsafe fallback: no-review-reader legacy fallback is acceptable, but runtime paths should not silently rely on it when review state exists
- cross-system write ambiguity: none for this round; this task stays inside Odyssey core

## Required Blocking Changes

- populate the new ExecutionContext fields on real runtime paths
- make workflow status or equivalent workflow-facing state actually consume review gate results
- tighten effective review interpretation enough to avoid obvious stale-history unblock errors

## Advisory Changes

- improve CLI output wording once runtime semantics are correct
- consider later adding artifact-scoped review linkage, but do not expand scope in this round

## Evidence Anchors

- contract lines or sections: Source of Truth, Severity to Gate Mapping, Recovery Boundary
- code paths: `internal/runtime/runtime.go`, `internal/runtime/integrated_run.go`, `internal/workflow/engine.go`, `cmd/odysseyctl/main.go`
- validation hooks: `go test ./...`, workflow-engine tests around review gating, plugin/runtime execution-context tests
