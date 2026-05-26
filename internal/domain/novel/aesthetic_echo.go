package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

// EchoReviewEvaluator evaluates all echo pairs at book level
// and produces P5 findings/strengths for the aesthetic review.
type EchoReviewEvaluator struct {
	contract *TextIntentContract
	pairs    []EchoPair
}

// NewEchoReviewEvaluator creates a new echo review evaluator.
func NewEchoReviewEvaluator(contract *TextIntentContract) *EchoReviewEvaluator {
	return &EchoReviewEvaluator{
		contract: contract,
		pairs:    predefinedEchoPairs(),
	}
}

// EchoReviewInput contains all chapter texts for echo evaluation.
type EchoReviewInput struct {
	ChapterTexts map[int]string // chapter number -> generated text (1-indexed)
}

// EchoPairResult is the evaluation result for a single echo pair.
type EchoPairResult struct {
	Pair           EchoPair       `json:"pair"`
	EarlyCoverage  float64        `json:"early_coverage"`
	LateCoverage   float64        `json:"late_coverage"`
	EarlyOK        bool           `json:"early_ok"`
	LateOK         bool           `json:"late_ok"`
	ProtectionOK   bool           `json:"protection_ok"`
	Issues         []string       `json:"issues,omitempty"`
	Strength       *IntentStrength `json:"strength,omitempty"`
}

// EchoReviewResult aggregates all echo pair evaluations.
type EchoReviewResult struct {
	Pairs     []EchoPairResult `json:"pairs"`
	Resolved  int              `json:"resolved"`
	Partial   int              `json:"partial"`
	Missing   int              `json:"missing"`
	Findings  []IntentFinding  `json:"findings,omitempty"`
	Strengths []IntentStrength `json:"strengths,omitempty"`
}

// echoFindingDedupKey derives a deduplication key from an echo issue message
// by extracting the primary failure category, used to tally how many pairs are
// affected by each issue type for the single aggregated echo finding.
func echoFindingDedupKey(rawMsg string) string {
	// Prefer specific issue categories over generic one
	issueCategories := []struct {
		marker, key string
	}{
		{"首章关键词覆盖率", "early_keyword_coverage"},
		{"首章泄露晚期关键词", "early_leak"},
		{"缺少情感种子标记", "missing_emotion_seed"},
		{"末章关键词覆盖率", "late_keyword_coverage"},
		{"情感对比标记不足", "emotion_contrast_insufficient"},
		{"缺少嬗变标记", "missing_transmutation"},
		{"中间章节", "protection_leak"},
		{"文本不可用", "text_unavailable"},
	}
	for _, cat := range issueCategories {
		if strings.Contains(rawMsg, cat.marker) {
			return cat.key
		}
	}
	return "echo_other"
}

// echoIssueCategoryLabel returns a Chinese label for an echo dedup key.
func echoIssueCategoryLabel(key string) string {
	labels := map[string]string{
		"early_keyword_coverage":        "首章关键词覆盖率不足",
		"early_leak":                    "首章泄露晚期关键词",
		"missing_emotion_seed":          "缺少情感种子标记",
		"late_keyword_coverage":         "末章关键词覆盖率不足",
		"emotion_contrast_insufficient": "情感对比标记不足",
		"missing_transmutation":         "缺少嬗变标记",
		"protection_leak":               "中间章节保护泄露",
		"text_unavailable":              "文本不可用",
		"echo_other":                    "其他回响问题",
	}
	if label, ok := labels[key]; ok {
		return label
	}
	return key
}

