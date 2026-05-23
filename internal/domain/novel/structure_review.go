package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const structuralReviewVersion = "structural_review_v0"

type StructuralReview struct {
	Version            string                   `json:"version"`
	Deterministic      bool                     `json:"deterministic"`
	OverallScore       float64                  `json:"overall_score"`
	StructureScore     float64                  `json:"structure_score"`
	StructuralRisk     string                   `json:"structural_risk"`
	MiddleSagRisk      string                   `json:"middle_sag_risk"`
	ClimaxStrength     float64                  `json:"climax_strength"`
	EndingClosureScore float64                  `json:"ending_closure_score"`
	ChapterReports     []ChapterStructureReport `json:"chapter_reports"`
	ActCurve           []StructuralActPoint     `json:"act_curve"`
	StageCurve         []StructuralStagePoint   `json:"structure_stage_curve"`
	WeakestChapters    []ChapterStructureReport `json:"weakest_chapters"`
	Summary            string                   `json:"summary"`
}

type ChapterStructureReport struct {
	Chapter             int      `json:"chapter"`
	Title               string   `json:"title"`
	Act                 string   `json:"act"`
	Stage               string   `json:"stage"`
	Function            string   `json:"function"`
	BeatCoverage        float64  `json:"beat_coverage"`
	GoalAlignment       float64  `json:"goal_alignment"`
	SectionBalance      float64  `json:"section_balance"`
	MiddleSagSignal     float64  `json:"middle_sag_signal"`
	ClimaxSignal        float64  `json:"climax_signal"`
	EndingClosureSignal float64  `json:"ending_closure_signal"`
	StructureScore      float64  `json:"structure_score"`
	StructuralRisk      string   `json:"structural_risk"`
	Notes               []string `json:"notes"`
}

type StructuralActPoint struct {
	Act   string  `json:"act"`
	Score float64 `json:"score"`
	Count int     `json:"count"`
}

type StructuralStagePoint struct {
	Chapter int     `json:"chapter"`
	Title   string  `json:"title"`
	Act     string  `json:"act"`
	Stage   string  `json:"stage"`
	Score   float64 `json:"score"`
}

var structuralBeatMarkers = []string{"转", "发现", "决定", "选择", "知道", "明白", "承认", "离开", "重逢", "回响", "错过", "留下", "问过", "终于"}
var structuralGoalMarkers = []string{"推动", "揭示", "完成", "进入", "改变", "关系", "线索", "闭环", "回报", "选择"}
var structuralClimaxMarkers = []string{"终于", "知道", "承认", "问过", "击穿", "重逢", "离开", "选择", "回响", "归零"}
var structuralClosureMarkers = []string{"回响", "归零", "继续活着", "释然", "圆满", "明白", "承认", "终于", "不疼", "呼出"}

func (p *Plugin) EvaluateStructuralReview(chapters []ChapterQualityReport) *StructuralReview {
	defs := p.qualityChapterDefs()
	reports := make([]ChapterStructureReport, 0, len(p.chapters))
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
		reports = append(reports, evaluateChapterStructure(def, text, quality, len(p.chapters)))
	}
	review := &StructuralReview{
		Version:        structuralReviewVersion,
		Deterministic:  true,
		ChapterReports: reports,
	}
	review.ActCurve = buildStructuralActCurve(reports)
	review.StageCurve = buildStructuralStageCurve(reports)
	review.WeakestChapters = weakestStructuralChapters(reports, 3)
	review.ClimaxStrength = structuralClimaxStrength(reports)
	review.EndingClosureScore = structuralEndingClosureScore(reports)
	review.MiddleSagRisk = structuralMiddleSagRisk(reports)
	review.OverallScore = structuralOverallScore(reports, review.MiddleSagRisk)
	review.StructureScore = review.OverallScore
	review.StructuralRisk = structuralReviewRisk(review)
	review.Summary = fmt.Sprintf("Structural review: %.1f/100, middle sag %s, climax %.1f, ending %.1f", review.OverallScore, review.MiddleSagRisk, review.ClimaxStrength, review.EndingClosureScore)
	return review
}

