package noveldomain

import (
	"context"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ── chapterAnchorConflictValidator ────────────────────────────

type chapterAnchorConflictValidator struct{ p *Plugin }

func (v *chapterAnchorConflictValidator) Name() string { return "chapter_anchor_conflict" }

// anchorRuleForChapter finds AnchorRule matching chapter n.
func anchorRuleForChapter(n int) *AnchorRule {
	for i := range AnchorRules {
		if AnchorRules[i].FromChapter <= n && n <= AnchorRules[i].ToChapter {
			return &AnchorRules[i]
		}
	}
	return nil
}

func (v *chapterAnchorConflictValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.8,
			Message: "no chapter output yet", Severity: quality.Info}, nil
	}
	n := v.p.chapterNum
	anchors := anchorRuleForChapter(n)
	if anchors == nil {
		return quality.ValidationOutput{Passed: true, Score: 100, Weight: 0.8,
			Message: fmt.Sprintf("no anchor rule for ch%d", n), Severity: quality.Info}, nil
	}

	score := 100.0
	var issues []string

	anchorFound := 0
	for _, at := range anchors.MustContain {
		if strings.Contains(text, at) {
			anchorFound++
		}
	}
	if anchorFound == 0 && len(anchors.MustContain) > 0 {
		score -= 30
		issues = append(issues, fmt.Sprintf("anchor conflict: ch%d — no anchor terms found (%v)", n, anchors.MustContain))
	}

	for _, ct := range anchors.Forbidden {
		if strings.Contains(text, ct) {
			score -= 50
			issues = append(issues, fmt.Sprintf("anchor conflict: ch%d — forbidden term %q", n, ct))
		}
	}

	if score < 0 {
		score = 0
	}
	passed := len(issues) == 0

	hasConflict := false
	for _, ct := range anchors.Forbidden {
		if strings.Contains(text, ct) {
			hasConflict = true
			break
		}
	}

	sev := quality.Warn
	if hasConflict {
		sev = quality.Critical
	} else if !passed {
		sev = quality.Error
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.8,
		Message:  fmt.Sprintf("anchor conflict: ch%02d — %d anchor(s) found, %d conflict(s)", n, anchorFound, len(issues)),
		Details:  map[string]interface{}{"chapter": n, "anchor_found": anchorFound, "issues": issues},
		Severity: sev,
	}, nil
}
