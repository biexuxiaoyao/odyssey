package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/odyssey-ai/odyssey/examples/plugins/novel"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("odyssey-novel-quality", flag.ContinueOnError)
	chaptersDir := flags.String("chapters", ".odyssey-data/zhongyaowei/chapters", "directory containing ch01.txt ... ch25.txt")
	output := flags.String("out", "", "output path for novel_quality_report.json; stdout when empty")
	format := flags.String("format", "json", "output format: json, summary, revision, or brief")
	if err := flags.Parse(args); err != nil {
		return err
	}

	chapters, err := readChapters(*chaptersDir)
	if err != nil {
		return err
	}
	p := novel.NewPluginWithConfig(novel.Config{
		Enhanced:     true,
		ChapterCount: len(chapters),
		Chapters:     novel.AllChapters,
	})
	p.LoadChaptersForQuality(chapters)
	report := p.EvaluateLoadedNovelQuality(ctx)
	var data []byte
	switch *format {
	case "json":
		data = report.JSON()
	case "summary":
		data = []byte(formatSummary(report))
	case "revision":
		data = []byte(formatRevision(report))
	case "brief":
		data = []byte(formatBriefs(report))
	default:
		return fmt.Errorf("unknown format %q", *format)
	}
	if *output == "" {
		_, err = os.Stdout.Write(data)
		if err == nil && len(data) > 0 && data[len(data)-1] != '\n' {
			_, err = os.Stdout.Write([]byte("\n"))
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*output), 0755); err != nil {
		return err
	}
	return os.WriteFile(*output, data, 0644)
}

func formatRevision(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Revision Repair Queue\n")
	fmt.Fprintf(&b, "Overall baseline: %.1f/100\n", report.OverallScore)
	if report.BaselineDiff != nil {
		fmt.Fprintf(&b, "Baseline target: overall %.1f, words %.1f%%, closure %.1f%%, final audit issues %d\n", report.BaselineDiff.TargetAfter.OverallScore, report.BaselineDiff.TargetAfter.TargetWordRatio*100, report.BaselineDiff.TargetAfter.ClosureScoreAvg*100, report.BaselineDiff.TargetAfter.FinalAuditIssues)
		fmt.Fprintf(&b, "Baseline delta: overall %+0.1f, words %+0.1f%%, closure %+0.1f%%, final audit issues %+d\n", report.BaselineDiff.Deltas.OverallScore, report.BaselineDiff.Deltas.TargetWordRatio*100, report.BaselineDiff.Deltas.ClosureScoreAvg*100, report.BaselineDiff.Deltas.FinalAuditIssues)
	}
	fmt.Fprintf(&b, "\nTop repair queue:\n")
	if len(report.RevisionRepairQueue) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, task := range firstNRevisionTasks(report.RevisionRepairQueue, 20) {
			if task.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
			fmt.Fprintf(&b, "    acceptance: %s\n", task.Acceptance)
			fmt.Fprintf(&b, "    prompt: %s\n", strings.ReplaceAll(task.SuggestedPrompt, "\n", " | "))
		}
	}
	return b.String()
}

func formatBriefs(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Chapter Repair Briefs\n")
	if len(report.ChapterRepairBriefs) == 0 {
		fmt.Fprintf(&b, "  - none\n")
		return b.String()
	}
	for _, brief := range report.ChapterRepairBriefs {
		fmt.Fprintf(&b, "\nch%02d %s — %.1f/100\n", brief.Chapter, brief.Title, brief.CurrentScore)
		fmt.Fprintf(&b, "Risk: words %.1f%%, closure %.1f%%, validators %.1f%%, key details %.1f%%\n", brief.RiskSnapshot.TargetWordRatio*100, brief.RiskSnapshot.ClosureScore*100, brief.RiskSnapshot.ValidatorPassRate*100, brief.RiskSnapshot.KeyDetailCoverage*100)
		fmt.Fprintf(&b, "Top problems:\n")
		for _, problem := range firstNStrings(brief.TopProblems, 5) {
			fmt.Fprintf(&b, "  - %s\n", problem)
		}
		fmt.Fprintf(&b, "Acceptance:\n")
		for _, criterion := range firstNStrings(brief.AcceptanceCriteria, 6) {
			fmt.Fprintf(&b, "  - %s\n", criterion)
		}
		fmt.Fprintf(&b, "Prompt:\n%s\n", brief.RewritePromptText)
	}
	return b.String()
}

