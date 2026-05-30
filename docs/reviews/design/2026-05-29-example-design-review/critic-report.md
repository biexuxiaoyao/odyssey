# Critic Report

## Review Scope

- reviewed packet: 2026-05-29-example-design-review
- reviewer: codex
- date: 2026-05-29

## Covered Objects

- design sections reviewed: all required contract sections
- code or runtime surfaces considered: gate script, Makefile entrypoint, CLAUDE.md protocol

## Unenforced Assumptions

- assumes reviewers will honestly maintain `gate-result.json`

## Path Divergence Risks

- Claude and Codex may fill templates differently unless examples remain current

## Long-horizon Risks

- the packet may degrade into ceremony if recurring findings are not written back

## Recovery Risks

- a copied packet could appear complete while referring to the wrong task id

## Source-of-truth Risks

- reviewers may treat the Markdown files, not `gate-result.json`, as the effective authority

## Required Blocking Changes

- none for the example packet

## Advisory Changes

- add a future task-id consistency check between Markdown files and JSON

## Evidence Anchors

- contract sections in `design-contract.md`
- gate fields in `gate-result.json`
- checker requirements in `scripts/design_review/check_gate.py`
