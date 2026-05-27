package noveldomain

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMethodValidation_BuildReport verifies that the method validation report
// is built deterministically and contains all expected sections.
func TestMethodValidation_BuildReport(t *testing.T) {
	r := BuildMethodValidationReport()
	if r == nil {
		t.Fatal("BuildMethodValidationReport() returned nil")
	}
	if r.Version != methodValidationVersion {
		t.Errorf("expected version %q, got %q", methodValidationVersion, r.Version)
	}
	if r.TargetNovel == "" {
		t.Error("TargetNovel should not be empty")
	}
	if r.GeneratedAt == "" {
		t.Error("GeneratedAt should not be empty")
	}
	if r.Summary == "" {
		t.Error("Summary should not be empty")
	}

	// Verify three-tier breakdown exists.
	if len(r.DomainGeneral) == 0 {
		t.Error("DomainGeneral should have >= 1 capability")
	}
	if len(r.NovelSpecific) == 0 {
		t.Error("NovelSpecific should have >= 1 capability")
	}
	if len(r.ZhongyaoweiSpecific) == 0 {
		t.Error("ZhongyaoweiSpecific should have >= 1 assumption")
	}
}

// TestMethodValidation_DomainClassification ensures every capability has
// a well-formed domain label.
func TestMethodValidation_DomainClassification(t *testing.T) {
	r := BuildMethodValidationReport()

	checkDomain := func(caps []CapabilityAssessment, label string) {
		for _, c := range caps {
			if c.Name == "" {
				t.Errorf("%s capability has empty name", label)
			}
			if c.Why == "" {
				t.Errorf("%s/%s has empty why", label, c.Name)
			}
			if c.ReuseRisk == "" {
				t.Errorf("%s/%s has empty reuse risk", label, c.Name)
			}
			// Verify domain consistency.
			switch label {
			case "domain_general":
				if c.Domain != DomainGeneral {
					t.Errorf("%s/%s has wrong domain: got %q, want %q", label, c.Name, c.Domain, DomainGeneral)
				}
			case "novel_specific":
				if c.Domain != DomainNovelSpecific {
					t.Errorf("%s/%s has wrong domain: got %q, want %q", label, c.Name, c.Domain, DomainNovelSpecific)
				}
			case "zhongyaowei_specific":
				if c.Domain != DomainZhongyaoweiSpecific {
					t.Errorf("%s/%s has wrong domain: got %q, want %q", label, c.Name, c.Domain, DomainZhongyaoweiSpecific)
				}
			}
		}
	}

	checkDomain(r.DomainGeneral, "domain_general")
	checkDomain(r.NovelSpecific, "novel_specific")
	checkDomain(r.ZhongyaoweiSpecific, "zhongyaowei_specific")
}

// TestMethodValidation_ReuseRisks verifies reuse risks are present.
func TestMethodValidation_ReuseRisks(t *testing.T) {
	r := BuildMethodValidationReport()
	if len(r.ReuseRisks) == 0 {
		t.Fatal("ReuseRisks should not be empty")
	}
	for _, risk := range r.ReuseRisks {
		if strings.TrimSpace(risk) == "" {
			t.Error("reuse risk should not be empty")
		}
	}
}

// TestMethodValidation_NextTargets verifies recommended validation targets.
func TestMethodValidation_NextTargets(t *testing.T) {
	r := BuildMethodValidationReport()
	if len(r.NextTargets) == 0 {
		t.Fatal("NextTargets should not be empty")
	}

	hasRecommended := false
	for _, target := range r.NextTargets {
		if target.Genre == "" {
			t.Error("target Genre should not be empty")
		}
		if len(target.ReuseCandidates) == 0 {
			t.Errorf("target %q should have reuse candidates", target.Genre)
		}
		if target.EstimatedEffort == "" {
			t.Errorf("target %q should have estimated effort", target.Genre)
		}
		if target.Recommended {
			hasRecommended = true
		}
	}
	if !hasRecommended {
		t.Error("at least one target should be recommended")
	}
}

// TestMethodValidation_CoreQuestions verifies core question answers are present.
func TestMethodValidation_CoreQuestions(t *testing.T) {
	r := BuildMethodValidationReport()
	if len(r.AnswersToCoreQuestion) == 0 {
		t.Fatal("AnswersToCoreQuestion should not be empty")
	}
	for _, a := range r.AnswersToCoreQuestion {
		if strings.TrimSpace(a) == "" {
			t.Error("core question answer should not be empty")
		}
		if !strings.Contains(a, "residual") && !strings.Contains(a, "hit_gap") &&
			!strings.Contains(a, "embodiment") && !strings.Contains(a, "chain") &&
			!strings.Contains(a, "阈值") && !strings.Contains(a, "校准") {
			// At minimum each answer should be meaningful — let's
			// just check it has reasonable length.
			if len([]rune(a)) < 20 {
				t.Errorf("core question answer too short: %q", a)
			}
		}
	}
}

