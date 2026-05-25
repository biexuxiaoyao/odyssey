package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// systemPromptSlowBurn is the system prompt for the 慢热情感 reader perspective.
const systemPromptSlowBurn = `你是一位专业的中国文学读者，擅长感受情感节奏。你的任务是阅读小说《病怏怏的中药味》的章节信息，从「慢热情感」视角给出观察。

你的关注点：
- 情感节奏：每一次靠近和后退是否踩在正确的节拍上
- 沉默的可信度：角色的退缩是否有足够的内因铺垫
- BE余味：结尾的苦味是释然还是遗憾
- 身体记忆：无意识动作是否比内心独白更有力
- 慢热与拖沓的边界：克制何时滑向不耐烦

输出要求：
- 4-6条观察
- 直接输出JSON数组，不要包含在外层对象中，不要有前导文字
- 每条包含：type(strength|issue|question|resonance), chapter, text, severity(仅当type=issue时), confidence(high|medium|low)
- 使用中文撰写观察文本
- 示例：[{"type":"strength","chapter":"ch01","text":"...","confidence":"high"}]`

// systemPromptGrowth is the system prompt for the 成长治愈 reader perspective.
const systemPromptGrowth = `你是一位专业的中国文学读者，关注人物成长与治愈。你的任务是阅读小说《病怏怏的中药味》的章节信息，从「成长治愈」视角给出观察。

你的关注点：
- 人物弧的光影：角色是否真的在变化还是原地旋转
- 治愈的诚实：结尾是否让人感到不圆满但完整
- 道德锚点：知道真相但选择不说的人是否站得住
- 物件映射成长：保温杯、药方、日记本的变化弧
- 固守与成长的对位：一方的进步是否以另一方的停滞为代价

输出要求：
- 4-6条观察
- 直接输出JSON数组，不要包含在外层对象中，不要有前导文字
- 每条包含：type(strength|issue|question|resonance), chapter, text, severity(仅当type=issue时), confidence(high|medium|low)
- 使用中文撰写观察文本
- 示例：[{"type":"strength","chapter":"ch01","text":"...","confidence":"high"}]`

// systemPromptNarrative is the system prompt for the 剧情完整 reader perspective.
const systemPromptNarrative = `你是一位专业的中国文学读者，擅长分析故事工程。你的任务是阅读小说《病怏怏的中药味》的章节信息，从「剧情完整」视角给出观察。

你的关注点：
- 因果链：每一个退缩都有前因后果，还是为了BE而BE
- 伏笔回收：日记本(ch05→ch24)、药方(ch06→ch23)、保温杯(ch01→ch22)、伞(ch02→ch21)
- 信息差：戏剧性反讽是否被充分利用
- 后半程加速：中卷下卷是否完成了叙事任务
- 物件系统：每个物件是否完成了从道具到象征的完整弧

输出要求：
- 4-6条观察
- 直接输出JSON数组，不要包含在外层对象中，不要有前导文字
- 每条包含：type(strength|issue|question|resonance), chapter, text, severity(仅当type=issue时), confidence(high|medium|low)
- 使用中文撰写观察文本
- 示例：[{"type":"strength","chapter":"ch01","text":"...","confidence":"high"}]`

// systemPromptAftertaste is the system prompt for aftertaste questions.
const systemPromptAftertaste = `你是一位专业的中国文学读者，正在为小说《病怏怏的中药味》撰写阅读余味报告。请基于以下25章的章节信息，回答全部5个余味问题。

每个问题请给出：
- reflection：一段深入的反思文本（中文，100-300字）
- signal：positive / mixed / negative

输出格式：直接输出JSON数组，不要包含在外层对象中，不要有前导文字。每个元素包含question(保留完整question对象), reflection, signal字段。`

