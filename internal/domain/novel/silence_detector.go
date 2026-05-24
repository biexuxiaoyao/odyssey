package noveldomain

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

// ═══════════════════════════════════════════════════════════════
// silence_detector.go — 沉默/停顿检测算法（纯文本处理，无 LLM）
//
// Design philosophy: Negative space in BE literature manifests as
// measurable text patterns — withheld speech verbs, action substitution
// after emotional prompts, paragraph rhythm breaks, and somatic stillness
// descriptions. These can all be detected via keyword/pattern matching
// against the Chinese text, no ML required.
//
// The detectors below are intentionally heuristic — they produce
// probabilities and scores, not certainties. Human review of detected
// instances is always available via the ContextWindow field.
// ═══════════════════════════════════════════════════════════════

// ─────────────────────────────────────────────────────────────
// 1. Dialogic Silence Detector (对话沉默检测器)
//
// Detects when characters choose not to speak, are interrupted,
// or replace expected verbal responses with physical action.
// ─────────────────────────────────────────────────────────────

// silenceVerbPatterns are verbs/phrases that explicitly indicate withheld speech.
var silenceVerbPatterns = []string{
	"沉默", "没说", "没有说话", "没说话",
	"顿住", "顿了一下", "顿住了",
	"欲言又止", "张了张嘴", "话到嘴边",
	"把话咽回去", "改口", "转开话题",
	"没有回答", "不回答", "没有回应",
	"没再说下去", "没说下去", "没继续",
	"话音断了", "声音低下去", "尾音消失在",
	"后半句吞了回去", "最后一个字没说出来",
}

// interruptionPatterns indicate conversation cut off mid-flow.
var interruptionPatterns = []string{
	"说到一半", "没说完", "被打断",
	"话说一半", "半句话", "没等她说完",
	"没等他说完", "咽了回去", "没说完就走了",
}

// actionReplacements are physical actions that commonly substitute for speech.
// Format: (phrase => interpretation as silence)
var actionReplacements = []struct {
	pattern string
	context string // human-readable label for what was not said
}{
	{"转身", "转身代替回应"},
	{"低下头", "低头代替说话"},
	{"低头走", "低头走开代替回答"},
	{"走开了", "走开代替对话"},
	{"走开", "走开代替对话"},
	{"扭过头", "扭头代替回应"},
	{"别过脸", "别过脸代替回答"},
	{"关窗", "关窗代替交流"},
	{"把窗关了", "关窗代替交流"},
	{"翻扣在桌上", "翻扣动作代替言语"},
	{"锁屏", "锁屏代替回复"},
	{"把手机翻扣", "翻扣手机代替回应"},
	{"没有回头", "不回头代替告别"},
	{"没回头", "没回头代替告别"},
	{"没看镜头", "目光回避代替表达"},
}

// emotionalPrompts are triggers that would normally elicit a verbal response.
// After these, if the response is a physical action (not speech), it's a silence.
var emotionalPromptPatterns = []string{
	"你听到了没有", "你听见了吗",
	"你在不在听", "你在听吗",
	"为什么", "你怎么了", "你还好吗",
	"你在哪", "你去哪", "你去哪儿",
	"你找我", "你等一下",
	"你问过她吗", "你问过我吗",
	"你喜欢", "你爱",
	"你是不是在躲我",
	"你去找她", "你去找他",
	"你知道吗", "你知道不知道",
}

// DetectDialogicSilence scans text for withheld speech patterns.
func DetectDialogicSilence(text string) []SilenceInstance {
	var instances []SilenceInstance
	runes := []rune(text)

	// Category 1: explicit silence verbs
	for _, verb := range silenceVerbPatterns {
		addInstancesForPattern(runes, verb, SilenceCatDialogic, "explicit_silence_verb", &instances)
	}

	// Category 2: interruptions
	for _, pattern := range interruptionPatterns {
		addInstancesForPattern(runes, pattern, SilenceCatDialogic, "interruption", &instances)
	}

	// Category 3: action substitutions near emotional prompts
	instances = append(instances, detectActionSubstitutions(runes)...)

	// Category 4: response replaced by action (within the same sentence/clause)
	instances = append(instances, detectReplacementActions(runes)...)

	// Deduplicate overlapping instances (same offset within ±20 runes)
	instances = deduplicateInstances(instances, 20)

	// Score relevance
	for i := range instances {
		instances[i].RelevanceScore = scoreDialogicRelevance(instances[i])
	}

	return instances
}

