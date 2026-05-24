package noveldomain

import (
	"context"
	"strings"
	"testing"
)

type llmCall struct {
	system string
	user   string
}

type scriptedLLM struct {
	responses []string
	calls     []llmCall
}

func (m *scriptedLLM) GenerateWithSystemPrompt(_ context.Context, systemPrompt, userPrompt string) (string, error) {
	m.calls = append(m.calls, llmCall{system: systemPrompt, user: userPrompt})
	if len(m.responses) == 0 {
		return "[]", nil
	}
	resp := m.responses[0]
	m.responses = m.responses[1:]
	return resp, nil
}

func TestRunReaderPanelLLM_RetriesEmptyPerspectiveAndIncludesAftertasteQuestions(t *testing.T) {
	mock := &scriptedLLM{
		responses: []string{
			"[]",
			`[{"type":"strength","chapter":"ch01","text":"慢热成立","confidence":"high"}]`,
			`[{"type":"strength","chapter":"ch01","text":"成长成立","confidence":"high"}]`,
			`[{"type":"strength","chapter":"ch01","text":"结构成立","confidence":"high"}]`,
			`[
				{"question":{"question":"中药味是否不可替代——如果换一个设定（比如其他慢性病），故事还会一样疼吗？","motivation":"检验设定与叙事的绑定深度——药味不能只是装饰，它必须嵌入命运结构","related_to":["motif_progression","mono_no_aware"]},"reflection":"可替代性低。","signal":"positive"},
				{"question":{"question":"结尾是否让前文重新发疼——读完 ch25 之后，ch01 的两个保温杯是否有了新的重量？","motivation":"检验回忆效应——好BE应该让读者想重读前文，发现当时没注意的细节","related_to":["foreshadow_payoff","object_weight"]},"reflection":"有新的重量。","signal":"positive"},
				{"question":{"question":"读者是否被留下——读完三天后，脑子里还会不会闪过某个画面？","motivation":"检验resonance——不是为了打分，而是为了确认故事有aftertaste","related_to":["silence_quality","correct_but_flat"]},"reflection":"会。","signal":"mixed"},
				{"question":{"question":"信息差是否被公平使用——读者'知道他不知道'的时刻，是否被用来制造张力而非优越感？","motivation":"检验戏剧性反讽是否诚实——不能让读者觉得自己在偷看","related_to":["dramatic_irony","epistemic_validator"]},"reflection":"大体公平。","signal":"mixed"},
				{"question":{"question":"如果宋晚和江辞有一个人能开口，故事还会是 BE 吗——他们的沉默是性格还是剧情需要？","motivation":"检验有无外部事故依赖——真正的 BE 应该源于人物性格而非情节安排","related_to":["character_arc","relationship_arc"]},"reflection":"仍然是 BE。","signal":"positive"}
			]`,
			`[{"title":"物件即记忆","description":"保温杯与药方共同承载时间。","perspectives":["slow_burn_emotion","narrative_completeness"],"chapters":["ch01","ch22"]}]`,
		},
	}

	review, err := RunReaderPanelLLM(context.Background(), mock, AllChapters[:2], []string{"第一章文本", "第二章文本"})
	if err != nil {
		t.Fatalf("RunReaderPanelLLM: %v", err)
	}

	if got := len(review.Perspectives[0].Observations); got != 1 {
		t.Fatalf("expected retry to recover first perspective observations, got %d", got)
	}
	if got := len(review.Aftertaste); got != len(DefaultAftertasteQuestions()) {
		t.Fatalf("expected %d aftertaste answers, got %d", len(DefaultAftertasteQuestions()), got)
	}
	if review.Aftertaste[0].Question.Question == "" {
		t.Fatal("expected aftertaste question payload to be preserved")
	}
	if len(mock.calls) != 6 {
		t.Fatalf("expected 6 llm calls with one retry, got %d", len(mock.calls))
	}
	aftertastePrompt := mock.calls[4].user
	for _, q := range DefaultAftertasteQuestions() {
		if !strings.Contains(aftertastePrompt, q.Question) {
			t.Fatalf("aftertaste prompt missing question %q", q.Question)
		}
	}
	if !strings.Contains(mock.calls[1].user, "上一轮") {
		t.Fatal("expected retry prompt to mention previous empty output")
	}
}
