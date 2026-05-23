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

	summaryPath := filepath.Join(dir, "quality", "summary.txt")
	if err := run(context.Background(), []string{"-chapters", chaptersDir, "-format", "summary", "-out", summaryPath}); err != nil {
		t.Fatal(err)
	}
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "Novel Quality Summary") || !strings.Contains(string(summary), "Quality gate:") || !strings.Contains(string(summary), "Recommendations:") || !strings.Contains(string(summary), "Lowest chapters:") || !strings.Contains(string(summary), "Affective score:") || !strings.Contains(string(summary), "Reader retention risk:") || !strings.Contains(string(summary), "Emotional payoff risk:") || !strings.Contains(string(summary), "Relationship score:") || !strings.Contains(string(summary), "Relationship arc risk:") || !strings.Contains(string(summary), "Weakest relationship chapters:") || !strings.Contains(string(summary), "Style score:") || !strings.Contains(string(summary), "Style risk:") || !strings.Contains(string(summary), "Weakest style chapters:") || !strings.Contains(string(summary), "Motif score:") || !strings.Contains(string(summary), "Motif risk:") || !strings.Contains(string(summary), "Underpaid motifs:") || !strings.Contains(string(summary), "Weakest motif chapters:") || !strings.Contains(string(summary), "Structural score:") || !strings.Contains(string(summary), "Structural risk:") || !strings.Contains(string(summary), "Weakest structural chapters:") || !strings.Contains(string(summary), "Character arc score:") || !strings.Contains(string(summary), "Character arc risk:") || !strings.Contains(string(summary), "Weakest character beats:") || !strings.Contains(string(summary), "Stalled character arcs:") || !strings.Contains(string(summary), "Foreshadow payoff score:") || !strings.Contains(string(summary), "Foreshadow payoff risk:") || !strings.Contains(string(summary), "Underpaid foreshadowing:") || !strings.Contains(string(summary), "Pacing score:") || !strings.Contains(string(summary), "Pacing risk:") || !strings.Contains(string(summary), "Weakest pacing chapters:") || !strings.Contains(string(summary), "Low momentum streaks:") || !strings.Contains(string(summary), "Revision priority:") || !strings.Contains(string(summary), "Revision estimated rounds:") || !strings.Contains(string(summary), "Top revision tasks:") || !strings.Contains(string(summary), "Top repair queue:") || !strings.Contains(string(summary), "Release stage:") || !strings.Contains(string(summary), "Readiness score:") || !strings.Contains(string(summary), "Estimated revision rounds:") {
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
	if !strings.Contains(string(revision), "Revision Repair Queue") || !strings.Contains(string(revision), "acceptance:") || !strings.Contains(string(revision), "prompt:") {
		t.Fatalf("unexpected revision output:\n%s", string(revision))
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