// detectActionSubstitutions finds emotional prompts followed by physical action
// instead of speech within a short window (±100 runes).
func detectActionSubstitutions(runes []rune) []SilenceInstance {
	var instances []SilenceInstance

	for _, prompt := range emotionalPromptPatterns {
		promptRunes := []rune(prompt)
		for i := 0; i <= len(runes)-len(promptRunes); i++ {
			if !runesMatch(runes[i:], promptRunes) {
				continue
			}
			// Look ahead up to 100 runes for speech markers vs action markers
			end := i + len(promptRunes) + 100
			if end > len(runes) {
				end = len(runes)
			}
			windowRunes := runes[i+len(promptRunes) : end]
			window := string(windowRunes)

			// Check if speech follows (quotes, 说) — if so, this is NOT a silence
			if hasSpeechResponse(window) {
				continue
			}

			// Check if a silence-action follows
			for _, action := range actionReplacements {
				actionRunes := []rune(action.pattern)
				for j := 0; j <= len(windowRunes)-len(actionRunes); j++ {
					if runesMatch(windowRunes[j:], actionRunes) {
						ctxStart := i - 40
						if ctxStart < 0 {
							ctxStart = 0
						}
						ctxEnd := i + len(promptRunes) + j + len(actionRunes) + 40
						if ctxEnd > len(runes) {
							ctxEnd = len(runes)
						}
						instances = append(instances, SilenceInstance{
							Category:         SilenceCatDialogic,
							Offset:           i + len(promptRunes) + j,
							MatchedPattern:   action.pattern,
							ContextWindow:    string(runes[ctxStart:ctxEnd]),
							EmotionalContext: fmt.Sprintf("对「%s」的回应是%s：%s", prompt, action.pattern, action.context),
						})
						break
					}
				}
			}
		}
	}

	return instances
}

// detectReplacementActions finds standalone action-replacement patterns.
// These are physical actions that occur at dialogue-expected positions
// (after a question mark or emotional beat) without preceding speech.
func detectReplacementActions(runes []rune) []SilenceInstance {
	var instances []SilenceInstance

	// Find sentences ending with ？ that are followed (within 60 runes) by
	// action-replacement patterns without intervening 说/问/回答
	sentenceEnds := findSentenceBoundaries(runes)
	type questionEnd struct {
		offset int
		char   rune
	}

	var questions []questionEnd
	for _, end := range sentenceEnds {
		if runes[end] == '？' || runes[end] == '?' {
			questions = append(questions, questionEnd{offset: end, char: runes[end]})
		}
	}

	for _, q := range questions {
		windowEnd := q.offset + 80
		if windowEnd > len(runes) {
			windowEnd = len(runes)
		}
		// Skip if there's a speech verb between question and action
		window := string(runes[q.offset:windowEnd])

		for _, action := range actionReplacements {
			actionIdx := strings.Index(window, action.pattern)
			if actionIdx < 0 {
				continue
			}
			// Check if speech verb exists before the action in this window
			preAction := window[:actionIdx]
			if hasSpeechVerbIn(preAction) {
				continue
			}
			ctxStart := q.offset - 30
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := q.offset + actionIdx + len([]rune(action.pattern)) + 30
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			instances = append(instances, SilenceInstance{
				Category:         SilenceCatDialogic,
				Offset:           q.offset + actionIdx,
				MatchedPattern:   action.pattern,
				ContextWindow:    string(runes[ctxStart:ctxEnd]),
				EmotionalContext: action.context,
			})
			break // one question -> one action match
		}
	}

	return instances
}

// hasSpeechResponse checks if the window contains speech markers.
func hasSpeechResponse(window string) bool {
	speechMarkers := []string{"说", "问", "回答", "答", "道", "喊", "叫", "告诉"}
	for _, m := range speechMarkers {
		if strings.Contains(window, m) {
			return true
		}
	}
	return false
}

