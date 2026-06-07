package noveldomain

import (
	"context"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ── relationshipStateValidator ────────────────────────────────

type relationshipStateValidator struct{ p *Plugin }

func (v *relationshipStateValidator) Name() string { return "relationship_state" }

// relationRuleForChapter returns all RelationRules matching chapter n.
func relationRuleForChapter(n int) []RelationRule {
	var rules []RelationRule
	for i := range RelationRules {
		if RelationRules[i].FromChapter <= n && n <= RelationRules[i].ToChapter {
			rules = append(rules, RelationRules[i])
		}
	}
	return rules
}

func (v *relationshipStateValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.8,
			Message: "no chapter output yet", Severity: quality.Info}, nil
	}
	n := v.p.chapterNum
	rules := relationRuleForChapter(n)
	if len(rules) == 0 {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.8,
			Message: fmt.Sprintf("no relation rules for ch%d", n), Severity: quality.Info}, nil
	}

	score := 100.0
	var issues []string
	details := map[string]interface{}{"chapter": n, "rule_type": "relationship_state"}
	hasMustNotViolation := false

	// ── 1. mustNot ──
	for _, rule := range rules {
		for _, mn := range rule.MustNot {
			if strings.Contains(text, mn) {
				score -= 50
				issues = append(issues, fmt.Sprintf("forbidden term %q", mn))
				hasMustNotViolation = true
			}
		}
	}

	// ── 2. skeleton sequence ──
	for _, rule := range rules {
		if len(rule.Skeleton) == 0 {
			continue
		}
		for _, step := range rule.Skeleton {
			stepFound := false
			wrongActor := ""
			for _, kw := range step.AnyOf {
				if strings.Contains(text, kw) {
					stepFound = true
					kwIdx := strings.Index(text, kw)
					if kwIdx >= 0 {
						start := kwIdx - 40
						if start < 0 {
							start = 0
						}
						end := kwIdx + len(kw) + 40
						if end > len(text) {
							end = len(text)
						}
						window := text[start:end]

						if step.Actor != "" && !strings.Contains(window, step.Actor) {
							others := []string{"林小满", "陈小满", "苏念北", "周慧", "王海"}
							for _, o := range others {
								if strings.Contains(window, o) {
									wrongActor = o
									break
								}
							}
							if wrongActor == "" {
								stepFound = true
							}
						}
					}
					break
				}
			}
			if stepFound && wrongActor != "" {
				score -= 40
				issues = append(issues, fmt.Sprintf("action skeleton %q: wrong actor %q (should be %q)", step.Note, wrongActor, step.Actor))
			} else if !stepFound {
				score -= 20
				issues = append(issues, fmt.Sprintf("action skeleton missing: %q (actor=%s)", step.Note, step.Actor))
			}
		}
	}

	if score < 0 {
		score = 0
	}
	passed := len(issues) == 0
	details["issues"] = issues

	sev := quality.Warn
	if hasMustNotViolation {
		sev = quality.Critical
	} else if !passed {
		sev = quality.Error
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.8,
		Message:  fmt.Sprintf("relationship state: ch%02d — %d issues", n, len(issues)),
		Details:  details,
		Severity: sev,
	}, nil
}
