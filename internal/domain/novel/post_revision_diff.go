package noveldomain

import "fmt"

const postRevisionBaselineDiffVersion = "post_revision_baseline_diff_v0"

type PostRevisionBaselineDiff struct {
	Version                  string                       `json:"version"`
	Deterministic            bool                         `json:"deterministic"`
	Verdict                  string                       `json:"verdict"`
	Before                   PostRevisionBaselineSnapshot `json:"before"`
	After                    PostRevisionBaselineSnapshot `json:"after"`
	Deltas                   PostRevisionBaselineSnapshot `json:"deltas"`
	RiskChanges              []RiskChange                 `json:"risk_changes"`
	WeakChapterFirstBatch    WeakChapterBatchDiff         `json:"weak_chapter_first_batch"`
	PromptBundleRecheckHints []PromptBundleRecheckSummary `json:"prompt_bundle_recheck_hints,omitempty"`
	Summary                  string                       `json:"summary"`
}

type PostRevisionBaselineSnapshot struct {
	OverallScore      float64 `json:"overall_score,omitempty"`
	TargetWordRatio   float64 `json:"target_word_ratio,omitempty"`
	ClosureScoreAvg   float64 `json:"closure_score_avg,omitempty"`
	ValidatorPassRate float64 `json:"validator_pass_rate,omitempty"`
	FinalAuditIssues  int     `json:"final_audit_issues,omitempty"`
	PacingScore       float64 `json:"pacing_score,omitempty"`
	PayoffScore       float64 `json:"payoff_score,omitempty"`
	ReadinessScore    float64 `json:"readiness_score,omitempty"`
}

