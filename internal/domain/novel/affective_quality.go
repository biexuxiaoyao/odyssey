package noveldomain

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode/utf8"
)

const audienceAffectiveVersion = "audience_affective_v0"

type AudienceProfile struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Focus       []string `json:"focus"`
}

type AudienceAffectiveReport struct {
	Chapter                  int      `json:"chapter"`
	Title                    string   `json:"title"`
	AudienceProfile          string   `json:"audience_profile"`
	TargetEmotions           []string `json:"target_emotions"`
	DetectedEmotions         []string `json:"detected_emotions"`
	EmotionAlignment         float64  `json:"emotion_alignment"`
	EmotionalValence         float64  `json:"emotional_valence"`
	EmotionalIntensity       float64  `json:"emotional_intensity"`
	EmotionalDensity         float64  `json:"emotional_density"`
	SomaticMarkerDensity     float64  `json:"somatic_marker_density"`
	PsychologicalDensity     float64  `json:"psychological_density"`
	RelationshipTension      float64  `json:"relationship_tension"`
	PayoffScore              float64  `json:"payoff_score"`
	AudienceSatisfactionRisk string   `json:"audience_satisfaction_risk"`
	Notes                    []string `json:"notes"`
}

type AudienceAffectiveQuality struct {
	Version                  string                    `json:"version"`
	Deterministic            bool                      `json:"deterministic"`
	OverallScore             float64                   `json:"overall_score"`
	AudienceProfiles         []string                  `json:"audience_profiles"`
	ChapterReports           []AudienceAffectiveReport `json:"chapter_reports"`
	EmotionCurve             []EmotionCurvePoint       `json:"emotion_curve"`
	RelationshipTensionCurve []ChapterScorePoint       `json:"relationship_tension_curve"`
	AudienceAlignmentBars    []AudienceAlignmentPoint  `json:"audience_alignment_bars"`
	ReaderRetentionRisk      string                    `json:"reader_retention_risk"`
	EmotionalPayoffRisk      string                    `json:"emotional_payoff_risk"`
	Summary                  string                    `json:"summary"`
}

type EmotionCurvePoint struct {
	Chapter   int     `json:"chapter"`
	Title     string  `json:"title"`
	Valence   float64 `json:"valence"`
	Intensity float64 `json:"intensity"`
	Density   float64 `json:"density"`
	Payoff    float64 `json:"payoff"`
}

type AudienceAlignmentPoint struct {
	AudienceProfile string  `json:"audience_profile"`
	Alignment       float64 `json:"alignment"`
	Satisfaction    float64 `json:"satisfaction"`
}

var audienceProfiles = []AudienceProfile{
	{ID: "emotion_romance_reader", Description: "慢热情感文读者", Focus: []string{"心疼感", "暧昧张力", "克制", "隐忍", "关系推进", "情绪回报"}},
	{ID: "growth_healing_reader", Description: "成长/治愈向读者", Focus: []string{"自我修复", "脆弱感真实性", "低谷到恢复的可信度"}},
	{ID: "plot_integrity_reader", Description: "剧情完整性读者", Focus: []string{"情绪服务事件", "节奏推动", "冲突推动力"}},
}

var affectiveEmotionLexicon = map[string]float64{
	"压抑": -0.7, "委屈": -0.65, "孤独": -0.6, "心疼": -0.35, "克制": -0.2, "隐忍": -0.3,
	"紧张": -0.25, "期待": 0.35, "释然": 0.65, "圆满": 0.8, "酸涩": -0.45, "温暖": 0.6,
	"痛": -0.7, "疼": -0.65, "冷": -0.35, "暖": 0.35, "苦": -0.3, "安静": -0.05,
}

var somaticMarkers = []string{"疼", "咳", "发冷", "发热", "胃", "药", "呼吸", "手指", "掌心", "喉咙", "眼眶", "心口"}
var psychologicalMarkers = []string{"想", "以为", "明白", "害怕", "犹豫", "忍住", "舍不得", "后悔", "终于"}
var relationshipTensionMarkers = []string{"靠近", "避开", "沉默", "等", "陪", "牵", "抱", "看着", "没有说话", "转身", "留下"}
var payoffMarkers = []string{"终于", "释然", "圆满", "明白", "承认", "问过", "回响", "归零", "呼出", "继续活着"}

