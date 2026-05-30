# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
# Core Odyssey
go test ./...                                # run all tests
go test ./internal/fsm/ -run TestHook        # run a single test package/pattern
go run ./cmd/odyssey-worker                  # demo end-to-end flow
go run ./cmd/odysseyctl --store .odyssey-data tasks           # list tasks
go run ./cmd/odysseyctl --store .odyssey-data restore <tid> <cid>
gofmt -w cmd internal examples               # format

# Novel Plugin Tests (test/validation only — NOT production generation)
go test -v -run TestNovelPlugin_Mock ./examples/plugins/novel/   # all mock tests (27 tests)
go test -v -run TestNovelPlugin_Ch01RealLLM ./examples/plugins/novel/  # real LLM (2-5min)
go test -v -run TestNovelPlugin_QualityGate ./examples/plugins/novel/  # quality gate tests

# Novel Plugin Run (25 chapters, file-LLM mode — test only, NOT production)
cd examples/plugins/novel && go test -v -run TestNovelPlugin_Full25Chapters -timeout 300s

# Novel Generation — PRODUCTION ENTRY POINT (formal 25-chapter pipeline)
# This is the ONLY correct way to generate a formal novel.
# It uses IntegratedRuntime + WireUp + quality gate retry + knowledge layer + artifact store.
go run ./cmd/odyssey-novel-generate                                    # default: API backend, .odyssey-data/zhongyaowei/
go run ./cmd/odyssey-novel-generate -llm claude                        # Claude Code backend
go run ./cmd/odyssey-novel-generate -output-dir .odyssey-data/my-novel # custom output dir
go run ./cmd/odyssey-novel-generate -title "我的小说" -chapters 10     # custom title/chapter count
go run ./cmd/odyssey-novel-generate -help                              # show all flags

# Novel real-LLM integration test (outputs to /tmp/odyssey_full25/ — TEST ONLY, NOT PRODUCTION)
# This bypasses IntegratedRuntime entirely. Do NOT use for formal novel generation.
go test ./internal/domain/novel -run TestRunFull25RealLLM -timeout 3600s

# World Engine DB (Docker)
docker start postgres mysql neo4j           # four DB suite (pwd in Keychain: keychain://db-postgresql)
```

### Cross-repo daily baseline (do NOT use Full25Chapters as daily baseline)

```bash
# World Engine full test suite (876 tests, ~3s)
cd ~/Projects/active/ai/world-engine && PYTHONPATH=src uv run pytest -q

# Odyssey novel plugin — directed integration tests (~2s, no LLM)
cd ~/Projects/active/ai/odyssey && make test

# Legacy pre-XX-12 example tests can be enabled only when debugging the wrapper:
cd ~/Projects/active/ai/odyssey && /usr/local/go/bin/go test -tags legacy_novel_examples ./examples/plugins/novel \
  -run 'WorldEngine|FinalAudit|NovelClosure|P3Bridge|WETimeout|BuildValidators' -timeout 120s