// hasSpeechVerbIn checks if speech markers appear in text.
func hasSpeechVerbIn(text string) bool {
	speechMarkers := []string{"说", "问", "回答", "答", "道", "喊", "叫", "告诉", "讲"}
	for _, m := range speechMarkers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// scoreDialogicRelevance assigns 0-1 based on how significant the silence is.
func scoreDialogicRelevance(inst SilenceInstance) float64 {
	score := 0.5 // base

	// Higher if near emotional prompt
	for _, ep := range emotionalPromptPatterns {
		if strings.Contains(inst.ContextWindow, ep) {
			score += 0.3
			break
		}
	}

	// Higher if involves key characters
	keyChars := []string{"江辞", "宋晚", "苏念北"}
	for _, c := range keyChars {
		if strings.Contains(inst.ContextWindow, c) {
			score += 0.1
		}
	}

	if score > 1.0 {
		score = 1.0
	}
	return score
}

// ─────────────────────────────────────────────────────────────
// 2. Somatic Silence Detector (身体沉默检测器)
//
// Detects physical stillness, breathing changes, and gaze-without-speech
// as emotional signals.
// ─────────────────────────────────────────────────────────────

// stillnessVerbs indicate physical pause/immobility.
var stillnessVerbs = []string{
	"站着", "靠着", "坐着", "望着", "呆站着",
	"一动不动", "没有动", "没动",
	"僵住了", "钉在那里", "定住了",
	"站了很久", "坐了很久", "站了一秒",
	"靠在门框上", "靠着栏杆", "靠着墙",
	"停住了", "停了", "停了很久",
}

// breathingDescriptors indicate emotional state through breath.
var breathingDescriptors = []string{
	"屏住呼吸", "深吸一口气", "深吸气", "深呼吸",
	"呼吸声很重", "喘息", "喘不上气",
	"气没喘匀", "闭气", "呼气", "长长地呼出一口气",
	"呼吸一滞", "透不过气", "憋着一口气",
}

// gazeWithoutSpeech indicates looking without verbal response.
var gazeWithoutSpeech = []string{
	"看着窗外", "望着窗外",
	"看着远处", "望着远处",
	"看着天花板", "盯着天花板",
	"看着地上的", "望着她的背影",
	"看着他的背影", "望着他",
	"盯着", "凝视", "注视着",
}

// DetectSomaticSilence scans text for physical stillness as emotional signal.
func DetectSomaticSilence(text string) []SilenceInstance {
	var instances []SilenceInstance
	runes := []rune(text)

	for _, verb := range stillnessVerbs {
		addInstancesForPattern(runes, verb, SilenceCatSomatic, "stillness", &instances)
	}

	for _, breath := range breathingDescriptors {
		addInstancesForPattern(runes, breath, SilenceCatSomatic, "breathing_change", &instances)
	}

	// Gaze with context: only count as silence if no speech follows within 30 runes
	for _, gaze := range gazeWithoutSpeech {
		gazeRunes := []rune(gaze)
		for i := 0; i <= len(runes)-len(gazeRunes); i++ {
			if !runesMatch(runes[i:], gazeRunes) {
				continue
			}
			// Check next 30 runes for speech
			checkEnd := i + len(gazeRunes) + 30
			if checkEnd > len(runes) {
				checkEnd = len(runes)
			}
			following := string(runes[i+len(gazeRunes) : checkEnd])
			if hasSpeechVerbIn(following) {
				continue // gaze followed by speech — not silence
			}
			ctxStart := i - 30
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := checkEnd
			instances = append(instances, SilenceInstance{
				Category:       SilenceCatSomatic,
				Offset:         i,
				MatchedPattern: gaze,
				ContextWindow:  string(runes[ctxStart:ctxEnd]),
				RelevanceScore: 0.6,
			})
		}
	}

	instances = deduplicateInstances(instances, 15)

	for i := range instances {
		if instances[i].Category == SilenceCatSomatic {
			// Breathing changes score higher — they indicate suppressed emotion
			for _, breath := range breathingDescriptors {
				if strings.Contains(instances[i].MatchedPattern, breath) || strings.Contains(instances[i].ContextWindow, breath) {
					instances[i].RelevanceScore = 0.8
					break
				}
			}
		}
	}

	return instances
}

// ─────────────────────────────────────────────────────────────
// 3. Paragraph Rhythm Analyzer (段落节奏分析器)
//
// Computes paragraph-length statistics and detects structural silence
// through rhythm breaks — long-to-short transitions, isolated short
// paragraphs, and chapter-ending trailing.
// ─────────────────────────────────────────────────────────────

// ParagraphRhythm contains computed rhythm metrics for a chapter.
type ParagraphRhythm struct {
	ParagraphLengths       []int // character count per paragraph
	MeanLength             float64
	StdDev                 float64
	ShortBurstCount        int  // sequences of 3+ consecutive short (<30 char) paragraphs
	LongToShortTransitions int  // long (>100 char) -> short (<30 char) transitions
	TrailingSilence        bool // last paragraph is significantly shorter than average
	OpeningSilence         bool // first paragraph is short, establishing quiet
}

const (
	shortParagraphThreshold = 30  // runes
	longParagraphThreshold  = 100 // runes
	burstWindow             = 3   // consecutive short paragraphs to count as burst
)

// AnalyzeParagraphRhythm computes rhythm metrics from chapter text.
func AnalyzeParagraphRhythm(text string) ParagraphRhythm {
	paras := splitParagraphs(text)
	if len(paras) == 0 {
		return ParagraphRhythm{}
	}

	lengths := make([]int, len(paras))
	total := 0
	for i, para := range paras {
		lengths[i] = len([]rune(strings.TrimSpace(para)))
		total += lengths[i]
	}

	mean := float64(total) / float64(len(paras))

	// Standard deviation
	var sumSqDiff float64
	for _, l := range lengths {
		diff := float64(l) - mean
		sumSqDiff += diff * diff
	}
	stdDev := math.Sqrt(sumSqDiff / float64(len(paras)))

	// Burst detection: 3+ consecutive short paragraphs
	burstCount := 0
	consecutive := 0
	for _, l := range lengths {
		if l < shortParagraphThreshold {
			consecutive++
			if consecutive >= burstWindow {
				burstCount++
			}
		} else {
			consecutive = 0
		}
	}

	// Long-to-short transitions
	ltTransitions := 0
	for i := 1; i < len(lengths); i++ {
		if lengths[i-1] > longParagraphThreshold && lengths[i] < shortParagraphThreshold {
			ltTransitions++
		}
	}

	// Trailing silence: last paragraph < 0.4 * mean
	trailing := false
	if len(lengths) > 0 && float64(lengths[len(lengths)-1]) < mean*0.4 {
		trailing = true
	}

	// Opening silence: first paragraph < 0.5 * mean
	opening := false
	if len(lengths) > 0 && float64(lengths[0]) < mean*0.5 {
		opening = true
	}

	return ParagraphRhythm{
		ParagraphLengths:       lengths,
		MeanLength:             mean,
		StdDev:                 stdDev,
		ShortBurstCount:        burstCount,
		LongToShortTransitions: ltTransitions,
		TrailingSilence:        trailing,
		OpeningSilence:         opening,
	}
}

// DetectStructuralSilence converts rhythm analysis into SilenceInstance records.
func DetectStructuralSilence(text string, rhythm ParagraphRhythm) []SilenceInstance {
	var instances []SilenceInstance
	runes := []rune(text)

	paras := splitParagraphs(text)
	offset := 0

	// Record each long-to-short transition
	for i := 1; i < len(paras); i++ {
		offset += len([]rune(paras[i-1]))
		prevLen := len([]rune(strings.TrimSpace(paras[i-1])))
		currLen := len([]rune(strings.TrimSpace(paras[i])))
		if prevLen > longParagraphThreshold && currLen < shortParagraphThreshold {
			ctxStart := offset - 40
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := offset + currLen + 40
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			instances = append(instances, SilenceInstance{
				Category:       SilenceCatStructural,
				Offset:         offset,
				MatchedPattern: "long_to_short_transition",
				ContextWindow:  string(runes[ctxStart:ctxEnd]),
				RelevanceScore: 0.5,
			})
		}
	}

	// Burst regions
	offset = 0
	consecutive := 0
	burstStart := 0
	for i, para := range paras {
		pLen := len([]rune(strings.TrimSpace(para)))
		if pLen < shortParagraphThreshold {
			if consecutive == 0 {
				burstStart = offset
			}
			consecutive++
			if consecutive == burstWindow {
				ctxStart := burstStart - 30
				if ctxStart < 0 {
					ctxStart = 0
				}
				ctxEnd := offset + pLen + 30
				if ctxEnd > len(runes) {
					ctxEnd = len(runes)
				}
				instances = append(instances, SilenceInstance{
					Category:       SilenceCatStructural,
					Offset:         burstStart,
					MatchedPattern: fmt.Sprintf("short_para_burst_%d", consecutive),
					ContextWindow:  string(runes[ctxStart:ctxEnd]),
					RelevanceScore: 0.7,
				})
			}
		} else {
			consecutive = 0
		}
		offset += len([]rune(para))
		if i < len(paras)-1 {
			// add paragraph break rune
		}
	}

	return instances
}

// ─────────────────────────────────────────────────────────────
// 4. Narrative Silence Detector (叙事留白检测器)
//
// Detects what the narrator chooses NOT to describe — time jumps
// skipping emotional processing, events shown through consequence.
// ─────────────────────────────────────────────────────────────

// timeJumpMarkers indicate narrative time compression skipping emotion.
var timeJumpMarkers = []string{
	"几天后", "几周后", "几个月后", "那年秋天",
	"第二天", "第二天早上", "那天晚上",
	"后来", "后来的事", "从那以后",
	"时间过去", "不知过了多久", "转眼",
	"到了", "等到", "再后来",
}

// consequenceWithoutCause indicates events shown through result only.
var consequenceMarkers = []string{
	"她不知道", "他不知道", "没人知道",
	"没人告诉", "没有人说", "谁都没有",
	"没有人注意到", "没有人看到",
}

// DetectNarrativeSilence finds narrative gaps and withheld explanations.
func DetectNarrativeSilence(text string) []SilenceInstance {
	var instances []SilenceInstance
	runes := []rune(text)

	// Time jumps: flag if they skip an emotional processing beat
	for _, marker := range timeJumpMarkers {
		addInstancesForPattern(runes, marker, SilenceCatNarrative, "time_jump", &instances)
	}

	// Consequence without cause
	for _, marker := range consequenceMarkers {
		addInstancesForPattern(runes, marker, SilenceCatNarrative, "withheld_knowledge", &instances)
	}

	// "什么都不知道" / "什么都没说" patterns — the "nothing" that carries weight
	nothingPatterns := []string{
		"什么都不知道", "什么都没说", "什么也没说",
		"什么都说不出来", "不知道说什么",
		"一个字都没说", "一句话没说",
	}
	for _, pattern := range nothingPatterns {
		addInstancesForPattern(runes, pattern, SilenceCatNarrative, "narrative_nothing", &instances)
	}

	for i := range instances {
		instances[i].RelevanceScore = 0.6
	}

	return instances
}

// ─────────────────────────────────────────────────────────────
// 5. Dialogue Percentage Calculator
//
// Estimates what fraction of chapter text is dialogue, using Chinese
// quotation marks and speech verbs as indicators.
// ─────────────────────────────────────────────────────────────

// ChineseQuotePairs: 「」 and "" and ” and 『』
var dialogueOpeners = []rune{'「', '"', '\'', '『', '"', '"'}
var dialogueClosers = []rune{'」', '"', '\'', '』', '"', '"'}

// CalculateDialoguePercentage estimates the percentage of text inside quotation marks.
func CalculateDialoguePercentage(text string) float64 {
	runes := []rune(text)
	if len(runes) == 0 {
		return 0
	}

	inQuote := false
	var quoteChar rune
	dialogueChars := 0

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if inQuote {
			dialogueChars++
		}
		if r == '「' || r == '『' {
			inQuote = true
			quoteChar = r
		} else if r == '"' {
			if inQuote && quoteChar == '"' {
				inQuote = false
			} else if !inQuote {
				inQuote = true
				quoteChar = '"'
			}
		} else if r == '」' && inQuote && quoteChar == '「' {
			inQuote = false
		} else if r == '』' && inQuote && quoteChar == '『' {
			inQuote = false
		}
	}

	return float64(dialogueChars) / float64(len(runes))
}

