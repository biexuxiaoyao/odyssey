# Quality Gate Design

Version: v0.1
Status: Draft

## Purpose

Quality gates determine whether a task can safely progress after a state produces output.

They are domain-specific, but the execution, scoring, routing, and audit model are platform concerns.

## Validator Contract

Validator input:

- task_id
- state
- plugin_id
- task context snapshot
- knowledge snapshot
- produced output reference
- invocation metadata

Validator output:

- validator_id
- passed
- score
- threshold
- severity
- explanation
- suggested_action
- metadata

## Suggested Actions

Allowed actions:

- pass
- retry
- rewrite
- downgrade
- require_human
- fail
- skip

Plugins may define domain-specific action labels, but they must map to runtime actions.

## Aggregation

Runtime supports:

- Weighted score.
- Hard blocker validators.
- Severity-based route.
- Plugin-defined aggregator.

Default route:

- Any critical failure: require_human or fail.
- High failure: retry or rewrite.
- Medium failure: retry or downgrade.
- Low failure: continue or record warning.

## Audit

Every quality gate execution emits:

- validation_started
- validator_completed
- validation_aggregated
- validation_route_decided

## v0.1 Scope

In scope:

- Validator SDK interface.
- Sequential execution.
- Weighted aggregation.
- Route decision.
- Audit events.

Out of scope:

- Visual rule editor.
- No-code validation DSL.
- Distributed validator execution.