# Full pre-release regression (LLM tests, ~5-8min)
cd ~/Projects/active/ai/odyssey && /usr/local/go/bin/go test ./internal/domain/novel -timeout 600s
```

The worker demo can use a file store instead of memory:
```bash
ODYSSEY_STORE_DIR=.odyssey-data go run ./cmd/odyssey-worker
```

Makefile shortcuts:
```bash
make test              # run all Go tests
make test-novel        # novel plugin mock tests only
```

## Architecture

**Module**: `github.com/odyssey-ai/odyssey` (Go 1.22, zero external dependencies)

Odyssey is a durable orchestration platform for AI agent and long-running intelligent tasks — a recoverable, auditable runtime with knowledge accumulation and quality gates. It powers a novel-writing pipeline with 25-chapter generation, World Engine integration for narrative simulation, and quality gates for output validation.

### Core execution flow

```
CreateTask → [AcquireLease → Checkpoint(Before) → Guard → Hook chain → Plugin.Execute → State transition → Checkpoint(After)]* → ReleaseLease
```

- `Runtime` (`internal/runtime/runtime.go`): the base orchestrator — task lifecycle, lease fencing, idempotent plugin execution, checkpoint creation, DLQ routing.
- `IntegratedRuntime` (`internal/runtime/integrated.go`): extends Runtime with knowledge layer, guard evaluation, hook chains, quality gates, metrics, health, audit, and side-effect management. Each concern is split into its own file (`integrated_guard.go`, `integrated_knowledge.go`, etc.).

### FSM engine (`internal/fsm/`)

- `fsm.Definition` declares states, transitions, guards, and version.
- `fsm.Engine` drives execution via `Next(state)` to find valid transitions.
- `fsm.GuardRegistry` evaluates guard conditions before transitions proceed.
- `fsm.HookRegistry` runs enter/exit/transition hooks; failed hook chains roll back via `HookTransaction.Rollback()`.

### Plugin contract (`internal/plugins/`)

```go
type Plugin interface {
    Manifest() Manifest
    Definition() fsm.Definition
    Execute(ctx context.Context, ec ExecutionContext) error
}
```

Plugins are registered globally via `Register()` / `Lookup()`. They cannot mutate core state — only interact through `Plugin.Execute`. Compatibility is checked via SemVer.

### Event sourcing and recovery

- Events are append-only (`internal/events/`), 14 types covering lifecycle, state transitions, invocations, and leases.
- Checkpoints reference `LastEventID` for consistency verification.
- `RecoveryManager` (`internal/runtime/recovery.go`) replays events, validates consistency, and generates recovery plans (resume/restore/retry/manual).

### Idempotency

- Plugin invocations are deduplicated via SHA-256 key hashing.
- External side effects (`internal/idempotency/sideeffect.go`) go through an envelope that caches results and supports reconciliation with external systems.

### L1 feature toggle

`IntegratedRuntime` uses a `Config` struct to enable/disable each L1 feature independently: knowledge, guards, hooks, quality, metrics, health, audit, side effects.

## Novel Plugin (examples/plugins/novel/)

The novel plugin generates a complete multi-chapter novel through Odyssey's orchestration.

### Pipeline

```
Seed Knowledge → [Chapter 1..25: Generate → Validate → Quality Gate → Commit Knowledge] → Final Audit
```

**Key files:** `examples/plugins/novel/plugin.go` is a compatibility wrapper. The domain pack lives in `internal/domain/novel/`: `plugin.go` (orchestration/hooks), `chapters.go` (25-chapter defs), `seeder.go` (knowledge seeding), `llm.go` (LLM backends), `prompt.go` (prompt construction), `quality_gates.go` (validators), `quality_feedback.go` (rewrite instructions), `adapter/` (WE bridge), `world_engine_fix.go` (WE integration helpers), `final_audit.go` (post-completion audit)

### Word target & segmented generation

- Each chapter has a `WordTarget` set in `chapters.go` (ranges 2K–12K+)
- Prompt injects target word count: `=== 字数目标 === 本章需约 XX 字`
- Chapters with WordTarget > 6,000 auto-split into 2–3 segments
- Quality gate `minWords` = WordTarget × 0.7 (70% minimum)
- Word counts follow Freytag's Pyramid / cognitive load curve

## World Engine Integration

World Engine (`~/Projects/active/ai/world-engine/`) provides narrative simulation. Project is Chinese-language (中药味 novel). All NPC names, character profiles, YAML events, and fixtures are in Chinese.

### Iceberg Model (7/8 underwater → 1/8 surface)

1. **Layer 1: NPCTimeline (deterministic)** — script-based underwater events committed via `npc_timeline_cli.py`
2. **Layer 2: LLM causal gap filling** — events grow organically between predefined structure nodes
3. **Surface rendering** — 1/8 of content is rendered by LLM into chapter prose
4. **Post-chapter verification** — `epistemicValidator` checks chapter text against forbidden facts (epistemic state)

### Key World Engine paths
- `fixtures/zhongyaowei/events_ch*.yaml`, `seed_events.yaml`, `plot_threads.yaml`, `character_profiles.yaml`
- `scripts/npc_timeline_cli.py`, `scripts/causal_check.py`
- `src/world_engine/epistemic.py`
- `docs/EVENT_DEFINITION_SPEC.md`

### Validators

Shared factory `buildValidators()` in `plugin.go` registers validators in order:

| Validator | Source | Checks |
|-----------|--------|--------|
| chapterValidator | quality_gates.go | word count ≥ target × 0.7 |
| structuralValidator | quality_gates.go | chapter structure (intro/body/close) |
| characterConstraintValidator | quality_gates.go | character personality alignment |
| epistemicValidator | world_engine.go | forbidden facts not leaked (WE required) |
| causalChainValidator | quality_gates.go | causal chain coherence ≥ 0.8 (WE required) |

WE-dependent validators only register when `worldEngineDB != ""`.

## Design invariants (do not break)

- State transitions must be explicit and auditable; illegal transitions fail closed.
- Checkpoints must reference event history (by `LastEventID`).
- External side effects go through the idempotency envelope.
- Plugin code cannot mutate core state directly.
- DLQ items must contain enough context for operator action.
- Hook chain failures trigger reverse-order rollback of already-executed hooks.
- **Code changes go through CC (Claude Code) workers** — Hermes Agent only dispatches, never edits code directly.
- **All project content is in Chinese** — NPC names, YAML events, chapter text, fixtures.
- **Chapter word counts follow a rhythm curve** (Freytag's Pyramid + cognitive load + iceberg model), not uniform distribution.

## Mandatory Design Review Protocol

For non-trivial changes, Claude Code should not jump straight from request to
patch.

### Changes that must enter design review first

- runtime behavior changes
- checkpoint, restore, replay, or side-effect changes
- source-of-truth or authority-boundary changes
- quality gate or severity semantic changes
- formal production path vs test path changes
- long-horizon generation behavior changes

### Required review packet

Create a task directory under:

`docs/reviews/design/<task-id>/`

Required files:

- `design-contract.md`
- `critic-report.md`
- `validation-plan.md`
- `gate-result.json`
- `handoff.md` when work is handed from one tool or session to another

Templates live in:

`docs/reviews/design/_template/`

### Required behavior

Before implementation is considered ready:

1. Fill the design contract.
2. Run a critic pass that explicitly searches for path divergence, long-horizon
   drift, recovery incompleteness, and source-of-truth ambiguity.
3. Write a validation plan covering S1-S5.
4. Run:

```bash
make design-review TASK=docs/reviews/design/<task-id>
```

### Short-context handoff rule

Claude Code should prefer compressed handoff state over replaying long chat
history.

When handing work to or receiving work from Codex or another session:

1. Read the packet files first.
2. Read `handoff.md` second.
3. Only read additional chat or terminal history if the packet and handoff are
   insufficient.

The goal is to preserve durable state in files and keep context cost bounded.

### Blocking rule

If `critic-report.md` contains unresolved blocking changes, or
`gate-result.json` has `"status": "blocked"`, Claude Code should not treat the
task as implementation-ready.

### Role guidance

- Builder: produce the contract and implementation plan
- Critic: challenge assumptions and fill `critic-report.md`
- Operator: inspect durability, replay, rollback, and observability concerns

These roles may be executed by one Claude session in sequence, but they must be
kept distinct in output.

## When changing runtime behavior

Pre-read: `docs/materials/01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`, `docs/materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`
Novel plugin: `ARCHITECTURE_GAP_ANALYSIS.md` (13 known gaps), `AGENT_PROGRESS.md` (pipeline status)
World Engine: `~/Projects/active/ai/world-engine/docs/EVENT_DEFINITION_SPEC.md`, `fixtures/zhongyaowei/plot_threads.yaml`
Narrative model work: query engramdb `recall_memories` for "reader knowledge curve", "bidirectional relationship", "somatic marker"

Add/update an ADR when changing: public API, storage model, event schema, checkpoint format, plugin contract, security model, or recovery behavior.
