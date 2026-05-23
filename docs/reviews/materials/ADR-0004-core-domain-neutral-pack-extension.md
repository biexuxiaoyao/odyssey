# ADR-0004: Core Must Remain Domain-Neutral And Extend Through Packs

Date: 2026-05-16
Status: Proposed

## Context

Odyssey is intended to support long-running intelligent workflows across multiple domains, including content production, quantitative operations, software development, SRE response, legal review, insurance, and other business workflows.

Several candidate scenarios require strong domain concepts:

- Content production needs characters, scripts, storyboards, media assets, and publishing targets.
- Quant operations need market data snapshots, factor files, risk reports, approvals, and broker receipts.
- Code development needs workspaces, patches, tests, reviews, and PR metadata.

If these concepts are built directly into core runtime packages, Odyssey will become a vertical application instead of a reusable control plane.

## Decision

Odyssey core remains domain-neutral.

Core owns platform primitives:

- Task.
- Workflow.
- TaskGraph.
- Event.
- Checkpoint.
- Artifact.
- HumanReview.
- Watcher rule.
- QualityGate execution.
- SideEffect governance.
- Pack loading and compatibility.
- Observability, audit, auth, and recovery.

Domain-specific behavior must be delivered through plugin packs and domain packs.

Domain packs may provide:

- Workflow templates.
- FSM plugins.
- Tool adapters.
- Knowledge schemas.
- Validators.
- Exporters.
- UI panels.
- Runbooks.
- Example data.

Core packages must not import domain pack packages.

## Consequences

Positive:

- Odyssey can support multiple materially different domains without runtime forks.
- Domain capabilities can evolve independently of the core.
- Customers can adopt only the packs they need.
- Pack compatibility can be checked and migrated separately.
- The core security model can reason about declared permissions.

Tradeoffs:

- The pack manifest and SDK must become real product surfaces.
- Some early demos may take longer because domain shortcuts are not allowed in core.
- UI extension points are needed to make domain workflows feel first-class.
- Integration tests must cover core-pack boundaries.

## Alternatives Considered

### Build first-domain features directly into core

Rejected. It accelerates early demos but risks turning Odyssey into a content, trading, or coding-specific product.

### Keep everything as external scripts

Rejected. It avoids core pollution but loses recoverability, compatibility checks, artifact lineage, and operator visibility.

### Use only a generic DAG engine

Rejected. Odyssey's value is durable intelligent-task control: checkpoint recovery, idempotency, knowledge evolution, quality gates, and human governance. A generic DAG is necessary but not sufficient.

## Migration Notes

Existing built-in example plugins should be treated as development fixtures. They should eventually move behind the same pack registry shape used by external packs.

The current minimal plugin interface should remain supported through a compatibility shim while the enhanced runtime context is introduced.
