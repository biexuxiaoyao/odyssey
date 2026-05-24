package noveldomain

import (
	"context"
	"fmt"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ═══════════════════════════════════════════════════════════════
// silence_validator.go — silenceDensityValidator 实现
//
// This validator is the quality gate for negative space. It operates at
// chapter level, checking the generated text for adequate silence density,
// proper distribution, and alignment with the BE silence curve.
//
// Design principle:
//   BE literature without silence is melodrama, not tragedy. The validator
//   enforces this by treating silence as a POSITIVE quality dimension —
//   too much dialogue, too little withheld speech, and action-without-speech
//   substitution rates that are too low all trigger validation failures.
// ═══════════════════════════════════════════════════════════════

// silenceDensityValidator validates chapter text for adequate negative space.
type silenceDensityValidator struct {
	p *Plugin
}

func (v *silenceDensityValidator) Name() string { return "silence_density" }

func (v *silenceDensityValidator) Validate(_ context.Context, _ quality.ValidationInput) (quality.ValidationOutput, error) {
	text := v.p.chapterText
	if text == "" {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter output yet", Severity: quality.Info,
		}, nil
	}

	n := v.p.chapterNum
	if n <= 0 || n > len(v.p.chaptersDef) {
		return quality.ValidationOutput{
			Passed: true, Score: 100, Weight: 1.0,
			Message: "no chapter definition available", Severity: quality.Info,
		}, nil
	}

	ch := v.p.chaptersDef[n-1]
	metrics := AnalyzeChapterSilence(n, ch.Title, text)

	// ── Get the expected silence target for this chapter ──
	expected := SilenceTargetForChapter(n, ch)

	var issues []string
	score := 100.0

	// ── Check 1: Minimum silence density ──
	// Each chapter must meet its target silence density, varying by phase.
	minDensity := expected.TargetDensity * 0.6
	if metrics.SilenceDensity < minDensity {
		score -= 30
		issues = append(issues, fmt.Sprintf(
			"silence density %.2f below minimum %.2f (expected %.2f for phase): only %d silence instances in text",
			metrics.SilenceDensity, minDensity, expected.TargetDensity, metrics.TotalCount))
	} else if metrics.SilenceDensity < expected.TargetDensity {
		score -= 10
		issues = append(issues, fmt.Sprintf(
			"silence density %.2f below target %.2f: %d instances — consider adding more withheld speech or stillness",
			metrics.SilenceDensity, expected.TargetDensity, metrics.TotalCount))
	}

	// ── Check 2: Dialogic silence density ──
	// The heart of BE writing: withheld speech and action-substitution.
	minDialogic := expected.TargetDialogicRate * 0.5
	if metrics.DialogicDensity < minDialogic && expected.TargetDialogicRate > 0 {
		score -= 25
		issues = append(issues, fmt.Sprintf(
			"dialogic silence density %.2f below minimum %.2f: only %d instances of withheld speech or action-substitution",
			metrics.DialogicDensity, minDialogic, metrics.DialogicCount))
	}

	// ── Check 3: Action-substitution rate ──
	// After emotional prompts, at least some should be answered by action, not speech.
	if metrics.EmotionalPrompts > 0 && metrics.ActionSubstitutionRate < 0.3 && expected.TargetDialogicRate > 0 {
		score -= 15
		issues = append(issues, fmt.Sprintf(
			"action-substitution rate %.0f%% too low: %d emotional prompts but only %d answered by action instead of speech",
			metrics.ActionSubstitutionRate*100, metrics.EmotionalPrompts, metrics.PromptsAnsweredByAction))
	}

	// ── Check 4: Dialogue percentage ──
	// Dialogue-heavy chapters in BE literature are suspicious.
	if metrics.DialoguePercentage > expected.MaxDialoguePercent {
		score -= 20
		issues = append(issues, fmt.Sprintf(
			"dialogue percentage %.0f%% exceeds max %.0f%%: BE literature should favor silence over speech",
			metrics.DialoguePercentage*100, expected.MaxDialoguePercent*100))
	}

	// ── Check 5: "说" count vs silence-action count ──
	if metrics.DialogicCount > 0 && metrics.SilenceActionRatio < 0.2 && metrics.SaidCount > 5 {
		score -= 10
		issues = append(issues, fmt.Sprintf(
			"silence-action ratio %.2f too low: %d instances of '说' but only %d silence-actions — characters should act more than they speak",
			metrics.SilenceActionRatio, metrics.SaidCount, metrics.DialogicCount))
	}

	// ── Check 6: Cluster detection ──
	// Silence must be distributed, not clustered.
	if metrics.ClusterScore < 0.5 {
		score -= 15
		issues = append(issues, fmt.Sprintf(
			"silence clustering detected (score %.2f): %d instances but they may be concentrated in one section",
			metrics.ClusterScore, metrics.TotalCount))
	}

	// ── Check 7: Somatic silence for key characters ──
	// In BE literature, stillness carries more weight than speech.
	if metrics.SomaticDensity < 0.5 && expected.TargetDensity > 0.2 {
		score -= 10
		issues = append(issues, fmt.Sprintf(
			"somatic silence density %.2f too low: add more physical stillness, breathing changes, or gaze-without-speech",
			metrics.SomaticDensity))
	}

	passed := len(issues) == 0
	if score < 0 {
		score = 0
	}

	details := map[string]interface{}{
		"chapter":                  n,
		"silence_density":          fmt.Sprintf("%.2f/1000chars", metrics.SilenceDensity),
		"total_instances":          metrics.TotalCount,
		"dialogic_count":           metrics.DialogicCount,
		"somatic_count":            metrics.SomaticCount,
		"dialogue_percentage":      fmt.Sprintf("%.0f%%", metrics.DialoguePercentage*100),
		"action_substitution_rate": fmt.Sprintf("%.0f%%", metrics.ActionSubstitutionRate*100),
		"said_count":               metrics.SaidCount,
		"silence_action_ratio":     fmt.Sprintf("%.2f", metrics.SilenceActionRatio),
		"cluster_score":            fmt.Sprintf("%.2f", metrics.ClusterScore),
		"paragraph_rhythm_stddev":  fmt.Sprintf("%.1f", metrics.ParagraphLengthStdDev),
		"expected_density":         fmt.Sprintf("%.2f", expected.TargetDensity),
		"phase":                    PhaseForChapter(n),
	}
	if len(issues) > 0 {
		details["issues"] = issues
	}

	severity := quality.Info
	if !passed {
		if score < 40 {
			severity = quality.Error
		} else {
			severity = quality.Warn
		}
	}

	return quality.ValidationOutput{
		Passed:   passed,
		Score:    score,
		Weight:   0.8,
		Message:  fmt.Sprintf("silence density: ch%02d — density=%.2f, %d instances, %d issues", n, metrics.SilenceDensity, metrics.TotalCount, len(issues)),
		Details:  details,
		Severity: severity,
	}, nil
}

