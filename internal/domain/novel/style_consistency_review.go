package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const styleConsistencyReviewVersion = "style_consistency_review_v0"

type StyleConsistencyReview struct {
	Version             string                   `json:"version"`
	Deterministic       bool                     `json:"deterministic"`
	HasAnalysis         bool                     `json:"has_analysis"`
	OverallScore        float64                  `json:"overall_score"`
	StyleRisk           string                   `json:"style_risk"`
	ChapterReports      []StyleConsistencyReport `json:"chapter_reports"`
	SensoryDensityCurve []ChapterScorePoint      `json:"sensory_density_curve"`
	SummaryToneCurve    []ChapterScorePoint      `json:"summary_tone_curve"`
	RepetitionRiskCurve []ChapterScorePoint      `json:"repetition_risk_curve"`
	LanguageLayerScore  float64                  `json:"language_layer_score"`
	WeakestChapters     []StyleConsistencyReport `json:"weakest_chapters"`
	Summary             string                   `json:"summary"`
}

// LanguageAnalysisOverlay holds LLM-as-judge analysis signals.
// When nil, only the deterministic statistical baseline is in effect.
type LanguageAnalysisOverlay struct {
	IntentionalPressure float64 `json:"intentional_pressure,omitempty"`
	RhythmIntent        float64 `json:"rhythm_intent,omitempty"`
	VoiceCoherence      float64 `json:"voice_coherence,omitempty"`
	ParagraphPacing     float64 `json:"paragraph_pacing,omitempty"`
	LanguageFreshness   float64 `json:"language_freshness,omitempty"`
	AnalysisNotes       string  `json:"analysis_notes,omitempty"`
}

type StyleConsistencyReport struct {
	Chapter                int                      `json:"chapter"`
	Title                  string                   `json:"title"`
	SensoryDensity         float64                  `json:"sensory_density"`
	SomaticDensity         float64                  `json:"somatic_density"`
	DialogueRatio          float64                  `json:"dialogue_ratio"`
	PsychologicalDensity   float64                  `json:"psychological_density"`
	ActionDensity          float64                  `json:"action_density"`
	SummaryToneScore       float64                  `json:"summary_tone_score"`
	RepetitionRisk         float64                  `json:"repetition_risk"`
	NarrativeDistanceDrift float64                  `json:"narrative_distance_drift"`
	SentencePressure       float64                  `json:"sentence_pressure"`
	RhythmControl          float64                  `json:"rhythm_control"`
	ParagraphBreath        float64                  `json:"paragraph_breath"`
	VoiceStability         float64                  `json:"voice_stability"`
	LanguageFatigue        float64                  `json:"language_fatigue"`
	Analysis               *LanguageAnalysisOverlay `json:"analysis,omitempty"`
	StyleScore             float64                  `json:"style_score"`
	StyleRisk              string                   `json:"style_risk"`
	Notes                  []string                 `json:"notes"`
}

var sensoryMarkers = []string{"药味", "中药", "苦", "甜", "冷", "热", "风", "雨", "雪", "光", "暗", "香", "味道", "声音", "安静", "发冷", "发热", "掌心", "眼眶", "喉咙", "心口", "胃"}
var actionMarkers = []string{"走", "跑", "回头", "转身", "靠近", "避开", "留下", "推开", "关", "拿", "放", "递", "牵", "抱", "看着", "等"}
var summaryToneMarkers = []string{"本章", "这一章", "开始", "随后", "然后", "最后", "说明", "表现", "体现", "推动", "揭示", "铺垫", "完成", "进入", "让读者知道", "可以看出", "总之"}
var narrativeDistanceMarkers = []string{"她意识到", "他意识到", "她知道", "他知道", "她明白", "他明白", "内心", "心理", "情绪", "感到", "觉得", "认为"}
var sentenceEndMarkers = []string{"。", "！", "？", "……", "；"}

