package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
	domainnovel "github.com/odyssey-ai/odyssey/internal/domain/novel"
)

func TestRunWritesQualityReport(t *testing.T) {
	dir := t.TempDir()
	chaptersDir := filepath.Join(dir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}
	for i, chapter := range novel.AllChapters {
		text := fmt.Sprintf("%s %s 保温杯 宝塔路 中药味", chapter.Title, chapter.Volume)
		if len(chapter.KeyDetails) > 0 {
			text += " " + chapter.KeyDetails[0]
		}
		if err := os.WriteFile(filepath.Join(chaptersDir, fmt.Sprintf("ch%02d.txt", i+1)), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	outPath := filepath.Join(dir, "quality", "novel_quality_report.json")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-out", outPath}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var report novel.NovelQualityReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.ChapterCount != len(novel.AllChapters) {
		t.Fatalf("expected %d chapters, got %d", len(novel.AllChapters), report.ChapterCount)
	}
	if report.Version == "" || report.InputHash == "" {
		t.Fatalf("expected version and input hash: %+v", report.SummaryView())
	}
	if len(report.Charts.ChapterScoreTrend) != len(novel.AllChapters) {
		t.Fatalf("expected chart points for each chapter")
	}
	if report.AffectiveQuality == nil {
		t.Fatal("expected affective_quality in JSON report")
	}
	if report.ReleaseReadiness == nil {
		t.Fatal("expected release_readiness in JSON report")
	}
	if report.RelationshipArc == nil {
		t.Fatal("expected relationship_arc in JSON report")
	}
	if report.StyleConsistency == nil {
		t.Fatal("expected style_consistency in JSON report")
	}
	if report.MotifContinuity == nil {
		t.Fatal("expected motif_continuity in JSON report")
	}
	if report.StructuralReview == nil {
		t.Fatal("expected structural_review in JSON report")
	}
	if report.CharacterArc == nil {
		t.Fatal("expected character_arc in JSON report")
	}
	if report.ForeshadowPayoff == nil {
		t.Fatal("expected foreshadow_payoff in JSON report")
	}
	if report.PacingReview == nil {
		t.Fatal("expected pacing_review in JSON report")
	}
	if report.RevisionPlan == nil {
		t.Fatal("expected revision_plan in JSON report")
	}
	if len(report.RevisionRepairQueue) == 0 {
		t.Fatal("expected revision_repair_queue in JSON report")
	}
	if len(report.ChapterRepairBriefs) == 0 {
		t.Fatal("expected chapter_repair_briefs in JSON report")
	}
	if report.BaselineDiff == nil {
		t.Fatal("expected revision_baseline_diff in JSON report")
	}
	if len(report.TopRiskPackages) == 0 {
		t.Fatal("expected top_risk_packages in JSON report")
	}
	if report.WeakChapterRepairOrder == nil || len(report.WeakChapterRepairOrder.FirstBatch) == 0 {
		t.Fatal("expected weak_chapter_repair_order in JSON report")
	}
	if len(report.RevisionPromptBundles) == 0 {
		t.Fatal("expected revision_prompt_bundles in JSON report")
	}
	if len(report.SoftGateTargets) != 2 {
		t.Fatalf("expected soft_gate_targets in JSON report: %+v", report.SoftGateTargets)
	}

	summaryPath := filepath.Join(dir, "quality", "summary.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "summary", "-out", summaryPath}); err != nil {
		t.Fatal(err)
	}
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "Novel Quality Summary") || !strings.Contains(string(summary), "Quality gate:") || !strings.Contains(string(summary), "Soft gate targets:") || !strings.Contains(string(summary), "Recommendations:") || !strings.Contains(string(summary), "Lowest chapters:") || !strings.Contains(string(summary), "Affective score:") || !strings.Contains(string(summary), "Reader retention risk:") || !strings.Contains(string(summary), "Emotional payoff risk:") || !strings.Contains(string(summary), "Relationship score:") || !strings.Contains(string(summary), "Relationship arc risk:") || !strings.Contains(string(summary), "Weakest relationship chapters:") || !strings.Contains(string(summary), "Style score:") || !strings.Contains(string(summary), "Style risk:") || !strings.Contains(string(summary), "Weakest style chapters:") || !strings.Contains(string(summary), "Motif score:") || !strings.Contains(string(summary), "Motif risk:") || !strings.Contains(string(summary), "Underpaid motifs:") || !strings.Contains(string(summary), "Weakest motif chapters:") || !strings.Contains(string(summary), "Structural score:") || !strings.Contains(string(summary), "Structural risk:") || !strings.Contains(string(summary), "Weakest structural chapters:") || !strings.Contains(string(summary), "Character arc score:") || !strings.Contains(string(summary), "Character arc risk:") || !strings.Contains(string(summary), "Weakest character beats:") || !strings.Contains(string(summary), "Stalled character arcs:") || !strings.Contains(string(summary), "Foreshadow payoff score:") || !strings.Contains(string(summary), "Foreshadow payoff risk:") || !strings.Contains(string(summary), "Underpaid foreshadowing:") || !strings.Contains(string(summary), "Pacing score:") || !strings.Contains(string(summary), "Pacing risk:") || !strings.Contains(string(summary), "Weakest pacing chapters:") || !strings.Contains(string(summary), "Low momentum streaks:") || !strings.Contains(string(summary), "Revision priority:") || !strings.Contains(string(summary), "Revision estimated rounds:") || !strings.Contains(string(summary), "Top repair categories:") || !strings.Contains(string(summary), "Top risk packages:") || !strings.Contains(string(summary), "Revision prompt bundles:") || !strings.Contains(string(summary), "Weak chapter first batch:") || !strings.Contains(string(summary), "Top revision tasks:") || !strings.Contains(string(summary), "Top repair queue:") || !strings.Contains(string(summary), "Release stage:") || !strings.Contains(string(summary), "Readiness score:") || !strings.Contains(string(summary), "Estimated revision rounds:") {
		t.Fatalf("unexpected summary output:\n%s", string(summary))
	}

	revisionPath := filepath.Join(dir, "quality", "revision.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "revision", "-out", revisionPath}); err != nil {
		t.Fatal(err)
	}
	revision, err := os.ReadFile(revisionPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(revision), "Revision Repair Queue") || !strings.Contains(string(revision), "acceptance:") || !strings.Contains(string(revision), "prompt:") || !strings.Contains(string(revision), "Top risk packages:") {
		t.Fatalf("unexpected revision output:\n%s", string(revision))
	}

	packagesPath := filepath.Join(dir, "quality", "packages.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "packages", "-out", packagesPath}); err != nil {
		t.Fatal(err)
	}
	packages, err := os.ReadFile(packagesPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(packages), "Top Risk Revision Packages") || !strings.Contains(string(packages), "Acceptance criteria:") || !strings.Contains(string(packages), "Prompt bundle:") || !strings.Contains(string(packages), "Recheck hints:") {
		t.Fatalf("unexpected packages output:\n%s", string(packages))
	}

	weakChaptersPath := filepath.Join(dir, "quality", "weak-chapters.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "weak-chapters", "-out", weakChaptersPath}); err != nil {
		t.Fatal(err)
	}
	weakChapters, err := os.ReadFile(weakChaptersPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(weakChapters), "Weak Chapter Repair Order") || !strings.Contains(string(weakChapters), "First batch:") || !strings.Contains(string(weakChapters), "Second batch candidates:") || !strings.Contains(string(weakChapters), "acceptance criteria:") || !strings.Contains(string(weakChapters), "recheck hints:") {
		t.Fatalf("unexpected weak chapters output:\n%s", string(weakChapters))
	}

	promptsPath := filepath.Join(dir, "quality", "prompts.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "prompts", "-out", promptsPath}); err != nil {
		t.Fatal(err)
	}
	prompts, err := os.ReadFile(promptsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prompts), "Revision Prompt Bundles") || !strings.Contains(string(prompts), "rewrite objectives:") || !strings.Contains(string(prompts), "preserved facts:") || !strings.Contains(string(prompts), "key details:") || !strings.Contains(string(prompts), "acceptance criteria:") || !strings.Contains(string(prompts), "recheck hints:") || !strings.Contains(string(prompts), "prompt:") {
		t.Fatalf("unexpected prompts output:\n%s", string(prompts))
	}

	beforePath := filepath.Join(dir, "quality", "before_report.json")
	afterPath := filepath.Join(dir, "quality", "after_report.json")
	if err := os.WriteFile(beforePath, data, 0644); err != nil {
		t.Fatal(err)
	}
	afterReport := report
	afterReport.OverallScore += 5
	afterReport.TargetWordRatio += 0.1
	afterReport.ClosureScoreAvg += 0.1
	afterReport.ValidatorPassRate += 0.1
	afterReport.FinalAuditIssueCounts = novel.FinalAuditIssueCounts{}
	if afterReport.PacingReview != nil {
		afterReport.PacingReview.OverallScore += 10
		afterReport.PacingReview.PacingRisk = "medium"
	}
	if afterReport.ForeshadowPayoff != nil {
		afterReport.ForeshadowPayoff.OverallScore += 10
		afterReport.ForeshadowPayoff.PayoffRisk = "medium"
	}
	if afterReport.ReleaseReadiness != nil {
		afterReport.ReleaseReadiness.ReadinessScore += 10
		afterReport.ReleaseReadiness.Stage = "revision_needed"
	}
	if afterReport.WeakChapterRepairOrder != nil && len(afterReport.WeakChapterRepairOrder.FirstBatch) > 1 {
		afterReport.WeakChapterRepairOrder.FirstBatch = afterReport.WeakChapterRepairOrder.FirstBatch[1:]
	}
	afterData, err := json.Marshal(afterReport)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(afterPath, afterData, 0644); err != nil {
		t.Fatal(err)
	}
	baselineDiffPath := filepath.Join(dir, "quality", "baseline-diff.txt")
	if err := run(context.Background(), []string{"-format", "baseline-diff", "-before", beforePath, "-after", afterPath, "-out", baselineDiffPath}); err != nil {
		t.Fatal(err)
	}
	baselineDiff, err := os.ReadFile(baselineDiffPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(baselineDiff), "Post-Revision Baseline Diff") || !strings.Contains(string(baselineDiff), "Verdict: improved") || !strings.Contains(string(baselineDiff), "Weak chapter first batch:") || !strings.Contains(string(baselineDiff), "Prompt bundle recheck:") {
		t.Fatalf("unexpected baseline diff output:\n%s", string(baselineDiff))
	}

	archiveRoot := filepath.Join(dir, "quality_baselines")
	archiveOutPath := filepath.Join(dir, "quality", "archive-path.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-archive", "-archive-dir", archiveRoot, "-out", archiveOutPath}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(archiveRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("expected one archive directory, got %+v", entries)
	}
	archivePath := filepath.Join(archiveRoot, entries[0].Name())
	for _, name := range []string{"novel_quality_report.json", "summary.txt", "revision.txt", "packages.txt", "weak-chapters.txt", "prompts.txt", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(archivePath, name)); err != nil {
			t.Fatalf("expected archive file %s: %v", name, err)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(archivePath, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifestData), "quality_archive_v0") || !strings.Contains(string(manifestData), "novel_quality_report.json") || !strings.Contains(string(manifestData), "prompts.txt") {
		t.Fatalf("unexpected archive manifest:\n%s", string(manifestData))
	}

	briefPath := filepath.Join(dir, "quality", "brief.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "brief", "-out", briefPath}); err != nil {
		t.Fatal(err)
	}
	brief, err := os.ReadFile(briefPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(brief), "Chapter Repair Briefs") || !strings.Contains(string(brief), "Prompt:") || !strings.Contains(string(brief), "验收标准") {
		t.Fatalf("unexpected brief output:\n%s", string(brief))
	}
}

