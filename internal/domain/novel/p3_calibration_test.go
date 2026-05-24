package noveldomain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func loadRealChapterTexts(baseDir string) ([]string, error) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return nil, err
	}
	type pair struct {
		num  int
		text string
	}
	var pairs []pair
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "ch") || !strings.HasSuffix(e.Name(), ".txt") {
			continue
		}
		numStr := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "ch"), ".txt")
		parts := strings.SplitN(numStr, "_", 2)
		num, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(baseDir, e.Name()))
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, pair{num, string(data)})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].num < pairs[j].num })

	texts := make([]string, 0, 25)
	for _, p := range pairs {
		texts = append(texts, p.text)
	}
	return texts, nil
}

func TestP4_RevisionPipeline(t *testing.T) {
	ctx := context.Background()

	// Load real chapter texts
	baseDir := filepath.Join("..", "..", "..", ".odyssey-data", "zhongyaowei", "chapters")
	texts, err := loadRealChapterTexts(baseDir)
	if err != nil {
		t.Fatalf("load chapters: %v", err)
	}
	t.Logf("Loaded %d chapter texts from %s", len(texts), baseDir)

	p := NewPluginWithConfig(Config{
		BatchCount:   25,
		ChapterCount: 25,
		Chapters:     AllChapters,
	})
	p.LoadChaptersForQuality(texts)

	report := p.EvaluateLoadedNovelQuality(ctx)

	// ── Overall ──
	t.Logf("===== P4 修订执行闭环 =====")
	t.Logf("Overall Score: %.1f", report.OverallScore)
	t.Logf("Total Words: %d / %d (%.1f%%)", report.TotalWords, report.TargetWords, report.TargetWordRatio*100)
	t.Logf("Validator Pass Rate: %.0f%%", report.ValidatorPassRate*100)
	t.Logf("Closure Score Avg: %.1f%%", report.ClosureScoreAvg*100)

	if report.AestheticSummary != nil {
		t.Logf("Aesthetic risk: %s | revision tasks: %d", report.AestheticSummary.SoftRiskLevel, report.AestheticSummary.RevisionTaskCount)
	}

	// ── Chapter overview (sorted by score ascending) ──
	type chStat struct {
		n     int
		title string
		score float64
	}
	stats := make([]chStat, 0, len(report.Chapters))
	for _, ch := range report.Chapters {
		stats = append(stats, chStat{ch.Chapter, ch.Title, ch.Score})
	}
	sort.Slice(stats, func(i, j int) bool { return stats[i].score < stats[j].score })

	t.Logf("")
	t.Logf("===== 章节排名（按分数升序）=====")
	for i, s := range stats {
		mark := ""
		if i < 5 {
			mark = " ← 弱章"
		}
		t.Logf("  #%d ch%02d《%s》 score=%.1f%s", i+1, s.n, s.title, s.score, mark)
	}

	// ── P4: Weak Chapter Repair Order ──
	t.Logf("")
	t.Logf("===== P4: WeakChapterRepairOrder =====")
	if report.WeakChapterRepairOrder != nil {
		t.Logf("Version: %s", report.WeakChapterRepairOrder.Version)
		t.Logf("First Batch:")
		for _, item := range report.WeakChapterRepairOrder.FirstBatch {
			t.Logf("  #%d ch%02d《%s》 score=%.1f", item.Order, item.Chapter, item.Title, item.CurrentScore)
			for _, reason := range item.WeakReasons {
				t.Logf("    - %s", reason)
			}
			for _, task := range item.RequiredRepairs {
				t.Logf("    repair: [%s/%s] %s", task.Priority, task.Category, task.Action)
			}
		}
		if len(report.WeakChapterRepairOrder.SecondBatchCandidates) > 0 {
			t.Logf("Second Batch Candidates:")
			for _, item := range report.WeakChapterRepairOrder.SecondBatchCandidates {
				t.Logf("  ch%02d《%s》 score=%.1f", item.Chapter, item.Title, item.CurrentScore)
			}
		}
	} else {
		t.Logf("  (none)")
	}

	// ── P4: Chapter Repair Briefs ──
	t.Logf("")
	t.Logf("===== P4: ChapterRepairBriefs =====")
	if len(report.ChapterRepairBriefs) > 0 {
		for _, brief := range report.ChapterRepairBriefs {
			risk := brief.RiskSnapshot
			t.Logf("  ch%02d《%s》 score=%.1f words=%.0f%% closure=%.0f%% val=%.0f%% details=%.0f%%",
				brief.Chapter, brief.Title, brief.CurrentScore,
				risk.TargetWordRatio*100, risk.ClosureScore*100,
				risk.ValidatorPassRate*100, risk.KeyDetailCoverage*100)
			for _, p := range brief.TopProblems {
				t.Logf("    problem: %s", p)
			}
		}
	} else {
		t.Logf("  (none)")
	}

	// ── P4: Revision Plan summary ──
	t.Logf("")
	t.Logf("===== P4: RevisionPlan =====")
	if report.RevisionPlan != nil {
		t.Logf("Rounds: %d | Category priorities: %d | Tasks: %d",
			report.RevisionPlan.RevisionRoundsEstimate, len(report.RevisionPlan.CategoryPriorities), len(report.RevisionPlan.Tasks))
		for _, cat := range report.RevisionPlan.CategoryPriorities {
			t.Logf("  category %s: count=%d priority=%s", cat.Category, cat.Count, cat.Priority)
		}
	} else {
		t.Logf("  (none)")
	}

	// ── P4: Baseline Diff ──
	t.Logf("")
	t.Logf("===== P4: BaselineDiff =====")
	if report.BaselineDiff != nil {
		bd := report.BaselineDiff
		t.Logf("  Before -> Target (Delta)")
		t.Logf("  OverallScore:      %.1f -> %.1f (%.1f)", bd.Before.OverallScore, bd.TargetAfter.OverallScore, bd.Deltas.OverallScore)
		t.Logf("  ClosureScoreAvg:   %.1f%% -> %.1f%% (%.1f%%)", bd.Before.ClosureScoreAvg*100, bd.TargetAfter.ClosureScoreAvg*100, bd.Deltas.ClosureScoreAvg*100)
		t.Logf("  ValidatorPassRate: %.0f%% -> %.0f%% (%.0f%%)", bd.Before.ValidatorPassRate*100, bd.TargetAfter.ValidatorPassRate*100, bd.Deltas.ValidatorPassRate*100)
		t.Logf("  FinalAuditIssues:  %d -> %d (%d)", bd.Before.FinalAuditIssues, bd.TargetAfter.FinalAuditIssues, bd.Deltas.FinalAuditIssues)
	} else {
		t.Logf("  (none)")
	}

	// ── P4: Revision Prompt Bundles (first 3) ──
	t.Logf("")
	t.Logf("===== P4: RevisionPromptBundles (前3章) =====")
	if len(report.RevisionPromptBundles) > 0 {
		for i, bundle := range report.RevisionPromptBundles {
			if i >= 3 {
				t.Logf("  ... and %d more", len(report.RevisionPromptBundles)-3)
				break
			}
			t.Logf("  [%d] ch%02d《%s》 score=%.1f", bundle.Order, bundle.Chapter, bundle.Title, bundle.CurrentScore)
			for _, obj := range bundle.RewriteObjectives {
				t.Logf("    objective: %s", obj)
			}
			for _, ac := range bundle.AcceptanceCriteria {
				t.Logf("    accept: %s", ac)
			}
			// Print first 300 chars of prompt
			if len(bundle.PromptText) > 300 {
				t.Logf("    prompt: %s...", bundle.PromptText[:300])
			} else {
				t.Logf("    prompt: %s", bundle.PromptText)
			}
		}
	} else {
		t.Logf("  (none)")
	}

	// ── P4: Top Risk Packages ──
	t.Logf("")
	t.Logf("===== P4: TopRiskPackages =====")
	if len(report.TopRiskPackages) > 0 {
		for _, pkg := range report.TopRiskPackages {
			t.Logf("  %s/%s: chapters=%v priority=%s",
				pkg.PackageID, pkg.Category, pkg.TargetChapters, pkg.Priority)
		}
	} else {
		t.Logf("  (none)")
	}

	fmt.Println()
}