func (p *Plugin) EvaluateStyleConsistencyReview(ctx context.Context) *StyleConsistencyReview {
	defs := p.qualityChapterDefs()
	reports := make([]StyleConsistencyReport, 0, len(p.chapters))
	for i, text := range p.chapters {
		chapterNum := i + 1
		title := fmt.Sprintf("第%d章", chapterNum)
		if i < len(defs) && defs[i].Title != "" {
			title = defs[i].Title
		}
		reports = append(reports, evaluateStyleConsistencyChapter(chapterNum, title, text))
	}

	// Generate analysis overlays (nil when no LLM — deterministic-only mode).
	overlays := p.generateLanguageAnalysisOverlay(ctx, reports)
	hasAnalysis := false
	for i, overlay := range overlays {
		if overlay != nil {
			reports[i].Analysis = overlay
			hasAnalysis = true
		}
	}

	review := &StyleConsistencyReview{
		Version:        styleConsistencyReviewVersion,
		Deterministic:  true,
		HasAnalysis:    hasAnalysis,
		ChapterReports: reports,
	}
	review.SensoryDensityCurve = buildStyleScoreCurve(reports, "sensory")
	review.SummaryToneCurve = buildStyleScoreCurve(reports, "summary_tone")
	review.RepetitionRiskCurve = buildStyleScoreCurve(reports, "repetition")
	review.WeakestChapters = weakestStyleChapters(reports, 3)
	review.LanguageLayerScore = languageLayerOverallScore(reports)
	review.OverallScore = styleOverallScore(reports)
	review.StyleRisk = styleReviewRisk(review)
	review.Summary = fmt.Sprintf("Style consistency: %.1f/100, risk %s", review.OverallScore, review.StyleRisk)
	return review
}

func evaluateStyleConsistencyChapter(chapter int, title, text string) StyleConsistencyReport {
	runes := utf8.RuneCountInString(text)
	sensory := round4(clamp01(float64(countWeightedHits(text, sensoryMarkers)) / scaledRuneBase(runes, 10)))
	somatic := round4(clamp01(float64(countWeightedHits(text, somaticMarkers)) / scaledRuneBase(runes, 7)))
	psychological := round4(clamp01(float64(countWeightedHits(text, psychologicalMarkers)) / scaledRuneBase(runes, 8)))
	action := round4(clamp01(float64(countWeightedHits(text, actionMarkers)) / scaledRuneBase(runes, 9)))
	summaryTone := round4(clamp01(float64(countWeightedHits(text, summaryToneMarkers)) / scaledRuneBase(runes, 4)))
	repetition := repetitionRisk(text)
	dialogue := dialogueRatio(text)
	drift := narrativeDistanceDrift(text, psychological, action)
	pressure := sentencePressure(text)
	rhythm := rhythmControl(text)
	breath := paragraphBreath(text)
	voice := voiceStability(text, psychological, action)
	fatigue := languageFatigue(text)
	report := StyleConsistencyReport{
		Chapter:                chapter,
		Title:                  title,
		SensoryDensity:         sensory,
		SomaticDensity:         somatic,
		DialogueRatio:          dialogue,
		PsychologicalDensity:   psychological,
		ActionDensity:          action,
		SummaryToneScore:       summaryTone,
		RepetitionRisk:         repetition,
		NarrativeDistanceDrift: drift,
		SentencePressure:       pressure,
		RhythmControl:          rhythm,
		ParagraphBreath:        breath,
		VoiceStability:         voice,
		LanguageFatigue:        fatigue,
	}
	report.StyleScore = styleChapterScore(report)
	report.StyleRisk = styleChapterRisk(report)
	report.Notes = styleChapterNotes(report)
	return report
}

func styleChapterScore(report StyleConsistencyReport) float64 {
	sensoryScore := clamp01(report.SensoryDensity/0.25) * 25
	somaticScore := clamp01(report.SomaticDensity/0.18) * 15
	balanceScore := (1 - clamp01(absFloat(report.PsychologicalDensity-report.ActionDensity))) * 15
	dialogueScore := (1 - clamp01(absFloat(report.DialogueRatio-0.25)/0.5)) * 10
	summaryPenalty := report.SummaryToneScore * 20
	repetitionPenalty := report.RepetitionRisk * 10
	driftPenalty := report.NarrativeDistanceDrift * 5
	languageScore := computeLanguageScore(report)
	return round2(clamp01((sensoryScore+somaticScore+balanceScore+dialogueScore+languageScore-summaryPenalty-repetitionPenalty-driftPenalty+30)/100) * 100)
}

