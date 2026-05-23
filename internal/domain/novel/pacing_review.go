package noveldomain

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const pacingReviewVersion = "pacing_review_v0"

type PacingReview struct {
	Version               string                `json:"version"`
	Deterministic         bool                  `json:"deterministic"`
	OverallScore          float64               `json:"overall_score"`
	PacingScore           float64               `json:"pacing_score"`
	PacingRisk            string                `json:"pacing_risk"`
	ChapterReports        []ChapterPacingReport `json:"chapter_reports"`
	EventDensityCurve     []ChapterScorePoint   `json:"event_density_curve"`
	EmotionalDensityCurve []ChapterScorePoint   `json:"emotional_density_curve"`
	DialogueRatioCurve    []ChapterScorePoint   `json:"dialogue_ratio_curve"`
	LowMomentumStreaks    []PacingStreak        `json:"low_momentum_streaks"`
	WeakestChapters       []ChapterPacingReport `json:"weakest_chapters"`
	Summary               string                `json:"summary"`
}

type ChapterPacingReport struct {
	Chapter          int      `json:"chapter"`
	Title            string   `json:"title"`
	ExpectedTempo    string   `json:"expected_tempo"`
	EventDensity     float64  `json:"event_density"`
	EmotionalDensity float64  `json:"emotional_density"`
	DialogueRatio    float64  `json:"dialogue_ratio"`
	SummaryTone      float64  `json:"summary_tone"`
	RepetitionRisk   float64  `json:"repetition_risk"`
	MomentumScore    float64  `json:"momentum_score"`
	PacingRisk       string   `json:"pacing_risk"`
	Notes            []string `json:"notes"`
}

type PacingStreak struct {
	StartChapter int     `json:"start_chapter"`
	EndChapter   int     `json:"end_chapter"`
	Length       int     `json:"length"`
	AverageScore float64 `json:"average_score"`
}

var pacingEmotionalMarkers = []string{"心口", "疼", "苦", "压抑", "难过", "心疼", "沉默", "眼泪", "哭", "笑", "释然", "明白", "承认", "终于"}
var pacingHighTempoMarkers = []string{"跑", "追", "转身", "离开", "冲", "急", "喘", "争", "推开", "赶到", "打断", "崩"}
var pacingLowTempoMarkers = []string{"等", "停", "沉默", "看着", "坐", "慢", "夜", "雨", "冬天", "发呆"}

func (p *Plugin) EvaluatePacingReview(chapters []ChapterQualityReport) *PacingReview {
	defs := p.qualityChapterDefs()
	reports := make([]ChapterPacingReport, 0, len(p.chapters))
	for i, text := range p.chapters {
		chapterNum := i + 1
		def := ChapterDef{Number: chapterNum, Title: fmt.Sprintf("第%d章", chapterNum)}
		if i < len(defs) {
			def = defs[i]
		}
		var quality ChapterQualityReport
		if i < len(chapters) {
			quality = chapters[i]
		}
		reports = append(reports, evaluateChapterPacing(def, text, quality, len(p.chapters)))
	}
	review := &PacingReview{
		Version:        pacingReviewVersion,
		Deterministic:  true,
		ChapterReports: reports,
	}
	review.EventDensityCurve = buildPacingCurve(reports, func(report ChapterPacingReport) float64 { return report.EventDensity * 100 })
	review.EmotionalDensityCurve = buildPacingCurve(reports, func(report ChapterPacingReport) float64 { return report.EmotionalDensity * 100 })
	review.DialogueRatioCurve = buildPacingCurve(reports, func(report ChapterPacingReport) float64 { return report.DialogueRatio * 100 })
	review.LowMomentumStreaks = lowMomentumStreaks(reports)
	review.WeakestChapters = weakestPacingChapters(reports, 5)
	review.OverallScore = pacingOverallScore(reports, review.LowMomentumStreaks)
	review.PacingScore = review.OverallScore
	review.PacingRisk = pacingReviewRisk(review)
	review.Summary = fmt.Sprintf("Pacing review: %.1f/100, risk %s, low momentum streaks %d", review.OverallScore, review.PacingRisk, len(review.LowMomentumStreaks))
	return review
}

