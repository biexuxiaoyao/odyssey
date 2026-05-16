# Domain Pack Scenarios

Version: v0.2 draft
Status: Planning material
Owner: Odyssey core team
Last updated: 2026-05-16

## Purpose

This document defines the first domain packs used to validate Odyssey's platform primitives.

The goal is not to build full vertical products immediately. The goal is to choose scenarios different enough to prove that Workflow, Artifact, HumanReview, Watcher, QualityGate, and SideEffect are truly domain-neutral.

## Selection Principle

A domain pack is valuable for platform validation when it has:

- Long-running execution.
- Multiple independent steps.
- Artifacts exchanged between steps.
- Human gates.
- External tools or systems.
- Failure recovery needs.
- Side effects that must not be duplicated.

## Scenario A: Content Studio Pack

### Business Story

Turn source material into publishable media through a supervised AI production pipeline.

### Workflow

```text
source_ingest
  -> script_adaptation
  -> storyboard_generation
  -> character_asset_generation
  -> scene_rendering
  -> video_assembly
  -> quality_review
  -> publishing_draft
```

### Main Artifacts

- Source text.
- Clean chapter files.
- Script.
- Storyboard JSON.
- Character bible.
- Prompt pack.
- Images.
- Audio.
- Scene videos.
- Final video.
- Publishing draft.
- Review decisions.

### Human Gates

- Script approval.
- Storyboard approval.
- Character consistency approval.
- Final video approval.
- Publish approval.

### Quality Gates

- Story continuity.
- Character consistency.
- Scene completeness.
- Audio/video sync.
- Resolution and duration checks.
- Platform policy checks.

### External Adapters

- LLM adapter.
- Image generation adapter.
- Video renderer adapter.
- ffmpeg adapter.
- Publishing platform adapter.

### Platform Capabilities Validated

- ArtifactStore.
- Knowledge schema.
- HumanReview.
- ToolAdapter.
- QualityGate.
- SideEffect governance.
- Workflow visualization.

### Non-Goals

- Odyssey core must not know what a character, chapter, or storyboard means.
- Odyssey core must not depend on a specific image or video generation tool.

## Scenario B: Quant Ops Pack

### Business Story

Run a supervised quantitative research or trading operation with strong audit and risk control.

### Workflow

```text
market_data_snapshot
  -> data_quality_check
  -> factor_calculation
  -> signal_generation
  -> backtest_or_simulation
  -> risk_gate
  -> human_approval
  -> paper_trade_or_order_submission
  -> execution_report
  -> reconciliation
```

### Main Artifacts

- Market data snapshot.
- Data quality report.
- Factor file.
- Signal file.
- Backtest report.
- Risk report.
- Order plan.
- Approval record.
- Broker receipt.
- Fill report.
- Reconciliation report.

### Human Gates

- Strategy deployment approval.
- Risk override approval.
- Live order approval.

### Quality Gates

- Data freshness.
- Missing data threshold.
- Factor stability.
- Backtest sanity.
- Position limits.
- Drawdown limits.
- Order notional limits.
- Blacklist checks.

### External Adapters

- Data vendor adapter.
- Research engine adapter.
- Backtest engine adapter.
- Broker or paper-trading adapter.
- Notification adapter.

### Platform Capabilities Validated

- ScheduleTrigger.
- Time window constraints.
- HumanReview.
- Strong SideEffect idempotency.
- Audit trail.
- Artifact lineage.
- Recovery after partial external execution.

### Non-Goals

- Odyssey core must not implement trading strategies.
- Odyssey core must not directly integrate any broker.
- Live trading should remain behind explicit human approval until proven safe.

## Scenario C: CodeDev Pack

### Business Story

Coordinate a multi-step software engineering task with generated code, tests, review, and delivery artifacts.

### Workflow

```text
requirement_analysis
  -> architecture_design
  -> task_breakdown
  -> workspace_setup
  -> implementation
  -> test_generation
  -> test_execution
  -> static_analysis
  -> human_code_review
  -> pr_summary
  -> delivery
```

### Main Artifacts

- Requirement summary.
- Architecture note.
- Task plan.
- Git branch or worktree reference.
- Patch.
- Test output.
- Coverage report.
- Static analysis report.
- Review comments.
- PR summary.

### Human Gates

- Architecture approval.
- High-risk patch approval.
- Merge approval.

### Quality Gates

- Tests pass.
- Coverage threshold.
- Lint/static analysis.
- Security scan.
- No unrelated file churn.
- Public API compatibility.

### External Adapters

- Git adapter.
- Test runner adapter.
- Static analysis adapter.
- Code generation agent adapter.
- GitHub/GitLab adapter.
- CI adapter.

### Platform Capabilities Validated

- Workspace isolation.
- ArtifactStore for patches and logs.
- QualityGate.
- HumanReview.
- SideEffect governance for PR creation and merge.
- ToolAdapter abstraction.

### Non-Goals

- Odyssey core must not become a code generation agent.
- Odyssey core must not hard-code GitHub, Go, Python, or JavaScript.

## Cross-Domain Capability Matrix

| Capability | Content Studio | Quant Ops | CodeDev | Core Candidate |
|------------|----------------|-----------|---------|----------------|
| TaskGraph | yes | yes | yes | yes |
| ArtifactStore | yes | yes | yes | yes |
| HumanReview | yes | yes | yes | yes |
| Watcher rules | yes | yes | yes | yes |
| QualityGate | yes | yes | yes | yes |
| SideEffect governance | yes | yes | yes | yes |
| Knowledge schema | yes | yes | partial | yes |
| ScheduleTrigger | partial | yes | partial | yes |
| Workspace isolation | no | partial | yes | pack/core boundary |
| Trading calendar | no | yes | no | domain pack |
| Character consistency | yes | no | no | domain pack |
| Git worktree | no | no | yes | domain pack |

## Acceptance Criteria for v0.5

- Each domain pack defines at least one workflow template.
- Each domain pack produces at least three artifacts.
- Each domain pack has at least one human review gate.
- Each domain pack has at least one quality gate.
- Each domain pack uses at least one external adapter.
- Each domain pack demonstrates one recovery or retry path.
- No domain-specific symbols are imported by core runtime packages.

## Customer Story Framing

Content Studio:

> Odyssey keeps a long AI media production chain observable, recoverable, and reviewable from source material to publishing draft.

Quant Ops:

> Odyssey keeps research, signals, risk decisions, approvals, and execution side effects tied to a durable audit trail.

CodeDev:

> Odyssey coordinates AI-assisted software delivery so generated changes are tested, reviewed, and recoverable instead of being an opaque agent session.