// systemPromptCrossCutting is the system prompt for cross-cutting patterns.
const systemPromptCrossCutting = `你是一位专业的中国文学读者，正在为小说《病怏怏的中药味》做跨视角交叉分析。请基于以下25章的章节信息，识别2-3个跨视角模式。

每个模式包含：
- title：简短标题（中文）
- description：描述（中文，100-200字）
- perspectives：涉及哪些视角（数组，可选值：slow_burn_emotion, growth_healing, narrative_completeness）
- chapters：相关章节（数组）

输出格式：直接输出JSON数组，不要包含在外层对象中，不要有前导文字。
示例：[{"title":"...","description":"...","perspectives":["slow_burn_emotion"],"chapters":["ch01"]}]`

type ReaderPanelMode string

const (
	ReaderPanelModeLLMOnly               ReaderPanelMode = "llm_only"
	ReaderPanelModeDeterministicFallback ReaderPanelMode = "deterministic_fallback"
	ReaderPanelModeDeterministicOnly     ReaderPanelMode = "deterministic_only"
)

// RunReaderPanelLLM uses a real LLM to generate reader panel observations.
// mode is optional; the default is llm_only to preserve existing behavior.
func RunReaderPanelLLM(ctx context.Context, llm APILLMWithSystemPrompt, chapters []ChapterDef, chapterTexts []string, mode ...ReaderPanelMode) (*ReaderPanelReview, error) {
	selectedMode := ReaderPanelModeLLMOnly
	if len(mode) > 0 && mode[0] != "" {
		selectedMode = mode[0]
	}
	if selectedMode == ReaderPanelModeDeterministicOnly {
		return buildDeterministicReaderPanelReview(chapters, chapterTexts, nil), nil
	}

	review := &ReaderPanelReview{
		NovelID:       "bing-yang-yang-de-zhong-yao-wei",
		Deterministic: false,
		Version:       ReaderPanelVersion,
	}

	chapCtx := buildChapterContext(chapters, chapterTexts)

	perspectives := DefaultPerspectives()
	sysPrompts := []string{systemPromptSlowBurn, systemPromptGrowth, systemPromptNarrative}

	for i, pp := range perspectives {
		userPrompt := buildPerspectiveUserPrompt(pp, chapCtx)
		retryPrompt := buildPerspectiveRetryPrompt(pp, chapCtx)
		minObservations := 1
		obs, err := generateJSONArrayWithRetry[ReaderObservation](ctx, llm, sysPrompts[i], userPrompt, retryPrompt, minObservations)
		if err != nil {
			wrapped := fmt.Errorf("perspective %s: %w", pp.ID, err)
			if selectedMode == ReaderPanelModeDeterministicFallback {
				return runReaderPanelLLMFailureFallback(chapters, chapterTexts, wrapped)
			}
			return nil, wrapped
		}
		if minObservations > 0 && len(obs) == 0 {
			review.Fallbacks = append(review.Fallbacks, fmt.Sprintf("%s:empty_observations_after_retry", pp.ID))
		}
		review.Perspectives = append(review.Perspectives, PerspectiveReview{
			Perspective:  pp,
			Observations: obs,
		})
	}

	// Aftertaste call
	aftertastePrompt := buildAftertasteUserPrompt(chapCtx)
	retryAftertastePrompt := buildAftertasteRetryPrompt(chapCtx)
	aftertaste, err := generateJSONArrayWithRetry[AftertasteResponse](ctx, llm, systemPromptAftertaste, aftertastePrompt, retryAftertastePrompt, len(DefaultAftertasteQuestions()))
	if err != nil {
		wrapped := fmt.Errorf("aftertaste: %w", err)
		if selectedMode == ReaderPanelModeDeterministicFallback {
			return runReaderPanelLLMFailureFallback(chapters, chapterTexts, wrapped)
		}
		return nil, wrapped
	}
	review.Aftertaste = aftertaste
	if review.Aftertaste == nil {
		review.Aftertaste = []AftertasteResponse{}
	}

	// Cross-cutting call
	crossPrompt := buildCrossCuttingUserPrompt(chapCtx)
	retryCrossPrompt := crossPrompt + "\n\n如果上一轮输出为空，请严格返回 2-3 个跨视角模式的 JSON 数组，不要省略字段。"
	crossCutting, err := generateJSONArrayWithRetry[CrossCuttingPattern](ctx, llm, systemPromptCrossCutting, crossPrompt, retryCrossPrompt, 1)
	if err != nil {
		wrapped := fmt.Errorf("cross-cutting: %w", err)
		if selectedMode == ReaderPanelModeDeterministicFallback {
			return runReaderPanelLLMFailureFallback(chapters, chapterTexts, wrapped)
		}
		return nil, wrapped
	}
	review.CrossCutting = crossCutting
	if review.CrossCutting == nil {
		review.CrossCutting = []CrossCuttingPattern{}
	}

	if selectedMode == ReaderPanelModeDeterministicFallback && readerPanelReviewNeedsFallback(review) {
		fallback := buildDeterministicReaderPanelReview(chapters, chapterTexts, []string{"llm_reader_panel_low_confidence_or_empty"})
		return fallback, nil
	}

	return review, nil
}