func TestRun_CalibrationReport_FromQualityReport(t *testing.T) {
	tmpDir := t.TempDir()
	chaptersDir := filepath.Join(tmpDir, "chapters")
	artifactsDir := filepath.Join(tmpDir, "artifacts")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("他握着她的手，胸口隐隐作痛。"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "ch02.txt"), []byte("命运注定遗憾，但是他知道这一切。"), 0644); err != nil {
		t.Fatal(err)
	}

	qualityReport := domainnovel.NovelQualityReport{
		Version: "novel_quality_v0",
		EmbodimentDiagnosis: &domainnovel.EmbodimentDiagnosisReport{
			Version: "v0.8",
			Chapters: []domainnovel.ChapterEmbodimentDiagnosis{
				{
					Chapter: 1,
					Title:   "第一章",
					DimensionScores: map[domainnovel.EmbodimentWeakness]float64{
						domainnovel.WeakSomatic:       45.0,
						domainnovel.WeakAction:        50.0,
						domainnovel.WeakSensory:       55.0,
						domainnovel.WeakEmbodiedPsych: 40.0,
						domainnovel.WeakExplanation:   60.0,
					},
				},
				{
					Chapter: 2,
					Title:   "第二章",
					DimensionScores: map[domainnovel.EmbodimentWeakness]float64{
						domainnovel.WeakSomatic:       30.0,
						domainnovel.WeakAction:        35.0,
						domainnovel.WeakSensory:       40.0,
						domainnovel.WeakEmbodiedPsych: 25.0,
						domainnovel.WeakExplanation:   70.0,
					},
				},
			},
		},
		ReaderHitMap: &domainnovel.ReaderHitMap{
			Version: "v0.7",
			Chapters: []domainnovel.ChapterHitProfile{
				{Chapter: 1, Title: "第一章", ReaderHitGap: 12.5},
				{Chapter: 2, Title: "第二章", ReaderHitGap: 25.0},
			},
		},
	}

	reportPath := filepath.Join(tmpDir, "novel_quality_report.json")
	reportData, err := json.MarshalIndent(qualityReport, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reportPath, reportData, 0644); err != nil {
		t.Fatal(err)
	}

	outputPath := filepath.Join(tmpDir, "calibration_report.json")
	args := []string{
		"-chapters", chaptersDir,
		"-quality-report", reportPath,
		"-format", "calibration-report",
		"-calibration-artifact-dir", artifactsDir,
		"-out", outputPath,
	}

	if err := run(context.Background(), args); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	var calReport domainnovel.CalibrationReport
	if err := json.Unmarshal(outputData, &calReport); err != nil {
		t.Fatalf("unmarshal calibration report: %v", err)
	}

	if calReport.ReferenceProfile != "zhongyaowei" {
		t.Errorf("ReferenceProfile = %q, want zhongyaowei", calReport.ReferenceProfile)
	}
	if calReport.Lexicon == nil {
		t.Error("expected non-nil Lexicon")
	}
	if calReport.Thresholds == nil {
		t.Error("expected non-nil Thresholds")
	}
	if calReport.ScoreDistribution == nil {
		t.Error("expected non-nil ScoreDistribution")
	}
}