func (p *Plugin) EvaluateAudienceAffectiveQuality(chapterQuality []ChapterQualityReport) *AudienceAffectiveQuality {
	defs := p.qualityChapterDefs()
	reports := make([]AudienceAffectiveReport, 0, len(p.chapters))
	for i, text := range p.chapters {
		chapterNum := i + 1
		var def ChapterDef
		if i < len(defs) {
			def = defs[i]
		} else {
			def = ChapterDef{Number: chapterNum, Title: fmt.Sprintf("第%d章", chapterNum)}
		}
		reports = append(reports, evaluateAudienceAffectiveChapter(def, text))
	}

	quality := &AudienceAffectiveQuality{
		Version:          audienceAffectiveVersion,
		Deterministic:    true,
		AudienceProfiles: audienceProfileIDs(),
		ChapterReports:   reports,
	}
	quality.EmotionCurve = buildEmotionCurve(reports)
	quality.RelationshipTensionCurve = buildRelationshipTensionCurve(reports)
	quality.AudienceAlignmentBars = buildAudienceAlignmentBars(reports)
	quality.OverallScore = round2(audienceOverallScore(reports))
	quality.ReaderRetentionRisk = readerRetentionRisk(reports)
	quality.EmotionalPayoffRisk = emotionalPayoffRisk(reports)
	quality.Summary = fmt.Sprintf("Audience affective quality: %.1f/100, retention risk %s, payoff risk %s", quality.OverallScore, quality.ReaderRetentionRisk, quality.EmotionalPayoffRisk)
	return quality
}

func evaluateAudienceAffectiveChapter(def ChapterDef, text string) AudienceAffectiveReport {
	targets := chapterTargetEmotions(def)
	detected, valence := detectEmotions(text)
	runes := utf8.RuneCountInString(text)
	emotionHits := countWeightedHits(text, keysOfFloatMap(affectiveEmotionLexicon))
	somaticHits := countWeightedHits(text, somaticMarkers)
	psychHits := countWeightedHits(text, psychologicalMarkers)
	tensionHits := countWeightedHits(text, relationshipTensionMarkers)
	payoffHits := countWeightedHits(text, payoffMarkers)

	report := AudienceAffectiveReport{
		Chapter:              def.Number,
		Title:                def.Title,
		AudienceProfile:      audienceProfileForChapter(def),
		TargetEmotions:       targets,
		DetectedEmotions:     detected,
		EmotionAlignment:     emotionAlignment(targets, detected),
		EmotionalValence:     round2(valence),
		EmotionalIntensity:   round2(clamp01(float64(emotionHits+somaticHits+psychHits) / scaledRuneBase(runes, 18))),
		EmotionalDensity:     round4(clamp01(float64(emotionHits) / scaledRuneBase(runes, 10))),
		SomaticMarkerDensity: round4(clamp01(float64(somaticHits) / scaledRuneBase(runes, 8))),
		PsychologicalDensity: round4(clamp01(float64(psychHits) / scaledRuneBase(runes, 8))),
		RelationshipTension:  round4(clamp01(float64(tensionHits) / scaledRuneBase(runes, 8))),
		PayoffScore:          round4(clamp01((float64(payoffHits)/scaledRuneBase(runes, 5))*0.6 + emotionAlignment(targets, detected)*0.4)),
	}
	report.AudienceSatisfactionRisk = audienceSatisfactionRisk(report)
	report.Notes = audienceAffectiveNotes(report)
	return report
}

