package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const revisionLoopBaselineFile = "revision_loop_baseline.json"

type RevisionLoopArtifact struct {
	Version       string                `json:"version"`
	Deterministic bool                  `json:"deterministic"`
	Items         []RevisionLoopItem    `json:"items"`
	Summary       string                `json:"summary"`
	NextRound     *RevisionLoopArtifact `json:"next_round,omitempty"`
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
	art := &RevisionLoopArtifact{Version: "revision_loop_v0", Deterministic: true, Items: items}
	art.Summary = fmt.Sprintf("Revision loop: %d machine-consumable queue items", len(items))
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
	return paths, nil
}

// RerunAndCompare reruns the deterministic quality evaluator over proseDir,
// compares it with the baseline stored by ExecuteRevisionLoop, updates item
// decisions with improved/regressed/unchanged, and links a next round when useful.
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
	p := NewPluginWithConfig(Config{Enhanced: true, ChapterCount: len(chapters), Chapters: AllChapters})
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

// AutoRunRevisionPipeline runs the automated revision loop pipeline.
// It evaluates novel quality, builds a revision loop artifact, and iteratively
// executes revisions, applies them (via applyRevisionPackages stub), reruns
// quality comparison, and follows NextRound links until one of these conditions:
//   - maxRounds is reached
//   - no findings are produced
//   - no revision packages are generated
//   - the post-revision verdict is not "improved"
//   - there is no NextRound to follow
//
// applyRevisionPackages is a placeholder for future LLM-based revision
// application.  It currently returns nil (no-op) so the pipeline skeleton
// can be tested end-to-end without real revision writing.
func AutoRunRevisionPipeline(ctx context.Context, proseDir string, maxRounds int) error {
	if maxRounds <= 0 {
		return nil
	}

	// 1. Load chapters and evaluate initial novel quality.
	chapters, err := readRevisionLoopChapters(proseDir)
	if err != nil {
		return fmt.Errorf("auto revision pipeline: read chapters: %w", err)
	}
	if len(chapters) == 0 {
		return fmt.Errorf("auto revision pipeline: no chapters found in %s", proseDir)
	}

	p := NewPluginWithConfig(Config{
		Enhanced:      true,
		ChapterCount:  len(chapters),
		Chapters:      AllChapters,
	})
	p.LoadChaptersForQuality(chapters)
	report := p.EvaluateLoadedNovelQuality(ctx)
	artifact := BuildRevisionLoopArtifact(report)

	// 2. No findings → return nil.
	if !hasContinueRevisionItems(artifact.Items) {
		return nil
	}

	// 3. Iterate up to maxRounds rounds.
	for round := 0; round < maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		// a. ExecuteRevisionLoop → get revision package paths.
		packages, err := artifact.ExecuteRevisionLoop(ctx, report, proseDir)
		if err != nil {
			return fmt.Errorf("auto revision pipeline round %d: execute revision loop: %w", round+1, err)
		}

		// b. No packages → nothing to revise.
		if len(packages) == 0 {
			break
		}

		// c. Apply revision packages (stub — currently a no-op).
		if err := applyRevisionPackages(ctx, packages, proseDir); err != nil {
			return fmt.Errorf("auto revision pipeline round %d: apply revision packages: %w", round+1, err)
		}

		// d. Rerun and compare.
		diff, err := artifact.RerunAndCompare(proseDir)
		if err != nil {
			return fmt.Errorf("auto revision pipeline round %d: rerun and compare: %w", round+1, err)
		}

		// e. Verdict must be "improved" to continue.
		decision := revisionLoopDiffDecision(diff)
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

	return nil
}

// applyRevisionPackages is a placeholder for applying LLM- or tool-based
// revision changes to the prose directory.  It receives the list of package
// file paths written by ExecuteRevisionLoop and should modify the chapter
// text files in proseDir accordingly.  Currently a no-op that returns nil.
func applyRevisionPackages(ctx context.Context, packages []string, proseDir string) error {
	_ = ctx
	_ = packages
	_ = proseDir
	return nil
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