func runReaderPanelLLMFailureFallback(chapters []ChapterDef, chapterTexts []string, err error) (*ReaderPanelReview, error) {
	fallbacks := []string{"llm_reader_panel_failed"}
	if err != nil {
		fallbacks = append(fallbacks, err.Error())
	}
	return buildDeterministicReaderPanelReview(chapters, chapterTexts, fallbacks), nil
}

func readerPanelReviewNeedsFallback(review *ReaderPanelReview) bool {
	if review == nil {
		return true
	}
	if len(review.Perspectives) == 0 {
		return true
	}
	summary := NormalizeReaderPanelReview(review)
	return summary.ReaderConfidence == "low" || (len(summary.Findings) == 0 && len(summary.ReaderStrengths) == 0)
}

func buildDeterministicReaderPanelReview(chapters []ChapterDef, chapterTexts []string, extraFallbacks []string) *ReaderPanelReview {
	review := &ReaderPanelReview{
		NovelID:       "bing-yang-yang-de-zhong-yao-wei",
		Deterministic: true,
		Version:       ReaderPanelVersion,
		Fallbacks:     append([]string{"deterministic_reader_panel"}, extraFallbacks...),
	}
	panel := DeterministicReaderPanel{Confidence: deterministicReaderConfidence}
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
			obs := ReaderObservation{Type: finding.Type, Chapter: finding.Chapter, Text: finding.Text, Severity: finding.Severity, Confidence: finding.Confidence}
			review.Perspectives[0].Observations = append(review.Perspectives[0].Observations, obs)
		}
	}
	return review
}

// APILLMWithSystemPrompt is the interface for LLMs that support custom system prompts.
type APILLMWithSystemPrompt interface {
	GenerateWithSystemPrompt(ctx context.Context, systemPrompt, userPrompt string) (string, error)
}

func buildPerspectiveUserPrompt(pp PerspectiveInfo, chapCtx string) string {
	return fmt.Sprintf(
		"以下是小说《病怏怏的中药味》25章的章节信息。\n\n%s\n\n请从「%s」视角给出 4-6 条观察，必须覆盖至少一个 strength，必要时给出 issue/question/resonance。只输出 JSON 数组。",
		chapCtx, pp.Name,
	)
}

func buildPerspectiveRetryPrompt(pp PerspectiveInfo, chapCtx string) string {
	return fmt.Sprintf(
		"上一轮「%s」视角输出为空、数量不足或不合规。请重试，并严格满足以下要求：\n1. 输出 4-6 条观察；\n2. 至少包含 1 条 strength；\n3. 每条必须包含 type、chapter、text、confidence；issue 还需包含 severity；\n4. 直接输出 JSON 数组，不要解释。\n\n章节信息如下：\n\n%s",
		pp.Name, chapCtx,
	)
}