func TestRun_CalibrationReport_WritesArtifacts(t *testing.T) {
	tmpDir := t.TempDir()
	chaptersDir := filepath.Join(tmpDir, "chapters")
	artifactsDir := filepath.Join(tmpDir, "artifacts")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("他握着她的手，胸口隐隐作痛。"), 0644); err != nil {
		t.Fatal(err)
	}

	qualityReport := domainnovel.NovelQualityReport{
		Version: "novel_quality_v0",
		EmbodimentDiagnosis: &domainnovel.EmbodimentDiagnosisReport{
			Version: "v0.8",
			Chapters: []domainnovel.ChapterEmbodimentDiagnosis{
				{
					Chapter: 1,
					Title:   "第一章",
					DimensionScores: map[domainnovel.EmbodimentWeakness]float64{
						domainnovel.WeakSomatic:       45.0,
						domainnovel.WeakAction:        50.0,
						domainnovel.WeakSensory:       55.0,
						domainnovel.WeakEmbodiedPsych: 40.0,
						domainnovel.WeakExplanation:   60.0,
					},
				},
			},
		},
		ReaderHitMap: &domainnovel.ReaderHitMap{
			Version: "v0.7",
			Chapters: []domainnovel.ChapterHitProfile{
				{Chapter: 1, Title: "第一章", ReaderHitGap: 12.5},
			},
		},
	}

	reportPath := filepath.Join(tmpDir, "novel_quality_report.json")
	reportData, err := json.MarshalIndent(qualityReport, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reportPath, reportData, 0644); err != nil {
		t.Fatal(err)
	}

	args := []string{
		"-chapters", chaptersDir,
		"-quality-report", reportPath,
		"-format", "calibration-report",
		"-calibration-artifact-dir", artifactsDir,
	}

	if err := run(context.Background(), args); err != nil {
		t.Fatalf("run failed: %v", err)
	}

	for _, name := range []string{
		"calibration.marker_lexicon.json",
		"calibration.thresholds.json",
		"calibration.report.json",
	} {
		path := filepath.Join(artifactsDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("artifact %s not written: %v", name, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("artifact %s is empty", name)
		}
	}
}