func styleChapterRisk(report StyleConsistencyReport) string {
	if report.StyleScore < 45 || report.SummaryToneScore > 0.45 || report.RepetitionRisk > 0.5 {
		return "high"
	}
	if report.StyleScore < 65 || report.SensoryDensity < 0.08 || report.SummaryToneScore > 0.25 || report.RepetitionRisk > 0.3 {
		return "medium"
	}
	return "low"
}

func styleChapterNotes(report StyleConsistencyReport) []string {
	notes := make([]string, 0)
	if report.SensoryDensity < 0.08 {
		notes = append(notes, "感官细节密度偏低，章节可能更像概述而非场景")
	}
	if report.SomaticDensity < 0.05 {
		notes = append(notes, "身体感细节偏少，人物情绪落点不够具身")
	}
	if report.SummaryToneScore > 0.25 {
		notes = append(notes, "summary tone 偏高，存在说明/总结/大纲化表达风险")
	}
	if report.RepetitionRisk > 0.3 {
		notes = append(notes, "重复句式或重复片段风险偏高")
	}
	if report.NarrativeDistanceDrift > 0.35 {
		notes = append(notes, "叙述距离可能漂移，心理说明与动作呈现不平衡")
	}
	if len(notes) == 0 {
		notes = append(notes, "感官、动作、心理和叙述距离基本平衡")
	}
	return notes
}

func dialogueRatio(text string) float64 {
	if text == "" {
		return 0
	}
	dialogueMarks := strings.Count(text, "“") + strings.Count(text, "”") + strings.Count(text, "：")
	sentences := sentenceCount(text)
	if sentences == 0 {
		return 0
	}
	return round4(clamp01(float64(dialogueMarks) / float64(sentences*2)))
}

func repetitionRisk(text string) float64 {
	sentences := splitStyleSentences(text)
	if len(sentences) < 3 {
		return 0
	}
	seen := make(map[string]int)
	repeats := 0
	for _, sentence := range sentences {
		key := sentenceKey(sentence)
		if key == "" {
			continue
		}
		seen[key]++
		if seen[key] > 1 {
			repeats++
		}
	}
	return round4(clamp01(float64(repeats) / float64(len(sentences))))
}

func narrativeDistanceDrift(text string, psychological, action float64) float64 {
	explicitDistance := clamp01(float64(countWeightedHits(text, narrativeDistanceMarkers)) / scaledRuneBase(utf8.RuneCountInString(text), 5))
	imbalance := clamp01(absFloat(psychological - action))
	return round4(clamp01(explicitDistance*0.6 + imbalance*0.4))
}

func sentenceCount(text string) int {
	count := 0
	for _, marker := range sentenceEndMarkers {
		count += strings.Count(text, marker)
	}
	if count == 0 && strings.TrimSpace(text) != "" {
		return 1
	}
	return count
}

func splitStyleSentences(text string) []string {
	parts := []string{text}
	for _, marker := range sentenceEndMarkers {
		var next []string
		for _, part := range parts {
			next = append(next, strings.Split(part, marker)...)
		}
		parts = next
	}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func sentenceKey(sentence string) string {
	runes := []rune(strings.TrimSpace(sentence))
	if len(runes) < 6 {
		return ""
	}
	if len(runes) > 12 {
		runes = runes[:12]
	}
	return string(runes)
}

func buildStyleScoreCurve(reports []StyleConsistencyReport, kind string) []ChapterScorePoint {
	curve := make([]ChapterScorePoint, 0, len(reports))
	for _, report := range reports {
		score := report.SensoryDensity * 100
		switch kind {
		case "summary_tone":
			score = report.SummaryToneScore * 100
		case "repetition":
			score = report.RepetitionRisk * 100
		}
		curve = append(curve, ChapterScorePoint{Chapter: report.Chapter, Title: report.Title, Score: round2(score)})
	}
	return curve
}

func weakestStyleChapters(reports []StyleConsistencyReport, n int) []StyleConsistencyReport {
	weak := append([]StyleConsistencyReport(nil), reports...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].StyleScore < weak[j].StyleScore })
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func styleOverallScore(reports []StyleConsistencyReport) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, report := range reports {
		total += report.StyleScore
	}
	return round2(total / float64(len(reports)))
}