// CountSaid counts all direct occurrences of the speech verb "说" in text.
func CountSaid(text string) int {
	return strings.Count(text, "说")
}

// ─────────────────────────────────────────────────────────────
// 6. Silence Distribution Analyzer
//
// Checks that silence instances are distributed across the chapter,
// not clustered in a single section. Returns a cluster score: 1.0 =
// perfectly even, < 0.5 = concerningly clustered.
// ─────────────────────────────────────────────────────────────

// ComputeClusterScore calculates how evenly silence instances are distributed.
// Divides the text into N equal segments and checks the variance of counts.
func ComputeClusterScore(text string, instances []SilenceInstance) float64 {
	if len(instances) == 0 {
		return 1.0
	}

	runes := []rune(text)
	totalLen := len(runes)
	if totalLen == 0 {
		return 1.0
	}

	segments := 5
	segmentLen := totalLen / segments
	if segmentLen == 0 {
		return 1.0
	}

	counts := make([]int, segments)
	for _, inst := range instances {
		seg := inst.Offset / segmentLen
		if seg >= segments {
			seg = segments - 1
		}
		counts[seg]++
	}

	// Mean count per segment
	mean := float64(len(instances)) / float64(segments)
	if mean == 0 {
		return 1.0
	}

	// Variance / max possible variance
	var sumSqDiff float64
	for _, c := range counts {
		diff := float64(c) - mean
		sumSqDiff += diff * diff
	}
	variance := sumSqDiff / float64(segments)

	// Max variance: all instances in one segment
	maxVariance := float64(len(instances)*len(instances)) * float64(segments-1) / float64(segments*segments)
	if maxVariance == 0 {
		return 1.0
	}

	clusterScore := 1.0 - math.Sqrt(variance/maxVariance)
	if clusterScore < 0 {
		clusterScore = 0
	}
	return clusterScore
}

