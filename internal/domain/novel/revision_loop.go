package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const revisionLoopBaselineFile = "revision_loop_baseline.json"

// RevisionApplyMode controls how revision packages are applied to chapter text.
type RevisionApplyMode int

const (
	// ModeDirectApply calls the LLM to revise the target chapter and writes the
	// result back to disk. This is the production behaviour.
	ModeDirectApply RevisionApplyMode = iota

	// ModeDryRun reads each revision package, prints a summary, and skips the
	// LLM call. No files are modified. Safe to run without an API key.
	ModeDryRun

	// ModeExternalWriter writes the revision package together with the original
	// chapter text into p4_revision_output/ so an external writing tool can
	// consume them later.
	ModeExternalWriter
)

// String returns a human-readable label for the apply mode.
func (m RevisionApplyMode) String() string {
	switch m {
	case ModeDirectApply:
		return "direct-apply"
	case ModeDryRun:
		return "dry-run"
	case ModeExternalWriter:
		return "external-writer"
	default:
		return "unknown"
	}
}

type RevisionLoopArtifact struct {
	Version       string                `json:"version"`
	Deterministic bool                  `json:"deterministic"`
	Items         []RevisionLoopItem    `json:"items"`
	Summary       string                `json:"summary"`
	NextRound     *RevisionLoopArtifact `json:"next_round,omitempty"`
	// FailedPackages accumulates paths of revision packages whose application
	// failed during per-package isolated execution. A non-empty slice means
	// that at least one package could not be applied, but the remaining
	// packages (if any) were processed normally.
	FailedPackages []string `json:"failed_packages,omitempty"`
	// PlanCorrections holds ChapterIntentPlan corrections generated from
	// the same findings that produced prose revision packages. Corrections
	// target the plan layer (silence budget, forbidden explanations, cashout
	// requirements) rather than the prose layer.
	PlanCorrections []ChapterIntentPlanCorrection `json:"plan_corrections,omitempty"`
}

type RevisionLoopItem struct {
	FindingSource string `json:"finding_source"`
	FindingType   string `json:"finding_type"`
	GeneratedTask string `json:"generated_task"`
	RerunTarget   string `json:"rerun_target"`
	AfterDiff     string `json:"after_diff,omitempty"`
	NextDecision  string `json:"next_decision"`
	Provenance    string `json:"provenance"`
}

// RevisionLoopTaskPackage is the executable payload written by ExecuteRevisionLoop.
// It is intentionally deterministic and JSON-only so an external writing tool can
// apply the task, then call RerunAndCompare on the same prose directory.
type RevisionLoopTaskPackage struct {
	Version            string              `json:"version"`
	Deterministic      bool                `json:"deterministic"`
	PackageID          string              `json:"package_id"`
	LoopItem           RevisionLoopItem    `json:"loop_item"`
	TargetChapter      string              `json:"target_chapter,omitempty"`
	Instruction        string              `json:"instruction"`
	AcceptanceCriteria []string            `json:"acceptance_criteria"`
	Preserve           []string            `json:"preserve,omitempty"`
	ForbiddenChange    []string            `json:"forbidden_change,omitempty"`
	SourceTask         *IntentRevisionTask `json:"source_task,omitempty"`
	ReaderFinding      *ReaderFinding      `json:"reader_finding,omitempty"`
	RecheckHints       []string            `json:"recheck_hints"`
}