// Evaluate runs all echo pair evaluations at book level and produces a single
// aggregated finding that summarizes echo quality across all pairs, replacing
// the previous per-category dedup that could produce up to 8 separate findings.
func (e *EchoReviewEvaluator) Evaluate(input EchoReviewInput) EchoReviewResult {
	result := EchoReviewResult{}
	totalPairs := len(e.pairs)
	failedPairCount := 0
	categoryCounts := make(map[string]int) // dedup key -> count of pairs with that issue type

	for _, pair := range e.pairs {
		pr := e.evaluatePair(pair, input)
		result.Pairs = append(result.Pairs, pr)

		if pr.EarlyOK && pr.LateOK && pr.ProtectionOK {
			result.Resolved++
			if pr.Strength != nil {
				result.Strengths = append(result.Strengths, *pr.Strength)
			}
		} else if pr.EarlyOK || pr.LateOK || pr.ProtectionOK {
			result.Partial++
		} else {
			result.Missing++
		}

		if len(pr.Issues) > 0 {
			failedPairCount++
			seenCats := make(map[string]bool)
			for _, issue := range pr.Issues {
				catKey := echoFindingDedupKey(issue)
				if !seenCats[catKey] {
					categoryCounts[catKey]++
					seenCats[catKey] = true
				}
			}
		}
	}

	// Single aggregated finding for all echo issues
	if failedPairCount > 0 {
		// Build category summary sorted by count (descending)
		type catCount struct {
			cat   string
			count int
		}
		cats := make([]catCount, 0, len(categoryCounts))
		for key, count := range categoryCounts {
			cats = append(cats, catCount{key, count})
		}
		sort.Slice(cats, func(i, j int) bool {
			return cats[i].count > cats[j].count
		})

		catParts := make([]string, 0, len(cats))
		for _, cc := range cats {
			chLabel := echoIssueCategoryLabel(cc.cat)
			catParts = append(catParts, fmt.Sprintf("%s×%d", chLabel, cc.count))
		}

		severity := SeverityMedium
		if float64(failedPairCount)/float64(totalPairs) > 0.5 {
			severity = SeverityHigh
		}

		result.Findings = append(result.Findings, IntentFinding{
			Type:              FindingEchoStructure,
			ChapterID:         "book",
			Severity:          severity,
			Confidence:        0.7,
			AutoRepairAllowed: true,
			Message: fmt.Sprintf("回响结构质量: %d/%d 对回响存在质量问题。问题分布——%s。",
				failedPairCount, totalPairs, strings.Join(catParts, "、")),
			DedupKey:       "echo_aggregated",
			DuplicateCount: 0,
		})
	}

	return result
}

