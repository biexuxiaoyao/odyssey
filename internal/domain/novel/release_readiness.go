package noveldomain

import (
	"fmt"
	"math"
	"sort"
)

const releaseReadinessVersion = "release_readiness_v0"

type ReleaseReadinessReview struct {
	Version                string                  `json:"version"`
	Deterministic          bool                    `json:"deterministic"`
	Stage                  string                  `json:"stage"`
	ReadinessScore         float64                 `json:"readiness_score"`
	RevisionRoundsEstimate int                     `json:"revision_rounds_estimate"`
	TopRisks               []ReleaseReadinessRisk  `json:"top_risks"`
	RevisionPriorities     []RevisionPriority      `json:"revision_priorities"`
	Signals                ReleaseReadinessSignals `json:"signals"`
	Summary                string                  `json:"summary"`
}

type ReleaseReadinessRisk struct {
	Severity string `json:"severity"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

type RevisionPriority struct {
	Priority string `json:"priority"`
	Category string `json:"category"`
	Chapter  int    `json:"chapter,omitempty"`
	Title    string `json:"title,omitempty"`
	Action   string `json:"action"`
}

type ReleaseReadinessSignals struct {
	OverallScore           float64 `json:"overall_score"`
	TargetWordRatio        float64 `json:"target_word_ratio"`
	ValidatorPassRate      float64 `json:"validator_pass_rate"`
	WeightedValidatorScore float64 `json:"weighted_validator_score"`
	KeyDetailCoverage      float64 `json:"key_detail_coverage"`
	ClosureScoreAvg        float64 `json:"closure_score_avg"`
	FinalAuditIssueCount   int     `json:"final_audit_issue_count"`
	FinalAuditPassed       bool    `json:"final_audit_passed"`
	AffectiveScore         float64 `json:"affective_score"`
	ReaderRetentionRisk    string  `json:"reader_retention_risk"`
	EmotionalPayoffRisk    string  `json:"emotional_payoff_risk"`
	RelationshipArcScore   float64 `json:"relationship_arc_score"`
	RelationshipArcRisk    string  `json:"relationship_arc_risk"`
	StyleConsistencyScore  float64 `json:"style_consistency_score"`
	StyleConsistencyRisk   string  `json:"style_consistency_risk"`
	MotifContinuityScore   float64 `json:"motif_continuity_score"`
	MotifContinuityRisk    string  `json:"motif_continuity_risk"`
	QualityGateStatus      string  `json:"quality_gate_status"`
}

func BuildReleaseReadinessReview(report NovelQualityReport) *ReleaseReadinessReview {
	signals := ReleaseReadinessSignals{
		OverallScore:           report.OverallScore,
		TargetWordRatio:        report.TargetWordRatio,
		ValidatorPassRate:      report.ValidatorPassRate,
		WeightedValidatorScore: report.WeightedValidatorScore,
		KeyDetailCoverage:      report.KeyDetailCoverage,
		ClosureScoreAvg:        report.ClosureScoreAvg,
		FinalAuditIssueCount:   report.FinalAuditIssueCounts.total(),
		FinalAuditPassed:       report.FinalAuditPassed,
		QualityGateStatus:      report.QualityGateStatus,
	}
	if report.AffectiveQuality != nil {
		signals.AffectiveScore = report.AffectiveQuality.OverallScore
		signals.ReaderRetentionRisk = report.AffectiveQuality.ReaderRetentionRisk
		signals.EmotionalPayoffRisk = report.AffectiveQuality.EmotionalPayoffRisk
	} else {
		signals.AffectiveScore = 100
		signals.ReaderRetentionRisk = "low"
		signals.EmotionalPayoffRisk = "low"
	}
	if report.RelationshipArc != nil {
		signals.RelationshipArcScore = report.RelationshipArc.OverallScore
		signals.RelationshipArcRisk = report.RelationshipArc.ArcRisk
	} else {
		signals.RelationshipArcScore = 100
		signals.RelationshipArcRisk = "low"
	}
	if report.StyleConsistency != nil {
		signals.StyleConsistencyScore = report.StyleConsistency.OverallScore
		signals.StyleConsistencyRisk = report.StyleConsistency.StyleRisk
	} else {
		signals.StyleConsistencyScore = 100
		signals.StyleConsistencyRisk = "low"
	}
	if report.MotifContinuity != nil {
		signals.MotifContinuityScore = report.MotifContinuity.OverallScore
		signals.MotifContinuityRisk = report.MotifContinuity.MotifRisk
	} else {
		signals.MotifContinuityScore = 100
		signals.MotifContinuityRisk = "low"
	}

	review := &ReleaseReadinessReview{
		Version:       releaseReadinessVersion,
		Deterministic: true,
		Signals:       signals,
	}
	review.ReadinessScore = releaseReadinessScore(signals)
	review.Stage = releaseReadinessStage(signals, review.ReadinessScore)
	review.TopRisks = releaseReadinessRisks(signals)
	review.RevisionPriorities = releaseRevisionPriorities(report, signals)
	review.RevisionRoundsEstimate = estimateRevisionRounds(signals, review.Stage)
	review.Summary = fmt.Sprintf("Release readiness: %s (%.1f/100), estimated revision rounds %d", review.Stage, review.ReadinessScore, review.RevisionRoundsEstimate)
	return review
}

func releaseReadinessScore(signals ReleaseReadinessSignals) float64 {
	lengthScore := math.Min(signals.TargetWordRatio, 1) * 100
	finalAuditScore := math.Max(0, 100-float64(signals.FinalAuditIssueCount)*5)
	affectiveScore := signals.AffectiveScore
	if affectiveScore == 0 {
		affectiveScore = 100
	}
	relationshipScore := signals.RelationshipArcScore
	if relationshipScore == 0 {
		relationshipScore = 100
	}
	styleScore := signals.StyleConsistencyScore
	if styleScore == 0 {
		styleScore = 100
	}
	motifScore := signals.MotifContinuityScore
	if motifScore == 0 {
		motifScore = 100
	}
	return round2(lengthScore*0.2 + signals.OverallScore*0.16 + signals.WeightedValidatorScore*0.12 + signals.ValidatorPassRate*100*0.08 + signals.ClosureScoreAvg*100*0.08 + finalAuditScore*0.1 + affectiveScore*0.07 + relationshipScore*0.07 + styleScore*0.06 + motifScore*0.06)
}

func releaseReadinessStage(signals ReleaseReadinessSignals, score float64) string {
	if signals.TargetWordRatio < 0.4 || signals.QualityGateStatus == "fail" {
		return "outline_draft"
	}
	if score < 70 || signals.TargetWordRatio < 0.7 || signals.ValidatorPassRate < 0.8 || signals.ClosureScoreAvg < 0.7 || signals.FinalAuditIssueCount > 5 || signals.ReaderRetentionRisk == "high" || signals.EmotionalPayoffRisk == "high" || signals.RelationshipArcRisk == "high" || signals.StyleConsistencyRisk == "high" || signals.MotifContinuityRisk == "high" {
		return "rough_draft"
	}
	if score < 82 || !signals.FinalAuditPassed || signals.FinalAuditIssueCount > 0 || signals.ReaderRetentionRisk == "medium" || signals.EmotionalPayoffRisk == "medium" || signals.RelationshipArcRisk == "medium" || signals.StyleConsistencyRisk == "medium" || signals.MotifContinuityRisk == "medium" {
		return "revision_ready"
	}
	if score < 92 || signals.TargetWordRatio < 0.95 || signals.KeyDetailCoverage < 0.98 {
		return "beta_reading_ready"
	}
	return "publishable"
}

func releaseReadinessRisks(signals ReleaseReadinessSignals) []ReleaseReadinessRisk {
	risks := make([]ReleaseReadinessRisk, 0)
	if signals.TargetWordRatio < 0.4 {
		risks = append(risks, ReleaseReadinessRisk{Severity: "critical", Category: "length", Message: fmt.Sprintf("正文总量只有 %.1f%%，仍处于压缩初稿/结构稿阶段。", signals.TargetWordRatio*100)})
	} else if signals.TargetWordRatio < 0.7 {
		risks = append(risks, ReleaseReadinessRisk{Severity: "high", Category: "length", Message: fmt.Sprintf("正文总量 %.1f%%，不足以判断发布级阅读体验。", signals.TargetWordRatio*100)})
	}
	if signals.ClosureScoreAvg < 0.7 {
		risks = append(risks, ReleaseReadinessRisk{Severity: "high", Category: "closure", Message: fmt.Sprintf("章节闭环平均 %.1f%%，需要先修复悬置关系和未推进线索。", signals.ClosureScoreAvg*100)})
	}
	if signals.ValidatorPassRate < 0.8 {
		risks = append(risks, ReleaseReadinessRisk{Severity: "medium", Category: "validators", Message: fmt.Sprintf("validator pass rate %.1f%%，结构/一致性问题仍偏多。", signals.ValidatorPassRate*100)})
	}
	if signals.FinalAuditIssueCount > 0 {
		risks = append(risks, ReleaseReadinessRisk{Severity: "high", Category: "final_audit", Message: fmt.Sprintf("final audit 仍有 %d 个 open issue。", signals.FinalAuditIssueCount)})
	}
	if signals.ReaderRetentionRisk != "" && signals.ReaderRetentionRisk != "low" {
		risks = append(risks, ReleaseReadinessRisk{Severity: riskSeverity(signals.ReaderRetentionRisk), Category: "reader_retention", Message: fmt.Sprintf("读者留存风险为 %s。", signals.ReaderRetentionRisk)})
	}
	if signals.EmotionalPayoffRisk != "" && signals.EmotionalPayoffRisk != "low" {
		risks = append(risks, ReleaseReadinessRisk{Severity: riskSeverity(signals.EmotionalPayoffRisk), Category: "emotional_payoff", Message: fmt.Sprintf("情绪回报风险为 %s。", signals.EmotionalPayoffRisk)})
	}
	if signals.RelationshipArcRisk != "" && signals.RelationshipArcRisk != "low" {
		risks = append(risks, ReleaseReadinessRisk{Severity: riskSeverity(signals.RelationshipArcRisk), Category: "relationship_arc", Message: fmt.Sprintf("主关系线风险为 %s。", signals.RelationshipArcRisk)})
	}
	if signals.StyleConsistencyRisk != "" && signals.StyleConsistencyRisk != "low" {
		risks = append(risks, ReleaseReadinessRisk{Severity: riskSeverity(signals.StyleConsistencyRisk), Category: "style_consistency", Message: fmt.Sprintf("文风一致性风险为 %s。", signals.StyleConsistencyRisk)})
	}
	if signals.MotifContinuityRisk != "" && signals.MotifContinuityRisk != "low" {
		risks = append(risks, ReleaseReadinessRisk{Severity: riskSeverity(signals.MotifContinuityRisk), Category: "motif_continuity", Message: fmt.Sprintf("主题与意象连续性风险为 %s。", signals.MotifContinuityRisk)})
	}
	sort.SliceStable(risks, func(i, j int) bool { return riskRank(risks[i].Severity) > riskRank(risks[j].Severity) })
	if len(risks) > 5 {
		return risks[:5]
	}
	return risks
}

func releaseRevisionPriorities(report NovelQualityReport, signals ReleaseReadinessSignals) []RevisionPriority {
	priorities := make([]RevisionPriority, 0)
	if signals.TargetWordRatio < 0.7 {
		priorities = append(priorities, RevisionPriority{Priority: "P0", Category: "length", Action: "先补足正文体量到规划字数 70% 以上，再评估发布级文风。"})
	}
	if signals.ClosureScoreAvg < 0.7 {
		priorities = append(priorities, RevisionPriority{Priority: "P0", Category: "closure", Action: "逐章修复 closure 为 0 或低于建议线的章节，优先补关系推进和线索闭环。"})
	}
	if signals.FinalAuditIssueCount > 0 {
		priorities = append(priorities, RevisionPriority{Priority: "P0", Category: "final_audit", Action: "清理 final audit open issues，尤其是 unresolved threads / foreshadowing / belief drift。"})
	}
	weak := append([]ChapterQualityReport(nil), report.Chapters...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].Score < weak[j].Score })
	for _, chapter := range firstNWeakChapters(weak, 3) {
		if chapter.Score >= 70 {
			continue
		}
		priorities = append(priorities, RevisionPriority{Priority: "P1", Category: "chapter_quality", Chapter: chapter.Chapter, Title: chapter.Title, Action: fmt.Sprintf("重修 ch%02d：补正文体量、KeyDetails 命中和 closure；当前 %.1f。", chapter.Chapter, chapter.Score)})
	}
	if report.AffectiveQuality != nil {
		for _, chapter := range weakestAffectiveChapters(report.AffectiveQuality.ChapterReports, 3) {
			if affectiveChapterScore(chapter) >= 65 {
				continue
			}
			priorities = append(priorities, RevisionPriority{Priority: "P1", Category: "affective_quality", Chapter: chapter.Chapter, Title: chapter.Title, Action: fmt.Sprintf("补强 ch%02d 目标情绪、关系张力和情绪回报；当前情感分 %.1f。", chapter.Chapter, affectiveChapterScore(chapter))})
		}
	}
	return priorities
}

func buildReleaseReadinessRecommendations(review *ReleaseReadinessReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0, len(review.RevisionPriorities)+1)
	if review.Stage == "outline_draft" || review.Stage == "rough_draft" {
		recommendations = append(recommendations, QualityRecommendation{Priority: "high", Category: "release_readiness", Message: fmt.Sprintf("Treat this draft as %s, not release-ready; estimated revision rounds: %d.", review.Stage, review.RevisionRoundsEstimate)})
	}
	for _, item := range review.RevisionPriorities {
		priority := "medium"
		if item.Priority == "P0" {
			priority = "high"
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: priority, Category: item.Category, Chapter: item.Chapter, Title: item.Title, Message: item.Action})
	}
	return recommendations
}

func estimateRevisionRounds(signals ReleaseReadinessSignals, stage string) int {
	rounds := 0
	switch stage {
	case "outline_draft":
		rounds = 4
	case "rough_draft":
		rounds = 3
	case "revision_ready":
		rounds = 2
	case "beta_reading_ready":
		rounds = 1
	case "publishable":
		rounds = 0
	}
	if signals.TargetWordRatio < 0.4 {
		rounds++
	}
	if signals.FinalAuditIssueCount > 10 {
		rounds++
	}
	if signals.ReaderRetentionRisk == "high" || signals.EmotionalPayoffRisk == "high" {
		rounds++
	}
	if rounds > 6 {
		return 6
	}
	return rounds
}

func riskSeverity(risk string) string {
	switch risk {
	case "high":
		return "high"
	case "medium":
		return "medium"
	default:
		return "low"
	}
}

func riskRank(severity string) int {
	switch severity {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}
