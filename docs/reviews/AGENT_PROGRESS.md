# Odyssey Novel Writer — Progress Report

**Last updated**: 2026-05-27 (v1.0.1 engineering stabilization complete)

## Status: v1.0.1 — STABLE, FULLY INSTRUMENTED

The novel pipeline is fully functional with 25-chapter end-to-end generation,
quality evaluation across 6 dimensions, World Engine integration for narrative
simulation, and a complete cross-work calibration toolchain ready for
second-work validation.

## v1.0 — Narrative Method Stack (2026-05-25)
- **VE-1**: ProseGroundedScore — P5 evaluator prose groundedness scoring
- **VE-2**: P3 Reader Panel stabilization + gate integration
- **VE-3**: Auto-closed-loop pipeline — ExecuteRevisionLoop + RerunAndCompare + NextRound
- **VE-4**: Language-level evaluation expansion — LanguageLayerBreakdown + --language-detail
- **v1.0 release**: `04d5018 feat(novel): complete v1.0 narrative method stack`

## v1.0.1 — Engineering Stabilization (2026-05-27)
### P1 Bridge Test Hardening
- UV_CACHE_DIR sandbox permission fix: use t.TempDir() and default cache instead of sibling repo path
- we_p1_adapter.go now reuses configureCommand() for consistent env setup
- adapter 17 tests all green
- **Commit**: `870ab77`, `5e40434`

### P2 Commit Splitting (50 files → 6 semantic commits)
1. `e551834` — Centralize diagnostic thresholds (diagnostic_constants.go)
2. `b589e85` — Extract intentional and never-reveal registries
3. `afb31b1` — Add calibration extraction and threshold tools
4. `694b461` — Expose diagnostic-config CLI
5. `870ab77` — Bridge test hardening
6. `cb6bb3a` — v1.0.1 hardening checklist + cross-work migration guide
- Format noise (runtime/workflow/watcher) excluded from commits

### P3 Calibration Toolchain Integration
- **CLI**: `-format calibration-report` with `-quality-report`, `-calibration-artifact-dir`, `-reference-profile`
- **Structures**: `ScoreDistributionInput`, `BuildScoreDistributionFromQualityReport()`
- **Accessors**: `DefaultReferenceLexicon()`, `DefaultReferenceThresholds()`, `ResolveReferenceProfile()`
- **Artifacts**: `calibration.marker_lexicon.json`, `calibration.thresholds.json`, `calibration.report.json`
- **7 tests** covering domain + CLI layers
- **Commit**: `5372856`

### P4 Cross-Work Migration Documentation
- `docs/跨作品复用检查单.md` upgraded from function-name references to CLI-driven SOP
- Includes: 4-step workflow (extract → validate → trial → lock), Done Definition, version record
- `docs/second-work-calibration-dry-run.md` with executable command examples
- **Commit**: `13a0c53`, `ddb5939`

### Single Source of Truth Registries
- `known_bugs_registry.go`: KnownBug type + GetKnownBugs() (black umbrella, Milan scent)
- `cognitive_closure_registry.go`: 6 cognitive closure expectations with keywords
- `boundary_check.go`: FormatBoundaryCheck() outputting 8-domain zhongyaowei-specific summary
- `-format boundary-check`: CLI entry for cross-work migration asset inventory
- final_audit.go now consumes registries instead of inline hardcoded lists
- **Commit**: `6478ae3`

### Final Audit Enhancement
- mechanism_failure residual category added (was missing despite P2-1 implementation)
- ResidualCategoryCounts and summary output include new category
- **Commit**: `71fb16d`

## Current CLI Capabilities
| Command | Purpose |
|---------|---------|
| `-format json` | Full quality evaluation report |
| `-format summary` | Summary view |
| `-format calibration-report` | Cross-work calibration with 3 artifacts |
| `-format diagnostic-config` | Diagnostic parameter observation |
| `-format boundary-check` | List all zhongyaowei-specific assets |
| `-format method-validation` | Cross-genre method validation |
| `-format baseline-diff` | Baseline comparison |
| `-format reader-panel` | Reader panel signals |
| `-format hit-map / embodiment / inevitability` | 6-dim evaluation views |

## Test Status
- **`make test`**: ✅ PASS (all packages)
- **`go test ./...` with repo-local cache**: ✅ PASS
- **adapter tests**: ✅ 17 tests PASS
- **Domain tests**: ✅ novel domain 21s, adapter 3.7s
- **Note**: Must use `make test` or set `UV_CACHE_DIR` for bridge tests

## Pipeline Results (Phase 1 & 2)
- **25 chapters**: 92,877 CJK characters (9.3万字), 162 events, 53 checkpoints
- **Crash recovery**: ch12 failure → restored from checkpoint → completed
- **Result**: PASSED

## Bridge Integration (Odyssey ↔ World Engine)
- 12 bridge scripts with unified `--db-path`/`--world-id` parameter convention
- 7 active validators (structural, character, continuity, sensory, world rules, causal chain, semantic overlap)
- dramaticIronyValidator + staleDetailValidator + segmentContinuityValidator active
- Cross-repo smoke: `~/Projects/smoke-test-bridge.sh`
- Bridge contract: `~/Projects/active/ai/world-engine/docs/bridge-contracts.md`

## Priorities After v1.0.1
1. **Second-work cross-genre validation** — calibration dry run on a different novel
2. Content versioning (A-domain) — prose git repo, version_manifest, version tags
3. Human review interface (F-domain) — ManualReviewTicket, review gate, audit trail

完成！25章全部生成并跑通 Odyssey pipeline。输出在 `.odyssey-data/zhongyaowei/chapters/`。
