# Design Review Protocol

This directory stores the minimal shared protocol for design-stage falsification
reviews used by Codex, Claude Code, and human reviewers.

## Goal

For non-trivial changes, do not start with code edits. Start with a design
review packet that forces hidden assumptions, failure paths, and verification
exits to become explicit.

## Packet Structure

Create one task directory per review:

```text
docs/reviews/design/<task-id>/
  design-contract.md
  critic-report.md
  validation-plan.md
  gate-result.json
  handoff.md
```

Example:

```text
docs/reviews/design/2026-05-29-summary-window-refactor/
```

## Risk Routing

- `low`: use the contract template only, and optionally emit a gate file
- `medium`: require contract, critic report, and validation plan
- `high`: require the full packet and a final gate result before code is
  considered implementation-ready

## Minimum Rule

For changes that affect runtime behavior, recovery, source-of-truth boundaries,
formal production paths, quality-gate semantics, or long-horizon generation
behavior, the task should not go straight into implementation.

Run:

```bash
make design-review TASK=docs/reviews/design/<task-id>
```

The checker enforces only a lightweight L1 gate:

- required files exist
- required section headers exist
- `gate-result.json` is structurally valid
- blocked status is surfaced clearly

It does not claim the design is good. It only enforces that the review was
explicitly performed.

## Short-Context Handoff Rule

Do not treat Codex and Claude Code as a long-lived shared conversation.
Treat them as short-session executors that hand off compressed state.

Preferred handoff medium:

- `handoff.md` for the current summarized state
- packet files for durable design evidence
- terminal/test output only when directly relevant

Avoid:

- replaying the entire chat log into the next tool
- forwarding large conversational history when packet files already contain the
  state
- using prose-only handoffs with no evidence anchors

## Recommended Handoff Flow

1. Update packet files.
2. Write or refresh `handoff.md`.
3. Point the next executor to the packet directory.
4. Ask it to read the packet and only the minimum additional code or evidence
   needed.