func BuildRevisionLoopArtifact(report NovelQualityReport) *RevisionLoopArtifact {
	items := make([]RevisionLoopItem, 0)
	for _, task := range report.AestheticRevisionTasks {
		decision := "continue_revision"
		if task.Type == FindingEchoStructure {
			decision = "hold_as_soft_debt"
		}
		items = append(items, RevisionLoopItem{FindingSource: "IntentFinding", FindingType: string(task.Type), GeneratedTask: string(task.ID), RerunTarget: task.ChapterID, AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: decision, Provenance: "p5_intent"})
	}
	if report.ReaderSignals != nil {
		for i, f := range report.ReaderSignals.Findings {
			decision := "continue_revision"
			if f.Type == ObservationQuestion || containsEchoDebt(f.Text) {
				decision = "hold_as_soft_debt"
			}
			items = append(items, RevisionLoopItem{FindingSource: "ReaderFinding", FindingType: string(f.Type), GeneratedTask: fmt.Sprintf("reader-%02d-%s", i+1, f.Chapter), RerunTarget: f.Chapter, AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: decision, Provenance: "p3_reader"})
		}
	}
	if len(report.AestheticRevisionTasks) > 0 && report.ReaderSignals != nil && len(report.ReaderSignals.Findings) > 0 {
		items = append(items, RevisionLoopItem{FindingSource: "MergedFinding", FindingType: "p3_p5_joint", GeneratedTask: "merged-reader-intent-queue", RerunTarget: "targeted_chapters", AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: "rerun_specific_chapters", Provenance: "p3_reader+p5_intent"})
	}
	planCorrections := BuildPlanCorrections(report)
	art := &RevisionLoopArtifact{
		Version:         "revision_loop_v0",
		Deterministic:   true,
		Items:           items,
		PlanCorrections: planCorrections,
	}
	art.Summary = fmt.Sprintf("Revision loop: %d machine-consumable queue items, %d plan corrections", len(items), len(planCorrections))
	return art
}

