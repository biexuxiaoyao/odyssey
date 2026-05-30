# Design Contract

## Task

- task_id: 2026-05-29-example-design-review
- owner: codex
- date: 2026-05-29
- risk_level: medium

## Goal

- user-visible outcome: establish a minimal shared design review protocol
- non-goals: prove design quality automatically

## Formal Path

- expected production path: design packet -> critic pass -> validation plan -> gate check -> implementation
- expected runtime entrypoint: `make design-review TASK=docs/reviews/design/2026-05-29-example-design-review`

## Test-only Path

- test-only entrypoints: manual editing of template files
- explicit differences from production: no code changes are applied

## Source of Truth

- critical state category: review packet status
- authority owner: `gate-result.json`
- allowed fallback: none

## Durable State

- must survive process restart: contract, critic report, validation plan, gate result

## Non-durable State

- allowed to remain in memory only: discussion drafts before they are written into the packet

## Irreversible Operations

- operations that mutate durable state or external systems: none

## Severity to Gate Mapping

- what is blocking: unresolved required blocking changes or blocked gate status
- what is advisory: wording improvements that do not change packet completeness
- where severity is enforced: `gate-result.json` and reviewer judgment

## Recovery Boundary

- what must be restorable: the full review packet
- what can be recomputed: human commentary outside the packet
- what must never be replayed: not applicable

## Observability Signals

- success evidence: gate check returns OK
- failure evidence: gate check returns missing sections or blocked status
- storage or output location: terminal output and task directory files

## Known Failure Hypotheses

- likely failure after short run: missing mandatory sections
- likely failure after long run: reviewers stop updating gate status consistently
- likely recovery failure: packet exists but fields drift from actual workflow
- likely path divergence: template use differs between Codex and Claude
