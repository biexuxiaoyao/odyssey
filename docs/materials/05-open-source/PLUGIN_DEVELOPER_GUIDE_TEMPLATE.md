# Plugin Developer Guide

Status: Template

## Purpose

This guide will teach developers how to build Odyssey plugins.

## Plugin Types

- FSM plugin.
- Knowledge schema plugin.
- Validator plugin.
- Tool/agent adapter plugin.
- Exporter plugin.

## Minimal Plugin

TBD after SDK implementation.

## Required Files

Expected:

- plugin manifest.
- state machine definition.
- schema definitions.
- tests.
- README.

## Runtime Rules

Plugins must:

- Use SDK for stateful operations.
- Use invocation envelope for external side effects.
- Serialize plugin context for checkpoints.
- Declare permissions.

Plugins must not:

- Directly mutate core state.
- Bypass event store.
- Store hidden progress that the runtime cannot checkpoint.

## Testing

Plugin should include:

- Manifest validation test.
- FSM transition test.
- E2E test.
- Recovery test if plugin performs side effects.