func styleReviewRisk(review *StyleConsistencyReview) string {
	if review == nil {
		return "low"
	}
	high := 0
	for _, report := range review.ChapterReports {
		if report.StyleRisk == "high" {
			high++
		}
	}
	if review.OverallScore < 50 || high >= 3 {
		return "high"
	}
	if review.OverallScore < 70 || high > 0 {
		return "medium"
	}
	return "low"
}

func buildStyleRecommendations(review *StyleConsistencyReview) []QualityRecommendation {
	if review == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	if review.StyleRisk != "low" {
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "style_consistency", Message: fmt.Sprintf("Repair prose style consistency; current score %.1f and risk %s.", review.OverallScore, review.StyleRisk)})
	}
	for _, chapter := range review.WeakestChapters {
		if chapter.StyleScore >= 65 {
			continue
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: "medium", Category: "style_chapter", Chapter: chapter.Chapter, Title: chapter.Title, Message: fmt.Sprintf("Revise ch%02d prose style: style %.1f, sensory %.1f%%, summary tone %.1f%%, repetition %.1f%%.", chapter.Chapter, chapter.StyleScore, chapter.SensoryDensity*100, chapter.SummaryToneScore*100, chapter.RepetitionRisk*100)})
	}
	return recommendations
}

func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

func sentencePressure(text string) float64 {
	sentences := splitStyleSentences(text)
	if len(sentences) == 0 {
		return 0
	}
	good := 0
	for _, s := range sentences {
		l := utf8.RuneCountInString(s)
		if l >= 12 && l <= 55 {
			good++
		}
	}
	return round4(float64(good) / float64(len(sentences)))
}

func rhythmControl(text string) float64 {
	sentences := splitStyleSentences(text)
	if len(sentences) < 2 {
		return 0.5
	}
	var last int
	changes := 0
	for i, s := range sentences {
		l := utf8.RuneCountInString(s)
		if i > 0 && styleAbsInt(l-last) >= 6 {
			changes++
		}
		last = l
	}
	return round4(clamp01(float64(changes) / float64(len(sentences)-1)))
}

func paragraphBreath(text string) float64 {
	paras := strings.Split(text, "\n")
	count, good := 0, 0
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		count++
		s := sentenceCount(p)
		if s >= 1 && s <= 6 {
			good++
		}
	}
	if count == 0 {
		return 0
	}
	return round4(float64(good) / float64(count))
}

func voiceStability(text string, psychological, action float64) float64 {
	meta := float64(countWeightedHits(text, []string{"作者", "读者", "本章", "说明", "表现", "象征"})) / scaledRuneBase(utf8.RuneCountInString(text), 3)
	imbalance := absFloat(psychological - action)
	return round4(1 - clamp01(meta*0.7+imbalance*0.3))
}

func languageFatigue(text string) float64 {
	return round4(clamp01(repetitionRisk(text)*0.6 + float64(countWeightedHits(text, []string{"然后", "于是", "开始", "最后", "知道", "觉得"}))/scaledRuneBase(utf8.RuneCountInString(text), 6)*0.4))
}

