package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const motifContinuityReviewVersion = "motif_continuity_review_v0"

type MotifContinuityReview struct {
	Version         string               `json:"version"`
	Deterministic   bool                 `json:"deterministic"`
	OverallScore    float64              `json:"overall_score"`
	MotifRisk       string               `json:"motif_risk"`
	MotifReports    []MotifReport        `json:"motif_reports"`
	ChapterReports  []ChapterMotifReport `json:"chapter_reports"`
	CoverageMatrix  []MotifCoverageCell  `json:"coverage_matrix"`
	MotifArcCurve   []MotifArcPoint      `json:"motif_arc_curve"`
	UnderpaidMotifs []MotifReport        `json:"underpaid_motifs"`
	WeakestChapters []ChapterMotifReport `json:"weakest_chapters"`
	Summary         string               `json:"summary"`
}

type MotifReport struct {
	Motif               string  `json:"motif"`
	Role                string  `json:"role"`
	PresenceChapters    []int   `json:"presence_chapters"`
	PresenceRatio       float64 `json:"presence_ratio"`
	RecurrenceScore     float64 `json:"recurrence_score"`
	TransformationScore float64 `json:"transformation_score"`
	PayoffScore         float64 `json:"payoff_score"`
	ContinuityScore     float64 `json:"continuity_score"`
	Risk                string  `json:"risk"`
}

type ChapterMotifReport struct {
	Chapter            int      `json:"chapter"`
	Title              string   `json:"title"`
	PresentMotifs      []string `json:"present_motifs"`
	MotifDensity       float64  `json:"motif_density"`
	TransformationHits int      `json:"transformation_hits"`
	PayoffHits         int      `json:"payoff_hits"`
	ChapterMotifScore  float64  `json:"chapter_motif_score"`
	ChapterMotifRisk   string   `json:"chapter_motif_risk"`
	Notes              []string `json:"notes"`
}

type MotifCoverageCell struct {
	Motif   string  `json:"motif"`
	Chapter int     `json:"chapter"`
	Present bool    `json:"present"`
	Density float64 `json:"density"`
}

type MotifArcPoint struct {
	Motif               string  `json:"motif"`
	PresenceRatio       float64 `json:"presence_ratio"`
	TransformationScore float64 `json:"transformation_score"`
	PayoffScore         float64 `json:"payoff_score"`
	ContinuityScore     float64 `json:"continuity_score"`
}

type motifDefinition struct {
	Name      string
	Role      string
	Markers   []string
	Transform []string
	Payoff    []string
	Core      bool
}

var motifDefinitions = []motifDefinition{
	{Name: "中药味", Role: "核心气味/关系记忆", Markers: []string{"中药味", "药味", "中药", "药", "苦香"}, Transform: []string{"不难闻", "温暖", "身体记忆", "味道", "记得"}, Payoff: []string{"回响", "归零", "继续活着", "不疼", "释然"}, Core: true},
	{Name: "保温杯", Role: "日常照护/重复物", Markers: []string{"保温杯", "杯子", "热水"}, Transform: []string{"留下", "掌心", "温暖", "路人", "重现"}, Payoff: []string{"米兰", "重现", "回响", "终于"}, Core: true},
	{Name: "宝塔路", Role: "空间记忆/错过场", Markers: []string{"宝塔路", "路口", "那条路"}, Transform: []string{"错过", "五米", "距离", "回头", "同一条路"}, Payoff: []string{"回去", "重逢", "知道", "回响"}, Core: true},
	{Name: "砂锅", Role: "家庭/照护触点", Markers: []string{"砂锅", "锅", "汤"}, Transform: []string{"热", "胃", "疼", "照顾", "家"}, Payoff: []string{"明白", "承认", "温暖"}, Core: true},
	{Name: "冬天", Role: "季节低谷/冷感", Markers: []string{"冬天", "冬", "冷", "雪", "发冷"}, Transform: []string{"两个人", "等待", "回避", "关窗", "跑完"}, Payoff: []string{"春", "暖", "呼出", "继续活着"}, Core: true},
	{Name: "南京", Role: "城市与现实坐标", Markers: []string{"南京", "米兰", "广场", "医院", "急诊"}, Transform: []string{"离开", "缺席", "回来", "路人"}, Payoff: []string{"米兰", "重逢", "知道"}, Core: true},
	{Name: "信", Role: "迟到的真相/认知闭合", Markers: []string{"信", "信封", "药方", "纸", "背面"}, Transform: []string{"写给她", "不知道", "重读", "看清"}, Payoff: []string{"终于", "知道", "明白", "问过"}, Core: true},
	{Name: "伞", Role: "早期靠近/照护动作", Markers: []string{"伞", "雨伞", "撑开", "合上"}, Transform: []string{"湿", "绕路", "陪", "最后一晚"}, Payoff: []string{"重新出现", "撑开又合上"}},
	{Name: "日记本", Role: "不可知的内心/遗留物", Markers: []string{"日记本", "日记", "纸痕", "划破"}, Transform: []string{"摸到", "不知道", "写的是什么"}, Payoff: []string{"永远不会知道", "到宋晚手上"}},
}