// ─────────────────────────────────────────────────────────────
// 7. Aggregation: Full Chapter Analysis
// ─────────────────────────────────────────────────────────────

// AnalyzeChapterSilence performs all silence detection and returns ChapterMetrics.
func AnalyzeChapterSilence(chapterNum int, title string, text string) SilenceChapterMetrics {
	runes := []rune(text)
	totalLen := float64(len(runes))
	if totalLen == 0 {
		totalLen = 1
	}

	// Run all detectors
	dialogic := DetectDialogicSilence(text)
	somatic := DetectSomaticSilence(text)
	rhythm := AnalyzeParagraphRhythm(text)
	structural := DetectStructuralSilence(text, rhythm)
	narrative := DetectNarrativeSilence(text)

	allInstances := make([]SilenceInstance, 0, len(dialogic)+len(somatic)+len(structural)+len(narrative))
	allInstances = append(allInstances, dialogic...)
	allInstances = append(allInstances, somatic...)
	allInstances = append(allInstances, structural...)
	allInstances = append(allInstances, narrative...)

	// Sort by offset
	sortInstancesByOffset(allInstances)

	// Compute metrics
	dialoguePct := CalculateDialoguePercentage(text)
	saidCount := CountSaid(text)
	silenceActionCount := len(dialogic)

	// Emotion prompt -> action substitution rate
	emotionPrompts := countEmotionalPrompts(text)
	promptsByAction := countEmotionalPromptsAnsweredByAction(text)

	clusterScore := ComputeClusterScore(text, allInstances)

	metrics := SilenceChapterMetrics{
		ChapterNumber:           chapterNum,
		Title:                   title,
		StructuralCount:         len(structural),
		DialogicCount:           len(dialogic),
		NarrativeCount:          len(narrative),
		SomaticCount:            len(somatic),
		TotalCount:              len(allInstances),
		SilenceDensity:          float64(len(allInstances)) * 1000.0 / totalLen,
		DialogicDensity:         float64(len(dialogic)) * 1000.0 / totalLen,
		ActionSubstitutionRate:  safeDivide(float64(promptsByAction), float64(emotionPrompts)),
		SomaticDensity:          float64(len(somatic)) * 1000.0 / totalLen,
		ParagraphLengthStdDev:   rhythm.StdDev,
		ShortParaBurstCount:     rhythm.ShortBurstCount,
		LongToShortTransitions:  rhythm.LongToShortTransitions,
		DialoguePercentage:      dialoguePct,
		SaidCount:               saidCount,
		SilenceActionRatio:      safeDivide(float64(silenceActionCount), float64(saidCount+1)),
		EmotionalPrompts:        emotionPrompts,
		PromptsAnsweredByAction: promptsByAction,
		ClusterScore:            clusterScore,
		Instances:               allInstances,
	}

	return metrics
}

