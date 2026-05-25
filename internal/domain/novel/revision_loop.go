package noveldomain

import "fmt"

type RevisionLoopArtifact struct {
	Version       string             `json:"version"`
	Deterministic bool               `json:"deterministic"`
	Items         []RevisionLoopItem `json:"items"`
	Summary       string             `json:"summary"`
}

type RevisionLoopItem struct {
	FindingSource string `json:"finding_source"`
	FindingType   string `json:"finding_type"`
	GeneratedTask string `json:"generated_task"`
	RerunTarget   string `json:"rerun_target"`
	AfterDiff     string `json:"after_diff,omitempty"`
	NextDecision  string `json:"next_decision"`
	Provenance    string `json:"provenance"`
}

func BuildRevisionLoopArtifact(report NovelQualityReport) *RevisionLoopArtifact {
	items := make([]RevisionLoopItem, 0)
	for _, task := range report.AestheticRevisionTasks {
		decision := "continue_revision"
		if task.Type == FindingEchoStructure {
			decision = "hold_as_soft_debt"
		}
		items = append(items, RevisionLoopItem{FindingSource: "IntentFinding", FindingType: string(task.Type), GeneratedTask: string(task.ID), RerunTarget: task.ChapterID, AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: decision, Provenance: "p5_intent"})
	}
	if report.ReaderSignals != nil {
		for i, f := range report.ReaderSignals.Findings {
			decision := "continue_revision"
			if f.Type == ObservationQuestion || containsEchoDebt(f.Text) {
				decision = "hold_as_soft_debt"
			}
			items = append(items, RevisionLoopItem{FindingSource: "ReaderFinding", FindingType: string(f.Type), GeneratedTask: fmt.Sprintf("reader-%02d-%s", i+1, f.Chapter), RerunTarget: f.Chapter, AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: decision, Provenance: "p3_reader"})
		}
	}
	if len(report.AestheticRevisionTasks) > 0 && report.ReaderSignals != nil && len(report.ReaderSignals.Findings) > 0 {
		items = append(items, RevisionLoopItem{FindingSource: "MergedFinding", FindingType: "p3_p5_joint", GeneratedTask: "merged-reader-intent-queue", RerunTarget: "targeted_chapters", AfterDiff: baselineDecision(report.BaselineDiff), NextDecision: "rerun_specific_chapters", Provenance: "p3_reader+p5_intent"})
	}
	art := &RevisionLoopArtifact{Version: "revision_loop_v0", Deterministic: true, Items: items}
	art.Summary = fmt.Sprintf("Revision loop: %d machine-consumable queue items", len(items))
	return art
}

func baselineDecision(diff *RevisionBaselineDiff) string {
	if diff == nil {
		return "not_rerun"
	}
	if diff.Deltas.OverallScore > 1 || diff.Deltas.ReadinessScore > 1 {
		return "improved"
	}
	if diff.Deltas.OverallScore < -1 || diff.Deltas.ReadinessScore < -1 {
		return "regressed"
	}
	return "unchanged"
}

func containsEchoDebt(text string) bool {
	return containsAny(text, []string{"echo_structure", "回响", "回声", "呼应"})
}
