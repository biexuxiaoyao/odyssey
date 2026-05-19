package novel

import (
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// QualityFeedback contains structured feedback for the LLM retry loop.
type QualityFeedback struct {
	GateName         string
	Score            float64
	ViolationDetails []string
	RewritePrompt    string // actionable instruction for the LLM
}

// buildRetryFeedback collects all gate failures from a set of validation outputs
// and generates a unified retry prompt section for the LLM.
//
// For each failed validation it extracts rewrite_suggestions and violation details
// from the Details map, then composes a "=== 修正指令 ===" section.
func buildRetryFeedback(results []quality.ValidationOutput) string {
	var failures []quality.ValidationOutput
	for _, r := range results {
		if !r.Passed {
			failures = append(failures, r)
		}
	}
	if len(failures) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n\n=== 修正指令 ===\n")
	b.WriteString(fmt.Sprintf(
		"上一轮生成未通过 %d 项品质检查，请根据以下反馈重写本章正文：\n\n",
		len(failures),
	))

	for i, f := range failures {
		b.WriteString(fmt.Sprintf("【问题 %d】%s（得分: %.0f/100）\n", i+1, f.Message, f.Score))
		if f.Details != nil {
			if suggestions, ok := f.Details["rewrite_suggestions"].([]string); ok {
				for _, s := range suggestions {
					b.WriteString(fmt.Sprintf("  → 重写建议：%s\n", s))
				}
			}
			if violations, ok := f.Details["violations"].([]string); ok {
				for _, v := range violations {
					b.WriteString(fmt.Sprintf("  · 违规项：%s\n", v))
				}
			}
			if warnings, ok := f.Details["warnings"].([]string); ok {
				for _, w := range warnings {
					b.WriteString(fmt.Sprintf("  · 警告：%s\n", w))
				}
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("请重写本章正文，确保解决上述所有问题。不要简单重试相同内容。")
	return b.String()
}