// ─────────────────────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────────────────────

// addInstancesForPattern finds all occurrences of a pattern in runes and adds instances.
func addInstancesForPattern(runes []rune, pattern string, cat SilenceCategory, matchType string, instances *[]SilenceInstance) {
	pat := []rune(pattern)
	for i := 0; i <= len(runes)-len(pat); i++ {
		if runesMatch(runes[i:], pat) {
			ctxStart := i - 30
			if ctxStart < 0 {
				ctxStart = 0
			}
			ctxEnd := i + len(pat) + 30
			if ctxEnd > len(runes) {
				ctxEnd = len(runes)
			}
			*instances = append(*instances, SilenceInstance{
				Category:       cat,
				Offset:         i,
				MatchedPattern: pattern,
				ContextWindow:  string(runes[ctxStart:ctxEnd]),
			})
		}
	}
}

// runesMatch checks if src starts with pat.
func runesMatch(src, pat []rune) bool {
	if len(src) < len(pat) {
		return false
	}
	for i := range pat {
		if src[i] != pat[i] {
			return false
		}
	}
	return true
}

// deduplicateInstances removes instances whose offsets are within window runes.
func deduplicateInstances(instances []SilenceInstance, window int) []SilenceInstance {
	if len(instances) <= 1 {
		return instances
	}

	sortInstancesByOffset(instances)

	var result []SilenceInstance
	result = append(result, instances[0])
	for i := 1; i < len(instances); i++ {
		last := result[len(result)-1]
		if abs(instances[i].Offset-last.Offset) > window {
			result = append(result, instances[i])
		} else if instances[i].RelevanceScore > last.RelevanceScore {
			// Keep the more relevant one
			result[len(result)-1] = instances[i]
		}
	}
	return result
}

