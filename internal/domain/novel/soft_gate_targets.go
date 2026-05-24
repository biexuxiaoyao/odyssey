package noveldomain

import "fmt"

const softGateTargetsVersion = "soft_gate_targets_v0"

type SoftGateTarget struct {
	Version             string                 `json:"version"`
	TargetID            string                 `json:"target_id"`
	Label               string                 `json:"label"`
	Status              string                 `json:"status"`
	Metrics             []SoftGateTargetMetric `json:"metrics"`
	LinkedTasks         []RevisionTask         `json:"linked_revision_tasks,omitempty"`
	LinkedWeakChapters  []int                  `json:"linked_weak_chapters,omitempty"`
	LinkedPromptBundles []int                  `json:"linked_prompt_bundles,omitempty"`
	RecheckHints        []string               `json:"recheck_hints"`
}

type SoftGateTargetMetric struct {
	Metric       string  `json:"metric"`
	CurrentValue float64 `json:"current_value"`
	TargetValue  float64 `json:"target_value"`
	RemainingGap float64 `json:"remaining_gap"`
	Unit         string  `json:"unit"`
	Status       string  `json:"status"`
}

func BuildSoftGateTargets(report NovelQualityReport) []SoftGateTarget {
	first := SoftGateTarget{
		Version:  softGateTargetsVersion,
		TargetID: "soft-gate-stage-1",
		Label:    "第一目标：总字数 >=40%、closure >=70%、final audit open issue <=5",
		Metrics: []SoftGateTargetMetric{
			softGateMetric("target_word_ratio", report.TargetWordRatio, 0.4, "ratio"),
			softGateMetric("closure_score_avg", report.ClosureScoreAvg, 0.7, "ratio"),
			softGateIssueMetric("final_audit_open_issues", report.FinalAuditIssueCounts.total(), 5),
		},
		LinkedTasks:         softGateLinkedTasks(report, []string{"length", "closure", "final_audit"}),
		LinkedWeakChapters:  firstBatchChapters(report),
		LinkedPromptBundles: promptBundleChapters(report),
		RecheckHints: []string{
			"rerun quality report and inspect target_word_ratio, closure_score_avg and final audit issue count",
			"confirm first-batch weak chapters have prompt bundles and recheck hints",
		},
	}
	first.Status = softGateTargetStatus(first.Metrics)
	second := SoftGateTarget{
		Version:  softGateTargetsVersion,
		TargetID: "soft-gate-stage-2",
		Label:    "第二目标：总字数 >=70%",
		Metrics: []SoftGateTargetMetric{
			softGateMetric("target_word_ratio", report.TargetWordRatio, 0.7, "ratio"),
		},
		LinkedTasks:         softGateLinkedTasks(report, []string{"length"}),
		LinkedWeakChapters:  firstBatchChapters(report),
		LinkedPromptBundles: promptBundleChapters(report),
		RecheckHints: []string{
			"rerun quality report and confirm target_word_ratio reaches 70% before prose polish review",
		},
	}
	second.Status = softGateTargetStatus(second.Metrics)
	return []SoftGateTarget{first, second}
}

func softGateMetric(name string, current, target float64, unit string) SoftGateTargetMetric {
	gap := target - current
	if gap < 0 {
		gap = 0
	}
	metric := SoftGateTargetMetric{Metric: name, CurrentValue: round4(current), TargetValue: round4(target), RemainingGap: round4(gap), Unit: unit}
	if gap == 0 {
		metric.Status = "pass"
	} else if current > 0 {
		metric.Status = "warn"
	} else {
		metric.Status = "fail"
	}
	return metric
}

func softGateIssueMetric(name string, current, target int) SoftGateTargetMetric {
	gap := current - target
	if gap < 0 {
		gap = 0
	}
	metric := SoftGateTargetMetric{Metric: name, CurrentValue: float64(current), TargetValue: float64(target), RemainingGap: float64(gap), Unit: "count"}
	if gap == 0 {
		metric.Status = "pass"
	} else if current <= target*2 {
		metric.Status = "warn"
	} else {
		metric.Status = "fail"
	}
	return metric
}

func softGateTargetStatus(metrics []SoftGateTargetMetric) string {
	status := "pass"
	for _, metric := range metrics {
		if metric.Status == "fail" {
			return "fail"
		}
		if metric.Status == "warn" {
			status = "warn"
		}
	}
	return status
}

func softGateLinkedTasks(report NovelQualityReport, categories []string) []RevisionTask {
	set := make(map[string]bool, len(categories))
	for _, category := range categories {
		set[category] = true
	}
	tasks := make([]RevisionTask, 0)
	for _, task := range report.RevisionRepairQueue {
		if set[task.Category] {
			tasks = append(tasks, task)
		}
	}
	if len(tasks) > 8 {
		return tasks[:8]
	}
	return tasks
}

func promptBundleChapters(report NovelQualityReport) []int {
	chapters := make([]int, 0, len(report.RevisionPromptBundles))
	for _, bundle := range report.RevisionPromptBundles {
		chapters = append(chapters, bundle.Chapter)
	}
	return chapters
}

func softGateTargetLine(target SoftGateTarget) string {
	return fmt.Sprintf("%s %s", target.TargetID, target.Status)
}