// ExecuteRevisionLoop consumes continue_revision items and writes deterministic
// revision task packages under proseDir/p4_revision. It also stores the input
// report as the rerun baseline so RerunAndCompare can compute before/after deltas.
func (a *RevisionLoopArtifact) ExecuteRevisionLoop(ctx context.Context, report NovelQualityReport, proseDir string) ([]string, error) {
	if a == nil {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	outDir := filepath.Join(proseDir, "p4_revision")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	if err := writeRevisionLoopBaseline(outDir, report); err != nil {
		return nil, err
	}

	paths := make([]string, 0)
	for _, item := range a.Items {
		if err := ctx.Err(); err != nil {
			return paths, err
		}
		if item.NextDecision != "continue_revision" {
			continue
		}
		pkg := BuildRevisionTask(report, item)
		data, err := json.MarshalIndent(pkg, "", "  ")
		if err != nil {
			return paths, err
		}
		path := filepath.Join(outDir, safeRevisionFileName(item.GeneratedTask)+".json")
		if err := os.WriteFile(path, data, 0644); err != nil {
			return paths, err
		}
		paths = append(paths, path)
	}

	// Write plan correction files alongside revision packages.
	for _, corr := range a.PlanCorrections {
		if err := ctx.Err(); err != nil {
			return paths, err
		}
		data, err := json.MarshalIndent(corr, "", "  ")
		if err != nil {
			return paths, err
		}
		fileName := fmt.Sprintf("plan-correction-%s-%s.json", corr.ChapterID, corr.CorrectionSource)
		corrPath := filepath.Join(outDir, safeRevisionFileName(fileName))
		if err := os.WriteFile(corrPath, data, 0644); err != nil {
			return paths, err
		}
		paths = append(paths, corrPath)
	}

	return paths, nil
}

// RerunAndCompare reruns the deterministic quality evaluator over proseDir,
// compares it with the baseline stored by ExecuteRevisionLoop, updates item
// decisions with improved/regressed/unchanged, and links a next round when useful.
//
// When the verdict is "regressed", RerunAndCompare automatically restores
// chapter backups (*.txt.bak) created by applyRevisionPackages so prose is
// reverted to its pre-revision state.
func (a *RevisionLoopArtifact) RerunAndCompare(proseDir string) (*RevisionBaselineDiff, error) {
	if a == nil {
		return nil, nil
	}
	before, err := readRevisionLoopBaseline(filepath.Join(proseDir, "p4_revision"))
	if err != nil {
		return nil, err
	}
	chapters, err := readRevisionLoopChapters(proseDir)
	if err != nil {
		return nil, err
	}
	p := NewPluginWithConfig(Config{Enhanced: true, ChapterCount: len(chapters)})
	p.LoadChaptersForQuality(chapters)
	after := p.EvaluateLoadedNovelQuality(context.Background())
	diff := ComputeBaselineDiff(before, after)
	decision := revisionLoopDiffDecision(diff)
	for i := range a.Items {
		if a.Items[i].NextDecision == "continue_revision" || a.Items[i].NextDecision == "rerun_specific_chapters" {
			a.Items[i].AfterDiff = decision
		}
		if decision == "regressed" && a.Items[i].NextDecision == "continue_revision" {
			a.Items[i].NextDecision = "hold_as_soft_debt"
		}
	}

	// — automatic rollback on regressed —
	if decision == "regressed" {
		restored := restoreRevisionBackups(proseDir)
		if restored > 0 {
			log.Printf("[revision-loop] RerunAndCompare: regressed — restored %d chapter backup(s)", restored)
		}
	}

	if decision == "improved" {
		next := BuildRevisionLoopArtifact(after)
		if hasContinueRevisionItems(next.Items) {
			a.NextRound = next
		}
	}
	return diff, nil
}

// BuildRevisionTask converts a single loop item into a concrete revision package.
func BuildRevisionTask(report NovelQualityReport, item RevisionLoopItem) RevisionLoopTaskPackage {
	pkg := RevisionLoopTaskPackage{
		Version:       "revision_loop_task_v0",
		Deterministic: true,
		PackageID:     safeRevisionFileName(item.GeneratedTask),
		LoopItem:      item,
		TargetChapter: item.RerunTarget,
		Instruction:   fmt.Sprintf("修订 %s/%s，目标章节 %s；修订后 rerun quality evaluator 并比较 baseline diff。", item.FindingSource, item.FindingType, item.RerunTarget),
		AcceptanceCriteria: []string{
			"target finding no longer appears as continue_revision after rerun",
			"post-revision comparison is improved or unchanged, not regressed",
		},
		RecheckHints: []string{"rerun novel quality report", "compare revision loop baseline", "inspect target chapter findings"},
	}
	if task, ok := findIntentRevisionTask(report.AestheticRevisionTasks, item.GeneratedTask); ok {
		pkg.SourceTask = &task
		pkg.Instruction = task.Instruction
		if pkg.Instruction == "" {
			pkg.Instruction = task.Summary
		}
		pkg.Preserve = append([]string(nil), task.Preserve...)
		pkg.ForbiddenChange = append([]string(nil), task.ForbiddenChange...)
		pkg.AcceptanceCriteria = append(pkg.AcceptanceCriteria,
			fmt.Sprintf("%s task %s is cleared or downgraded", task.Type, task.ID),
			fmt.Sprintf("allowed_change=%s", task.AllowedChange),
		)
	}
	if finding, ok := findReaderFinding(report.ReaderSignals, item.GeneratedTask); ok {
		pkg.ReaderFinding = &finding
		pkg.Instruction = fmt.Sprintf("根据读者面板反馈修订：%s", finding.Text)
		pkg.AcceptanceCriteria = append(pkg.AcceptanceCriteria, "reader finding is absent or no longer notable after rerun")
	}
	pkg.AcceptanceCriteria = dedupeStrings(pkg.AcceptanceCriteria)
	return pkg
}

// ComputeBaselineDiff compares a pre-revision report with a rerun report.
func ComputeBaselineDiff(before, after NovelQualityReport) *RevisionBaselineDiff {
	beforeSnap := revisionLoopSnapshot(before)
	afterSnap := revisionLoopSnapshot(after)
	return &RevisionBaselineDiff{
		Version:       revisionBriefVersion,
		Deterministic: true,
		Before:        beforeSnap,
		TargetAfter:   afterSnap,
		Deltas: RevisionBaselineSnapshot{
			OverallScore:      round2(afterSnap.OverallScore - beforeSnap.OverallScore),
			TargetWordRatio:   round4(afterSnap.TargetWordRatio - beforeSnap.TargetWordRatio),
			ClosureScoreAvg:   round4(afterSnap.ClosureScoreAvg - beforeSnap.ClosureScoreAvg),
			ValidatorPassRate: round4(afterSnap.ValidatorPassRate - beforeSnap.ValidatorPassRate),
			FinalAuditIssues:  afterSnap.FinalAuditIssues - beforeSnap.FinalAuditIssues,
			ReadinessScore:    round2(afterSnap.ReadinessScore - beforeSnap.ReadinessScore),
		},
	}
}

func baselineDecision(diff *RevisionBaselineDiff) string {
	if diff == nil {
		return "not_rerun"
	}
	if diff.Deltas.OverallScore > 1 || diff.Deltas.ReadinessScore > 1 {
		return "improved"
	}
	if diff.Deltas.OverallScore < -1 || diff.Deltas.ReadinessScore < -1 {
		return "regressed"
	}
	return "unchanged"
}

func revisionLoopDiffDecision(diff *RevisionBaselineDiff) string {
	if diff == nil {
		return "unchanged"
	}
	improved, regressed := 0, 0
	if diff.Deltas.OverallScore > 0 {
		improved++
	} else if diff.Deltas.OverallScore < 0 {
		regressed++
	}
	if diff.Deltas.ReadinessScore > 0 {
		improved++
	} else if diff.Deltas.ReadinessScore < 0 {
		regressed++
	}
	if diff.Deltas.ValidatorPassRate > 0 {
		improved++
	} else if diff.Deltas.ValidatorPassRate < 0 {
		regressed++
	}
	if diff.Deltas.ClosureScoreAvg > 0 {
		improved++
	} else if diff.Deltas.ClosureScoreAvg < 0 {
		regressed++
	}
	if diff.Deltas.FinalAuditIssues < 0 {
		improved++
	} else if diff.Deltas.FinalAuditIssues > 0 {
		regressed++
	}
	if improved > regressed {
		return "improved"
	}
	if regressed > improved {
		return "regressed"
	}
	return "unchanged"
}

func containsEchoDebt(text string) bool {
	return containsAny(text, []string{"echo_structure", "回响", "回声", "呼应"})
}

func writeRevisionLoopBaseline(outDir string, report NovelQualityReport) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, revisionLoopBaselineFile), data, 0644)
}