type RiskChange struct {
	Category string `json:"category"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Verdict  string `json:"verdict"`
}

type WeakChapterBatchDiff struct {
	BeforeFirstBatch  []int `json:"before_first_batch"`
	AfterFirstBatch   []int `json:"after_first_batch"`
	ExitedFirstBatch  []int `json:"exited_first_batch"`
	EnteredFirstBatch []int `json:"entered_first_batch"`
	Unchanged         []int `json:"unchanged"`
}

type PromptBundleRecheckSummary struct {
	Chapter         int     `json:"chapter"`
	Title           string  `json:"title"`
	BeforeScore     float64 `json:"before_score"`
	AfterScore      float64 `json:"after_score"`
	ScoreDelta      float64 `json:"score_delta"`
	BeforeInWeakSet bool    `json:"before_in_weak_set"`
	AfterInWeakSet  bool    `json:"after_in_weak_set"`
	Verdict         string  `json:"verdict"`
}

func BuildPostRevisionBaselineDiff(before, after NovelQualityReport) *PostRevisionBaselineDiff {
	diff := &PostRevisionBaselineDiff{
		Version:       postRevisionBaselineDiffVersion,
		Deterministic: true,
		Before:        postRevisionSnapshot(before),
		After:         postRevisionSnapshot(after),
		RiskChanges:   postRevisionRiskChanges(before, after),
	}
	diff.Deltas = postRevisionDelta(diff.Before, diff.After)
	diff.WeakChapterFirstBatch = weakChapterBatchDiff(before, after)
	diff.PromptBundleRecheckHints = promptBundleRecheckSummaries(before, after, diff.WeakChapterFirstBatch)
	diff.Verdict = postRevisionVerdict(diff)
	diff.Summary = fmt.Sprintf("Post-revision baseline diff: %s; overall %+0.1f, words %+0.1f%%, closure %+0.1f%%, final audit issues %+d", diff.Verdict, diff.Deltas.OverallScore, diff.Deltas.TargetWordRatio*100, diff.Deltas.ClosureScoreAvg*100, diff.Deltas.FinalAuditIssues)
	return diff
}

func postRevisionSnapshot(report NovelQualityReport) PostRevisionBaselineSnapshot {
	snapshot := PostRevisionBaselineSnapshot{
		OverallScore:      report.OverallScore,
		TargetWordRatio:   report.TargetWordRatio,
		ClosureScoreAvg:   report.ClosureScoreAvg,
		ValidatorPassRate: report.ValidatorPassRate,
		FinalAuditIssues:  report.FinalAuditIssueCounts.total(),
	}
	if report.PacingReview != nil {
		snapshot.PacingScore = report.PacingReview.OverallScore
	}
	if report.ForeshadowPayoff != nil {
		snapshot.PayoffScore = report.ForeshadowPayoff.OverallScore
	}
	if report.ReleaseReadiness != nil {
		snapshot.ReadinessScore = report.ReleaseReadiness.ReadinessScore
	}
	return snapshot
}

func postRevisionDelta(before, after PostRevisionBaselineSnapshot) PostRevisionBaselineSnapshot {
	return PostRevisionBaselineSnapshot{
		OverallScore:      round2(after.OverallScore - before.OverallScore),
		TargetWordRatio:   round4(after.TargetWordRatio - before.TargetWordRatio),
		ClosureScoreAvg:   round4(after.ClosureScoreAvg - before.ClosureScoreAvg),
		ValidatorPassRate: round4(after.ValidatorPassRate - before.ValidatorPassRate),
		FinalAuditIssues:  after.FinalAuditIssues - before.FinalAuditIssues,
		PacingScore:       round2(after.PacingScore - before.PacingScore),
		PayoffScore:       round2(after.PayoffScore - before.PayoffScore),
		ReadinessScore:    round2(after.ReadinessScore - before.ReadinessScore),
	}
}

func postRevisionRiskChanges(before, after NovelQualityReport) []RiskChange {
	changes := []RiskChange{
		{Category: "quality_gate", Before: before.QualityGateStatus, After: after.QualityGateStatus},
	}
	if before.PacingReview != nil || after.PacingReview != nil {
		changes = append(changes, RiskChange{Category: "pacing", Before: pacingRisk(before), After: pacingRisk(after)})
	}
	if before.ForeshadowPayoff != nil || after.ForeshadowPayoff != nil {
		changes = append(changes, RiskChange{Category: "foreshadow_payoff", Before: payoffRisk(before), After: payoffRisk(after)})
	}
	if before.ReleaseReadiness != nil || after.ReleaseReadiness != nil {
		changes = append(changes, RiskChange{Category: "release_readiness", Before: postRevisionReleaseReadinessStage(before), After: postRevisionReleaseReadinessStage(after)})
	}
	for i := range changes {
		changes[i].Verdict = riskChangeVerdict(changes[i].Before, changes[i].After)
	}
	return changes
}

func pacingRisk(report NovelQualityReport) string {
	if report.PacingReview == nil {
		return ""
	}
	return report.PacingReview.PacingRisk
}

func payoffRisk(report NovelQualityReport) string {
	if report.ForeshadowPayoff == nil {
		return ""
	}
	return report.ForeshadowPayoff.PayoffRisk
}

func postRevisionReleaseReadinessStage(report NovelQualityReport) string {
	if report.ReleaseReadiness == nil {
		return ""
	}
	return report.ReleaseReadiness.Stage
}

func riskChangeVerdict(before, after string) string {
	if before == after {
		return "unchanged"
	}
	beforeRank := postRevisionRiskRank(before)
	afterRank := postRevisionRiskRank(after)
	if afterRank < beforeRank {
		return "improved"
	}
	if afterRank > beforeRank {
		return "regressed"
	}
	return "changed"
}

func postRevisionRiskRank(value string) int {
	switch value {
	case "pass", "ready", "low", "release_ready":
		return 0
	case "warn", "medium", "outline_draft", "revision_needed":
		return 1
	case "fail", "high", "critical":
		return 2
	case "":
		return 3
	default:
		return 1
	}
}

func weakChapterBatchDiff(before, after NovelQualityReport) WeakChapterBatchDiff {
	beforeBatch := firstBatchChapters(before)
	afterBatch := firstBatchChapters(after)
	return WeakChapterBatchDiff{
		BeforeFirstBatch:  beforeBatch,
		AfterFirstBatch:   afterBatch,
		ExitedFirstBatch:  intsDifference(beforeBatch, afterBatch),
		EnteredFirstBatch: intsDifference(afterBatch, beforeBatch),
		Unchanged:         intsIntersection(beforeBatch, afterBatch),
	}
}

func firstBatchChapters(report NovelQualityReport) []int {
	if report.WeakChapterRepairOrder == nil {
		return nil
	}
	chapters := make([]int, 0, len(report.WeakChapterRepairOrder.FirstBatch))
	for _, item := range report.WeakChapterRepairOrder.FirstBatch {
		chapters = append(chapters, item.Chapter)
	}
	return chapters
}

func promptBundleRecheckSummaries(before, after NovelQualityReport, batch WeakChapterBatchDiff) []PromptBundleRecheckSummary {
	summaries := make([]PromptBundleRecheckSummary, 0, len(before.RevisionPromptBundles))
	for _, bundle := range before.RevisionPromptBundles {
		beforeChapter, _ := findChapterQualityReport(before.Chapters, bundle.Chapter)
		afterChapter, _ := findChapterQualityReport(after.Chapters, bundle.Chapter)
		summary := PromptBundleRecheckSummary{
			Chapter:         bundle.Chapter,
			Title:           bundle.Title,
			BeforeScore:     beforeChapter.Score,
			AfterScore:      afterChapter.Score,
			ScoreDelta:      round2(afterChapter.Score - beforeChapter.Score),
			BeforeInWeakSet: containsInt(batch.BeforeFirstBatch, bundle.Chapter),
			AfterInWeakSet:  containsInt(batch.AfterFirstBatch, bundle.Chapter),
		}
		summary.Verdict = promptBundleVerdict(summary)
		summaries = append(summaries, summary)
	}
	return summaries
}

func promptBundleVerdict(summary PromptBundleRecheckSummary) string {
	if summary.BeforeInWeakSet && !summary.AfterInWeakSet {
		return "improved"
	}
	if summary.ScoreDelta > 0 {
		return "improved"
	}
	if summary.ScoreDelta < 0 {
		return "regressed"
	}
	return "unchanged"
}

func postRevisionVerdict(diff *PostRevisionBaselineDiff) string {
	improved := 0
	regressed := 0
	if diff.Deltas.OverallScore > 0 {
		improved++
	} else if diff.Deltas.OverallScore < 0 {
		regressed++
	}
	if diff.Deltas.TargetWordRatio > 0 {
		improved++
	} else if diff.Deltas.TargetWordRatio < 0 {
		regressed++
	}
	if diff.Deltas.ClosureScoreAvg > 0 {
		improved++
	} else if diff.Deltas.ClosureScoreAvg < 0 {
		regressed++
	}
	if diff.Deltas.ValidatorPassRate > 0 {
		improved++
	} else if diff.Deltas.ValidatorPassRate < 0 {
		regressed++
	}
	if diff.Deltas.FinalAuditIssues < 0 {
		improved++
	} else if diff.Deltas.FinalAuditIssues > 0 {
		regressed++
	}
	for _, change := range diff.RiskChanges {
		switch change.Verdict {
		case "improved":
			improved++
		case "regressed":
			regressed++
		}
	}
	improved += len(diff.WeakChapterFirstBatch.ExitedFirstBatch)
	regressed += len(diff.WeakChapterFirstBatch.EnteredFirstBatch)
	if improved > regressed {
		return "improved"
	}
	if regressed > improved {
		return "regressed"
	}
	return "unchanged"
}

func intsDifference(left, right []int) []int {
	values := make([]int, 0)
	for _, value := range left {
		if !containsInt(right, value) {
			values = append(values, value)
		}
	}
	return values
}

func intsIntersection(left, right []int) []int {
	values := make([]int, 0)
	for _, value := range left {
		if containsInt(right, value) {
			values = append(values, value)
		}
	}
	return values
}

func containsInt(values []int, value int) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