func evaluateChapterStructure(def ChapterDef, text string, quality ChapterQualityReport, totalChapters int) ChapterStructureReport {
	seed := def.Title + " " + def.EmotionalTarget + " " + def.BeatType + " " + def.MonoNoAware + " " + strings.Join(def.KeyDetails, " ") + " " + text
	act, stage := structuralActAndStage(def.Number, totalChapters)
	beatCoverage := structuralBeatCoverage(def, seed)
	goalAlignment := structuralGoalAlignment(def, seed)
	sectionBalance := structuralSectionBalance(text, quality.TargetWordRatio)
	middleSag := 0.0
	if act == "act_2" && stage != "midpoint" {
		middleSag = round4(clamp01(1 - (beatCoverage*0.45 + goalAlignment*0.35 + sectionBalance*0.2)))
	}
	climax := structuralClimaxSignal(def, seed, totalChapters)
	ending := structuralEndingClosureSignal(def, seed, quality, totalChapters)
	report := ChapterStructureReport{
		Chapter:             def.Number,
		Title:               def.Title,
		Act:                 act,
		Stage:               stage,
		Function:            structuralChapterFunction(def, stage),
		BeatCoverage:        beatCoverage,
		GoalAlignment:       goalAlignment,
		SectionBalance:      sectionBalance,
		MiddleSagSignal:     middleSag,
		ClimaxSignal:        climax,
		EndingClosureSignal: ending,
	}
	report.StructureScore = structuralChapterScore(report)
	report.StructuralRisk = structuralChapterRisk(report)
	report.Notes = structuralChapterNotes(report)
	return report
}

func structuralActAndStage(chapter, total int) (string, string) {
	if total <= 0 {
		return "act_1", "setup"
	}
	ratio := float64(chapter) / float64(total)
	switch {
	case ratio <= 0.2:
		return "act_1", "setup"
	case ratio <= 0.45:
		return "act_2", "rising"
	case ratio <= 0.6:
		return "act_2", "midpoint"
	case ratio <= 0.78:
		return "act_2", "fallout"
	case ratio <= 0.92:
		return "act_3", "climax"
	default:
		return "act_3", "resolution"
	}
}

func structuralBeatCoverage(def ChapterDef, seed string) float64 {
	beats := 0
	if def.BeatType != "" {
		beats++
	}
	if def.EmotionalTarget != "" && countAny(seed, structuralBeatMarkers) > 0 {
		beats++
	}
	if len(def.PlotThreads) > 0 {
		beats++
	}
	if len(def.Foreshadowing) > 0 || countAny(seed, []string{"伏笔", "重现", "回响", "揭示"}) > 0 {
		beats++
	}
	if len(def.KeyDetails) > 0 && countCoveredDetails(seed, def.KeyDetails) > 0 {
		beats++
	}
	return round4(clamp01(float64(beats) / 5))
}

func structuralGoalAlignment(def ChapterDef, seed string) float64 {
	expected := 1
	matched := 0
	if def.EmotionalTarget != "" {
		expected++
		if countAny(seed, strings.Fields(def.EmotionalTarget)) > 0 || countAny(seed, structuralGoalMarkers) > 0 {
			matched++
		}
	}
	if len(def.KeyDetails) > 0 {
		expected++
		matched += countCoveredDetails(seed, def.KeyDetails)
		if matched > expected {
			matched = expected
		}
	}
	if len(def.Characters) > 0 {
		expected++
		for _, character := range def.Characters {
			if strings.Contains(seed, character.Name) {
				matched++
				break
			}
		}
	}
	if def.BeatType != "" {
		expected++
		if countAny(seed, structuralBeatMarkers) > 0 || strings.Contains(seed, def.BeatType) {
			matched++
		}
	}
	return round4(clamp01(float64(matched) / float64(expected)))
}

func structuralSectionBalance(text string, wordRatio float64) float64 {
	if text == "" {
		return 0
	}
	sentences := sentenceCount(text)
	if sentences == 0 {
		return 0.35
	}
	lengthScore := clamp01(wordRatio)
	if wordRatio == 0 {
		lengthScore = clamp01(float64(sentences) / 12)
	}
	sceneScore := clamp01(float64(sentences) / 20)
	return round4(clamp01(lengthScore*0.55 + sceneScore*0.45))
}

