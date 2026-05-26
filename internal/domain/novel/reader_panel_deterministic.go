package noveldomain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const deterministicReaderConfidence = 0.5

// DeterministicReaderPanel generates conservative reader-panel signals from
// prose features when an LLM reader is unavailable or intentionally skipped.
type DeterministicReaderPanel struct {
	StyleReports map[int]StyleConsistencyReport
	Confidence   float64
}

// NewDeterministicReaderPanel builds a deterministic reader panel with optional
// style consistency reports. When review is nil, EvaluateChapter falls back to
// direct prose analysis.
func NewDeterministicReaderPanel(review *StyleConsistencyReview) DeterministicReaderPanel {
	panel := DeterministicReaderPanel{Confidence: deterministicReaderConfidence}
	if review != nil && len(review.ChapterReports) > 0 {
		panel.StyleReports = make(map[int]StyleConsistencyReport, len(review.ChapterReports))
		for _, report := range review.ChapterReports {
			panel.StyleReports[report.Chapter] = report
		}
	}
	return panel
}

// EvaluateChapter returns static reader findings for a single chapter. Empty
// prose intentionally produces no findings and no panic.
func (p DeterministicReaderPanel) EvaluateChapter(chapter ChapterDef, prose string) ReaderSignalSummary {
	prose = strings.TrimSpace(prose)
	summary := ReaderSignalSummary{
		ReaderRisk:       "low",
		ReaderConfidence: "medium",
		Fallbacks:        []string{fmt.Sprintf("deterministic_reader_panel:confidence=%.1f", deterministicReaderConfidence)},
	}
	if prose == "" {
		return summary
	}

	chapterID := formatReaderChapterID(chapter)
	addIssue := func(text string) {
		summary.Findings = append(summary.Findings, ReaderFinding{
			Source:     "reader_panel_deterministic",
			Chapter:    chapterID,
			Type:       ObservationIssue,
			Severity:   "minor",
			Confidence: "medium",
			Text:       text,
		})
	}

	if utf8.RuneCountInString(prose) < 5000 {
		addIssue("pacing: 可能在关键场景处不够充分展开")
	}

	if report, ok := p.StyleReports[chapter.Number]; ok {
		p.evaluateFromStyleReport(report, addIssue)
	} else {
		p.evaluateFromProse(prose, addIssue)
	}

	summary.ReaderDebt = len(summary.Findings)
	if len(summary.Findings) >= 3 {
		summary.ReaderRisk = "medium"
	}
	return summary
}

func (p DeterministicReaderPanel) evaluateFromStyleReport(report StyleConsistencyReport, addIssue func(string)) {
	// --- voice ---
	if report.DialogueRatio > 0.6 {
		addIssue("voice: 对话偏多")
	}
	if report.VoiceStability < 0.5 {
		addIssue("voice: 叙述声音不稳定")
	}
	if report.NarrativeDistanceDrift > 0.5 {
		addIssue("voice: 叙事距离漂移过大")
	}

	// --- silence / body ---
	if report.SomaticDensity < 0.05 && styleReportMentionsSilence(report) {
		addIssue("silence: 沉默缺乏身体锚点")
	}

	// --- fatigue ---
	if report.LanguageFatigue >= 0.35 || report.RepetitionRisk > 0.3 {
		addIssue("fatigue: 语言疲劳")
	}

	// --- rhythm ---
	if report.SentencePressure > 0.4 {
		addIssue("rhythm: 句子压力过高，节奏急促")
	} else if report.SentencePressure < 0.08 {
		addIssue("rhythm: 句子过于单调平铺")
	}
	if report.RhythmControl < 0.5 {
		addIssue("rhythm: 节奏控制薄弱")
	}

	// --- pacing ---
	if report.ParagraphBreath < 0.3 {
		addIssue("pacing: 段落呼吸不足，信息密度过高")
	}

	// --- depth ---
	if report.PsychologicalDensity < 0.05 {
		addIssue("depth: 心理密度不足，人物内心描写薄弱")
	}
	if report.SensoryDensity < 0.05 {
		addIssue("depth: 感官密度不足")
	}
	if report.ActionDensity < 0.02 {
		addIssue("pacing: 动作密度过低，场景趋于静态")
	}
}

