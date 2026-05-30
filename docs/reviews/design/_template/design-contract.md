# Design Contract

## Task

- task_id:
- owner:
- date:
- risk_level: low | medium | high

## Goal

- user-visible outcome:
- non-goals:

## Formal Path

- expected production path:
- expected runtime entrypoint:

## Test-only Path

- test-only entrypoints:
- explicit differences from production:

## Source of Truth

- critical state category:
- authority owner:
- allowed fallback:

## Durable State

- must survive process restart:

## Non-durable State

- allowed to remain in memory only:

## Irreversible Operations

- operations that mutate durable state or external systems:

## Severity to Gate Mapping

- what is blocking:
- what is advisory:
- where severity is enforced:

## Recovery Boundary

- what must be restorable:
- what can be recomputed:
- what must never be replayed:

## Observability Signals

- success evidence:
- failure evidence:
- storage or output location:

## Known Failure Hypotheses

- likely failure after short run:
- likely failure after long run:
- likely recovery failure:
- likely path divergence:
