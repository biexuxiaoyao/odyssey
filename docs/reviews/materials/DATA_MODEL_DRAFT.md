# Data Model Draft

Version: v0.1
Status: Draft placeholder

## Purpose

This document sketches the initial persistence model. It should become migrations and ERD in the engineering repository.

## Core Tables

### tasks

Fields:

- id
- tenant_id
- plugin_id
- plugin_version
- status
- current_state
- fsm_definition_version
- priority
- retry_policy
- current_checkpoint_id
- created_by
- created_at
- updated_at

### task_events

Fields:

- id
- task_id
- tenant_id
- sequence_no
- event_type
- event_version
- correlation_id
- causation_id
- trace_id
- actor_type
- actor_id
- idempotency_key
- payload_hash
- payload
- created_at

### checkpoints

Fields:

- id
- task_id
- tenant_id
- checkpoint_type
- fsm_state
- plugin_id
- plugin_version
- knowledge_version
- last_event_id
- last_sequence_no
- payload_ref
- checksum
- created_at

### invocations

Fields:

- id
- task_id
- tenant_id
- invocation_key
- operation_type
- operation_name
- input_hash
- output_hash
- status
- side_effect_key
- result_ref
- error
- created_at
- completed_at

### knowledge_versions

Fields:

- id
- tenant_id
- plugin_id
- task_id
- version
- parent_version
- frozen
- schema_version
- created_at

### knowledge_records

Fields:

- id
- knowledge_version_id
- entity_type
- entity_id
- record_hash
- payload
- created_at

### worker_leases

Fields:

- task_id
- lease_token
- worker_id
- acquired_at
- heartbeat_at
- expires_at

### dlq_items

Fields:

- id
- task_id
- tenant_id
- failed_state
- error_type
- error_message
- retry_count
- checkpoint_id
- context_ref
- suggested_actions
- owner
- status
- created_at
- updated_at

### plugins

Fields:

- id
- name
- version
- manifest
- enabled
- created_at

## Required Indexes

- tasks `(tenant_id, status, priority)`
- task_events `(task_id, sequence_no)`
- task_events `(tenant_id, created_at)`
- checkpoints `(task_id, created_at)`
- invocations `(task_id, invocation_key)`
- knowledge_versions `(tenant_id, plugin_id, task_id, version)`
- dlq_items `(tenant_id, status, created_at)`

## To Do

- Produce ER diagram.
- Define retention policy.
- Define partitioning strategy.
- Define encryption strategy.
- Define migration plan.