func (p DeterministicReaderPanel) evaluateFromProse(prose string, addIssue func(string)) {
	if quotedRuneRatio(prose) > 0.6 {
		addIssue("voice: 对话偏多")
	}
	if hasSilenceMarker(prose) && !hasEmbodiedEvidence(prose) {
		addIssue("silence: 沉默缺乏身体锚点")
	}
	if hasShortParagraphRepetition(prose) {
		addIssue("fatigue: 语言疲劳")
	}

	// --- rhythm from prose ---
	avgSentenceLen := avgSentenceRuneCount(prose)
	if avgSentenceLen > 120 {
		addIssue("rhythm: 平均句子偏长")
	} else if avgSentenceLen < 15 && len([]rune(prose)) > 2000 {
		addIssue("rhythm: 句子碎片化严重")
	}

	// --- pacing from prose ---
	paragraphs := splitReaderParagraphs(prose)
	totalRunes := utf8.RuneCountInString(prose)
	if len(paragraphs) > 0 && totalRunes > 0 {
		avgParaLen := float64(totalRunes) / float64(len(paragraphs))
		if avgParaLen > 500 {
			addIssue("pacing: 段落密度过低，可能存在信息堆砌")
		}
	}

	// --- depth from prose ---
	if totalRunes > 1000 && !hasSensoryMarker(prose) {
		addIssue("depth: 缺乏感官描写")
	}
	if totalRunes > 2000 && hasExclamationOveruse(prose) {
		addIssue("voice: 感叹号过多，可能削弱克制余味")
	}

	// --- object (v0.5.1-P0-2): check for core novel objects in long prose ---
	if totalRunes > 2000 && !containsAnyMarker(prose, coreObjectMarkersForReader) {
		addIssue("object: 长段落中未提及核心物件（保温杯/伞/日记本/药方/砂锅）")
	}

	// --- motif (v0.5.1-P0-2): check for core thematic motifs ---
	if totalRunes > 2000 && !containsAnyMarker(prose, coreMotifMarkersForReader) {
		addIssue("motif: 长段落中缺乏核心母题（中药味/苦/沉默/距离）")
	}
}

func formatReaderChapterID(chapter ChapterDef) string {
	if chapter.Number > 0 {
		return fmt.Sprintf("ch%02d", chapter.Number)
	}
	if strings.TrimSpace(chapter.Title) != "" {
		return strings.TrimSpace(chapter.Title)
	}
	return "chapter"
}

func styleReportMentionsSilence(report StyleConsistencyReport) bool {
	for _, note := range report.Notes {
		if hasSilenceMarker(note) {
			return true
		}
	}
	return false
}

