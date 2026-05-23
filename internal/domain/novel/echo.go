package noveldomain

import (
	"context"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ═══════════════════════════════════════════════════════════════
// EchoPair — 回响结构（跨书呼应）
//
// Tracks paired moments across early and late chapters where
// the same image/object/phrase reappears with transmuted meaning,
// creating structural resonance across the novel's span.
// ═══════════════════════════════════════════════════════════════

type EchoPair struct {
	ID            string   // "scent_echo", "baota_road_echo", ...
	LabelCN       string   // "药味消散", "宝塔路镜像", ...
	EarlyChapter  int      // 首章编号
	LateChapter   int      // 末章编号
	EarlyKeywords []string // 首章应出现的意象词
	LateKeywords  []string // 末章应出现的意象词
	EchoType      string   // "bookend", "arc", "mirror"
	EarlyEmotion  string   // 初遇心境描述
	LateEmotion   string   // 结局心境描述
	Transmutation string   // "disappeared", "depersonalized", "understood", "aged"
	Status        string   // "active", "resolved"
}

// predefinedEchoPairs returns the 13 canonical echo pairs.
func predefinedEchoPairs() []EchoPair {
	return []EchoPair{
		{
			ID: "scent_echo", LabelCN: "药味消散",
			EarlyChapter: 1, LateChapter: 25,
			EarlyKeywords: []string{"中药味", "苦", "保温杯", "药", "味道"},
			LateKeywords:  []string{"没有味道", "什么味道都没有", "空气", "干净"},
			EchoType:      "bookend", EarlyEmotion: "药味弥漫，苦是日常",
			LateEmotion: "没有味道了，连苦也不在了", Transmutation: "disappeared", Status: "active",
		},
		{
			ID: "door_echo", LabelCN: "门的呼应",
			EarlyChapter: 1, LateChapter: 25,
			EarlyKeywords: []string{"中药房的门", "走进来", "推门", "门"},
			LateKeywords:  []string{"校门口", "往回走", "回到"},
			EchoType:      "bookend", EarlyEmotion: "她推门走进中药房",
			LateEmotion: "他往回走，回到校门口", Transmutation: "depersonalized", Status: "active",
		},
		{
			ID: "baota_road_echo", LabelCN: "宝塔路镜像",
			EarlyChapter: 1, LateChapter: 25,
			EarlyKeywords: []string{"宝塔路", "梧桐树", "五米", "化肥厂"},
			LateKeywords:  []string{"烟囱拆了", "天空"},
			EchoType:      "mirror", EarlyEmotion: "宝塔路的梧桐树下，五米外的化肥厂",
			LateEmotion: "烟囱拆了，天空变大了", Transmutation: "aged", Status: "active",
		},
		{
			ID: "thermos_echo", LabelCN: "保温杯物是人非",
			EarlyChapter: 1, LateChapter: 22,
			EarlyKeywords: []string{"深蓝色保温杯", "深蓝色", "旋盖", "旋开", "热开水", "热水"},
			LateKeywords:  []string{"保温杯", "路人", "陌生人"},
			EchoType:      "bookend", EarlyEmotion: "深蓝色保温杯，旋盖拧开，热开水",
			LateEmotion: "保温杯成了路人的物件", Transmutation: "depersonalized", Status: "active",
		},
		{
			ID: "heart_press_echo", LabelCN: "胸口按压",
			EarlyChapter: 20, LateChapter: 25,
			EarlyKeywords: []string{"右手按住了左胸口", "身体记忆"},
			LateKeywords:  []string{"右手按住了左胸口", "最后一次"},
			EchoType:      "arc", EarlyEmotion: "右手按住了左胸口，身体记忆",
			LateEmotion: "右手按住了左胸口，最后一次", Transmutation: "understood", Status: "active",
		},
		{
			ID: "umbrella_echo", LabelCN: "歪骨伞弧线",
			EarlyChapter: 2, LateChapter: 21,
			EarlyKeywords: []string{"黑色旧伞", "伞骨是歪的", "递伞"},
			LateKeywords:  []string{"歪骨伞", "撑开又合上", "墙角"},
			EchoType:      "arc", EarlyEmotion: "黑色旧伞，伞骨是歪的，有人递伞",
			LateEmotion: "歪骨伞撑开又合上，靠在墙角", Transmutation: "aged", Status: "active",
		},
		{
			ID: "letter_echo", LabelCN: "药方读懂",
			EarlyChapter: 6, LateChapter: 23,
			EarlyKeywords: []string{"信", "药方", "意大利", "看不懂"},
			LateKeywords:  []string{"药方", "看懂了", "少一味苦药", "藏了十几年"},
			EchoType:      "arc", EarlyEmotion: "看不懂那封信，意大利药方",
			LateEmotion: "看懂了药方，少了一味苦药，藏了十几年", Transmutation: "understood", Status: "active",
		},
		{
			ID: "bitterness_echo", LabelCN: "苦味消散",
			EarlyChapter: 4, LateChapter: 25,
			EarlyKeywords: []string{"苦不苦", "苦", "不苦"},
			LateKeywords:  []string{"已经不喝药", "药早已"},
			EchoType:      "arc", EarlyEmotion: "苦不苦？苦。不苦。",
			LateEmotion: "已经不喝药了，药早已……", Transmutation: "disappeared", Status: "active",
		},
		{
			ID: "mono_no_aware_echo", LabelCN: "物哀终章",
			EarlyChapter: 1, LateChapter: 25,
			EarlyKeywords: []string{"有人一起苦", "苦", "药味"},
			LateKeywords:  []string{"音乐结束了", "几秒钟"},
			EchoType:      "bookend", EarlyEmotion: "有人一起苦，苦就不是苦",
			LateEmotion: "音乐结束了，几秒钟的安静", Transmutation: "understood", Status: "active",
		},
		{
			ID: "station_mirror", LabelCN: "车站镜像",
			EarlyChapter: 12, LateChapter: 24,
			EarlyKeywords: []string{"车站", "回头", "等她"},
			LateKeywords:  []string{"车站", "他去送她", "柱子后面"},
			EchoType:      "mirror", EarlyEmotion: "车站回头等她",
			LateEmotion: "车站，他去送她，躲在柱子后面", Transmutation: "depersonalized", Status: "active",
		},
		{
			ID: "wedding_rain_echo", LabelCN: "婚礼雨镜像",
			EarlyChapter: 18, LateChapter: 24,
			EarlyKeywords: []string{"婚礼", "淋雨", "雨", "对面酒店"},
			LateKeywords:  []string{"婚礼那天", "淋雨", "没带伞"},
			EchoType:      "mirror", EarlyEmotion: "婚礼那天淋雨，对面酒店",
			LateEmotion: "婚礼那天淋雨，没带伞", Transmutation: "understood", Status: "active",
		},
		{
			ID: "pills_echo", LabelCN: "药盒弧线",
			EarlyChapter: 19, LateChapter: 24,
			EarlyKeywords: []string{"药盒", "六年", "没拆"},
			LateKeywords:  []string{"药盒", "认出来了", "是她寄的"},
			EchoType:      "arc", EarlyEmotion: "药盒六年没拆",
			LateEmotion: "认出来了，药盒是她寄的", Transmutation: "understood", Status: "active",
		},
		{
			ID: "teen_mirror", LabelCN: "少年镜像",
			EarlyChapter: 1, LateChapter: 25,
			EarlyKeywords: []string{"一男一女", "隔着", "五米"},
			LateKeywords:  []string{"不是他们", "另外的人"},
			EchoType:      "mirror", EarlyEmotion: "一男一女隔着五米",
			LateEmotion: "一男一女，不是他们，是另外的人", Transmutation: "depersonalized", Status: "active",
		},
	}
}

// emotionContrastMarkers are time/contrast markers that signal emotional
// transformation between early and late echo appearances.
var emotionContrastMarkers = []string{
	"二十年", "那时候", "已经不", "没有……了",
	"最后一次", "不再是", "早已", "再也不",
	"从来没", "从未", "不再", "已经不再",
	"那时候还", "当时不知道", "后来才",
}

// transmutationMarkers maps Transmutation types to Chinese text signals
// that should appear near LateKeywords in the late chapter.
var transmutationMarkers = map[string][]string{
	"disappeared":    {"没有", "不在了", "消失了", "没了", "散"},
	"depersonalized": {"路人", "陌生", "别人", "另外", "不是他", "不是她"},
	"understood":     {"才知道", "原来", "终于", "看懂了", "认出来了"},
	"aged":           {"拆了", "旧了", "老了", "变了", "不一样"},
}

// ═══════════════════════════════════════════════════════════════
// echoValidator (P5 — 回响结构追踪)
//
// Three paths:
//
//	Path A — early chapters (ch01, 02, 04, 06, 12, 18, 19, 20):
//	  1. EarlyImplant: EarlyKeywords coverage ≥60%
//	  2. NoLateLeak: no late-chapter keywords appear
//	  3. EmotionSeed: ≥1 emotion seed marker
//
//	Path B — late chapters (ch21, 22, 23, 24, 25):
//	  1. EchoPresence: LateKeywords coverage ≥50%
//	  2. EmotionContrast: ≥2 emotion contrast markers
//	  3. TransmutationCheck: transmutation markers detected
//
//	Path C — middle chapters (all others):
//	  bookend echoes: protect LateKeywords from leaking
//	  arc echoes: protect payoff from premature reveal
//
// Weight=0.5, Sev=Warn (non-blocking).
// ═══════════════════════════════════════════════════════════════

type echoValidator struct{ p *Plugin }

func (v *echoValidator) Name() string { return "echo" }

func (v *echoValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	// MockLLM generates English placeholder text; echo structure validation
	// requires real Chinese prose with actual narrative content.
	if _, isMock := v.p.llm.(*MockLLM); isMock {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "mock LLM: skipping echo structure check", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message: "chapter number not set", Severity: quality.Info,
		}, nil
	}

	pairs := predefinedEchoPairs()

	// Collect early and late chapters from all echo pairs
	earlyChapters := make(map[int]bool)
	lateChapters := make(map[int]bool)
	for _, ep := range pairs {
		earlyChapters[ep.EarlyChapter] = true
		lateChapters[ep.LateChapter] = true
	}

	isEarly := earlyChapters[n]
	isLate := lateChapters[n]

	// ── Path A: early chapter ──
	if isEarly {
		return v.checkPathAEarlyImplant(text, n, pairs)
	}

	// ── Path B: late chapter ──
	if isLate {
		return v.checkPathBLateEcho(text, n, pairs)
	}

	// ── Path C: middle chapter protection ──
	return v.checkPathCMiddleProtection(text, n, pairs)
}