func readRevisionLoopBaseline(outDir string) (NovelQualityReport, error) {
	data, err := os.ReadFile(filepath.Join(outDir, revisionLoopBaselineFile))
	if err != nil {
		return NovelQualityReport{}, err
	}
	var report NovelQualityReport
	if err := json.Unmarshal(data, &report); err != nil {
		return NovelQualityReport{}, err
	}
	return report, nil
}

func readRevisionLoopChapters(proseDir string) ([]string, error) {
	chapters, err := readChapterTextFiles(proseDir)
	if err != nil {
		return nil, err
	}
	if len(chapters) > 0 {
		return chapters, nil
	}
	return readChapterTextFiles(filepath.Join(proseDir, "chapters"))
}

func readChapterTextFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".txt") && strings.HasPrefix(lower, "ch") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	chapters := make([]string, 0, len(names))
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		chapters = append(chapters, string(data))
	}
	return chapters, nil
}

func revisionLoopSnapshot(report NovelQualityReport) RevisionBaselineSnapshot {
	snapshot := RevisionBaselineSnapshot{
		OverallScore:      report.OverallScore,
		TargetWordRatio:   report.TargetWordRatio,
		ClosureScoreAvg:   report.ClosureScoreAvg,
		ValidatorPassRate: report.ValidatorPassRate,
		FinalAuditIssues:  report.FinalAuditIssueCounts.total(),
	}
	if report.ReleaseReadiness != nil {
		snapshot.ReadinessScore = report.ReleaseReadiness.ReadinessScore
	}
	return snapshot
}

func hasContinueRevisionItems(items []RevisionLoopItem) bool {
	for _, item := range items {
		if item.NextDecision == "continue_revision" {
			return true
		}
	}
	return false
}

func findIntentRevisionTask(tasks []IntentRevisionTask, generatedTask string) (IntentRevisionTask, bool) {
	for _, task := range tasks {
		if string(task.ID) == generatedTask {
			return task, true
		}
	}
	return IntentRevisionTask{}, false
}

func findReaderFinding(signals *ReaderSignalSummary, generatedTask string) (ReaderFinding, bool) {
	if signals == nil {
		return ReaderFinding{}, false
	}
	for i, finding := range signals.Findings {
		if fmt.Sprintf("reader-%02d-%s", i+1, finding.Chapter) == generatedTask {
			return finding, true
		}
	}
	return ReaderFinding{}, false
}