// computeLanguageScore returns the combined language score.
// When analysis overlay is present, it contributes 40% of the language score;
// the statistical baseline always contributes at least 60%.
func computeLanguageScore(report StyleConsistencyReport) float64 {
	statScore := (report.SentencePressure + report.RhythmControl + report.ParagraphBreath + report.VoiceStability + (1 - report.LanguageFatigue)) / 5 * 10
	if report.Analysis == nil {
		return statScore
	}
	analysisScore := (report.Analysis.IntentionalPressure + report.Analysis.RhythmIntent + report.Analysis.VoiceCoherence + report.Analysis.ParagraphPacing + report.Analysis.LanguageFreshness) / 5 * 10
	return statScore*0.6 + analysisScore*0.4
}

func languageLayerOverallScore(reports []StyleConsistencyReport) float64 {
	if len(reports) == 0 {
		return 100
	}
	var total float64
	for _, r := range reports {
		total += computeLanguageScore(r)
	}
	return round2(total / float64(len(reports)))
}

func styleAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// generateLanguageAnalysisOverlay attempts to produce LLM-as-judge analysis overlays
// for each chapter. When no LLM is available, it returns nil overlays (deterministic-only mode).
func (p *Plugin) generateLanguageAnalysisOverlay(ctx context.Context, reports []StyleConsistencyReport) []*LanguageAnalysisOverlay {
	// Try to get LLM with system prompt support
	llm, ok := p.llm.(APILLMWithSystemPrompt)
	if !ok {
		// No LLM — return nil overlays for all chapters (deterministic-only)
		overlays := make([]*LanguageAnalysisOverlay, len(reports))
		return overlays
	}

	overlays := make([]*LanguageAnalysisOverlay, len(reports))
	for i, report := range reports {
		overlay, err := generateSingleChapterOverlay(ctx, llm, report)
		if err != nil {
			// LLM call failed — leave as nil (deterministic fallback per chapter)
			overlays[i] = nil
			continue
		}
		overlays[i] = overlay
	}
	return overlays
}

// generateSingleChapterOverlay calls LLM-as-judge to produce an analysis overlay
// for a single chapter's language signals. Returns nil on any error (fallback to deterministic).
func generateSingleChapterOverlay(ctx context.Context, llm APILLMWithSystemPrompt, report StyleConsistencyReport) (*LanguageAnalysisOverlay, error) {
	systemPrompt := `You are a literary style judge evaluating Chinese prose.
Given a chapter's statistical language signals, provide qualitative analysis scores (0.0-1.0) for:
- intentional_pressure: whether sentence length variation feels intentional vs random
- rhythm_intent: whether rhythm changes serve narrative purpose
- voice_coherence: whether narrative voice stays coherent across the chapter
- paragraph_pacing: whether paragraph breaks support pacing intent
- language_freshness: whether language avoids fatigue patterns

Output ONLY valid JSON with these 5 float fields. No explanation.`

	userPrompt := fmt.Sprintf(`Chapter %d statistical signals:
sentence_pressure: %.4f (ratio of 12-55 char sentences)
rhythm_control: %.4f (ratio of sentences with length change >= 6 chars)
paragraph_breath: %.4f (ratio of paragraphs with 1-6 sentences)
voice_stability: %.4f (1 - meta-language and psych/action imbalance)
language_fatigue: %.4f (repetition and filler word density)

Return a JSON object with: intentional_pressure, rhythm_intent, voice_coherence, paragraph_pacing, language_freshness`,
		report.Chapter, report.SentencePressure, report.RhythmControl, report.ParagraphBreath, report.VoiceStability, report.LanguageFatigue)

	response, err := llm.GenerateWithSystemPrompt(ctx, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}

	var overlay LanguageAnalysisOverlay
	if err := json.Unmarshal([]byte(response), &overlay); err != nil {
		return nil, fmt.Errorf("unmarshal overlay: %w", err)
	}
	// Clamp values to [0, 1]
	overlay.IntentionalPressure = clamp01(overlay.IntentionalPressure)
	overlay.RhythmIntent = clamp01(overlay.RhythmIntent)
	overlay.VoiceCoherence = clamp01(overlay.VoiceCoherence)
	overlay.ParagraphPacing = clamp01(overlay.ParagraphPacing)
	overlay.LanguageFreshness = clamp01(overlay.LanguageFreshness)
	return &overlay, nil
}