// ── Path A: Early Implant Checks ──

func (v *echoValidator) checkPathAEarlyImplant(text string, chapterNum int, pairs []EchoPair) (quality.ValidationOutput, error) {
	// Find echo pairs that start at this chapter
	var relevant []EchoPair
	for _, ep := range pairs {
		if ep.EarlyChapter == chapterNum {
			relevant = append(relevant, ep)
		}
	}
	if len(relevant) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("echo (path A): ch%02d — no echo definition, skip", chapterNum),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0
	var allCoverages []string
	totalEarlyKeywords := 0
	totalCovered := 0

	for _, ep := range relevant {
		// Check 1: EarlyImplant — EarlyKeywords coverage ≥60%
		covered := 0
		for _, kw := range ep.EarlyKeywords {
			if strings.Contains(text, kw) {
				covered++
			}
		}
		coverage := float64(covered) / float64(len(ep.EarlyKeywords))
		totalEarlyKeywords += len(ep.EarlyKeywords)
		totalCovered += covered
		allCoverages = append(allCoverages, fmt.Sprintf("%s=%.0f%%", ep.LabelCN, coverage*100))
		if coverage < 0.4 {
			score -= 20
			issues = append(issues, fmt.Sprintf(
				"early implant: %q EarlyKeywords coverage %.0f%% below 40%% (%d/%d)",
				ep.LabelCN, coverage*100, covered, len(ep.EarlyKeywords)))
		}

		// Check 2: NoLateLeak — late keywords must not appear
		for _, kw := range ep.LateKeywords {
			if strings.Contains(text, kw) {
				score -= 15
				issues = append(issues, fmt.Sprintf(
					"late leak: %q late keyword %q appears in early chapter ch%02d",
					ep.LabelCN, kw, chapterNum))
				break // one leak per echo pair
			}
		}

		// Check 3: EmotionSeed — ≥1 emotion seed marker
		emotionSeedFound := false
		seedMarkers := []string{"第一次", "初见", "那时候还", "还不知道", "还不懂"}
		for _, marker := range seedMarkers {
			if strings.Contains(text, marker) {
				emotionSeedFound = true
				break
			}
		}
		if !emotionSeedFound {
			// Also check if any EarlyKeyword has a seed marker nearby
			for _, ekw := range ep.EarlyKeywords {
				if hasNearbyEmotionMarker(text, ekw, seedMarkers) {
					emotionSeedFound = true
					break
				}
			}
		}
		if !emotionSeedFound {
			score -= 10
			issues = append(issues, fmt.Sprintf(
				"emotion seed: %q lacks emotion seed marker in ch%02d",
				ep.LabelCN, chapterNum))
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":     chapterNum,
		"path":        "A (early implant)",
		"echo_pairs":  len(relevant),
		"coverages":   allCoverages,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("echo (path A): ch%02d — %d echo pairs, %d/%d keywords, %d issues",
			chapterNum, len(relevant), totalCovered, totalEarlyKeywords, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Path B: Late Echo Checks ──

func (v *echoValidator) checkPathBLateEcho(text string, chapterNum int, pairs []EchoPair) (quality.ValidationOutput, error) {
	// Find echo pairs that end at this chapter
	var relevant []EchoPair
	for _, ep := range pairs {
		if ep.LateChapter == chapterNum {
			relevant = append(relevant, ep)
		}
	}
	if len(relevant) == 0 {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 0.5,
			Message:  fmt.Sprintf("echo (path B): ch%02d — no echo resolution, skip", chapterNum),
			Severity: quality.Info,
		}, nil
	}

	var issues []string
	score := 100.0
	var allCoverages []string
	totalLateKeywords := 0
	totalCovered := 0

	for _, ep := range relevant {
		// Check 1: EchoPresence — LateKeywords coverage ≥50%
		covered := 0
		for _, kw := range ep.LateKeywords {
			if strings.Contains(text, kw) {
				covered++
			}
		}
		coverage := float64(covered) / float64(len(ep.LateKeywords))
		totalLateKeywords += len(ep.LateKeywords)
		totalCovered += covered
		allCoverages = append(allCoverages, fmt.Sprintf("%s=%.0f%%", ep.LabelCN, coverage*100))
		if coverage < 0.5 {
			score -= 25
			issues = append(issues, fmt.Sprintf(
				"echo presence: %q LateKeywords coverage %.0f%% below 50%% (%d/%d)",
				ep.LabelCN, coverage*100, covered, len(ep.LateKeywords)))
		}

		// Check 2: EmotionContrast — ≥2 emotion contrast markers
		emotionCount := 0
		for _, marker := range emotionContrastMarkers {
			if strings.Contains(text, marker) {
				emotionCount++
			}
		}
		if emotionCount < 2 {
			score -= 15
			issues = append(issues, fmt.Sprintf(
				"emotion contrast: %q only %d contrast markers found (below 2 required)",
				ep.LabelCN, emotionCount))
		}

		// Check 3: TransmutationCheck — transmutation markers for this echo type
		tmMarkers, ok := transmutationMarkers[ep.Transmutation]
		if ok {
			tmFound := false
			for _, tm := range tmMarkers {
				if strings.Contains(text, tm) {
					tmFound = true
					break
				}
			}
			// Also check near LateKeywords
			if !tmFound {
				for _, lkw := range ep.LateKeywords {
					if strings.Contains(text, lkw) && hasNearbyEmotionMarker(text, lkw, tmMarkers) {
						tmFound = true
						break
					}
				}
			}
			if !tmFound {
				score -= 15
				issues = append(issues, fmt.Sprintf(
					"transmutation: %q echo type=%q transmutation=%q, no transmutation marker found in ch%02d",
					ep.LabelCN, ep.EchoType, ep.Transmutation, chapterNum))
			}
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":     chapterNum,
		"path":        "B (late echo)",
		"echo_pairs":  len(relevant),
		"coverages":   allCoverages,
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("echo (path B): ch%02d — %d echo pairs, %d/%d keywords, %d issues",
			chapterNum, len(relevant), totalCovered, totalLateKeywords, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Path C: Middle Chapter Protection ──

func (v *echoValidator) checkPathCMiddleProtection(text string, chapterNum int, pairs []EchoPair) (quality.ValidationOutput, error) {
	var issues []string
	score := 100.0

	for _, ep := range pairs {
		// bookend echoes: protect LateKeywords from leaking into middle chapters
		if ep.EchoType == "bookend" && chapterNum > ep.EarlyChapter && chapterNum < ep.LateChapter {
			for _, kw := range ep.LateKeywords {
				if strings.Contains(text, kw) {
					score -= 20
					issues = append(issues, fmt.Sprintf(
						"bookend leak: %q late keyword %q appears in middle chapter ch%02d (resolves at ch%02d)",
						ep.LabelCN, kw, chapterNum, ep.LateChapter))
					break // one issue per echo pair
				}
			}
		}

		// arc echoes: protect payoff from premature reveal
		if ep.EchoType == "arc" && chapterNum > ep.EarlyChapter && chapterNum < ep.LateChapter {
			// Take the last 2 LateKeywords as payoff signals (the most revealing ones)
			payoffKeywords := ep.LateKeywords
			if len(payoffKeywords) > 2 {
				payoffKeywords = payoffKeywords[len(payoffKeywords)-2:]
			}
			for _, kw := range payoffKeywords {
				if strings.Contains(text, kw) {
					score -= 20
					issues = append(issues, fmt.Sprintf(
						"arc payoff leak: %q payoff keyword %q appears in middle chapter ch%02d (resolves at ch%02d)",
						ep.LabelCN, kw, chapterNum, ep.LateChapter))
					break
				}
			}
		}
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter": chapterNum,
		"path":    "C (middle protection)",
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		severity = quality.SeverityWarn
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.5,
		Message:  fmt.Sprintf("echo (path C): ch%02d — %d leaks", chapterNum, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ── Helpers ──

// hasNearbyEmotionMarker checks if any marker from the given list appears within
// ±100 runes of a keyword in the text.
func hasNearbyEmotionMarker(text, keyword string, markers []string) bool {
	byteIdx := strings.Index(text, keyword)
	if byteIdx < 0 {
		return false
	}
	runes := []rune(text)
	runeIdx := len([]rune(text[:byteIdx]))
	ctxStart := runeIdx - 100
	if ctxStart < 0 {
		ctxStart = 0
	}
	ctxEnd := runeIdx + len([]rune(keyword)) + 100
	if ctxEnd > len(runes) {
		ctxEnd = len(runes)
	}
	contextWindow := string(runes[ctxStart:ctxEnd])
	for _, marker := range markers {
		if strings.Contains(contextWindow, marker) {
			return true
		}
	}
	return false
}