func chapterTargetEmotions(def ChapterDef) []string {
	seed := strings.Join([]string{def.EmotionalTarget, def.Title, def.Volume, strings.Join(def.KeyDetails, " ")}, " ")
	matched := make([]string, 0)
	for _, emotion := range orderedEmotionKeys() {
		if strings.Contains(seed, emotion) || chapterTargetFallback(seed, emotion) {
			matched = append(matched, emotion)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if strings.Contains(seed, "冬") || strings.Contains(seed, "散") || strings.Contains(seed, "错过") || strings.Contains(seed, "离开") {
		return []string{"酸涩", "心疼", "克制"}
	}
	if strings.Contains(seed, "回响") || strings.Contains(seed, "归零") || strings.Contains(seed, "结局") {
		return []string{"释然", "温暖", "圆满"}
	}
	if strings.Contains(seed, "苦") || strings.Contains(seed, "药") || strings.Contains(seed, "冷") {
		return []string{"压抑", "孤独", "心疼"}
	}
	return []string{"克制", "期待", "温暖"}
}

func chapterTargetFallback(seed, emotion string) bool {
	switch emotion {
	case "心疼":
		return strings.Contains(seed, "痛") || strings.Contains(seed, "击穿") || strings.Contains(seed, "缺席")
	case "克制", "隐忍":
		return strings.Contains(seed, "没说") || strings.Contains(seed, "不能说") || strings.Contains(seed, "没有说") || strings.Contains(seed, "躲")
	case "期待":
		return strings.Contains(seed, "等") || strings.Contains(seed, "机会") || strings.Contains(seed, "准备")
	case "释然":
		return strings.Contains(seed, "承认") || strings.Contains(seed, "呼出") || strings.Contains(seed, "继续活着")
	case "酸涩":
		return strings.Contains(seed, "错过") || strings.Contains(seed, "回头") || strings.Contains(seed, "没走")
	case "温暖":
		return strings.Contains(seed, "温暖") || strings.Contains(seed, "伞") || strings.Contains(seed, "陪")
	}
	return false
}

func detectEmotions(text string) ([]string, float64) {
	type detectedEmotion struct {
		name  string
		count int
	}
	detected := make([]detectedEmotion, 0)
	var valenceSum float64
	var hitSum int
	for _, emotion := range orderedEmotionKeys() {
		count := strings.Count(text, emotion)
		if count == 0 {
			continue
		}
		detected = append(detected, detectedEmotion{name: emotion, count: count})
		valenceSum += affectiveEmotionLexicon[emotion] * float64(count)
		hitSum += count
	}
	sort.Slice(detected, func(i, j int) bool {
		if detected[i].count == detected[j].count {
			return detected[i].name < detected[j].name
		}
		return detected[i].count > detected[j].count
	})
	out := make([]string, 0, len(detected))
	for _, item := range detected {
		out = append(out, item.name)
	}
	if hitSum == 0 {
		return out, 0
	}
	return out, valenceSum / float64(hitSum)
}

func emotionAlignment(targets, detected []string) float64 {
	if len(targets) == 0 {
		return 1
	}
	detectedSet := make(map[string]bool, len(detected))
	for _, emotion := range detected {
		detectedSet[emotion] = true
	}
	matched := 0
	for _, target := range targets {
		if detectedSet[target] {
			matched++
		}
	}
	return round4(float64(matched) / float64(len(targets)))
}

func audienceProfileForChapter(def ChapterDef) string {
	seed := def.EmotionalTarget + " " + def.Title + " " + strings.Join(def.KeyDetails, " ")
	if strings.Contains(seed, "自") || strings.Contains(seed, "恢复") || strings.Contains(seed, "承认") || strings.Contains(seed, "继续活着") || strings.Contains(seed, "治愈") {
		return "growth_healing_reader"
	}
	if len(def.PlotThreads) >= 3 || strings.Contains(seed, "事实") || strings.Contains(seed, "认知") || strings.Contains(seed, "秘密") {
		return "plot_integrity_reader"
	}
	return "emotion_romance_reader"
}

func audienceSatisfactionRisk(report AudienceAffectiveReport) string {
	score := affectiveChapterScore(report)
	if score < 45 || report.EmotionAlignment < 0.25 || report.EmotionalDensity < 0.08 {
		return "high"
	}
	if score < 65 || report.EmotionAlignment < 0.5 || report.RelationshipTension < 0.12 {
		return "medium"
	}
	return "low"
}

func audienceAffectiveNotes(report AudienceAffectiveReport) []string {
	notes := make([]string, 0)
	if report.EmotionAlignment < 0.5 {
		notes = append(notes, "目标情绪命中不足，读者预期体验可能落空")
	}
	if report.EmotionalDensity < 0.08 {
		notes = append(notes, "情绪词密度偏低，章节的情绪辨识度不足")
	}
	if report.SomaticMarkerDensity < 0.06 {
		notes = append(notes, "身体感标记偏少，心疼感和临场感可能不足")
	}
	if report.PsychologicalDensity < 0.06 {
		notes = append(notes, "心理描写标记偏少，脆弱感和内在转折不够显性")
	}
	if report.RelationshipTension < 0.12 {
		notes = append(notes, "关系张力标记偏少，暧昧/回避/陪伴的推进不够明显")
	}
	if report.PayoffScore < 0.25 {
		notes = append(notes, "情绪回报偏弱，需要补足承认、明白、释然或动作兑现")
	}
	if len(notes) == 0 {
		notes = append(notes, "目标情绪、身体感、心理描写与关系张力基本匹配")
	}
	return notes
}

func affectiveChapterScore(report AudienceAffectiveReport) float64 {
	return round2(report.EmotionAlignment*30 + report.EmotionalIntensity*20 + report.EmotionalDensity*15 + report.RelationshipTension*15 + report.PayoffScore*20)
}

func audienceOverallScore(reports []AudienceAffectiveReport) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += affectiveChapterScore(report)
	}
	return total / float64(len(reports))
}

