package noveldomain

import (
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

func TestBuildFeedbackPackageWithPromisePlan_Ch06ForbiddenTermGetsExplicitRewrite(t *testing.T) {
	results := []quality.ValidationOutput{
		{
			Passed:   false,
			Score:    50,
			Weight:   0.8,
			Message:  "relationship state: ch06 — 1 issues",
			Severity: quality.Critical,
			Details: map[string]interface{}{
				"chapter":   6,
				"rule_type": "relationship_state",
				"issues":    []string{`forbidden term "七班"`},
			},
		},
	}

	text := strings.Repeat("毕业那天她把信封压在语文书下。", 12) +
		"他差一点写到高一开学后去七班门口找她，又把那句话划掉。" +
		strings.Repeat("她只看见信纸正面的意大利三个字。", 12)

	pkg := BuildFeedbackPackageWithPromisePlan(results, text, 6, nil)
	if pkg == nil {
		t.Fatal("expected feedback package")
	}

	for _, want := range []string{"七班", "初中毕业当下", "信件场景"} {
		if !strings.Contains(pkg.RewritePrompt, want) {
			t.Fatalf("expected rewrite prompt to contain %q, got:\n%s", want, pkg.RewritePrompt)
		}
	}
	for _, want := range []string{"命中禁词：七班", "七班门口找她"} {
		if !strings.Contains(pkg.TargetSegment, want) {
			t.Fatalf("expected target segment to contain %q, got:\n%s", want, pkg.TargetSegment)
		}
	}
}