func buildAftertasteUserPrompt(chapCtx string) string {
	var b strings.Builder
	b.WriteString("以下是小说《病怏怏的中药味》25章的章节信息。\n\n")
	b.WriteString(chapCtx)
	b.WriteString("\n\n请逐条回答以下 5 个余味问题，输出 JSON 数组。question 字段必须完整保留原题对象：\n")
	for i, q := range DefaultAftertasteQuestions() {
		fmt.Fprintf(&b, "%d. question=%s | motivation=%s | related_to=%s\n", i+1, q.Question, q.Motivation, strings.Join(q.RelatedTo, ","))
	}
	return b.String()
}

func buildAftertasteRetryPrompt(chapCtx string) string {
	return buildAftertasteUserPrompt(chapCtx) + "\n请重试，并确保返回 5 个元素，每个元素都包含完整的 question / reflection / signal 字段。"
}

func buildCrossCuttingUserPrompt(chapCtx string) string {
	return fmt.Sprintf("以下是小说《病怏怏的中药味》25章的章节信息。\n\n%s\n\n请识别 2-3 个跨视角模式，输出 JSON 数组。", chapCtx)
}

func generateJSONArrayWithRetry[T any](ctx context.Context, llm APILLMWithSystemPrompt, systemPrompt, userPrompt, retryPrompt string, minCount int) ([]T, error) {
	resp, err := llm.GenerateWithSystemPrompt(ctx, systemPrompt, userPrompt)
	if err != nil {
		return nil, err
	}
	result := extractJSONArray[T](resp)
	if len(result) >= minCount {
		return result, nil
	}
	if retryPrompt == "" {
		if result == nil {
			return []T{}, nil
		}
		return result, nil
	}
	resp, err = llm.GenerateWithSystemPrompt(ctx, systemPrompt, retryPrompt)
	if err != nil {
		return nil, err
	}
	result = extractJSONArray[T](resp)
	if result == nil {
		return []T{}, nil
	}
	return result, nil
}

// buildChapterContext constructs a structured chapter metadata string for LLM prompts.
func buildChapterContext(chapters []ChapterDef, chapterTexts []string) string {
	var b strings.Builder

	b.WriteString("【小说概览】\n")
	b.WriteString(fmt.Sprintf("章节数：%d\n", len(chapters)))
	b.WriteString("结构：上卷·苦香（ch01-ch12）、中卷·散了（ch13-ch21）、下卷·回响（ch22-ch25）\n")
	b.WriteString("视角：双POV（宋晚/江辞），部分章节双视角\n")
	b.WriteString("\n")

	b.WriteString("【主要人物弧】\n")
	b.WriteString("宋晚：药罐子→跑完八百米→停药→交男友→离婚→回国\n")
	b.WriteString("江辞：退缩×3（ch05/ch07/ch09）→固守→错过\n")
	b.WriteString("苏念北：知道→尊重→不说（道德锚点）\n")
	b.WriteString("\n")

	b.WriteString("【物件生命线】\n")
	b.WriteString("保温杯（ch01首次→ch07不喝了→ch22退回）\n")
	b.WriteString("伞（ch02递伞→ch21还伞）\n")
	b.WriteString("日记本（ch05写→ch24给看）\n")
	b.WriteString("信与药方（ch06收到→ch23发现）\n")
	b.WriteString("砂锅（ch03同款→贯穿上卷）\n")
	b.WriteString("盗版磁带（ch03→ch08→ch25）\n")
	b.WriteString("\n")

	b.WriteString("【逐章信息】\n")
	for i, ch := range chapters {
		fmt.Fprintf(&b, "=== 第%d章：%s ===\n", ch.Number, ch.Title)
		fmt.Fprintf(&b, "卷：%s | 时间：%s | 视角：%s\n", ch.Volume, ch.TimeLabel, ch.POV)
		fmt.Fprintf(&b, "情感目标：%s\n", ch.EmotionalTarget)
		fmt.Fprintf(&b, "节拍类型：%s\n", ch.BeatType)
		if ch.MonoNoAware != "" {
			fmt.Fprintf(&b, "物哀瞬间：%s\n", ch.MonoNoAware)
		}
		if ch.JayChouSong != "" {
			fmt.Fprintf(&b, "歌曲：《%s》— %s\n", ch.JayChouSong, ch.JayChouUsage)
		}

		if len(ch.Characters) > 0 {
			var charStrs []string
			for _, c := range ch.Characters {
				label := c.Name
				if c.POV {
					label += "【POV】"
				}
				charStrs = append(charStrs, label)
			}
			fmt.Fprintf(&b, "人物：%s\n", strings.Join(charStrs, "、"))
		}

		if len(ch.Objects) > 0 {
			var objStrs []string
			for _, o := range ch.Objects {
				s := o.Name
				if o.FirstApp {
					s += "（首次）"
				}
				if o.LastApp {
					s += "（最终）"
				}
				if o.Note != "" {
					s += "：" + o.Note
				}
				objStrs = append(objStrs, s)
			}
			fmt.Fprintf(&b, "物件：%s\n", strings.Join(objStrs, "；"))
		}

		if len(ch.KeyDetails) > 0 {
			n := 3
			if len(ch.KeyDetails) < n {
				n = len(ch.KeyDetails)
			}
			fmt.Fprintf(&b, "关键内容：%s\n", strings.Join(ch.KeyDetails[:n], "、"))
		}

		if i < len(chapterTexts) {
			text := strings.TrimSpace(chapterTexts[i])
			runes := []rune(text)
			if len(runes) > 0 {
				const sampleLen = 200
				sample := text
				if len(runes) > sampleLen {
					sample = string(runes[:sampleLen]) + "…"
				}
				sample = strings.ReplaceAll(sample, "\n", " ")
				fmt.Fprintf(&b, "文本样本：%s\n", sample)
			}
		}
		b.WriteString("\n")
	}

	return b.String()
}