func buildAffectiveRecommendations(quality *AudienceAffectiveQuality) []QualityRecommendation {
	if quality == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	for _, report := range weakestAffectiveChapters(quality.ChapterReports, 3) {
		if report.EmotionalDensity < 0.08 {
			recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "affective_density", Chapter: report.Chapter, Title: report.Title, Message: fmt.Sprintf("Increase emotional density in ch%02d %s; current density is %.1f%%.", report.Chapter, report.Title, report.EmotionalDensity*100)})
		}
		if report.EmotionAlignment < 0.5 {
			recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "affective_alignment", Chapter: report.Chapter, Title: report.Title, Message: fmt.Sprintf("Backfill target emotions for ch%02d %s; target %v, detected %v.", report.Chapter, report.Title, report.TargetEmotions, report.DetectedEmotions)})
		}
		if report.RelationshipTension < 0.12 {
			recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "relationship_tension", Chapter: report.Chapter, Title: report.Title, Message: fmt.Sprintf("Add relationship tension markers in ch%02d %s through avoidance, silence, waiting, staying, or restrained closeness.", report.Chapter, report.Title)})
		}
	}
	if quality.EmotionalPayoffRisk != "low" {
		recommendations = append(recommendations, QualityRecommendation{Priority: "high", Category: "emotional_payoff", Message: fmt.Sprintf("Strengthen late-book emotional payoff; current risk is %s.", quality.EmotionalPayoffRisk)})
	}
	return recommendations
}

func weakestAffectiveChapters(reports []AudienceAffectiveReport, n int) []AudienceAffectiveReport {
	weak := append([]AudienceAffectiveReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool { return affectiveChapterScore(weak[i]) < affectiveChapterScore(weak[j]) })
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func buildEmotionCurve(reports []AudienceAffectiveReport) []EmotionCurvePoint {
	curve := make([]EmotionCurvePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, EmotionCurvePoint{Chapter: report.Chapter, Title: report.Title, Valence: report.EmotionalValence, Intensity: report.EmotionalIntensity, Density: report.EmotionalDensity, Payoff: report.PayoffScore})
	}
	return curve
}

func buildRelationshipTensionCurve(reports []AudienceAffectiveReport) []ChapterScorePoint {
	curve := make([]ChapterScorePoint, 0, len(reports))
	for _, report := range reports {
		curve = append(curve, ChapterScorePoint{Chapter: report.Chapter, Title: report.Title, Score: round2(report.RelationshipTension * 100)})
	}
	return curve
}

func averageAudienceAlignment(bars []AudienceAlignmentPoint) float64 {
	if len(bars) == 0 {
		return 100
	}
	var total float64
	for _, bar := range bars {
		total += bar.Alignment * 100
	}
	return round2(total / float64(len(bars)))
}

func buildAudienceAlignmentBars(reports []AudienceAffectiveReport) []AudienceAlignmentPoint {
	bars := make([]AudienceAlignmentPoint, 0, len(audienceProfiles))
	for _, profile := range audienceProfiles {
		var alignment, satisfaction float64
		count := 0
		for _, report := range reports {
			if report.AudienceProfile != profile.ID {
				continue
			}
			alignment += report.EmotionAlignment
			satisfaction += affectiveChapterScore(report) / 100
			count++
		}
		if count == 0 {
			bars = append(bars, AudienceAlignmentPoint{AudienceProfile: profile.ID, Alignment: 1, Satisfaction: 1})
			continue
		}
		bars = append(bars, AudienceAlignmentPoint{AudienceProfile: profile.ID, Alignment: round4(alignment / float64(count)), Satisfaction: round4(satisfaction / float64(count))})
	}
	return bars
}

func readerRetentionRisk(reports []AudienceAffectiveReport) string {
	if len(reports) == 0 {
		return "low"
	}
	high, medium := 0, 0
	for _, report := range reports {
		switch report.AudienceSatisfactionRisk {
		case "high":
			high++
		case "medium":
			medium++
		}
	}
	ratio := float64(high*2+medium) / float64(len(reports)*2)
	if ratio >= 0.5 {
		return "high"
	}
	if ratio >= 0.25 {
		return "medium"
	}
	return "low"
}

func emotionalPayoffRisk(reports []AudienceAffectiveReport) string {
	if len(reports) == 0 {
		return "low"
	}
	start := len(reports) * 2 / 3
	if start >= len(reports) {
		start = len(reports) - 1
	}
	var payoff float64
	for _, report := range reports[start:] {
		payoff += report.PayoffScore
	}
	avg := payoff / float64(len(reports[start:]))
	if avg < 0.25 {
		return "high"
	}
	if avg < 0.5 {
		return "medium"
	}
	return "low"
}

func countWeightedHits(text string, markers []string) int {
	total := 0
	for _, marker := range markers {
		total += strings.Count(text, marker)
	}
	return total
}

func scaledRuneBase(runes int, expectedPerHundred float64) float64 {
	if runes <= 0 {
		return expectedPerHundred
	}
	return math.Max(1, float64(runes)/100*expectedPerHundred)
}

func orderedEmotionKeys() []string {
	keys := keysOfFloatMap(affectiveEmotionLexicon)
	sort.Strings(keys)
	return keys
}

func keysOfFloatMap(values map[string]float64) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

func audienceProfileIDs() []string {
	ids := make([]string, 0, len(audienceProfiles))
	for _, profile := range audienceProfiles {
		ids = append(ids, profile.ID)
	}
	return ids
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}
