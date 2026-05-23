package noveldomain

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const relationshipArcReviewVersion = "relationship_arc_review_v0"

type RelationshipArcReview struct {
	Version         string                   `json:"version"`
	Deterministic   bool                     `json:"deterministic"`
	OverallScore    float64                  `json:"overall_score"`
	ArcRisk         string                   `json:"arc_risk"`
	PrimaryPair     string                   `json:"primary_pair"`
	ChapterReports  []RelationshipBeatReport `json:"chapter_reports"`
	StageCurve      []RelationshipStagePoint `json:"stage_curve"`
	TensionCurve    []ChapterScorePoint      `json:"tension_curve"`
	PayoffCurve     []ChapterScorePoint      `json:"payoff_curve"`
	WeakestChapters []RelationshipBeatReport `json:"weakest_chapters"`
	ArcBreaks       []RelationshipArcBreak   `json:"arc_breaks"`
	Summary         string                   `json:"summary"`
}

type RelationshipBeatReport struct {
	Chapter              int      `json:"chapter"`
	Title                string   `json:"title"`
	ExpectedStage        string   `json:"expected_stage"`
	DetectedStages       []string `json:"detected_stages"`
	StageAlignment       float64  `json:"stage_alignment"`
	IntimacyScore        float64  `json:"intimacy_score"`
	AvoidanceScore       float64  `json:"avoidance_score"`
	SeparationScore      float64  `json:"separation_score"`
	PayoffScore          float64  `json:"payoff_score"`
	RelationshipTension  float64  `json:"relationship_tension"`
	ProgressionScore     float64  `json:"progression_score"`
	RelationshipBeatRisk string   `json:"relationship_beat_risk"`
	Notes                []string `json:"notes"`
}

type RelationshipStagePoint struct {
	Chapter       int     `json:"chapter"`
	Title         string  `json:"title"`
	ExpectedStage string  `json:"expected_stage"`
	Alignment     float64 `json:"alignment"`
}