// AutoRunRevisionPipeline runs the automated revision loop pipeline with an
// explicit split between PhasePlanning (evaluate → build artifact → generate
// packages → rerun baseline) and PhaseExecuting (apply packages → verify
// quality).
//
// Parameters:
//   - ctx: request-scoped context for cancellation propagation
//   - proseDir: directory containing chapter txt files (ch01.txt …)
//   - maxRounds: maximum number of revision rounds; 0 returns immediately
//   - mode: controls how revision packages are applied (direct-apply, dry-run,
//     or external-writer)
//
// The pipeline stops when:
//   - maxRounds is exhausted
//   - the quality evaluator produces no actionable findings
//   - no revision packages are generated
//   - the post-revision verdict is not "improved" (regressed restores backups)
//   - there is no NextRound to follow
//
// Per-package failures are recorded in artifact.FailedPackages and do not
// prevent the remaining packages from being applied.
func AutoRunRevisionPipeline(ctx context.Context, proseDir string, maxRounds int, mode RevisionApplyMode) error {
	if maxRounds <= 0 {
		return nil
	}

	// ══════════════════════════════════════════════════════════════════
	// PhasePlanning — evaluate novel quality and build the revision plan
	// ══════════════════════════════════════════════════════════════════

	// 1. Load chapters and evaluate initial novel quality.
	chapters, err := readRevisionLoopChapters(proseDir)
	if err != nil {
		return fmt.Errorf("auto revision pipeline: read chapters: %w", err)
	}
	if len(chapters) == 0 {
		return fmt.Errorf("auto revision pipeline: no chapters found in %s", proseDir)
	}

	p := NewPluginWithConfig(Config{
		Enhanced:     true,
		ChapterCount: len(chapters),
	})
	p.LoadChaptersForQuality(chapters)
	report := p.EvaluateLoadedNovelQuality(ctx)
	artifact := BuildRevisionLoopArtifact(report)

	// 2. No findings → early exit.
	if !hasContinueRevisionItems(artifact.Items) {
		return nil
	}

	// 3. Iterate up to maxRounds rounds.
	for round := 0; round < maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		// ═══════════════════════════════════════════════════════════
		// PhasePlanning — generate revision packages for this round
		// ═══════════════════════════════════════════════════════════

		// a. ExecuteRevisionLoop → get deterministic revision package paths.
		packages, err := artifact.ExecuteRevisionLoop(ctx, report, proseDir)
		if err != nil {
			return fmt.Errorf("auto revision pipeline round %d: execute revision loop: %w", round+1, err)
		}

		// b. No packages → nothing to revise in this round.
		if len(packages) == 0 {
			break
		}

		// ═══════════════════════════════════════════════════════════
		// PhaseExecuting — apply packages and verify post-revision
		// quality (mode-aware with per-package failure isolation)
		// ═══════════════════════════════════════════════════════════

		// c. Apply revision packages with the requested mode.
		//    Per-package failures are isolated and accumulated in
		//    artifact.FailedPackages — they do not abort the round.
		if err := applyRevisionPackages(ctx, packages, proseDir, mode, artifact); err != nil {
			return fmt.Errorf("auto revision pipeline round %d: apply revision packages: %w", round+1, err)
		}

		// d. Rerun quality evaluator and compare against baseline.
		diff, err := artifact.RerunAndCompare(proseDir)
		if err != nil {
			return fmt.Errorf("auto revision pipeline round %d: rerun and compare: %w", round+1, err)
		}

		// e. Verdict-based routing.
		decision := revisionLoopDiffDecision(diff)
		switch decision {
		case "regressed":
			// RerunAndCompare already restored chapter backups
			// above — no secondary rollback needed.
			// Do not continue to the next round.
		case "improved":
			// Continue — fall through to NextRound check.
		default:
			// "unchanged" — stop iterating.
		}
		if decision != "improved" {
			break
		}

		// f. Follow NextRound if present.
		if artifact.NextRound != nil {
			artifact = artifact.NextRound
			// Re-read chapters and re-evaluate for the next round's baseline.
			chapters, err = readRevisionLoopChapters(proseDir)
			if err != nil {
				return fmt.Errorf("auto revision pipeline round %d: re-read chapters: %w", round+1, err)
			}
			p.LoadChaptersForQuality(chapters)
			report = p.EvaluateLoadedNovelQuality(ctx)
			continue
		}

		// g. No NextRound → break.
		break
	}

	// ══════════════════════════════════════════════════════════════════
	// Summary — log any accumulated per-package failures
	// ══════════════════════════════════════════════════════════════════
	if len(artifact.FailedPackages) > 0 {
		log.Printf("[revision-loop] %d package(s) failed: %v", len(artifact.FailedPackages), artifact.FailedPackages)
	}

	return nil
}

