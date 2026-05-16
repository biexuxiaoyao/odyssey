# Architecture Decision Records

Version: v0.1
Status: Template

## Purpose

ADRs record important decisions that shape Odyssey's runtime, API, storage, security, and open-source direction.

Every decision that changes a public contract, persistence model, recovery model, or plugin boundary should have an ADR.

## ADR List

| ADR | Title | Status |
|-----|-------|--------|
| ADR-0001 | Runtime core is state-machine-first, not DAG-first | Proposed |
| ADR-0002 | Event store and checkpoint are mandatory for all stateful tasks | Proposed |
| ADR-0003 | Plugins cannot bypass the idempotency envelope | Proposed |
| ADR-0004 | Core must remain domain-neutral and extend through packs | Proposed |
| ADR-0005 | OpenTelemetry is the standard observability interface | Proposed |

## ADR Template

```md
# ADR-XXXX: Title

Date:
Status: Proposed | Accepted | Superseded | Rejected

## Context

What problem or decision pressure exists?

## Decision

What are we choosing?

## Consequences

What improves, what gets harder, and what becomes constrained?

## Alternatives Considered

What else was considered?

## Migration Notes

If this affects an existing contract, how do users migrate?
```