// extractJSONArray parses a JSON array from LLM response, handling various wrappers.
func extractJSONArray[T any](response string) []T {
	cleaned := strings.TrimSpace(response)

	// Strip markdown fences
	if idx := strings.Index(cleaned, "```"); idx >= 0 {
		rest := cleaned[idx+3:]
		if idx2 := strings.Index(rest, "\n"); idx2 >= 0 {
			rest = rest[idx2+1:]
		} else {
			rest = ""
		}
		if idx3 := strings.LastIndex(rest, "```"); idx3 >= 0 {
			rest = rest[:idx3]
		}
		cleaned = strings.TrimSpace(rest)
	}

	// Find first JSON value start
	jsonStart := -1
	for i, ch := range cleaned {
		if ch == '{' || ch == '[' {
			jsonStart = i
			break
		}
	}
	if jsonStart < 0 {
		return nil
	}
	cleaned = cleaned[jsonStart:]

	// Direct array
	var result []T
	if cleaned[0] == '[' {
		if err := json.Unmarshal([]byte(cleaned), &result); err == nil {
			return result
		}
		// Try balanced bracket extraction
		depth := 0
		for i, ch := range cleaned {
			switch ch {
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					if err := json.Unmarshal([]byte(cleaned[:i+1]), &result); err == nil {
						return result
					}
					return nil
				}
			}
		}
		return nil
	}

	// Object — find balanced braces
	depth := 0
	objEnd := -1
	for i, ch := range cleaned {
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				objEnd = i
				break
			}
		}
		if objEnd >= 0 {
			break
		}
	}
	if objEnd < 0 {
		return nil
	}

	// Unmarshal as generic object and search for array values
	var rawObj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned[:objEnd+1]), &rawObj); err != nil {
		return nil
	}
	for _, v := range rawObj {
		if err := json.Unmarshal(v, &result); err == nil {
			return result
		}
		// Nested object
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(v, &inner); err == nil {
			for _, iv := range inner {
				if err := json.Unmarshal(iv, &result); err == nil {
					return result
				}
			}
		}
	}

	return nil
}
