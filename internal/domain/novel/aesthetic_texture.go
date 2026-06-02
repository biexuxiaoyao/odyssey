package noveldomain

import (
	"fmt"
	"strings"
)

// TextureQualityEvaluator assesses prose-level mechanical quality for P5 review.
// It checks enumeration patterns, confirmation loops, simile density, subject density,
// defensive writing, and paragraph length — all defined in CRAFT.md.
//
// This evaluator references the same checks as Q1 proseTextureValidator but produces
// P5-style IntentFindings and IntentRevisionTasks instead of quality gate scores.
type TextureQualityEvaluator struct {
	contract *TextIntentContract
}

// TextureInput holds the prose text to evaluate.
type TextureInput struct {
	ChapterID  string
	ChapterNum int
	ProseText  string // full chapter text in Chinese
}

// TextureResult holds P5 findings for prose texture issues.
type TextureResult struct {
	Findings  []IntentFinding
	Strengths []IntentStrength
	Debts     []IntentDebt
	Score     float64 // 0-100 prose texture health score
}

// NewTextureQualityEvaluator creates a TextureQualityEvaluator.
func NewTextureQualityEvaluator(contract *TextIntentContract) *TextureQualityEvaluator {
	return &TextureQualityEvaluator{contract: contract}
}

// Evaluate runs all prose texture checks and returns findings.
func (e *TextureQualityEvaluator) Evaluate(input TextureInput) TextureResult {
	text := input.ProseText
	if text == "" {
		return TextureResult{Score: 100}
	}

	var findings []IntentFinding
	score := 100.0
	runes := []rune(text)
	textLen := len(runes)

	// ── 1. Enumeration patterns ──
	enumViolations := 0
	clusterPats := []string{"落在", "洒在", "照在", "滴在", "飘在", "贴在"}
	for _, pat := range clusterPats {
		lastIdx := -1
		for i := 0; i < textLen; i++ {
			idx := strings.Index(text[lastIdx+1:], pat)
			if idx < 0 {
				break
			}
			absIdx := lastIdx + 1 + idx
			if lastIdx > 0 && absIdx-lastIdx < 60 {
				enumViolations++
			}
			lastIdx = absIdx
		}
	}
	tripleAdj := 0
	for i := 0; i < textLen-6; i++ {
		if strings.Count(string(runes[i:i+6]), "的") >= 3 {
			tripleAdj++
		}
	}
	totalEnum := enumViolations + tripleAdj
	if totalEnum > 1 {
		score -= float64(totalEnum) * 10
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("medium"),
			Message:      fmt.Sprintf("enumeration patterns: %d violations (max 1 per chapter)", totalEnum),
			EvidenceRefs: evidenceRefsFromText(text, []string{"落在", "的的"}),
		})
	}

	// ── 2. Confirmation loops ──
	confirmCount := 0
	for i := 0; i < textLen-4; i++ {
		if runes[i] == '又' && runes[i+2] == '了' && runes[i+3] == '一' && runes[i+4] == '下' {
			confirmCount++
		}
	}
	if confirmCount > 2 {
		score -= float64(confirmCount-2) * 15
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("high"),
			Message:      fmt.Sprintf("confirmation loops (又X了一下): %d occurrences (max 2 per chapter)", confirmCount),
			EvidenceRefs: evidenceRefsFromText(text, []string{"又"}),
		})
	}

	// ── 3. Defensive writing ──
	defensiveCount := 0
	for i := 0; i < textLen-1; i++ {
		if i+4 < textLen && runes[i] == '不' && runes[i+1] == '是' {
			for j := i + 2; j < i+30 && j < textLen; j++ {
				if runes[j] == '是' {
					defensiveCount++
					break
				}
			}
		}
	}
	if defensiveCount > 2 {
		score -= float64(defensiveCount-2) * 10
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("medium"),
			Message:      fmt.Sprintf("defensive writing (不是...是): %d occurrences (max 2 per chapter)", defensiveCount),
			EvidenceRefs: evidenceRefsFromText(text, []string{"不是"}),
		})
	}

	// ── 4. Simile density ──
	simileCount := strings.Count(text, "像")
	if simileCount > 2 {
		score -= float64(simileCount-2) * 10
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("medium"),
			Message:      fmt.Sprintf("simile density (像): %d occurrences (max 2 per chapter)", simileCount),
			EvidenceRefs: evidenceRefsFromText(text, []string{"像"}),
		})
	}

	// ── 5. Subject density ──
	paraSubjects := 0
	paras := strings.Split(text, "\n\n")
	if len(paras) < 2 {
		paras = strings.Split(text, "\n")
	}
	for _, para := range paras {
		paraRunes := []rune(para)
		if len(paraRunes) < 10 {
			continue
		}
		taCount := strings.Count(para, "她") + strings.Count(para, "他")
		if float64(taCount)/float64(len(paraRunes))*100 > 30 {
			paraSubjects++
		}
	}
	if paraSubjects > 0 {
		p := float64(paraSubjects)
		if p > 3 {
			p = 3
		}
		score -= p * 8
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("low"),
			Message:      fmt.Sprintf("high subject density in %d paragraphs (她/他 >30%% of runes)", paraSubjects),
		})
	}

	// ── 6. Paragraph length ──
	longParas := 0
	for _, para := range paras {
		if len(wordSplit(para)) > 150 {
			longParas++
		}
	}
	if longParas > 0 {
		score -= float64(longParas) * 5
		findings = append(findings, IntentFinding{
			ChapterID:   input.ChapterID,
			Type:        FindingProseTexture,
			Severity:    IntentSeverity("low"),
			Message:      fmt.Sprintf("overlong paragraphs: %d paragraphs exceed 150 words", longParas),
		})
	}

	if score < 0 {
		score = 0
	}

	return TextureResult{
		Findings:  findings,
		Score:     score,
	}
}

// evidenceRefsFromText creates SourceRef entries for each matched pattern.
func evidenceRefsFromText(text string, patterns []string) []SourceRef {
	var refs []SourceRef
	for _, pat := range patterns {
		idx := strings.Index(text, pat)
		if idx >= 0 {
			refs = append(refs, SourceRef{
				ChapterID: "",
				Kind:      "prose_texture",
				Span: &Span{
					Start: idx,
					End:   idx + len([]rune(pat)),
					Unit:  "rune",
				},
				Source:    "texture_evaluator",
			})
		}
	}
	return refs
}
