# Storage Evolution Plan

Status: draft, not active implementation work

Last updated: 2026-05-28

## Purpose

This document records the practical storage evolution plan for Odyssey's local
novel-generation workflow.

The key constraint is intentional:

- Database migration is **not** the current task.
- Odyssey should first stabilize in the local single-machine environment.
- Migration should begin only after the current file-backed recovery loop is
  proven stable under real interruption and resume scenarios.

## Current Position

The current formal novel-generation path is primarily file-backed:

- task, event, checkpoint, DLQ, invocation, and lease state live in
  `odyssey-store.json`
- novel output lives under the selected `-output-dir`
- World Engine uses a local SQLite database file such as `world_engine.db`

This is aligned with the current engineering direction: prefer local,
inspectable, file-backed implementations before distributed infrastructure.

## Decision

Odyssey should **not** migrate to Redis, PostgreSQL, MySQL, Neo4j, or any other
external database backend yet.

Before any migration work starts, the local single-machine workflow must be made
stable and recoverable end to end.

## Why Migration Is Deferred

The main current risk is not database scale. The main current risk is incomplete
single-machine durability across process interruption.

In particular:

- task/checkpoint persistence already exists in the file store
- the formal novel-generation path still needs stronger artifact/review
  persistence guarantees
- recovery quality depends on whether generated chapter text and related
  artifacts can be reloaded after restart

If migration starts before that loop is stable, the project risks combining:

- recovery logic problems
- data model churn
- infrastructure complexity

That would make debugging and operator recovery substantially harder.

## Stage 0: Stabilize Local Single-Machine Storage

This is the current stage.

### Goals

- keep `FileStore + output-dir + World Engine SQLite` as the primary path
- make interruption and recovery reproducible
- ensure generated novel context can survive process restart

### Required Work

1. Keep runtime state in the file store:
   - `tasks`
   - `events`
   - `checkpoints`
   - `dlq`
   - `invocations`
   - `leases`

2. Make the formal novel-generation path durably persist:
   - artifact metadata
   - review metadata
   - chapter text recovery inputs
   - quality reports
   - audit outputs
   - rewrite-plan outputs

3. Verify restore and resume behavior under real interruption:
   - stop generation mid-run
   - inspect checkpoints
   - restore to a valid checkpoint
   - resume execution
   - confirm completed chapters are not regenerated
   - confirm later chapters still receive prior context

### Suggested Local Storage Layout

- `output-dir/odyssey-store.json`
  runtime durable state
- `output-dir/artifacts/`
  artifact metadata and reloadable generation outputs
- `output-dir/reviews/`
  review metadata
- `output-dir/chapters/`
  exported final chapter files
- `output-dir/world_engine.db`
  World Engine SQLite database

### Exit Criteria

Stage 0 is complete only when all of the following are true:

1. formal CLI runs can complete repeatedly in a single-machine environment
2. forced interruption followed by `restore` and `resume` is reproducible
3. recovery does not regenerate already completed chapters
4. restored runs preserve enough prior chapter context for continued generation
5. output directory structure is stable enough to document as operator-facing
   behavior

## Stage 1: Approve Migration Readiness

Migration planning may begin only after Stage 0 is complete.

### Readiness Checklist

- local recovery has been validated against real novel-generation runs
- artifact and review persistence format is stable
- checkpoint/event schema is not changing frequently
- the split between metadata and large text payloads is clearly defined
- an ADR is written for storage evolution and migration boundaries

If these conditions are not met, migration should not start.

## Stage 2: Migrate Core Metadata to PostgreSQL

This should be the first real database migration stage.

### Scope

Move structured runtime metadata to PostgreSQL:

- tasks
- events
- checkpoints
- DLQ items
- invocations
- lease metadata
- artifact metadata
- review metadata

### Keep Out Of Scope

Do not move large generated bodies first:

- full chapter text
- large quality reports
- revision bundles
- rich audit payload exports

These should remain file-backed, or later move to an object-storage style
backend behind a separate abstraction.

### Why PostgreSQL First

- it matches Odyssey's longer-term architecture direction
- it is a better fit than MySQL for the documented target model
- it supports task/event/checkpoint-style relational durability cleanly
- it avoids introducing graph or cache complexity too early

## Stage 3: Add Redis Only When Coordination Requires It

Redis should not be introduced just because it is available locally.

It should be added only when Odyssey needs:

- multi-worker lease coordination
- hot task cache
- short-lived distributed coordination

Until then, Redis is optional and should stay out of the critical path.

## Stage 4: Re-evaluate World Engine Storage Separately

World Engine storage should not be coupled automatically to Odyssey runtime
migration.

For now:

- Odyssey runtime storage evolution is one track
- World Engine SQLite evolution is another track

Only revisit World Engine migration when SQLite becomes a proven bottleneck or
reliability constraint in actual usage.

## Neo4j Position

Neo4j is not part of the current storage evolution plan.

This does **not** mean graph-shaped data is unimportant or unused.

Today, graph-like runtime structures are already active in the system:

- Odyssey workflow graphs are used to resolve task dependencies, review
  blocks, and unblock conditions.
- World Engine causal graphs are used for causal-chain tracing, open
  consequence detection, audit, narrative selection, and constraint
  extraction.
- World knowledge and epistemic state are already consumed by snapshot and
  prompt-building flows as structured world-state context.

The current implementation model is:

- SQLite or file-backed stores act as the source of truth
- runtime components rebuild in-memory graph objects when needed
- snapshots and constraint sections expose graph-derived summaries upward

So the current decision is not "we do not need graphs." The current decision
is:

- we already use graph logic
- we do not yet require Neo4j as a primary runtime dependency or query layer

Neo4j becomes reasonable only when graph-native querying itself becomes
first-class and high-frequency, for example:

- interactive relationship exploration across many characters or worlds
- repeated multi-hop causal traversal as an operator or runtime primitive
- graph analytics that exceed the practical cost of rebuilding in-memory
  structures from SQLite or file-backed data
- a dedicated world-knowledge query surface that must serve graph queries
  directly rather than via snapshots or precomputed summaries

It should be considered only if graph-native queries become first-class
requirements, such as:

- character-relationship traversal
- cross-chapter causal graph analysis
- narrative knowledge graph exploration as a runtime dependency

Until then, Neo4j would add complexity without solving the current bottlenecks.

## Recommended Implementation Order

1. Complete file-backed artifact persistence in the formal CLI path
2. Complete file-backed review persistence in the formal CLI path
3. Add restart/recovery integration tests for real interruption scenarios
4. Freeze the local storage layout and operator runbook
5. Write the storage-evolution ADR
6. Implement a PostgreSQL store for structured runtime metadata
7. Introduce Redis only if multi-worker coordination becomes necessary

## Non-Goals For The Current Phase

The following are explicitly out of scope right now:

- migrating to PostgreSQL immediately
- introducing Redis before single-machine stability is proven
- using MySQL as the primary long-term Odyssey backend
- introducing Neo4j for the novel-generation workflow
- replacing World Engine SQLite during the current stabilization phase

## One-Line Rule

Storage migration is a **post-stabilization task**.

The current task is to make the local single-machine file-backed recovery loop
stable enough that migration is a simplification, not a rescue attempt.
