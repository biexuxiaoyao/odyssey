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

# Novel Plugin Tests
go test -v -run TestNovelPlugin_Mock ./examples/plugins/novel/   # all mock tests (27 tests)
go test -v -run TestNovelPlugin_Ch01RealLLM ./examples/plugins/novel/  # real LLM (2-5min)
go test -v -run TestNovelPlugin_QualityGate ./examples/plugins/novel/  # quality gate tests

# Novel Plugin Run (25 chapters, file-LLM mode)
cd examples/plugins/novel && go test -v -run TestNovelPlugin_Full25Chapters -timeout 300s

# World Engine DB (Docker)
docker start postgres mysql neo4j           # four DB suite (pwd: myPassw0rd!)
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

**Key files:**
- `plugin.go` — main orchestration: hooks, chapter lifecycle, `enterChapterHook`/`exitChapterHook`; `buildValidators()` shared factory used by both `WireUp` and `executeEnhanced`
- `chapters.go` — 25-chapter definitions (KeyDetails, POV, plot beats, word targets)
- `seeder.go` — knowledge seeding: narrative goals, character profiles, objects, plot threads, foreshadowing
- `llm.go` — LLM interface: MockLLM (tests), FileLLM (pre-generated), APILLM (remote API), ClaudeCodeLLM (claude -p)
- `prompt.go` — prompt construction: chapter context, key details, word targets, POV perspective
- `quality_gates.go` — quality validators: chapterValidator, epistemicValidator (World Engine), causalChainValidator, characterConstraintValidator, structuralValidator
- `quality_feedback.go` — rewrite instruction builder per violation type (role-aware, position-aware)
- `world_engine.go` — World Engine bridge: NPCTimeline (Layer 1 deterministic events), CognitiveContext (forbidden facts), UnderwaterEvents (Layer 2 LLM causal gap filling), epistemic fact query
- `final_audit.go` — post-completion audit: foreshadowing closure, plot thread resolution, narrative goal drift
- `run_full25_test.go` — full 25-chapter orchestration test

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

### Key World Engine files

- `fixtures/zhongyaowei/events_ch01.yaml` to `events_ch25.yaml` — underwater event templates
- `fixtures/zhongyaowei/seed_events.yaml` — seed events for all chapters
- `fixtures/zhongyaowei/plot_threads.yaml` — 8 plot threads mapped to 3 volumes (苦香/散了/回响)
- `fixtures/zhongyaowei/character_profiles.yaml` — character profiles
- `scripts/npc_timeline_cli.py` — NPCTimeline CLI (deterministic underwater events)
- `scripts/causal_check.py` — causal chain validation (score ≥ 0.8)
- `src/world_engine/epistemic.py` — epistemic model (forbidden fact management)
- `docs/EVENT_DEFINITION_SPEC.md` — event spec documentation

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

## When changing runtime behavior

Read these first:
- `docs/materials/01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`
- `docs/materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`

Read these when changing novel plugin:
- `ARCHITECTURE_GAP_ANALYSIS.md` — 13 known gaps (P0–P2), prioritization, phased roadmap
- `AGENT_PROGRESS.md` — current pipeline status, test results, chapter word count table
- `~/Projects/active/ai/world-engine/docs/EVENT_DEFINITION_SPEC.md` — World Engine event spec
- `~/Projects/active/ai/world-engine/fixtures/zhongyaowei/plot_threads.yaml` — plot thread definitions

### CC Memory — Deep Architecture Derivation (May 2026)

CC's project memory at `~/.claude/projects/.../memory/` contains architecture derivations from sub-agent deep reasoning:
- `deep-derive-reader-knowledge-curve.md` — Reader as virtual character (3 knowledge channels)
- `deep-derive-bidirectional-relationship.md` — Meta-belief model for character pairs
- `deep-derive-somatic-marker-system.md` — Sensory-physical markers as emotional proxies

Read these when designing narrative model extensions or quality gate additions.

Add or update an ADR when changing: public API, storage model, event schema, checkpoint format, plugin contract, security model, or recovery behavior.