func (p *Plugin) EvaluateMotifContinuityReview() *MotifContinuityReview {
	defs := p.qualityChapterDefs()
	chapterReports := make([]ChapterMotifReport, 0, len(p.chapters))
	for i, text := range p.chapters {
		chapterNum := i + 1
		title := fmt.Sprintf("第%d章", chapterNum)
		if i < len(defs) && defs[i].Title != "" {
			title = defs[i].Title
		}
		chapterReports = append(chapterReports, evaluateChapterMotifs(chapterNum, title, text, defs, i))
	}
	motifReports := evaluateMotifs(p.chapters)
	review := &MotifContinuityReview{
		Version:        motifContinuityReviewVersion,
		Deterministic:  true,
		MotifReports:   motifReports,
		ChapterReports: chapterReports,
	}
	review.CoverageMatrix = buildMotifCoverageMatrix(p.chapters)
	review.MotifArcCurve = buildMotifArcCurve(motifReports)
	review.UnderpaidMotifs = underpaidMotifs(motifReports)
	review.WeakestChapters = weakestMotifChapters(chapterReports, 3)
	review.OverallScore = motifOverallScore(motifReports, chapterReports)
	review.MotifRisk = motifReviewRisk(review)
	review.Summary = fmt.Sprintf("Motif continuity: %.1f/100, risk %s", review.OverallScore, review.MotifRisk)
	return review
}

func evaluateChapterMotifs(chapter int, title, text string, defs []ChapterDef, index int) ChapterMotifReport {
	seed := text
	if index < len(defs) {
		seed += " " + defs[index].Title + " " + defs[index].EmotionalTarget + " " + strings.Join(defs[index].KeyDetails, " ")
	}
	present := make([]string, 0)
	transforms := 0
	payoffs := 0
	for _, motif := range motifDefinitions {
		if countAny(seed, motif.Markers) > 0 {
			present = append(present, motif.Name)
			transforms += countAny(seed, motif.Transform)
			payoffs += countAny(seed, motif.Payoff)
		}
	}
	density := round4(clamp01(float64(len(present)) / 4))
	report := ChapterMotifReport{
		Chapter:            chapter,
		Title:              title,
		PresentMotifs:      present,
		MotifDensity:       density,
		TransformationHits: transforms,
		PayoffHits:         payoffs,
	}
	report.ChapterMotifScore = chapterMotifScore(report)
	report.ChapterMotifRisk = chapterMotifRisk(report)
	report.Notes = chapterMotifNotes(report)
	return report
}

func evaluateMotifs(chapters []string) []MotifReport {
	reports := make([]MotifReport, 0, len(motifDefinitions))
	for _, motif := range motifDefinitions {
		presence := make([]int, 0)
		transformHits := 0
		payoffHits := 0
		for i, text := range chapters {
			if countAny(text, motif.Markers) > 0 {
				presence = append(presence, i+1)
				transformHits += countAny(text, motif.Transform)
				if isLateChapter(i+1, len(chapters)) {
					payoffHits += countAny(text, motif.Payoff)
				}
			}
		}
		presenceRatio := 0.0
		if len(chapters) > 0 {
			presenceRatio = round4(float64(len(presence)) / float64(len(chapters)))
		}
		report := MotifReport{
			Motif:               motif.Name,
			Role:                motif.Role,
			PresenceChapters:    presence,
			PresenceRatio:       presenceRatio,
			RecurrenceScore:     motifRecurrenceScore(presence, len(chapters), motif.Core),
			TransformationScore: round4(clamp01(float64(transformHits) / 4)),
			PayoffScore:         round4(clamp01(float64(payoffHits) / 2)),
		}
		report.ContinuityScore = motifContinuityScore(report, motif.Core)
		report.Risk = motifRisk(report, motif.Core)
		reports = append(reports, report)
	}
	return reports
}

func motifRecurrenceScore(presence []int, chapterCount int, core bool) float64 {
	if chapterCount == 0 {
		return 1
	}
	target := 2
	if core {
		target = 3
	}
	spread := 0.0
	if len(presence) >= 2 {
		spread = float64(presence[len(presence)-1]-presence[0]) / float64(chapterCount)
	}
	return round4(clamp01(float64(len(presence))/float64(target)*0.7 + spread*0.3))
}

func motifContinuityScore(report MotifReport, core bool) float64 {
	presenceWeight := 0.2
	if core {
		presenceWeight = 0.25
	}
	return round4(clamp01(report.PresenceRatio*presenceWeight + report.RecurrenceScore*0.3 + report.TransformationScore*0.25 + report.PayoffScore*0.2))
}

func motifRisk(report MotifReport, core bool) string {
	if core && (len(report.PresenceChapters) == 0 || report.ContinuityScore < 0.25) {
		return "high"
	}
	if report.ContinuityScore < 0.45 || (core && report.PayoffScore == 0) {
		return "medium"
	}
	return "low"
}