func structuralClimaxSignal(def ChapterDef, seed string, total int) float64 {
	if total == 0 || def.Number < int(float64(total)*0.75) {
		return 0
	}
	return round4(clamp01(float64(countAny(seed, structuralClimaxMarkers)) / 5))
}

func structuralEndingClosureSignal(def ChapterDef, seed string, quality ChapterQualityReport, total int) float64 {
	if total == 0 || def.Number < int(float64(total)*0.85) {
		return 0
	}
	markerScore := clamp01(float64(countAny(seed, structuralClosureMarkers)) / 5)
	return round4(clamp01(markerScore*0.55 + quality.ClosureScore*0.45))
}

func structuralChapterFunction(def ChapterDef, stage string) string {
	if def.BeatType != "" {
		return def.BeatType
	}
	if len(def.Foreshadowing) > 0 && stage == "setup" {
		return "setup_foreshadowing"
	}
	if len(def.PlotThreads) > 0 {
		for _, thread := range def.PlotThreads {
			if thread.Status == "resolved" {
				return "thread_resolution"
			}
			if thread.Status == "introduced" {
				return "thread_setup"
			}
		}
	}
	return stage
}

func structuralChapterScore(report ChapterStructureReport) float64 {
	stageBonus := 0.0
	if report.Stage == "climax" {
		stageBonus = report.ClimaxSignal * 10
	}
	if report.Stage == "resolution" {
		stageBonus = report.EndingClosureSignal * 10
	}
	penalty := report.MiddleSagSignal * 15
	return round2(clamp01((report.BeatCoverage*35+report.GoalAlignment*30+report.SectionBalance*25+stageBonus-penalty)/100) * 100)
}

func structuralChapterRisk(report ChapterStructureReport) string {
	if report.StructureScore < 45 || report.MiddleSagSignal > 0.65 {
		return "high"
	}
	if report.StructureScore < 65 || report.BeatCoverage < 0.45 || report.GoalAlignment < 0.45 || report.SectionBalance < 0.35 {
		return "medium"
	}
	return "low"
}

func structuralChapterNotes(report ChapterStructureReport) []string {
	notes := make([]string, 0)
	if report.BeatCoverage < 0.45 {
		notes = append(notes, "章节结构功能信号偏弱，需要明确本章承担的铺垫、推进或回收任务")
	}
	if report.GoalAlignment < 0.45 {
		notes = append(notes, "章节目标与正文/细节命中不足，建议补足关键选择或情绪目标")
	}
	if report.SectionBalance < 0.35 {
		notes = append(notes, "章节场景展开不足，存在大纲化或压缩叙述风险")
	}
	if report.MiddleSagSignal > 0.45 {
		notes = append(notes, "中段推进信号偏弱，可能形成 middle sag")
	}
	if report.Stage == "climax" && report.ClimaxSignal < 0.35 {
		notes = append(notes, "高潮段强度不足，建议补关键揭示、选择或不可逆行动")
	}
	if report.Stage == "resolution" && report.EndingClosureSignal < 0.55 {
		notes = append(notes, "结尾闭环信号不足，建议补情绪回报和关系/伏笔回收")
	}
	if len(notes) == 0 {
		notes = append(notes, "章节结构功能、目标命中与阶段位置基本匹配")
	}
	return notes
}

func buildStructuralActCurve(reports []ChapterStructureReport) []StructuralActPoint {
	totals := map[string]float64{}
	counts := map[string]int{}
	order := []string{"act_1", "act_2", "act_3"}
	for _, report := range reports {
		totals[report.Act] += report.StructureScore
		counts[report.Act]++
	}
	points := make([]StructuralActPoint, 0, len(order))
	for _, act := range order {
		if counts[act] == 0 {
			continue
		}
		points = append(points, StructuralActPoint{Act: act, Score: round2(totals[act] / float64(counts[act])), Count: counts[act]})
	}
	return points
}