func (e *EchoReviewEvaluator) evaluatePair(pair EchoPair, input EchoReviewInput) EchoPairResult {
	pr := EchoPairResult{Pair: pair}
	earlyText := input.ChapterTexts[pair.EarlyChapter]
	lateText := input.ChapterTexts[pair.LateChapter]

	// ── Early chapter checks ──
	if earlyText != "" {
		pr.EarlyOK = true

		// Keyword coverage
		covered := 0
		for _, kw := range pair.EarlyKeywords {
			if strings.Contains(earlyText, kw) {
				covered++
			}
		}
		pr.EarlyCoverage = float64(covered) / float64(len(pair.EarlyKeywords))
		if pr.EarlyCoverage < 0.4 {
			pr.EarlyOK = false
			pr.Issues = append(pr.Issues, fmt.Sprintf(
				"首章关键词覆盖率 %.0f%% (< 40%%)", pr.EarlyCoverage*100))
		}

		// No late leak
		for _, kw := range pair.LateKeywords {
			if strings.Contains(earlyText, kw) {
				pr.EarlyOK = false
				pr.Issues = append(pr.Issues, fmt.Sprintf(
					"首章泄露晚期关键词 %q", kw))
				break
			}
		}

		// Emotion seed
		seedMarkers := []string{"第一次", "初见", "那时候还", "还不知道", "还不懂"}
		hasSeed := false
		for _, m := range seedMarkers {
			if strings.Contains(earlyText, m) {
				hasSeed = true
				break
			}
		}
		if !hasSeed {
			for _, ekw := range pair.EarlyKeywords {
				if hasNearbyEmotionMarker(earlyText, ekw, seedMarkers) {
					hasSeed = true
					break
				}
			}
		}
		if !hasSeed {
			pr.Issues = append(pr.Issues, "缺少情感种子标记")
		}
	} else {
		pr.EarlyOK = false
		pr.Issues = append(pr.Issues, fmt.Sprintf(
			"首章 ch%02d 文本不可用", pair.EarlyChapter))
	}

	// ── Late chapter checks ──
	if lateText != "" {
		pr.LateOK = true

		// Keyword coverage
		covered := 0
		for _, kw := range pair.LateKeywords {
			if strings.Contains(lateText, kw) {
				covered++
			}
		}
		pr.LateCoverage = float64(covered) / float64(len(pair.LateKeywords))
		if pr.LateCoverage < 0.5 {
			pr.LateOK = false
			pr.Issues = append(pr.Issues, fmt.Sprintf(
				"末章关键词覆盖率 %.0f%% (< 50%%)", pr.LateCoverage*100))
		}

		// Emotion contrast
		emotionCount := 0
		for _, marker := range emotionContrastMarkers {
			if strings.Contains(lateText, marker) {
				emotionCount++
			}
		}
		if emotionCount < 2 {
			pr.LateOK = false
			pr.Issues = append(pr.Issues, fmt.Sprintf(
				"情感对比标记不足 (%d, 需要≥2)", emotionCount))
		}

		// Transmutation check
		tmMarkers, ok := transmutationMarkers[pair.Transmutation]
		if ok {
			tmFound := false
			for _, tm := range tmMarkers {
				if strings.Contains(lateText, tm) {
					tmFound = true
					break
				}
			}
			if !tmFound {
				for _, lkw := range pair.LateKeywords {
					if strings.Contains(lateText, lkw) && hasNearbyEmotionMarker(lateText, lkw, tmMarkers) {
						tmFound = true
						break
					}
				}
			}
			if !tmFound {
				pr.LateOK = false
				pr.Issues = append(pr.Issues, fmt.Sprintf(
					"缺少嬗变标记 (%s)", pair.Transmutation))
			}
		}
	} else {
		pr.LateOK = false
		pr.Issues = append(pr.Issues, fmt.Sprintf(
			"末章 ch%02d 文本不可用", pair.LateChapter))
	}

	// ── Middle chapter protection ──
	pr.ProtectionOK = true
	for chNum := pair.EarlyChapter + 1; chNum < pair.LateChapter; chNum++ {
		chText := input.ChapterTexts[chNum]
		if chText == "" {
			continue
		}

		if pair.EchoType == "bookend" {
			for _, kw := range pair.LateKeywords {
				if strings.Contains(chText, kw) {
					pr.ProtectionOK = false
					pr.Issues = append(pr.Issues, fmt.Sprintf(
						"中间章节 ch%02d 泄露晚期关键词 %q", chNum, kw))
					goto doneProtection
				}
			}
		}

		if pair.EchoType == "arc" {
			payoffKeywords := pair.LateKeywords
			if len(payoffKeywords) > 2 {
				payoffKeywords = payoffKeywords[len(payoffKeywords)-2:]
			}
			for _, kw := range payoffKeywords {
				if strings.Contains(chText, kw) {
					pr.ProtectionOK = false
					pr.Issues = append(pr.Issues, fmt.Sprintf(
						"中间章节 ch%02d 泄露 payoff 关键词 %q", chNum, kw))
					goto doneProtection
				}
			}
		}
	}
doneProtection:

	// ── Strength for fully resolved pairs ──
	if pr.EarlyOK && pr.LateOK && pr.ProtectionOK {
		transLabel := map[string]string{
			"disappeared":    "消散",
			"depersonalized": "物是人非",
			"understood":     "理解",
			"aged":           "变迁",
		}
		label := transLabel[pair.Transmutation]
		if label == "" {
			label = pair.Transmutation
		}
		pr.Strength = &IntentStrength{
			Type:    FindingEchoStructure,
			Chapter: fmt.Sprintf("ch%02d→ch%02d", pair.EarlyChapter, pair.LateChapter),
			Strength: fmt.Sprintf("%s 回响完成：%s（%s）",
				pair.LabelCN, pair.EchoType, label),
		}
	}

	return pr
}