type RelationshipArcBreak struct {
	Chapter  int    `json:"chapter"`
	Title    string `json:"title"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

var relationshipStages = []string{"陌生", "注意", "靠近", "回避", "错过", "分离", "重逢", "承认", "回响"}

var intimacyMarkers = []string{"靠近", "陪", "牵", "抱", "看着", "留下", "等", "伞", "保温杯", "掌心", "并肩", "一起"}
var avoidanceMarkers = []string{"避开", "沉默", "没有说话", "没说", "忍住", "转身", "躲", "退缩", "不问", "不能说"}
var separationMarkers = []string{"错过", "缺席", "离开", "分开", "没走过去", "没走", "关窗", "回头", "距离", "五米", "四十米"}
var relationshipPayoffMarkers = []string{"终于", "明白", "承认", "问过", "牵住", "留下", "回响", "释然", "圆满", "呼出", "继续活着"}

func (p *Plugin) EvaluateRelationshipArcReview() *RelationshipArcReview {
	defs := p.qualityChapterDefs()
	reports := make([]RelationshipBeatReport, 0, len(p.chapters))
	for i, text := range p.chapters {
		chapterNum := i + 1
		var def ChapterDef
		if i < len(defs) {
			def = defs[i]
		} else {
			def = ChapterDef{Number: chapterNum, Title: fmt.Sprintf("第%d章", chapterNum)}
		}
		reports = append(reports, evaluateRelationshipBeat(def, text))
	}
	review := &RelationshipArcReview{
		Version:        relationshipArcReviewVersion,
		Deterministic:  true,
		PrimaryPair:    "宋晚—江辞",
		ChapterReports: reports,
	}
	review.StageCurve = buildRelationshipStageCurve(reports)
	review.TensionCurve = buildRelationshipReviewTensionCurve(reports)
	review.PayoffCurve = buildRelationshipPayoffCurve(reports)
	review.WeakestChapters = weakestRelationshipChapters(reports, 3)
	review.ArcBreaks = detectRelationshipArcBreaks(reports)
	review.OverallScore = relationshipOverallScore(reports, review.ArcBreaks)
	review.ArcRisk = relationshipArcRisk(review)
	review.Summary = fmt.Sprintf("Relationship arc: %.1f/100 for %s, risk %s", review.OverallScore, review.PrimaryPair, review.ArcRisk)
	return review
}

func evaluateRelationshipBeat(def ChapterDef, text string) RelationshipBeatReport {
	expected := expectedRelationshipStage(def)
	detected := detectRelationshipStages(def, text)
	runes := utf8.RuneCountInString(text)
	intimacy := round4(clamp01(float64(countWeightedHits(text, intimacyMarkers)) / scaledRuneBase(runes, 8)))
	avoidance := round4(clamp01(float64(countWeightedHits(text, avoidanceMarkers)) / scaledRuneBase(runes, 7)))
	separation := round4(clamp01(float64(countWeightedHits(text, separationMarkers)) / scaledRuneBase(runes, 5)))
	payoff := round4(clamp01(float64(countWeightedHits(text, relationshipPayoffMarkers)) / scaledRuneBase(runes, 5)))
	alignment := relationshipStageAlignment(expected, detected)
	report := RelationshipBeatReport{
		Chapter:             def.Number,
		Title:               def.Title,
		ExpectedStage:       expected,
		DetectedStages:      detected,
		StageAlignment:      alignment,
		IntimacyScore:       intimacy,
		AvoidanceScore:      avoidance,
		SeparationScore:     separation,
		PayoffScore:         payoff,
		RelationshipTension: round4(clamp01(intimacy*0.35 + avoidance*0.35 + separation*0.2 + payoff*0.1)),
	}
	report.ProgressionScore = relationshipProgressionScore(report)
	report.RelationshipBeatRisk = relationshipBeatRisk(report)
	report.Notes = relationshipBeatNotes(report)
	return report
}

func expectedRelationshipStage(def ChapterDef) string {
	seed := def.Title + " " + def.EmotionalTarget + " " + strings.Join(def.KeyDetails, " ")
	if strings.Contains(seed, "回响") || strings.Contains(seed, "归零") || strings.Contains(seed, "继续活着") {
		return "回响"
	}
	if strings.Contains(seed, "承认") || strings.Contains(seed, "问过") || strings.Contains(seed, "道德完成") {
		return "承认"
	}
	if strings.Contains(seed, "重逢") || strings.Contains(seed, "击穿") || strings.Contains(seed, "知道") {
		return "重逢"
	}
	if strings.Contains(seed, "离开") || strings.Contains(seed, "缺席") || strings.Contains(seed, "分岔") {
		return "分离"
	}
	if strings.Contains(seed, "错过") || strings.Contains(seed, "距离") || strings.Contains(seed, "没走") || strings.Contains(seed, "回头") {
		return "错过"
	}
	if strings.Contains(seed, "退缩") || strings.Contains(seed, "不能说") || strings.Contains(seed, "躲") || strings.Contains(seed, "没有说") {
		return "回避"
	}
	if strings.Contains(seed, "温暖") || strings.Contains(seed, "伞") || strings.Contains(seed, "等") || strings.Contains(seed, "陪") {
		return "靠近"
	}
	if strings.Contains(seed, "看") || strings.Contains(seed, "认识") || strings.Contains(seed, "第一次") {
		return "注意"
	}
	if def.Number <= 1 {
		return "陌生"
	}
	if def.Number <= 4 {
		return "靠近"
	}
	if def.Number <= 8 {
		return "回避"
	}
	if def.Number <= 12 {
		return "错过"
	}
	if def.Number <= 18 {
		return "分离"
	}
	if def.Number <= 22 {
		return "重逢"
	}
	if def.Number <= 24 {
		return "承认"
	}
	return "回响"
}

func detectRelationshipStages(def ChapterDef, text string) []string {
	seed := def.Title + " " + def.EmotionalTarget + " " + strings.Join(def.KeyDetails, " ") + " " + text
	stageHits := map[string]int{
		"陌生": countAny(seed, []string{"陌生", "不认识", "冷", "日常"}),
		"注意": countAny(seed, []string{"看", "看着", "第一次", "认识", "发现"}),
		"靠近": countAny(seed, intimacyMarkers),
		"回避": countAny(seed, avoidanceMarkers),
		"错过": countAny(seed, []string{"错过", "没走", "回头", "距离", "五米", "四十米"}),
		"分离": countAny(seed, []string{"离开", "缺席", "分开", "散", "分岔"}),
		"重逢": countAny(seed, []string{"重逢", "击穿", "才知道", "知道", "回来"}),
		"承认": countAny(seed, []string{"承认", "问过", " confession", "道德完成"}),
		"回响": countAny(seed, []string{"回响", "归零", "呼出", "继续活着", "释然", "圆满"}),
	}
	type stageHit struct {
		stage string
		hits  int
	}
	items := make([]stageHit, 0, len(stageHits))
	for _, stage := range relationshipStages {
		if stageHits[stage] > 0 {
			items = append(items, stageHit{stage: stage, hits: stageHits[stage]})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].hits == items[j].hits {
			return relationshipStageIndex(items[i].stage) < relationshipStageIndex(items[j].stage)
		}
		return items[i].hits > items[j].hits
	})
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.stage)
	}
	return out
}

func relationshipStageAlignment(expected string, detected []string) float64 {
	if expected == "" {
		return 1
	}
	expectedIndex := relationshipStageIndex(expected)
	best := 0.0
	for _, stage := range detected {
		delta := absInt(relationshipStageIndex(stage) - expectedIndex)
		score := 1 - float64(delta)*0.25
		if score > best {
			best = score
		}
	}
	return round4(clamp01(best))
}

func relationshipProgressionScore(report RelationshipBeatReport) float64 {
	stageWeight := report.StageAlignment * 0.35
	tensionWeight := report.RelationshipTension * 0.25
	payoffWeight := report.PayoffScore * 0.2
	balanceWeight := 0.0
	switch report.ExpectedStage {
	case "靠近", "重逢", "承认", "回响":
		balanceWeight = report.IntimacyScore * 0.2
	case "回避":
		balanceWeight = report.AvoidanceScore * 0.2
	case "错过", "分离":
		balanceWeight = report.SeparationScore * 0.2
	default:
		balanceWeight = (report.IntimacyScore + report.AvoidanceScore) * 0.1
	}
	return round4(clamp01(stageWeight + tensionWeight + payoffWeight + balanceWeight))
}

func relationshipBeatRisk(report RelationshipBeatReport) string {
	if report.ProgressionScore < 0.35 || report.StageAlignment < 0.25 {
		return "high"
	}
	if report.ProgressionScore < 0.6 || report.StageAlignment < 0.5 {
		return "medium"
	}
	return "low"
}

func relationshipBeatNotes(report RelationshipBeatReport) []string {
	notes := make([]string, 0)
	if report.StageAlignment < 0.5 {
		notes = append(notes, "关系阶段命中不足，章节承担的关系功能不够清晰")
	}
	if report.RelationshipTension < 0.15 {
		notes = append(notes, "关系张力偏低，缺少靠近、回避、沉默、等待或错过动作")
	}
	if (report.ExpectedStage == "承认" || report.ExpectedStage == "回响") && report.PayoffScore < 0.25 {
		notes = append(notes, "后段关系回报偏弱，承认/明白/释然/动作兑现不足")
	}
	if (report.ExpectedStage == "错过" || report.ExpectedStage == "分离") && report.SeparationScore < 0.2 {
		notes = append(notes, "错过或分离阶段的距离感不够显性")
	}
	if len(notes) == 0 {
		notes = append(notes, "关系阶段、张力和回报信号基本匹配")
	}
	return notes
}

func buildRelationshipStageCurve(reports []RelationshipBeatReport) []RelationshipStagePoint {
	curve := make([]RelationshipStagePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, RelationshipStagePoint{Chapter: report.Chapter, Title: report.Title, ExpectedStage: report.ExpectedStage, Alignment: report.StageAlignment})
	}
	return curve
}

func buildRelationshipReviewTensionCurve(reports []RelationshipBeatReport) []ChapterScorePoint {
	curve := make([]ChapterScorePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, ChapterScorePoint{Chapter: report.Chapter, Title: report.Title, Score: round2(report.RelationshipTension * 100)})
	}
	return curve
}

func buildRelationshipPayoffCurve(reports []RelationshipBeatReport) []ChapterScorePoint {
	curve := make([]ChapterScorePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, ChapterScorePoint{Chapter: report.Chapter, Title: report.Title, Score: round2(report.PayoffScore * 100)})
	}
	return curve
}

func weakestRelationshipChapters(reports []RelationshipBeatReport, n int) []RelationshipBeatReport {
	weak := append([]RelationshipBeatReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].ProgressionScore < weak[j].ProgressionScore })
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func detectRelationshipArcBreaks(reports []RelationshipBeatReport) []RelationshipArcBreak {
	breaks := make([]RelationshipArcBreak, 0)
	for _, report := range reports {
		if report.RelationshipBeatRisk == "high" {
			breaks = append(breaks, RelationshipArcBreak{Chapter: report.Chapter, Title: report.Title, Category: "stage_alignment", Message: fmt.Sprintf("ch%02d 关系阶段 %s 命中不足。", report.Chapter, report.ExpectedStage)})
		}
		if (report.ExpectedStage == "承认" || report.ExpectedStage == "回响") && report.PayoffScore < 0.25 {
			breaks = append(breaks, RelationshipArcBreak{Chapter: report.Chapter, Title: report.Title, Category: "payoff", Message: fmt.Sprintf("ch%02d 后段关系回报不足。", report.Chapter)})
		}
	}
	return breaks
}

func relationshipOverallScore(reports []RelationshipBeatReport, breaks []RelationshipArcBreak) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += report.ProgressionScore * 100
	}
	penalty := float64(len(breaks)) * 2
	return round2(maxFloat(0, total/float64(len(reports))-penalty))
}

func relationshipArcRisk(review *RelationshipArcReview) string {
	if review == nil {
		return "low"
	}
	high := 0
	for _, report := range review.ChapterReports {
		if report.RelationshipBeatRisk == "high" {
			high++
		}
	}
	if review.OverallScore < 45 || high >= 3 {
		return "high"
	}
	if review.OverallScore < 65 || high > 0 || len(review.ArcBreaks) > 0 {
		return "medium"
	}
	return "low"
}

func buildRelationshipRecommendations(review *RelationshipArcReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	if review.ArcRisk != "low" {
		recommendations = append(recommendations, QualityRecommendation{Priority: "high", Category: "relationship_arc", Message: fmt.Sprintf("Repair primary relationship arc %s; current score %.1f and risk %s.", review.PrimaryPair, review.OverallScore, review.ArcRisk)})
	}
	for _, chapter := range review.WeakestChapters {
		if chapter.ProgressionScore >= 0.6 {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "relationship_beat", Chapter: chapter.Chapter, Title: chapter.Title, Message: fmt.Sprintf("Revise ch%02d relationship beat: expected %s, alignment %.1f%%, tension %.1f%%, payoff %.1f%%.", chapter.Chapter, chapter.ExpectedStage, chapter.StageAlignment*100, chapter.RelationshipTension*100, chapter.PayoffScore*100)})
	}
	return recommendations
}

func countAny(text string, markers []string) int {
	total := 0
	for _, marker := range markers {
		total += strings.Count(text, marker)
	}
	return total
}

func relationshipStageIndex(stage string) int {
	for i, item := range relationshipStages {
		if item == stage {
			return i
		}
	}
	return 0
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