func quotedRuneRatio(text string) float64 {
	total := 0
	quoted := 0
	inQuote := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		switch r {
		case '“', '「', '『':
			inQuote = true
			continue
		case '”', '」', '』':
			inQuote = false
			continue
		case '"':
			inQuote = !inQuote
			continue
		}
		total++
		if inQuote {
			quoted++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(quoted) / float64(total)
}

var silenceMarkersForReader = []string{"沉默", "安静", "无声", "不说话", "没说话", "没有说话", "缄默", "静默"}
var embodiedEvidenceMarkersForReader = []string{"疼", "咳", "发冷", "发热", "胃", "呼吸", "手指", "掌心", "喉咙", "眼眶", "心口", "肩", "背", "胸口", "低头", "抬头", "握", "攥", "看着", "避开", "转身", "脚步", "停住"}

func hasSilenceMarker(text string) bool {
	return containsAnyMarker(text, silenceMarkersForReader)
}

func hasEmbodiedEvidence(text string) bool {
	return containsAnyMarker(text, embodiedEvidenceMarkersForReader)
}

func containsAnyMarker(text string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func hasShortParagraphRepetition(text string) bool {
	paragraphs := splitReaderParagraphs(text)
	for _, paragraph := range paragraphs {
		if paragraphHasRepeatedToken(paragraph) || paragraphHasRepeatedPhrase(paragraph) {
			return true
		}
	}
	return false
}

func splitReaderParagraphs(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		trimmed := strings.TrimSpace(field)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 && strings.TrimSpace(text) != "" {
		out = append(out, strings.TrimSpace(text))
	}
	return out
}

func paragraphHasRepeatedToken(paragraph string) bool {
	counts := map[string]int{}
	for _, token := range strings.FieldsFunc(paragraph, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || strings.ContainsRune("，。！？；：、“”‘’（）《》…—,.!?;:\"'()[]{}", r)
	}) {
		token = strings.TrimSpace(token)
		if utf8.RuneCountInString(token) < 2 {
			continue
		}
		counts[token]++
		if counts[token] >= 3 {
			return true
		}
	}
	return false
}

func paragraphHasRepeatedPhrase(paragraph string) bool {
	runes := normalizeReaderRunes(paragraph)
	if len(runes) < 6 {
		return false
	}
	for size := 2; size <= 4; size++ {
		counts := map[string]int{}
		for i := 0; i+size <= len(runes); i++ {
			phrase := string(runes[i : i+size])
			if phraseHasOnlyStopRunes(phrase) {
				continue
			}
			counts[phrase]++
			if counts[phrase] >= 3 {
				return true
			}
		}
	}
	return false
}

func normalizeReaderRunes(text string) []rune {
	out := make([]rune, 0, utf8.RuneCountInString(text))
	for _, r := range text {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || strings.ContainsRune("，。！？；：、“”‘’（）《》…—,.!?;:\"'()[]{}", r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func phraseHasOnlyStopRunes(phrase string) bool {
	for _, r := range phrase {
		if !strings.ContainsRune("的是了在和也就都而及与或", r) {
			return false
		}
	}
	return true
}

// avgSentenceRuneCount estimates the average sentence length in runes.
func avgSentenceRuneCount(text string) float64 {
	sentences := strings.FieldsFunc(text, func(r rune) bool {
		return strings.ContainsRune("。！？……\n", r)
	})
	if len(sentences) == 0 {
		return 0
	}
	total := 0
	for _, s := range sentences {
		total += utf8.RuneCountInString(strings.TrimSpace(s))
	}
	return float64(total) / float64(len(sentences))
}

var sensoryMarkersForReader = []string{
	"药味", "中药", "苦", "甜", "冷", "热", "风", "雨", "雪",
	"光", "暗", "香", "味道", "声音", "发冷", "发热",
}

// hasSensoryMarker checks whether the prose contains any sensory-rich words.
func hasSensoryMarker(text string) bool {
	return containsAnyMarker(text, sensoryMarkersForReader)
}

// hasExclamationOveruse checks whether exclamation marks appear too frequently.
func hasExclamationOveruse(text string) bool {
	runeCount := utf8.RuneCountInString(text)
	if runeCount == 0 {
		return false
	}
	exclCount := strings.Count(text, "！") + strings.Count(text, "!")
	return float64(exclCount)/float64(runeCount) > 0.008
}

// coreObjectMarkersForReader lists the novel's canonical objects. Used by
// evaluateFromProse to check object presence in chapter prose.
var coreObjectMarkersForReader = []string{
	"保温杯", "伞", "日记本", "药方", "砂锅", "磁带", "保温",
}

// coreMotifMarkersForReader lists the novel's core thematic motifs. Used by
// evaluateFromProse to check motif presence in chapter prose.
var coreMotifMarkersForReader = []string{
	"中药味", "药味", "苦", "沉默", "距离", "安静",
}

// buildDeterministicReviewFromPanel constructs a ReaderPanelReview by iterating
// every chapter through a deter ministic panel. Unlike the bare prose fallback in
// reader_panel_llm.go, this path receives StyleReports when available, producing
// richer findings.
func buildDeterministicReviewFromPanel(panel DeterministicReaderPanel, chapters []ChapterDef, chapterTexts []string) *ReaderPanelReview {
	review := &ReaderPanelReview{
		NovelID:       "bing-yang-yang-de-zhong-yao-wei",
		Deterministic: true,
		Version:       ReaderPanelVersion,
		Fallbacks:     []string{"deterministic_reader_panel"},
	}
	perspectives := DefaultPerspectives()
	review.Perspectives = make([]PerspectiveReview, len(perspectives))
	for i, pp := range perspectives {
		review.Perspectives[i] = PerspectiveReview{Perspective: pp}
	}
	for i, chapter := range chapters {
		prose := ""
		if i < len(chapterTexts) {
			prose = chapterTexts[i]
		}
		summary := panel.EvaluateChapter(chapter, prose)
		for _, finding := range summary.Findings {
			obs := ReaderObservation{
				Type:       finding.Type,
				Chapter:    finding.Chapter,
				Text:       finding.Text,
				Severity:   finding.Severity,
				Confidence: finding.Confidence,
			}
			review.Perspectives[0].Observations = append(review.Perspectives[0].Observations, obs)
		}
	}
	return review
}
