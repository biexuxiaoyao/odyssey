#!/usr/bin/env python3
"""Lightweight L1 checker for design review packets."""

from __future__ import annotations

import json
import sys
from pathlib import Path


REQUIRED_FILES = {
    "design-contract.md": [
        "## Task",
        "## Formal Path",
        "## Test-only Path",
        "## Source of Truth",
        "## Durable State",
        "## Irreversible Operations",
        "## Severity to Gate Mapping",
        "## Recovery Boundary",
        "## Observability Signals",
    ],
    "critic-report.md": [
        "## Covered Objects",
        "## Unenforced Assumptions",
        "## Path Divergence Risks",
        "## Recovery Risks",
        "## Source-of-truth Risks",
        "## Required Blocking Changes",
        "## Evidence Anchors",
    ],
    "validation-plan.md": [
        "## S1 Path Divergence",
        "## S2 Long-horizon Obligation",
        "## S3 Recovery Completeness",
        "## S4 Severity-to-Gate Consistency",
        "## S5 Source-of-Truth Boundary",
    ],
}

REQUIRED_GATE_KEYS = [
    "task_id",
    "risk_level",
    "contract_complete",
    "critic_complete",
    "validation_plan_complete",
    "blocking_findings",
    "status",
]

ALLOWED_RISK = {"low", "medium", "high"}
ALLOWED_STATUS = {"draft", "ready", "blocked"}


def fail(msg: str) -> int:
    print(f"ERROR: {msg}", file=sys.stderr)
    return 1


def check_sections(path: Path, required_sections: list[str]) -> list[str]:
    text = path.read_text(encoding="utf-8")
    missing = [section for section in required_sections if section not in text]
    return missing


def main() -> int:
    if len(sys.argv) != 2:
        return fail("usage: check_gate.py <task-dir>")

    task_dir = Path(sys.argv[1]).resolve()
    if not task_dir.exists() or not task_dir.is_dir():
        return fail(f"task directory not found: {task_dir}")

    for filename, sections in REQUIRED_FILES.items():
        path = task_dir / filename
        if not path.exists():
            return fail(f"missing required file: {path}")
        missing = check_sections(path, sections)
        if missing:
            return fail(f"{filename} missing sections: {', '.join(missing)}")

    gate_path = task_dir / "gate-result.json"
    if not gate_path.exists():
        return fail(f"missing required file: {gate_path}")

    try:
        gate = json.loads(gate_path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        return fail(f"invalid JSON in {gate_path}: {exc}")

    missing_keys = [key for key in REQUIRED_GATE_KEYS if key not in gate]
    if missing_keys:
        return fail(f"gate-result.json missing keys: {', '.join(missing_keys)}")

    if gate["risk_level"] not in ALLOWED_RISK:
        return fail(f"invalid risk_level: {gate['risk_level']}")
    if gate["status"] not in ALLOWED_STATUS:
        return fail(f"invalid status: {gate['status']}")

    if gate["status"] == "blocked":
        print(f"BLOCKED: {task_dir.name} has blocking findings", file=sys.stderr)
        return 2

    print(
        f"OK: {task_dir.name} risk={gate['risk_level']} "
        f"blocking_findings={gate['blocking_findings']} status={gate['status']}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