func chapterMotifScore(report ChapterMotifReport) float64 {
	return round2(clamp01(report.MotifDensity*0.45+clamp01(float64(report.TransformationHits)/3)*0.3+clamp01(float64(report.PayoffHits)/2)*0.25) * 100)
}

func chapterMotifRisk(report ChapterMotifReport) string {
	if report.ChapterMotifScore < 25 || len(report.PresentMotifs) == 0 {
		return "high"
	}
	if report.ChapterMotifScore < 50 || report.TransformationHits == 0 {
		return "medium"
	}
	return "low"
}

func chapterMotifNotes(report ChapterMotifReport) []string {
	notes := make([]string, 0)
	if len(report.PresentMotifs) == 0 {
		notes = append(notes, "章节缺少核心意象锚点，可能像孤立事件")
	}
	if report.TransformationHits == 0 {
		notes = append(notes, "意象只出现但缺少语义转化")
	}
	if report.Chapter >= 20 && report.PayoffHits == 0 {
		notes = append(notes, "后段章节缺少意象回响或 payoff")
	}
	if len(notes) == 0 {
		notes = append(notes, "意象出现、转化和回响信号基本匹配")
	}
	return notes
}

func buildMotifCoverageMatrix(chapters []string) []MotifCoverageCell {
	matrix := make([]MotifCoverageCell, 0, len(chapters)*len(motifDefinitions))
	for i, text := range chapters {
		for _, motif := range motifDefinitions {
			hits := countAny(text, motif.Markers)
			matrix = append(matrix, MotifCoverageCell{Motif: motif.Name, Chapter: i + 1, Present: hits > 0, Density: round4(clamp01(float64(hits) / 3))})
		}
	}
	return matrix
}

func buildMotifArcCurve(reports []MotifReport) []MotifArcPoint {
	curve := make([]MotifArcPoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, MotifArcPoint{Motif: report.Motif, PresenceRatio: report.PresenceRatio, TransformationScore: report.TransformationScore, PayoffScore: report.PayoffScore, ContinuityScore: report.ContinuityScore})
	}
	return curve
}

func underpaidMotifs(reports []MotifReport) []MotifReport {
	underpaid := make([]MotifReport, 0)
	for _, report := range reports {
		if report.Risk != "low" || report.PayoffScore < 0.25 {
			underpaid = append(underpaid, report)
		}
	}
	sort.Slice(underpaid, func(i, j int) bool { return underpaid[i].ContinuityScore < underpaid[j].ContinuityScore })
	if len(underpaid) > 5 {
		return underpaid[:5]
	}
	return underpaid
}

func weakestMotifChapters(reports []ChapterMotifReport, n int) []ChapterMotifReport {
	weak := append([]ChapterMotifReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].ChapterMotifScore < weak[j].ChapterMotifScore })
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func motifOverallScore(motifs []MotifReport, chapters []ChapterMotifReport) float64 {
	if len(motifs) == 0 && len(chapters) == 0 {
		return 100
	}
	var motifTotal float64
	for _, motif := range motifs {
		motifTotal += motif.ContinuityScore * 100
	}
	var chapterTotal float64
	for _, chapter := range chapters {
		chapterTotal += chapter.ChapterMotifScore
	}
	motifAvg := 100.0
	if len(motifs) > 0 {
		motifAvg = motifTotal / float64(len(motifs))
	}
	chapterAvg := 100.0
	if len(chapters) > 0 {
		chapterAvg = chapterTotal / float64(len(chapters))
	}
	return round2(motifAvg*0.65 + chapterAvg*0.35)
}

func motifReviewRisk(review *MotifContinuityReview) string {
	if review == nil {
		return "low"
	}
	high := 0
	for _, motif := range review.MotifReports {
		if motif.Risk == "high" {
			high++
		}
	}
	if review.OverallScore < 45 || high >= 2 {
		return "high"
	}
	if review.OverallScore < 65 || high > 0 || len(review.UnderpaidMotifs) >= 3 {
		return "medium"
	}
	return "low"
}

func buildMotifRecommendations(review *MotifContinuityReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	if review.MotifRisk != "low" {
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "motif_continuity", Message: fmt.Sprintf("Repair motif continuity; current score %.1f and risk %s.", review.OverallScore, review.MotifRisk)})
	}
	for _, motif := range review.UnderpaidMotifs {
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "motif_payoff", Message: fmt.Sprintf("Strengthen motif %s: recurrence %.1f%%, transformation %.1f%%, payoff %.1f%%.", motif.Motif, motif.RecurrenceScore*100, motif.TransformationScore*100, motif.PayoffScore*100)})
	}
	for _, chapter := range review.WeakestChapters {
		if chapter.ChapterMotifScore >= 50 {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "motif_chapter", Chapter: chapter.Chapter, Title: chapter.Title, Message: fmt.Sprintf("Add or transform recurring motifs in ch%02d %s; current motif score %.1f.", chapter.Chapter, chapter.Title, chapter.ChapterMotifScore)})
	}
	return recommendations
}

func isLateChapter(chapter, total int) bool {
	if total == 0 {
		return false
	}
	return chapter > total*2/3
}