func buildStructuralStageCurve(reports []ChapterStructureReport) []StructuralStagePoint {
	points := make([]StructuralStagePoint, 0, len(reports))
	for _, report := range reports {
		points = append(points, StructuralStagePoint{Chapter: report.Chapter, Title: report.Title, Act: report.Act, Stage: report.Stage, Score: report.StructureScore})
	}
	return points
}

func weakestStructuralChapters(reports []ChapterStructureReport, n int) []ChapterStructureReport {
	weak := append([]ChapterStructureReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool {
		if weak[i].StructureScore == weak[j].StructureScore {
			return weak[i].Chapter < weak[j].Chapter
		}
		return weak[i].StructureScore < weak[j].StructureScore
	})
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func structuralClimaxStrength(reports []ChapterStructureReport) float64 {
	var total float64
	count := 0
	for _, report := range reports {
		if report.Stage == "climax" {
			total += report.ClimaxSignal
			count++
		}
	}
	if count == 0 {
		return 100
	}
	return round2(total / float64(count) * 100)
}

func structuralEndingClosureScore(reports []ChapterStructureReport) float64 {
	var total float64
	count := 0
	for _, report := range reports {
		if report.Stage == "resolution" {
			total += report.EndingClosureSignal
			count++
		}
	}
	if count == 0 {
		return 100
	}
	return round2(total / float64(count) * 100)
}

func structuralMiddleSagRisk(reports []ChapterStructureReport) string {
	worst := 0.0
	streak := 0
	maxStreak := 0
	for _, report := range reports {
		if report.MiddleSagSignal > worst {
			worst = report.MiddleSagSignal
		}
		if report.Act == "act_2" && report.StructureScore < 60 {
			streak++
			if streak > maxStreak {
				maxStreak = streak
			}
		} else {
			streak = 0
		}
	}
	if worst > 0.65 || maxStreak >= 3 {
		return "high"
	}
	if worst > 0.4 || maxStreak >= 2 {
		return "medium"
	}
	return "low"
}

func structuralOverallScore(reports []ChapterStructureReport, middleSagRisk string) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += report.StructureScore
	}
	penalty := 0.0
	if middleSagRisk == "high" {
		penalty = 8
	} else if middleSagRisk == "medium" {
		penalty = 4
	}
	return round2(clamp01((total/float64(len(reports))-penalty)/100) * 100)
}

func structuralReviewRisk(review *StructuralReview) string {
	if review.OverallScore < 50 || review.MiddleSagRisk == "high" || review.ClimaxStrength < 35 || review.EndingClosureScore < 35 {
		return "high"
	}
	if review.OverallScore < 70 || review.MiddleSagRisk == "medium" || review.ClimaxStrength < 55 || review.EndingClosureScore < 55 {
		return "medium"
	}
	return "low"
}

func buildStructuralRecommendations(review *StructuralReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	if review.MiddleSagRisk != "low" {
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(review.MiddleSagRisk), Category: "structure", Message: fmt.Sprintf("Middle sag risk is %s; strengthen act-2 irreversible choices and causal turns.", review.MiddleSagRisk)})
	}
	if review.ClimaxStrength < 55 {
		recommendations = append(recommendations, QualityRecommendation{Priority: "high", Category: "structure", Message: fmt.Sprintf("Climax strength is %.1f; add decisive reveal/choice/payoff beats before judging release readiness.", review.ClimaxStrength)})
	}
	if review.EndingClosureScore < 55 {
		recommendations = append(recommendations, QualityRecommendation{Priority: "high", Category: "structure", Message: fmt.Sprintf("Ending closure score is %.1f; reinforce final emotional and causal closure.", review.EndingClosureScore)})
	}
	for _, chapter := range review.WeakestChapters {
		if chapter.StructuralRisk == "low" {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: riskPriority(chapter.StructuralRisk), Category: "structure_chapter", Chapter: chapter.Chapter, Title: chapter.Title, Message: fmt.Sprintf("Repair ch%02d structural function %s: score %.1f, beat %.1f%%, goal %.1f%%.", chapter.Chapter, chapter.Function, chapter.StructureScore, chapter.BeatCoverage*100, chapter.GoalAlignment*100)})
	}
	return recommendations
}

func riskPriority(risk string) string {
	if risk == "high" {
		return "high"
	}
	return "medium"
}
