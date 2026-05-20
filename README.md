# Odyssey

Odyssey is a durable orchestration platform for long-running intelligent tasks.

It is designed for AI agent workflows that need explicit state, recoverable
checkpoints, audit events, idempotent external invocations, quality gates,
human-review pauses, and plugin-based domain adaptation.

## Current Status

Status: active prototype, with a green Go test suite and a working novel-writing
domain plugin.

The core runtime now includes:

- FSM-based task execution with guarded transitions.
- Event recording, checkpoints, restore/resume paths, and DLQ routing.
- Artifact and knowledge stores for long-running task state.
- Quality gates with retry, halt, and manual-review actions.
- API server, worker, CLI, health checks, metrics, audit logging, and rate limiting.
- Plugin examples for hello-world, retry, webhooks, and novel generation.
- Project and platform materials under `docs/materials/`.

The novel plugin under `examples/plugins/novel/` is the main validation domain.
It has run a 25-chapter Chinese novella pipeline for `病怏怏的中药味`, including
World Engine snapshot integration, chapter render packages, quality feedback,
final audit/rewrite planning, FileLLM playback, API/Claude LLM backends, and
segmented generation for long chapters.

## Validation

Use the repository Makefile rather than a direct `go test` command. The Makefile
pins the local Go toolchain path and sandbox-safe build cache.

```bash
make test
make run-server
make smoke
make stop-server
```

Current local verification:

- `make test` -> pass, including runtime, server, CLI, quality, workflow, and
  `examples/plugins/novel`.
- Full 25-chapter FileLLM playback was recorded in `.odyssey-data/zhongyaowei/`.
- Crash recovery at chapter 12 was recorded in `.odyssey-data/zhongyaowei-recovery/`.

## Repository Layout

```text
cmd/
  odyssey-server/       API/control-plane entry point
  odyssey-worker/       worker entry point
  odysseyctl/           local CLI
  odyssey-novel-sim/    novel pipeline simulator
  odyssey-stress-test/  stress-test utility
  write-prompts/        prompt-file generator for novel chapters
internal/
  artifact/             generated artifact metadata
  audit/                audit recording and async audit path
  auth/                 API auth and rate limiting
  checkpoint/           checkpoint and DLQ models
  events/               event model
  fsm/                  finite state machine engine
  health/               readiness/liveness checks
  idempotency/          side-effect idempotency envelope
  knowledge/            versioned knowledge snapshots
  logging/              structured runtime logging
  metrics/              runtime metrics
  plugins/              plugin contracts and registry
  quality/              quality validators and gates
  review/               manual-review model
  runtime/              orchestration and recovery
  scheduler/            worker lease models
  store/                in-memory/persistent task stores
  watcher/              watcher YAML support
  workflow/             workflow/task graph primitives
examples/
  plugins/novel/        main novel-writing validation plugin
  plugins/hello-world/  minimal plugin example
  plugins/retry-plugin/ retry example
  plugins/webhook-plugin/
docs/
  materials/            roadmap, ADRs, requirements, design, testing, operations
```

## World Engine Integration

Odyssey should remain the domain-neutral runtime. World Engine is the narrative
world-simulation domain layer and should connect as a plugin/domain package, not
be hard-coded into Odyssey core.

The current integration points are:

- `Config.WorldEngineDB` and `Config.WorldEngineProject`.
- `ensureWorldEngineInitialized` and `world_snapshot.py` bridge calls.
- Cognitive/forbidden-fact context injection before chapter generation.
- Underwater event commit/audit paths.
- Final audit checks for cognitive closure gaps and never-reveal fact leaks.

## Design Commitments

Odyssey's runtime must preserve these invariants:

- State transitions are explicit and auditable.
- Illegal transitions fail closed.
- Checkpoints reference event history.
- External side effects go through an idempotency envelope.
- Plugin code cannot mutate core state directly.
- Domain behavior lives in plugins/packs, not in runtime core.
- DLQ items must contain enough context for operator action.

Read the guiding materials first:

- `docs/materials/总领说明.md`
- `docs/materials/00-governance/PROJECT_CHARTER.md`
- `docs/materials/00-governance/VERSION_EVOLUTION_ROADMAP.md`
- `docs/materials/00-governance/ADR-0004-core-domain-neutral-pack-extension.md`
- `docs/materials/02-design/WORKFLOW_KERNEL_AND_PACK_SYSTEM.md`
- `docs/materials/03-implementation-testing/PLATFORM_DEVELOPMENT_BACKLOG.md`