func evaluateChapterPacing(def ChapterDef, text string, quality ChapterQualityReport, total int) ChapterPacingReport {
	seed := def.Title + " " + def.EmotionalTarget + " " + def.BeatType + " " + strings.Join(def.KeyDetails, " ") + " " + text
	runes := utf8.RuneCountInString(text)
	tempo := expectedChapterTempo(def, total)
	eventDensity := round4(clamp01(float64(countWeightedHits(seed, actionMarkers)+countAny(seed, pacingHighTempoMarkers)) / scaledRuneBase(runes, 10)))
	emotionalDensity := round4(clamp01(float64(countWeightedHits(seed, pacingEmotionalMarkers)) / scaledRuneBase(runes, 8)))
	dialogue := dialogueRatio(text)
	summaryTone := round4(clamp01(float64(countWeightedHits(seed, summaryToneMarkers)) / scaledRuneBase(runes, 4)))
	repetition := repetitionRisk(text)
	if quality.TargetWordRatio > 0 && quality.TargetWordRatio < 0.35 {
		eventDensity = round4(eventDensity * 0.8)
		emotionalDensity = round4(emotionalDensity * 0.8)
	}
	report := ChapterPacingReport{
		Chapter:          def.Number,
		Title:            def.Title,
		ExpectedTempo:    tempo,
		EventDensity:     eventDensity,
		EmotionalDensity: emotionalDensity,
		DialogueRatio:    dialogue,
		SummaryTone:      summaryTone,
		RepetitionRisk:   repetition,
	}
	report.MomentumScore = chapterMomentumScore(report)
	report.PacingRisk = chapterPacingRisk(report)
	report.Notes = chapterPacingNotes(report)
	return report
}

func expectedChapterTempo(def ChapterDef, total int) string {
	if total <= 0 {
		return "medium"
	}
	if countAny(def.BeatType+" "+def.EmotionalTarget, []string{"climax", "confession", "reveal", "midpoint", "转折", "高潮", "揭示", "承认"}) > 0 {
		return "high"
	}
	if countAny(def.BeatType+" "+def.EmotionalTarget, []string{"resolution", "closure", "回响", "释然", "收束"}) > 0 {
		return "slow_burn"
	}
	ratio := float64(def.Number) / float64(total)
	if ratio > 0.75 && ratio < 0.95 {
		return "high"
	}
	if ratio < 0.2 || ratio > 0.95 {
		return "slow_burn"
	}
	return "medium"
}

func chapterMomentumScore(report ChapterPacingReport) float64 {
	tempoScore := 0.0
	switch report.ExpectedTempo {
	case "high":
		tempoScore = report.EventDensity*0.45 + report.EmotionalDensity*0.3 + clamp01(report.DialogueRatio*2)*0.15 + (1-report.SummaryTone)*0.1
	case "slow_burn":
		tempoScore = report.EmotionalDensity*0.4 + clamp01(report.EventDensity*1.2)*0.25 + (1-report.RepetitionRisk)*0.2 + (1-report.SummaryTone)*0.15
	default:
		tempoScore = report.EventDensity*0.35 + report.EmotionalDensity*0.3 + clamp01(report.DialogueRatio*1.5)*0.15 + (1-report.SummaryTone)*0.1 + (1-report.RepetitionRisk)*0.1
	}
	return round2(clamp01(tempoScore) * 100)
}

func chapterPacingRisk(report ChapterPacingReport) string {
	if report.MomentumScore < 30 || report.SummaryTone > 0.75 || report.RepetitionRisk > 0.8 {
		return "high"
	}
	if report.MomentumScore < 55 || report.SummaryTone > 0.5 || report.RepetitionRisk > 0.55 {
		return "medium"
	}
	return "low"
}