// applyRevisionPackages reads each revision task package from the given file
// paths and, depending on mode, either:
//
//	ModeDryRun        — prints a summary of what would be applied (no LLM call, no writes)
//	ModeDirectApply   — backs up chapter → calls LLM → writes revised text → re-reads for
//	                   the subsequent RerunAndCompare
//	ModeExternalWriter — writes the full package + original chapter text to
//	                   p4_revision_output/ for external tooling
//
// Per-package failures are recorded in artifact.FailedPackages and do not
// prevent remaining packages from being processed. The function only returns
// a non-nil error for context cancellation.
func applyRevisionPackages(ctx context.Context, packages []string, proseDir string, mode RevisionApplyMode, artifact *RevisionLoopArtifact) error {
	if len(packages) == 0 {
		return nil
	}

	var (
		failed []string
		llm    interface {
			Generate(context.Context, string) (string, error)
		}
	)

	// Only initialise the LLM client when we are going to use it.
	if mode == ModeDirectApply {
		llm = NewAPILLM()
	}

	for _, pkgPath := range packages {
		// — context cancellation is the only hard-stop —
		if err := ctx.Err(); err != nil {
			return err
		}

		// Read and parse the revision task package.
		data, err := os.ReadFile(pkgPath)
		if err != nil {
			failed = append(failed, pkgPath)
			continue
		}

		var pkg RevisionLoopTaskPackage
		if err := json.Unmarshal(data, &pkg); err != nil {
			failed = append(failed, pkgPath)
			continue
		}

		// Skip packages without a target chapter.
		if pkg.TargetChapter == "" {
			continue
		}

		chapterFile := pkg.TargetChapter + ".txt"
		chapterPath := filepath.Join(proseDir, chapterFile)

		// Read the existing chapter text.
		chapterText, err := os.ReadFile(chapterPath)
		if err != nil {
			failed = append(failed, pkgPath)
			continue
		}

		// Empty chapter text is a failure — cannot revise nothing.
		if len(chapterText) == 0 {
			failed = append(failed, pkgPath)
			continue
		}

		switch mode {
		case ModeDryRun:
			// Print what would be done without touching files or the LLM.
			fmt.Printf("[DRY-RUN   ] package      : %s\n", pkgPath)
			fmt.Printf("[DRY-RUN   ] target       : %s\n", chapterFile)
			fmt.Printf("[DRY-RUN   ] instruction  : %s\n", pkg.Instruction)
			if len(pkg.Preserve) > 0 {
				fmt.Printf("[DRY-RUN   ] preserve     : %v\n", pkg.Preserve)
			}
			if len(pkg.ForbiddenChange) > 0 {
				fmt.Printf("[DRY-RUN   ] forbidden    : %v\n", pkg.ForbiddenChange)
			}
			fmt.Println(strings.Repeat("-", 60))

		case ModeDirectApply:
			bakPath := chapterPath + ".bak"
			// Only create a backup once per chapter per batch. If a backup
			// already exists (e.g. from an earlier package in the same batch
			// targeting the same chapter), the original is preserved as the
			// canonical pre-revision state.
			if _, bakExists := os.Stat(bakPath); os.IsNotExist(bakExists) {
				if bakErr := os.WriteFile(bakPath, chapterText, 0644); bakErr != nil {
					failed = append(failed, pkgPath)
					continue
				}
				// Verify the backup was written correctly.
				if bakInfo, statErr := os.Stat(bakPath); statErr != nil || bakInfo.Size() == 0 {
					failed = append(failed, pkgPath)
					_ = os.Remove(bakPath)
					continue
				}
			}

			// Build the revision prompt and call the LLM.
			prompt := buildRevisionPrompt(string(chapterText), pkg)
			revisedText, llmErr := llm.Generate(ctx, prompt)
			if llmErr != nil {
				failed = append(failed, pkgPath)
				// Remove the orphaned backup so it isn't accidentally
				// restored later.
				_ = os.Remove(bakPath)
				continue
			}

			// Write the revised text back to the chapter file, with meta.
			chNum := 0
			if n, err := fmt.Sscanf(pkg.TargetChapter, "ch%02d", &chNum); err == nil && n == 1 {
				if writeErr := WriteChapterWithMeta(proseDir, chNum, "", string(revisedText), SourceRevisionDirect, "", "", 1); writeErr != nil {
					failed = append(failed, pkgPath)
					log.Printf("  ⚠ revision write ch%02d: %v", chNum, writeErr)
					if _, bakStat := os.Stat(bakPath); bakStat == nil {
						_ = os.Rename(bakPath, chapterPath)
					}
				}
			} else {
				// 章节号解析失败：不写无 provenance 的正文
				failed = append(failed, pkgPath)
				log.Printf("  ❌ revision: cannot parse chapter from %q, skip (no un-tracked file written)", pkg.TargetChapter)
			}

		case ModeExternalWriter:
			// Write a self-contained package for external consumption.
			outDir := filepath.Join(proseDir, "p4_revision_output")
			if mkErr := os.MkdirAll(outDir, 0755); mkErr != nil {
				failed = append(failed, pkgPath)
				continue
			}
			outPayload := struct {
				RevisionLoopTaskPackage
				OriginalChapterText string `json:"original_chapter_text"`
			}{
				RevisionLoopTaskPackage: pkg,
				OriginalChapterText:     string(chapterText),
			}
			outData, marshalErr := json.MarshalIndent(outPayload, "", "  ")
			if marshalErr != nil {
				failed = append(failed, pkgPath)
				continue
			}
			outPath := filepath.Join(outDir, filepath.Base(pkgPath))
			if writeErr := os.WriteFile(outPath, outData, 0644); writeErr != nil {
				failed = append(failed, pkgPath)
			}
		}
	}

	// Accumulate failures on the artifact so callers can inspect them.
	if artifact != nil {
		// Preserve any failures accumulated across rounds.
		artifact.FailedPackages = append(artifact.FailedPackages, failed...)
	}

	return nil
}

