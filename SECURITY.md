# Security Policy

Odyssey is in early development.

Do not report sensitive security issues through public issue trackers after the project becomes public. Until a formal disclosure address exists, security process details are tracked in:

- `docs/materials/02-design/SECURITY_DESIGN.md`
- `docs/materials/05-open-source/OPEN_SOURCE_STRATEGY.md`

## Security Baseline

Runtime changes should preserve:

- Authentication for state-changing APIs.
- Audit events for operator actions.
- Secret redaction.
- Plugin capability declaration.
- No direct plugin mutation of core state.