// ─────────────────────────────────────────────────────────────
// Cross-Chapter Silence Curve Analyzer
// Runs after all chapters are generated (in completedHook or final audit).
// ─────────────────────────────────────────────────────────────

// AnalyzeCrossChapterSilence processes all generated chapters and produces
// a curve conformance report.
func AnalyzeCrossChapterSilence(chapters []string, chapterDefs []ChapterDef) CrossChapterSilenceReport {
	report := CrossChapterSilenceReport{
		WorldID: zhongyaoweiWorldID,
	}

	var chapterMetrics []SilenceChapterMetrics
	squaredErrors := 0.0
	count := 0

	for i, text := range chapters {
		n := i + 1
		var title string
		if n <= len(chapterDefs) {
			title = chapterDefs[n-1].Title
		} else {
			title = fmt.Sprintf("第%d章", n)
		}

		metrics := AnalyzeChapterSilence(n, title, text)
		chapterMetrics = append(chapterMetrics, metrics)

		// Compute curve fit: compare actual density to expected
		expected := SilenceCurveForChapter(n)
		if expected != nil {
			diff := metrics.SilenceDensity - expected.ExpectedDensity
			squaredErrors += diff * diff
			count++

			// Check for anomalies
			if metrics.SilenceDensity < expected.ToleranceLow {
				report.Anomalies = append(report.Anomalies, SilenceCurveAnomaly{
					Chapter:  n,
					Issue:    fmt.Sprintf("silence density %.2f below tolerance %.2f in %s phase", metrics.SilenceDensity, expected.ToleranceLow, expected.Phase),
					Expected: expected.ExpectedDensity,
					Actual:   metrics.SilenceDensity,
					Severity: "warn",
				})
			} else if metrics.SilenceDensity > expected.ToleranceHigh {
				report.Anomalies = append(report.Anomalies, SilenceCurveAnomaly{
					Chapter:  n,
					Issue:    fmt.Sprintf("silence density %.2f above tolerance %.2f in %s phase — text may be overly silent (emotionally numb)", metrics.SilenceDensity, expected.ToleranceHigh, expected.Phase),
					Expected: expected.ExpectedDensity,
					Actual:   metrics.SilenceDensity,
					Severity: "warn",
				})
			}
		}
	}

	report.Chapters = chapterMetrics

	if count > 0 {
		rmse := squaredErrors / float64(count)
		// Curve fit: 1.0 = perfect, RMSE of 1.0 = 0 fit
		report.CurveFit = 1.0 - rmse/2.0
		if report.CurveFit < 0 {
			report.CurveFit = 0
		}
		if report.CurveFit > 1.0 {
			report.CurveFit = 1.0
		}
	}

	// Summary
	switch {
	case report.CurveFit >= 0.8:
		report.Summary = "Silence curve well-aligned with expected BE trajectory — negative space is properly managed across chapters."
	case report.CurveFit >= 0.5:
		report.Summary = fmt.Sprintf("Silence curve moderately aligned (%.0f%%). %d chapters deviate from expected density.", report.CurveFit*100, len(report.Anomalies))
	default:
		report.Summary = fmt.Sprintf("Silence curve significantly misaligned (%.0f%%). %d chapters deviate — review chapter-level silence profiles.", report.CurveFit*100, len(report.Anomalies))
	}

	return report
}
