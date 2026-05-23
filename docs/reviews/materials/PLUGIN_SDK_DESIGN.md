# Plugin SDK Design

Version: v0.1
Status: Draft

## Purpose

Plugins are how Odyssey supports broad business adaptation without polluting the platform core.

## Plugin Types

Initial plugin capabilities:

- FSM plugin.
- Knowledge schema plugin.
- Validator plugin.
- Tool or agent adapter plugin.
- Exporter plugin.
- UI extension plugin later.

## Plugin Manifest

Required fields:

```yaml
id:
name:
version:
runtime_api_version:
description:
capabilities:
fsm:
knowledge_schema:
validators:
tools:
permissions:
```

## FSM Interface

Plugin provides:

- states
- transitions
- guards
- enter hooks
- exit hooks
- action hooks
- state schema version

## Knowledge Interface

Plugin provides:

- entity schemas
- environment schemas
- evolution schemas
- consistency validation
- migration hooks
- rollback impact scan

## Validator Interface

Plugin provides:

- validator ID.
- input requirements.
- validate function.
- score and threshold.
- severity.
- suggested action.

## Tool/Agent Adapter Interface

Plugin provides:

- operation name.
- input schema.
- output schema.
- idempotency support level.
- side effect reconciliation function.

## Runtime SDK Context

Plugin receives:

- task context.
- plugin context.
- knowledge snapshot.
- invocation wrapper.
- logger.
- trace context.
- emit domain event helper.

Plugin does not receive:

- direct database connection to core tables.
- raw secret values unless explicitly granted.
- ability to commit state directly.

## Version Compatibility

Plugin declares:

- runtime_api_version.
- state_schema_version.
- knowledge_schema_version.
- migration support.

Runtime behavior:

- Compatible patch/minor versions may run.
- Incompatible versions require migration.
- Unsafe resume fails closed.

## v0.1 Plugin Examples

Required:

- Minimal hello-world FSM plugin.
- One real validation plugin for chosen first domain.
- One tool adapter with idempotency support.

## To Do

- Choose implementation language for SDK.
- Define packaging format.
- Define plugin test harness.
- Define sandbox model.