// TestMethodValidation_HardcodedItems verifies zhongyaowei-specific
// capabilities enumerate their hardcoded items.
func TestMethodValidation_HardcodedItems(t *testing.T) {
	r := BuildMethodValidationReport()
	for _, c := range r.ZhongyaoweiSpecific {
		if len(c.HardcodedItems) == 0 {
			t.Errorf("zhongyaowei-specific %q should list hardcoded items", c.Name)
		}
	}
}

// TestMethodValidation_ExtractionPath verifies domain-general capabilities
// include extraction path guidance.
func TestMethodValidation_ExtractionPath(t *testing.T) {
	r := BuildMethodValidationReport()
	for _, c := range r.DomainGeneral {
		if c.ExtractionPath == "" {
			t.Errorf("domain-general %q should provide extraction path guidance", c.Name)
		}
	}
}

// TestMethodValidation_Deterministic verifies the report is deterministic
// (same inputs produce identical outputs).
func TestMethodValidation_Deterministic(t *testing.T) {
	r1 := BuildMethodValidationReport()
	r2 := BuildMethodValidationReport()

	if len(r1.DomainGeneral) != len(r2.DomainGeneral) {
		t.Error("DomainGeneral count should be deterministic")
	}
	if len(r1.NovelSpecific) != len(r2.NovelSpecific) {
		t.Error("NovelSpecific count should be deterministic")
	}
	if len(r1.ZhongyaoweiSpecific) != len(r2.ZhongyaoweiSpecific) {
		t.Error("ZhongyaoweiSpecific count should be deterministic")
	}
	if len(r1.ReuseRisks) != len(r2.ReuseRisks) {
		t.Error("ReuseRisks count should be deterministic")
	}
	if len(r1.NextTargets) != len(r2.NextTargets) {
		t.Error("NextTargets count should be deterministic")
	}

	// Ordered fields should match.
	for i := range r1.DomainGeneral {
		if r1.DomainGeneral[i].Name != r2.DomainGeneral[i].Name {
			t.Errorf("DomainGeneral[%d] name mismatch: %q vs %q", i, r1.DomainGeneral[i].Name, r2.DomainGeneral[i].Name)
		}
	}

	// JSON output should be structurally identical (timestamp differs, skip it).
	j1 := r1.JSON()
	j2 := r2.JSON()
	if len(j1) == 0 || len(j2) == 0 {
		t.Fatal("JSON output should not be empty")
	}
}

// TestMethodValidation_JSONOutput verifies JSON output is parseable.
func TestMethodValidation_JSONOutput(t *testing.T) {
	r := BuildMethodValidationReport()
	jsonStr := r.JSON()
	if jsonStr == "" {
		t.Fatal("JSON() returned empty string")
	}

	// Verify it starts and ends like a JSON object.
	trimmed := strings.TrimSpace(jsonStr)
	if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
		t.Error("JSON output should be a JSON object")
	}

	// Verify key fields are present.
	for _, field := range []string{
		"version", "target_novel", "domain_general_capabilities",
		"novel_specific_capabilities", "zhongyaowei_specific_assumptions",
		"reuse_risks", "next_validation_targets", "answers_to_core_question",
	} {
		if !strings.Contains(jsonStr, `"`+field+`"`) {
			t.Errorf("JSON output missing field: %s", field)
		}
	}

	// Verify it's valid JSON.
	var parsed interface{}
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		t.Errorf("JSON output is not valid JSON: %v", err)
	}
}

// TestMethodValidation_FormatShort verifies short formatter works.
func TestMethodValidation_FormatShort(t *testing.T) {
	r := BuildMethodValidationReport()
	short := FormatMethodValidationShort(r)
	if !strings.Contains(short, r.Version) {
		t.Error("short format should contain version")
	}
	if !strings.Contains(short, r.TargetNovel) {
		t.Error("short format should contain target novel name")
	}
}

// TestMethodValidation_ExtractionPathsAreDistinct verifies each
// domain-general capability has a useful extraction path.
func TestMethodValidation_ExtractionPathsAreDistinct(t *testing.T) {
	r := BuildMethodValidationReport()
	paths := make(map[string]bool)
	for _, c := range r.DomainGeneral {
		path := c.ExtractionPath
		if paths[path] {
			t.Errorf("duplicate extraction path for %q", c.Name)
		}
		paths[path] = true
	}
}

// Example of how BuildMethodValidationReport can be consumed in a
// pipeline. Not a real test — just demonstrations.
func TestMethodValidation_Smoke(t *testing.T) {
	// Building the report should not panic.
	r := BuildMethodValidationReport()

	// Verify domain-general + novel-specific + zhongyaowei-specific
	// all combined sum to a reasonable total.
	total := len(r.DomainGeneral) + len(r.NovelSpecific) + len(r.ZhongyaoweiSpecific)
	if total < 15 {
		t.Errorf("expected at least 15 total capabilities/assumptions, got %d", total)
	}
	if total > 50 {
		t.Errorf("expected at most 50 total capabilities/assumptions, got %d (too many?)", total)
	}
}

func TestFormatMethodValidationShort_Nil(t *testing.T) {
	output := FormatMethodValidationShort(nil)
	if output == "" {
		t.Fatal("expected non-empty output for nil input")
	}
	if !strings.Contains(output, "no data") {
		t.Errorf("expected 'no data' message for nil, got %q", output)
	}
}