func TestRun_WithNovelDataDir_LoadsQualityContractSummary(t *testing.T) {
	tmpDir := t.TempDir()

	// Write at least one chapter file
	chaptersDir := filepath.Join(tmpDir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("ch01 保温杯 test content"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create novel-data-dir with quality/quality_contract.json
	novelDataDir := filepath.Join(tmpDir, "novel-data")
	qualityDir := filepath.Join(novelDataDir, "quality")
	if err := os.MkdirAll(qualityDir, 0755); err != nil {
		t.Fatal(err)
	}

	qc := domainnovel.NovelQualityContract{
		SchemaVersion: "test_v1",
		WorldID:       "zhongyaowei",
		ProfileID:     "test",
		WorldDepth:    "v2",
		Rules: []domainnovel.NovelQualityContractRule{
			{
				RuleID:       "novel_key_details_coverage",
				Owner:        "novel",
				RuleType:     "compliance",
				Severity:     "blocker",
				ProfileScope: "zhongyaowei",
				Description:  "考察关键细节（KeyDetails）是否在章节正文中全部体现",
				Source:       "chapter_validator",
				LegacyRef:    "key_details",
			},
			{
				RuleID:       "novel_constraint_compliance",
				Owner:        "novel",
				RuleType:     "compliance",
				Severity:     "blocker",
				ProfileScope: "zhongyaowei",
				Description:  "考察约束条件（Constraints/ForbiddenMoves）是否在正文中被遵守",
				Source:       "structural_compliance",
				LegacyRef:    "forbidden_moves",
			},
		},
	}
	qcData, err := json.MarshalIndent(qc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(qualityDir, "quality_contract.json"), qcData, 0644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmpDir, "output.json")
	if err := run(context.Background(), []string{
		"-chapters", chaptersDir,
		"-novel-data-dir", novelDataDir,
		"-format", "json",
		"-out", outPath,
	}); err != nil {
		t.Fatal(err)
	}

	outData, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	var report novel.NovelQualityReport
	if err := json.Unmarshal(outData, &report); err != nil {
		t.Fatal(err)
	}

	if report.QualityContractSummary == nil {
		t.Fatal("expected quality_contract_summary in JSON output when -novel-data-dir is set, got nil")
	}
	if !report.QualityContractSummary.Loaded {
		t.Fatal("expected quality_contract_summary.loaded == true")
	}
	if report.QualityContractSummary.RuleCount <= 0 {
		t.Fatalf("expected quality_contract_summary.rule_count > 0, got %d", report.QualityContractSummary.RuleCount)
	}
	if report.QualityContractSummary.SchemaVersion != "test_v1" {
		t.Fatalf("expected schema_version test_v1, got %q", report.QualityContractSummary.SchemaVersion)
	}
	t.Logf("✅ quality_contract_summary loaded=%v schema_version=%s rule_count=%d mapped_failure_count=%d",
		report.QualityContractSummary.Loaded,
		report.QualityContractSummary.SchemaVersion,
		report.QualityContractSummary.RuleCount,
		report.QualityContractSummary.MappedFailureCount,
	)
}

func TestRun_WithoutNovelDataDir_DoesNotRequireQualityContract(t *testing.T) {
	// Regression: existing behaviour without -novel-data-dir must not crash.
	tmpDir := t.TempDir()
	chaptersDir := filepath.Join(tmpDir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("ch01 test content"), 0644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmpDir, "output.json")
	if err := run(context.Background(), []string{
		"-chapters", chaptersDir,
		"-format", "json",
		"-out", outPath,
	}); err != nil {
		t.Fatal(err)
	}

	outData, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	var report novel.NovelQualityReport
	if err := json.Unmarshal(outData, &report); err != nil {
		t.Fatal(err)
	}

	// Must not panic; quality_contract_summary is optional without -novel-data-dir.
	if report.QualityContractSummary != nil {
		t.Logf("quality_contract_summary present (not required without -novel-data-dir): loaded=%v", report.QualityContractSummary.Loaded)
	}
}

func TestRun_WithNovelDataDir_LoadsPromisePlanSummary(t *testing.T) {
	tmpDir := t.TempDir()

	// Write at least one chapter file
	chaptersDir := filepath.Join(tmpDir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("ch01 保温杯 中药味 test content"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create novel-data-dir with packs/novel/promise_plan.json
	novelDataDir := filepath.Join(tmpDir, "novel-data")
	packsDir := filepath.Join(novelDataDir, "packs", "novel")
	if err := os.MkdirAll(packsDir, 0755); err != nil {
		t.Fatal(err)
	}

	planJSON := `{
		"promises": [
			{
				"promise_id": "italy",
				"description": "信上说等我病好了跟你去意大利",
				"created_chapter": 6,
				"expected_resolution": 23,
				"promise_type": "plot",
				"weight": 0.85,
				"referents": ["信", "意大利"]
			},
			{
				"promise_id": "scent_milan",
				"description": "药味核心感官",
				"created_chapter": 1,
				"expected_resolution": 22,
				"promise_type": "emotional",
				"weight": 1.0,
				"referents": ["药味", "米兰"]
			}
		],
		"force_arcs": [
			{
				"force_id": "jiang_ci_fear",
				"name": "江辞的负担恐惧",
				"description": "核心信念",
				"owner": "jiang_ci",
				"direction": "pulling",
				"resolution_chapter": 21,
				"resolve_type": "exhaust",
				"behaviors": [
					{"chapter": 8, "description": "退出她的生活"}
				]
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(packsDir, "promise_plan.json"), []byte(planJSON), 0644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmpDir, "output.json")
	if err := run(context.Background(), []string{
		"-chapters", chaptersDir,
		"-novel-data-dir", novelDataDir,
		"-format", "json",
		"-out", outPath,
	}); err != nil {
		t.Fatal(err)
	}

	outData, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	var report novel.NovelQualityReport
	if err := json.Unmarshal(outData, &report); err != nil {
		t.Fatal(err)
	}

	if report.PromisePlanSummary == nil {
		t.Fatal("expected promise_plan_summary in JSON output when -novel-data-dir has promise_plan.json, got nil")
	}
	if !report.PromisePlanSummary.Loaded {
		t.Fatal("expected promise_plan_summary.loaded == true")
	}
	if report.PromisePlanSummary.PromiseCount <= 0 {
		t.Fatalf("expected promise_plan_summary.promise_count > 0, got %d", report.PromisePlanSummary.PromiseCount)
	}
	if report.PromisePlanSummary.PromiseCount != 2 {
		t.Fatalf("expected 2 promises, got %d", report.PromisePlanSummary.PromiseCount)
	}
	if report.PromisePlanSummary.ForceArcCount != 1 {
		t.Fatalf("expected 1 force_arc, got %d", report.PromisePlanSummary.ForceArcCount)
	}
	if report.PromisePlanSummary.HighWeightPromiseCount <= 0 {
		t.Fatalf("expected high_weight_promise_count > 0, got %d", report.PromisePlanSummary.HighWeightPromiseCount)
	}
	if len(report.PromisePlanSummary.ResolutionChapters) == 0 {
		t.Fatal("expected non-empty resolution_chapters")
	}
	t.Logf("✅ promise_plan_summary loaded=%v promises=%d force_arcs=%d high_weight=%d resolution_chapters=%v",
		report.PromisePlanSummary.Loaded,
		report.PromisePlanSummary.PromiseCount,
		report.PromisePlanSummary.ForceArcCount,
		report.PromisePlanSummary.HighWeightPromiseCount,
		report.PromisePlanSummary.ResolutionChapters)
}

func TestRun_WithoutNovelDataDir_PromisePlanSummaryNotRequired(t *testing.T) {
	// Regression: existing behaviour without -novel-data-dir must not crash.
	tmpDir := t.TempDir()
	chaptersDir := filepath.Join(tmpDir, "chapters")
	if err := os.MkdirAll(chaptersDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chaptersDir, "ch01.txt"), []byte("ch01 test content"), 0644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(tmpDir, "output.json")
	if err := run(context.Background(), []string{
		"-chapters", chaptersDir,
		"-format", "json",
		"-out", outPath,
	}); err != nil {
		t.Fatal(err)
	}

	outData, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	var report novel.NovelQualityReport
	if err := json.Unmarshal(outData, &report); err != nil {
		t.Fatal(err)
	}

	// Without -novel-data-dir, promise_plan_summary must be nil (omitted from JSON).
	if report.PromisePlanSummary != nil {
		t.Fatalf("expected nil promise_plan_summary without -novel-data-dir, got loaded=%v", report.PromisePlanSummary.Loaded)
	}
}