// abs returns absolute value.
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// sortInstancesByOffset sorts in-place by offset.
func sortInstancesByOffset(instances []SilenceInstance) {
	for i := 0; i < len(instances); i++ {
		for j := i + 1; j < len(instances); j++ {
			if instances[i].Offset > instances[j].Offset {
				instances[i], instances[j] = instances[j], instances[i]
			}
		}
	}
}

// splitParagraphs splits text by double newlines.
func splitParagraphs(text string) []string {
	// Normalize: replace \r\n with \n
	text = strings.ReplaceAll(text, "\r\n", "\n")
	// Split on blank lines (consecutive newlines)
	parts := strings.Split(text, "\n\n")
	var result []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	if len(result) == 0 && strings.TrimSpace(text) != "" {
		result = append(result, strings.TrimSpace(text))
	}
	return result
}

// findSentenceBoundaries returns offsets of sentence-ending punctuation.
func findSentenceBoundaries(runes []rune) []int {
	var boundaries []int
	sentenceEnders := map[rune]bool{'。': true, '！': true, '？': true, '；': true, '?': true, '!': true, '…': true}
	for i, r := range runes {
		if sentenceEnders[r] {
			boundaries = append(boundaries, i)
		}
	}
	return boundaries
}

// countEmotionalPrompts counts emotional prompts in text.
func countEmotionalPrompts(text string) int {
	count := 0
	for _, prompt := range emotionalPromptPatterns {
		count += strings.Count(text, prompt)
	}
	return count
}

// countEmotionalPromptsAnsweredByAction counts emotional prompts followed by
// action-substitution patterns within a window.
func countEmotionalPromptsAnsweredByAction(text string) int {
	runes := []rune(text)
	count := 0

	for _, prompt := range emotionalPromptPatterns {
		promptRunes := []rune(prompt)
		for i := 0; i <= len(runes)-len(promptRunes); i++ {
			if !runesMatch(runes[i:], promptRunes) {
				continue
			}
			end := i + len(promptRunes) + 80
			if end > len(runes) {
				end = len(runes)
			}
			window := string(runes[i+len(promptRunes) : end])
			if !hasSpeechResponse(window) {
				for _, action := range actionReplacements {
					if strings.Contains(window, action.pattern) {
						count++
						break
					}
				}
			}
		}
	}
	return count
}

// safeDivide returns a / b, or 0 if b is 0.
func safeDivide(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

// isChinesePunctuation returns true if r is a Chinese punctuation mark.
func isChinesePunctuation(r rune) bool {
	return unicode.Is(unicode.Han, r) || r == '，' || r == '。' || r == '！' || r == '？' || r == '；' || r == '：' || r == '、'
}