func chapterPacingNotes(report ChapterPacingReport) []string {
	notes := make([]string, 0)
	if report.EventDensity < 0.2 {
		notes = append(notes, "事件推进密度偏低")
	}
	if report.EmotionalDensity < 0.2 {
		notes = append(notes, "情绪密度偏低，慢热段可能缺少内在推进")
	}
	if report.SummaryTone > 0.5 {
		notes = append(notes, "概述/说明语气偏高，可能削弱场景推进")
	}
	if report.RepetitionRisk > 0.55 {
		notes = append(notes, "重复风险偏高，节奏可能原地打转")
	}
	if len(notes) == 0 {
		notes = append(notes, "事件、情绪和叙述节奏基本匹配")
	}
	return notes
}

func buildPacingCurve(reports []ChapterPacingReport, value func(ChapterPacingReport) float64) []ChapterScorePoint {
	curve := make([]ChapterScorePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, ChapterScorePoint{Chapter: report.Chapter, Title: report.Title, Score: round2(value(report))})
	}
	return curve
}

func lowMomentumStreaks(reports []ChapterPacingReport) []PacingStreak {
	streaks := make([]PacingStreak, 0)
	start := -1
	var total float64
	for i, report := range reports {
		if report.MomentumScore < 45 {
			if start == -1 {
				start = i
				total = 0
			}
			total += report.MomentumScore
			continue
		}
		if start != -1 && i-start >= 2 {
			streaks = append(streaks, PacingStreak{StartChapter: reports[start].Chapter, EndChapter: reports[i-1].Chapter, Length: i - start, AverageScore: round2(total / float64(i-start))})
		}
		start = -1
	}
	if start != -1 && len(reports)-start >= 2 {
		streaks = append(streaks, PacingStreak{StartChapter: reports[start].Chapter, EndChapter: reports[len(reports)-1].Chapter, Length: len(reports) - start, AverageScore: round2(total / float64(len(reports)-start))})
	}
	return streaks
}

func weakestPacingChapters(reports []ChapterPacingReport, n int) []ChapterPacingReport {
	weak := append([]ChapterPacingReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool {
		if weak[i].MomentumScore == weak[j].MomentumScore {
			return weak[i].Chapter < weak[j].Chapter
		}
		return weak[i].MomentumScore < weak[j].MomentumScore
	})
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func pacingOverallScore(reports []ChapterPacingReport, streaks []PacingStreak) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += report.MomentumScore
	}
	penalty := float64(len(streaks)) * 5
	return round2(clamp01((total/float64(len(reports))-penalty)/100) * 100)
}

func pacingReviewRisk(review *PacingReview) string {
	if review.OverallScore < 45 || len(review.LowMomentumStreaks) >= 2 {
		return "high"
	}
	if review.OverallScore < 65 || len(review.LowMomentumStreaks) > 0 {
		return "medium"
	}
	return "low"
}

func buildPacingRecommendations(review *PacingReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	for _, streak := range review.LowMomentumStreaks {
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "pacing_streak", Chapter: streak.StartChapter, Message: fmt.Sprintf("Repair low momentum streak ch%02d-ch%02d; average momentum %.1f.", streak.StartChapter, streak.EndChapter, streak.AverageScore)})
	}
	for _, chapter := range review.WeakestChapters {
		if chapter.PacingRisk == "low" {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(chapter.PacingRisk), Category: "pacing", Chapter: chapter.Chapter, Title: chapter.Title, Message: fmt.Sprintf("Strengthen pacing in ch%02d: momentum %.1f, event %.1f%%, emotion %.1f%%, summary %.1f%%.", chapter.Chapter, chapter.MomentumScore, chapter.EventDensity*100, chapter.EmotionalDensity*100, chapter.SummaryTone*100)})
	}
	return recommendations
}
