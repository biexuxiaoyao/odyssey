# Knowledge Layer Design

Version: v0.1
Status: Draft

## Purpose

The knowledge layer stores domain state that evolves across a long-running task.

It must support versioning, consistency validation, freezing, rollback, and plugin-defined schemas.

## Core Concepts

| Concept | Meaning |
|---------|---------|
| Knowledge schema | Domain-defined model supplied by plugin |
| Knowledge version | Immutable version marker for a consistent knowledge snapshot |
| Frozen version | Version that can be read but not mutated |
| Staged write | Pending write validated before commit |
| Aggregate root | Top-level version boundary for cross-entity consistency |

## Generic Three-Layer Model

Odyssey keeps the original three-knowledge idea but makes it generic:

- Entity knowledge: actors, objects, systems, resources.
- Environment knowledge: external context, rules, constraints, world or system state.
- Evolution knowledge: timeline, progress, decisions, changes, experiments.

Plugins map their domain into these layers.

## Required Interfaces

Plugin supplies:

- Schema definition.
- Snapshot validation.
- Cross-reference validation.
- Migration function.
- Optional merge policy.

Runtime supplies:

- Version creation.
- Frozen snapshot.
- Transaction boundary.
- Rollback API.
- Audit events.

## Version Rules

- Every committed knowledge write creates or belongs to a knowledge version.
- Knowledge version is tied to task state transition.
- Frozen versions cannot be mutated.
- Rollback creates a rollback event.
- Cross-version references must be explicit.

## Consistency Checks

Required:

- Schema validation.
- Cross-reference validation.
- Frozen reference validation.
- Plugin-defined semantic validation.

## Rollback

Rollback process:

1. Select target stable version.
2. Run impact scan.
3. Identify affected task states and references.
4. Emit rollback_requested event.
5. Apply rollback or route to human if unsafe.
6. Emit rollback_completed event.

## v0.1 Scope

In scope:

- Versioned knowledge records.
- Frozen versions.
- Plugin schema registration.
- Snapshot read.
- Basic rollback.
- Cross-reference validation hook.

Out of scope:

- Full graph query engine.
- Complex branching and merging.
- Large-scale knowledge lifecycle management.

