# Security Design

Version: v0.1
Status: Draft

## Purpose

Security is a baseline requirement for Odyssey because it runs long-lived tasks, stores task context, executes plugins, and records operational decisions.

## v0.1 Requirements

- API key authentication.
- Basic RBAC.
- Audit log for all state-changing operations.
- Secret redaction in logs and events.
- Plugin capability declaration.
- Input validation on public APIs.
- Least-privilege runtime configuration.

## Roles

Initial roles:

- admin
- operator
- developer
- viewer

## Permissions

| Action | Admin | Operator | Developer | Viewer |
|--------|-------|----------|-----------|--------|
| Create task | Yes | Yes | Yes | No |
| Pause/resume task | Yes | Yes | No | No |
| Cancel task | Yes | Yes | No | No |
| Register plugin | Yes | No | Yes | No |
| View events | Yes | Yes | Yes | Yes |
| Restore checkpoint | Yes | Yes | No | No |
| Manage users/keys | Yes | No | No | No |

## Audit Events

Audit required for:

- Task lifecycle mutation.
- Operator decision.
- Checkpoint restore.
- Plugin registration.
- Plugin enable/disable.
- Permission change.
- Secret configuration change.

## Plugin Security

Plugins must declare:

- Required tools.
- Required network access.
- Required file access.
- Required secret names.
- Knowledge schema mutations.

Runtime should enforce capabilities progressively:

- v0.1: validation and audit.
- L2: sandbox and runtime enforcement.

## Secret Handling

Rules:

- No secrets in logs.
- No secrets in event payloads.
- Secret references allowed.
- Secret values loaded at execution time.

## Future Requirements

- OIDC/OAuth2.
- mTLS for internal services.
- Tenant-level encryption.
- Policy-as-code.
- Vulnerability disclosure workflow.
- Dependency and container scanning.

