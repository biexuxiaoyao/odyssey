# Workflow Kernel and Pack System Design

Version: v0.2 draft
Status: Planning material
Owner: Odyssey core team
Last updated: 2026-05-16

## Purpose

This document defines the platform primitives Odyssey needs in order to support plugin packs and domain packs without hard-coding domain logic into the core runtime.

## Design Goal

Odyssey should support multi-step, multi-tool, human-governed workflows while preserving a small, domain-neutral core.

The core should know about tasks, workflows, dependencies, artifacts, progress, reviews, side effects, and events. It should not know about novels, trading strategies, ComfyUI, GitHub, exchanges, brokers, or publishing platforms.

## Core Concepts

### Workflow

A workflow groups related tasks under one business or engineering objective.

Example workflows:

- Content production workflow.
- Quant daily rebalance workflow.
- Code development workflow.
- Incident response workflow.

Required fields:

```text
id
template_id
status
root_task_ids
created_by
created_at
updated_at
context
```

### TaskGraph

TaskGraph represents dependencies between tasks.

Required edge types:

- `depends_on`: task B cannot run until task A reaches a terminal condition.
- `produces_for`: task A creates artifacts consumed by task B.
- `review_blocks`: task B waits for a human review decision.
- `fallback_to`: failure route.

### Artifact

Artifact is a durable reference to a produced object.

Artifacts may be structured JSON, documents, code patches, images, audio, video, reports, orders, receipts, or review records.

Required fields:

```text
id
workflow_id
task_id
kind
media_type
uri
checksum
size_bytes
metadata
created_at
```

Core should store metadata and references. Large payloads should live in filesystem-compatible or object storage.

### TaskContext

TaskContext is the runtime context visible to plugins.

Required fields:

```text
workflow_id
task_id
state
progress
upstream_task_ids
input_artifact_ids
output_artifact_ids
knowledge_version
engine_job_id
checkpoint_ref
metadata
```

### HumanReview

HumanReview is a first-class gate.

Required states:

```text
requested
approved
rejected
needs_revision
expired
cancelled
```

Review decisions must emit events and include actor, reason, and target artifact or task.

### Watcher Rule

Watcher rules transform events into actions.

Example:

```yaml
on:
  event: task.completed
  where:
    plugin_id: content.script-adapter
do:
  create_task:
    plugin_id: content.storyboard-adapter
    input_from:
      artifact: latest.script
```

Core actions:

- create task
- run task
- request human review
- restore task
- retry task
- mark workflow blocked
- emit notification

## Pack System

### Pack Types

#### Plugin Pack

A plugin pack contributes one or a few technical capabilities:

- FSM plugin.
- Tool adapter.
- Validator.
- Exporter.
- UI panel.

#### Domain Pack

A domain pack contributes a complete domain solution:

- Multiple plugins.
- Workflow templates.
- Knowledge schemas.
- Validators.
- Tool adapters.
- Human review templates.
- UI panels.
- Example tasks.
- Runbooks.

## Pack Manifest

Initial manifest shape:

```yaml
id: content-studio
name: Content Studio Pack
version: 0.1.0
runtime_api_version: 0.4
domain: content
description: Long-form content to media production workflows.

capabilities:
  - workflow_template
  - fsm_plugin
  - tool_adapter
  - validator
  - knowledge_schema
  - ui_panel

permissions:
  filesystem:
    read:
      - "${workspace}"
    write:
      - "${workspace}/.odyssey-artifacts"
  network:
    allow:
      - "localhost"
  secrets:
    - "content.publisher.token"

workflows:
  - workflows/novel-to-manhua.yaml

plugins:
  - plugins/novel-ingest.yaml
  - plugins/script-adapter.yaml
  - plugins/storyboard-adapter.yaml

validators:
  - validators/story-consistency.yaml

knowledge_schemas:
  - schemas/character.schema.json
  - schemas/world.schema.json

ui_panels:
  - ui/content-workflow-panel.json
```

## Enhanced Plugin Runtime Context

The current plugin interface should evolve toward:

```go
type ExecutionContext struct {
    WorkflowID string
    TaskID     string
    State      string
    Input      map[string]string
    Context    TaskContext
    Artifacts  ArtifactClient
    Knowledge  KnowledgeSnapshot
    Logger     Logger
    Trace      TraceContext
    Events     EventEmitter
    Reviews    ReviewClient
    SideEffects SideEffectClient
}
```

Core rule: plugins request operations through SDK clients. Plugins do not directly mutate core state.

## Event Model Additions

Required new event families:

```text
workflow.created
workflow.completed
workflow.blocked
task.progress
task.blocked
artifact.created
artifact.updated
review.requested
review.approved
review.rejected
watcher.triggered
tool.submitted
tool.progress
tool.completed
tool.failed
side_effect.pending
side_effect.committed
```

Events should move from string-only payloads toward typed or JSON payloads with schema version.

## Data Model Additions

Add stores for:

- workflows
- task graph edges
- artifacts
- human reviews
- watcher rules
- pack registry entries
- tool jobs

## API Additions

Minimum API surface:

```text
GET  /api/workflows
POST /api/workflows
GET  /api/workflows/{id}
GET  /api/workflows/{id}/graph

GET  /api/artifacts/{id}
GET  /api/tasks/{id}/artifacts

POST /api/tasks/{id}/reviews
POST /api/reviews/{id}/approve
POST /api/reviews/{id}/reject

GET  /api/packs
POST /api/packs:reload
GET  /api/packs/{id}

GET  /api/watchers
POST /api/watchers
```

## CLI Additions

```text
odysseyctl workflow create <template>
odysseyctl workflow graph <workflow_id>
odysseyctl artifacts list <task_id>
odysseyctl review approve <review_id> --reason ...
odysseyctl pack validate <path>
odysseyctl pack load <path>
odysseyctl watcher list
```

## Implementation Phases

### Phase 1: Local Workflow Kernel

- Workflow model.
- TaskGraph model.
- Artifact metadata store.
- Basic workflow API and CLI.
- Workflow progress derived from child task states.

### Phase 2: Human and Watcher

- HumanReview model.
- Review APIs.
- Watcher rules.
- Event-driven creation and run of downstream tasks.

### Phase 3: Pack Foundation

- Pack manifest parser.
- Pack registry.
- Local pack loader.
- Pack validation.
- Pack-defined workflow templates.

### Phase 4: Runtime SDK Context

- Enhanced ExecutionContext.
- Artifact client.
- Progress emitter.
- SideEffect client.
- Knowledge snapshot handle.

### Phase 5: Domain Pack Validation

- Content Studio Pack.
- Quant Ops Pack.
- CodeDev Pack.

## Invariants

- Core never imports a domain pack.
- Domain packs never mutate core tables directly.
- Every action that changes workflow, task, artifact, review, or side-effect state emits an event.
- Every external side effect has an idempotency key and reconciliation strategy.
- Every human decision records actor, timestamp, reason, and target.
- Every pack declares required runtime API version.

## Open Decisions

1. Should workflows be immutable after creation, or can graph edges be added dynamically?
2. Should artifact payload storage be file-only in v0.3?
3. Should watcher rules be YAML-only initially?
4. Should pack loader support subprocess plugins before HTTP plugins?
5. Should event payloads be migrated from `map[string]string` to JSON raw messages in one step or through a compatibility layer?