// buildRevisionPrompt constructs a structured revision prompt for the LLM.
// It includes the original chapter text, the revision instruction, preserve
// constraints, forbidden changes, and acceptance criteria.
func buildRevisionPrompt(originalText string, pkg RevisionLoopTaskPackage) string {
	var b strings.Builder
	b.WriteString("你正在修订小说《病怏怏的中药味》的章节。请根据以下指令修改原文。\n\n")

	b.WriteString("=== 原文 ===\n")
	b.WriteString(originalText)
	b.WriteString("\n\n")

	b.WriteString("=== 修订指令 ===\n")
	b.WriteString(pkg.Instruction)
	b.WriteString("\n\n")

	if len(pkg.Preserve) > 0 {
		b.WriteString("=== 必须保留 ===\n")
		for _, item := range pkg.Preserve {
			b.WriteString("- " + item + "\n")
		}
		b.WriteString("\n")
	}

	if len(pkg.ForbiddenChange) > 0 {
		b.WriteString("=== 禁止修改 ===\n")
		for _, item := range pkg.ForbiddenChange {
			b.WriteString("- " + item + "\n")
		}
		b.WriteString("\n")
	}

	if len(pkg.AcceptanceCriteria) > 0 {
		b.WriteString("=== 验收标准 ===\n")
		for _, item := range pkg.AcceptanceCriteria {
			b.WriteString("- " + item + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString("请输出修订后的完整章节正文，保持原文的风格和叙事基调。仅输出正文，不要包含任何解释或前缀。")

	return b.String()
}

// restoreRevisionBackups looks for *.txt.bak files in proseDir (and also
// proseDir/chapters as a fallback), renames each back to *.txt, and returns
// the number of files restored.
//
// It is called by RerunAndCompare when the post-revision quality verdict is
// "regressed", and also by AutoRunRevisionPipeline for a secondary safety net.
func restoreRevisionBackups(proseDir string) int {
	dirs := []string{proseDir, filepath.Join(proseDir, "chapters")}
	restored := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".txt.bak") {
				continue
			}
			bakPath := filepath.Join(dir, name)
			origPath := strings.TrimSuffix(bakPath, ".bak")
			if renErr := os.Rename(bakPath, origPath); renErr == nil {
				restored++
			}
		}
	}
	return restored
}

func safeRevisionFileName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "revision-task"
	}
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(value) {
		safe := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
		if safe {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteRune('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" {
		return "revision-task"
	}
	return out
}