func formatSummary(report novel.NovelQualityReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Novel Quality Summary\n")
	fmt.Fprintf(&b, "Overall: %.1f/100\n", report.OverallScore)
	fmt.Fprintf(&b, "Chapters: %d\n", report.ChapterCount)
	fmt.Fprintf(&b, "Words: %d / %d (%.1f%%)\n", report.TotalWords, report.TargetWords, report.TargetWordRatio*100)
	fmt.Fprintf(&b, "Validators: pass %.1f%%, weighted %.1f\n", report.ValidatorPassRate*100, report.WeightedValidatorScore)
	fmt.Fprintf(&b, "Key details: %.1f%%\n", report.KeyDetailCoverage*100)
	fmt.Fprintf(&b, "Closure avg: %.1f%%\n", report.ClosureScoreAvg*100)
	fmt.Fprintf(&b, "Final audit passed: %v\n", report.FinalAuditPassed)
	fmt.Fprintf(&b, "Quality gate: %s\n", report.QualityGateStatus)
	for _, reason := range report.BlockingReasons {
		fmt.Fprintf(&b, "  blocking: %s\n", reason)
	}
	for _, reason := range report.WarningReasons {
		fmt.Fprintf(&b, "  warning: %s\n", reason)
	}
	fmt.Fprintf(&b, "White-box score: %.1f\n", report.MetricLayers.WhiteBox.Score)
	fmt.Fprintf(&b, "Black-box score: %.1f\n", report.MetricLayers.BlackBox.Score)
	if report.AffectiveQuality != nil {
		fmt.Fprintf(&b, "Affective score: %.1f/100\n", report.AffectiveQuality.OverallScore)
		fmt.Fprintf(&b, "Reader retention risk: %s\n", report.AffectiveQuality.ReaderRetentionRisk)
		fmt.Fprintf(&b, "Emotional payoff risk: %s\n", report.AffectiveQuality.EmotionalPayoffRisk)
	}
	if report.RelationshipArc != nil {
		fmt.Fprintf(&b, "Relationship score: %.1f/100\n", report.RelationshipArc.OverallScore)
		fmt.Fprintf(&b, "Relationship arc risk: %s\n", report.RelationshipArc.ArcRisk)
		fmt.Fprintf(&b, "Primary relationship: %s\n", report.RelationshipArc.PrimaryPair)
	}
	if report.StyleConsistency != nil {
		fmt.Fprintf(&b, "Style score: %.1f/100\n", report.StyleConsistency.OverallScore)
		fmt.Fprintf(&b, "Style risk: %s\n", report.StyleConsistency.StyleRisk)
	}
	if report.MotifContinuity != nil {
		fmt.Fprintf(&b, "Motif score: %.1f/100\n", report.MotifContinuity.OverallScore)
		fmt.Fprintf(&b, "Motif risk: %s\n", report.MotifContinuity.MotifRisk)
		fmt.Fprintf(&b, "Underpaid motifs:\n")
		if len(report.MotifContinuity.UnderpaidMotifs) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, motif := range firstNMotifs(report.MotifContinuity.UnderpaidMotifs, 5) {
				fmt.Fprintf(&b, "  - %s: %.1f (recurrence %.1f%%, transform %.1f%%, payoff %.1f%%, risk %s)\n", motif.Motif, motif.ContinuityScore*100, motif.RecurrenceScore*100, motif.TransformationScore*100, motif.PayoffScore*100, motif.Risk)
			}
		}
	}
	if report.StructuralReview != nil {
		fmt.Fprintf(&b, "Structural score: %.1f/100\n", report.StructuralReview.OverallScore)
		fmt.Fprintf(&b, "Structural risk: %s\n", report.StructuralReview.StructuralRisk)
		fmt.Fprintf(&b, "Middle sag risk: %s\n", report.StructuralReview.MiddleSagRisk)
		fmt.Fprintf(&b, "Climax strength: %.1f/100\n", report.StructuralReview.ClimaxStrength)
		fmt.Fprintf(&b, "Ending closure score: %.1f/100\n", report.StructuralReview.EndingClosureScore)
	}
	if report.CharacterArc != nil {
		fmt.Fprintf(&b, "Character arc score: %.1f/100\n", report.CharacterArc.OverallScore)
		fmt.Fprintf(&b, "Character arc risk: %s\n", report.CharacterArc.CharacterArcRisk)
		fmt.Fprintf(&b, "Stalled character arcs: %d\n", len(report.CharacterArc.StalledCharacterArcs))
	}
	if report.ForeshadowPayoff != nil {
		fmt.Fprintf(&b, "Foreshadow payoff score: %.1f/100\n", report.ForeshadowPayoff.OverallScore)
		fmt.Fprintf(&b, "Foreshadow payoff risk: %s\n", report.ForeshadowPayoff.PayoffRisk)
		fmt.Fprintf(&b, "Underpaid foreshadowing: %d\n", len(report.ForeshadowPayoff.UnderpaidShadows))
	}
	if report.PacingReview != nil {
		fmt.Fprintf(&b, "Pacing score: %.1f/100\n", report.PacingReview.OverallScore)
		fmt.Fprintf(&b, "Pacing risk: %s\n", report.PacingReview.PacingRisk)
		fmt.Fprintf(&b, "Low momentum streaks: %d\n", len(report.PacingReview.LowMomentumStreaks))
	}
	if report.RevisionPlan != nil {
		revisionPriority := "none"
		if len(report.RevisionPlan.CategoryPriorities) > 0 {
			revisionPriority = report.RevisionPlan.CategoryPriorities[0].Category
		}
		fmt.Fprintf(&b, "Revision priority: %s\n", revisionPriority)
		fmt.Fprintf(&b, "Revision estimated rounds: %d\n", report.RevisionPlan.RevisionRoundsEstimate)
	}
	if report.ReleaseReadiness != nil {
		fmt.Fprintf(&b, "Release stage: %s\n", report.ReleaseReadiness.Stage)
		fmt.Fprintf(&b, "Readiness score: %.1f/100\n", report.ReleaseReadiness.ReadinessScore)
		fmt.Fprintf(&b, "Estimated revision rounds: %d\n", report.ReleaseReadiness.RevisionRoundsEstimate)
		fmt.Fprintf(&b, "Top release risks:\n")
		if len(report.ReleaseReadiness.TopRisks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, risk := range report.ReleaseReadiness.TopRisks {
				fmt.Fprintf(&b, "  - [%s/%s] %s\n", risk.Severity, risk.Category, risk.Message)
			}
		}
	}
	fmt.Fprintf(&b, "\nRecommendations:\n")
	if len(report.Recommendations) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, rec := range report.Recommendations {
			if rec.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s] ch%02d %s: %s\n", rec.Priority, rec.Category, rec.Chapter, rec.Title, rec.Message)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s] %s\n", rec.Priority, rec.Category, rec.Message)
			}
		}
	}
	fmt.Fprintf(&b, "\nIssue counts:\n")
	for _, point := range report.Charts.FinalAuditIssueBars {
		if point.Count > 0 {
			fmt.Fprintf(&b, "  - %s: %d\n", point.IssueType, point.Count)
		}
	}
	if report.AffectiveQuality != nil {
		affective := append([]novel.AudienceAffectiveReport(nil), report.AffectiveQuality.ChapterReports...)
		sort.Slice(affective, func(i, j int) bool { return affectiveChapterScore(affective[i]) < affectiveChapterScore(affective[j]) })
		fmt.Fprintf(&b, "\nWeakest affective chapters:\n")
		for _, chapter := range firstNAffectiveChapters(affective, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (alignment %.1f%%, tension %.1f%%, payoff %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, affectiveChapterScore(chapter), chapter.EmotionAlignment*100, chapter.RelationshipTension*100, chapter.PayoffScore*100, chapter.AudienceSatisfactionRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.RelationshipArc != nil {
		fmt.Fprintf(&b, "\nWeakest relationship chapters:\n")
		for _, chapter := range firstNRelationshipChapters(report.RelationshipArc.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (stage %s, alignment %.1f%%, tension %.1f%%, payoff %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.ProgressionScore*100, chapter.ExpectedStage, chapter.StageAlignment*100, chapter.RelationshipTension*100, chapter.PayoffScore*100, chapter.RelationshipBeatRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.StyleConsistency != nil {
		fmt.Fprintf(&b, "\nWeakest style chapters:\n")
		for _, chapter := range firstNStyleChapters(report.StyleConsistency.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (sensory %.1f%%, summary tone %.1f%%, repetition %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.StyleScore, chapter.SensoryDensity*100, chapter.SummaryToneScore*100, chapter.RepetitionRisk*100, chapter.StyleRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.MotifContinuity != nil {
		fmt.Fprintf(&b, "\nWeakest motif chapters:\n")
		for _, chapter := range firstNMotifChapters(report.MotifContinuity.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (motifs %d, transform hits %d, payoff hits %d, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.ChapterMotifScore, len(chapter.PresentMotifs), chapter.TransformationHits, chapter.PayoffHits, chapter.ChapterMotifRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.StructuralReview != nil {
		fmt.Fprintf(&b, "\nWeakest structural chapters:\n")
		for _, chapter := range firstNStructuralChapters(report.StructuralReview.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (act %s, stage %s, function %s, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.StructureScore, chapter.Act, chapter.Stage, chapter.Function, chapter.StructuralRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.CharacterArc != nil {
		fmt.Fprintf(&b, "\nWeakest character beats:\n")
		for _, beat := range firstNCharacterBeats(report.CharacterArc.WeakestBeats, 5) {
			fmt.Fprintf(&b, "  - ch%02d %s / %s: %.1f (presence %.1f%%, agency %.1f%%, voice %.1f%%, risk %s)\n",
				beat.Chapter, beat.Title, beat.Character, beat.BeatScore, beat.PresenceScore*100, beat.AgencyScore*100, beat.VoiceAlignment*100, beat.BeatRisk)
			for _, note := range firstNStrings(beat.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
	}
	if report.ForeshadowPayoff != nil {
		fmt.Fprintf(&b, "\nUnderpaid foreshadowing:\n")
		if len(report.ForeshadowPayoff.UnderpaidShadows) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, item := range firstNForeshadowItems(report.ForeshadowPayoff.UnderpaidShadows, 5) {
				fmt.Fprintf(&b, "  - ch%02d→ch%02d %s: %.1f (setup %.1f%%, timing %.1f%%, payoff %.1f%%, risk %s)\n",
					item.SetupChapter, item.PayoffChapter, item.Description, item.PayoffScore, item.SetupVisibility*100, item.RevealTiming*100, item.EmotionalPayoff*100, item.UnresolvedReaderRisk)
			}
		}
	}
	if report.PacingReview != nil {
		fmt.Fprintf(&b, "\nWeakest pacing chapters:\n")
		for _, chapter := range firstNPacingChapters(report.PacingReview.WeakestChapters, 3) {
			fmt.Fprintf(&b, "  - ch%02d %s: %.1f (tempo %s, event %.1f%%, emotion %.1f%%, dialogue %.1f%%, risk %s)\n",
				chapter.Chapter, chapter.Title, chapter.MomentumScore, chapter.ExpectedTempo, chapter.EventDensity*100, chapter.EmotionalDensity*100, chapter.DialogueRatio*100, chapter.PacingRisk)
			for _, note := range firstNStrings(chapter.Notes, 2) {
				fmt.Fprintf(&b, "    note: %s\n", note)
			}
		}
		fmt.Fprintf(&b, "\nLow momentum streaks:\n")
		if len(report.PacingReview.LowMomentumStreaks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, streak := range report.PacingReview.LowMomentumStreaks {
				fmt.Fprintf(&b, "  - ch%02d-ch%02d: %.1f (%d chapters)\n", streak.StartChapter, streak.EndChapter, streak.AverageScore, streak.Length)
			}
		}
	}
	if report.RevisionPlan != nil {
		fmt.Fprintf(&b, "\nTop revision tasks:\n")
		if len(report.RevisionPlan.TopRisks) == 0 {
			fmt.Fprintf(&b, "  - none\n")
		} else {
			for _, task := range firstNRevisionTasks(report.RevisionPlan.TopRisks, 8) {
				if task.Chapter > 0 {
					fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
				} else {
					fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
				}
			}
		}
	}
	fmt.Fprintf(&b, "\nTop repair queue:\n")
	if len(report.RevisionRepairQueue) == 0 {
		fmt.Fprintf(&b, "  - none\n")
	} else {
		for _, task := range firstNRevisionTasks(report.RevisionRepairQueue, 8) {
			if task.Chapter > 0 {
				fmt.Fprintf(&b, "  - [%s/%s/%s] ch%02d %s: %s\n", task.TaskID, task.Priority, task.Category, task.Chapter, task.Title, task.Action)
			} else {
				fmt.Fprintf(&b, "  - [%s/%s/%s] %s\n", task.TaskID, task.Priority, task.Category, task.Action)
			}
		}
	}
	chapters := append([]novel.ChapterQualityReport(nil), report.Chapters...)
	sort.Slice(chapters, func(i, j int) bool { return chapters[i].Score < chapters[j].Score })
	fmt.Fprintf(&b, "\nLowest chapters:\n")
	for _, chapter := range firstNChapters(chapters, 5) {
		fmt.Fprintf(&b, "  - ch%02d %s: %.1f (words %.1f%%, validator %.1f, closure %.1f%%)\n",
			chapter.Chapter, chapter.Title, chapter.Score, chapter.TargetWordRatio*100, chapter.WeightedValidatorScore, chapter.ClosureScore*100)
	}
	sort.Slice(chapters, func(i, j int) bool { return chapters[i].Score > chapters[j].Score })
	fmt.Fprintf(&b, "\nHighest chapters:\n")
	for _, chapter := range firstNChapters(chapters, 5) {
		fmt.Fprintf(&b, "  - ch%02d %s: %.1f (words %.1f%%, validator %.1f, closure %.1f%%)\n",
			chapter.Chapter, chapter.Title, chapter.Score, chapter.TargetWordRatio*100, chapter.WeightedValidatorScore, chapter.ClosureScore*100)
	}
	return b.String()
}

func firstNChapters(chapters []novel.ChapterQualityReport, n int) []novel.ChapterQualityReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNAffectiveChapters(chapters []novel.AudienceAffectiveReport, n int) []novel.AudienceAffectiveReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNStrings(values []string, n int) []string {
	if len(values) < n {
		return values
	}
	return values[:n]
}

func firstNRelationshipChapters(chapters []novel.RelationshipBeatReport, n int) []novel.RelationshipBeatReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNStyleChapters(chapters []novel.StyleConsistencyReport, n int) []novel.StyleConsistencyReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNMotifChapters(chapters []novel.ChapterMotifReport, n int) []novel.ChapterMotifReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNMotifs(motifs []novel.MotifReport, n int) []novel.MotifReport {
	if len(motifs) < n {
		return motifs
	}
	return motifs[:n]
}

func firstNStructuralChapters(chapters []novel.ChapterStructureReport, n int) []novel.ChapterStructureReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNCharacterBeats(beats []novel.CharacterBeatReport, n int) []novel.CharacterBeatReport {
	if len(beats) < n {
		return beats
	}
	return beats[:n]
}

func firstNForeshadowItems(items []novel.ForeshadowPayoffItem, n int) []novel.ForeshadowPayoffItem {
	if len(items) < n {
		return items
	}
	return items[:n]
}

func firstNPacingChapters(chapters []novel.ChapterPacingReport, n int) []novel.ChapterPacingReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNRevisionTasks(tasks []novel.RevisionTask, n int) []novel.RevisionTask {
	if len(tasks) < n {
		return tasks
	}
	return tasks[:n]
}

func affectiveChapterScore(report novel.AudienceAffectiveReport) float64 {
	return report.EmotionAlignment*30 + report.EmotionalIntensity*20 + report.EmotionalDensity*15 + report.RelationshipTension*15 + report.PayoffScore*20
}

func readChapters(dir string) ([]string, error) {
	chapters := make([]string, 0, len(novel.AllChapters))
	for i := 1; i <= len(novel.AllChapters); i++ {
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i)))
		if err != nil {
			return nil, fmt.Errorf("read ch%02d: %w", i, err)
		}
		chapters = append(chapters, string(data))
	}
	return chapters, nil
}
