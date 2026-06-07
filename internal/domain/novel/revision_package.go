package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const revisionPackageVersion = "revision_package_v0"

type RevisionRepairPackage struct {
	Version            string         `json:"version"`
	PackageID          string         `json:"package_id"`
	Category           string         `json:"category"`
	Priority           string         `json:"priority"`
	TargetChapters     []int          `json:"target_chapters,omitempty"`
	ChapterSpan        string         `json:"chapter_span,omitempty"`
	WhyNow             string         `json:"why_now"`
	RequiredTasks      []RevisionTask `json:"required_tasks"`
	AcceptanceCriteria []string       `json:"acceptance_criteria"`
	PromptBundleText   string         `json:"prompt_bundle_text"`
	RecheckHints       []string       `json:"recheck_hints"`
	PromisePlanHints   []string       `json:"promise_plan_hints,omitempty"`
}

func BuildTopRiskRevisionPackages(report NovelQualityReport) []RevisionRepairPackage {
	queue := report.RevisionRepairQueue
	if len(queue) == 0 && report.RevisionPlan != nil {
		queue = BuildRevisionRepairQueue(report)
	}
	if !hasRevisionCategory(queue, "character_arc") {
		if task, ok := fallbackPackageTask(report, "character_arc"); ok {
			queue = append(queue, task)
			completeRevisionTasks(queue)
		}
	}
	weakChapters := firstNChapterNumbers(weakestRevisionChapters(report.Chapters, 5), 5)
	categories := []string{"closure", "final_audit", "length", "character_arc", "foreshadow_payoff", "pacing"}
	packages := make([]RevisionRepairPackage, 0, len(categories))
	for i, category := range categories {
		tasks := tasksForPackageCategory(queue, report, category)
		if len(tasks) == 0 && category == "character_arc" && report.CharacterArc != nil {
			tasks = []RevisionTask{{Priority: riskToP(report.CharacterArc.CharacterArcRisk), Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Repair cross-chapter character arc risk; current score %.1f.", report.CharacterArc.OverallScore), Acceptance: "Character arc risk is low or no stalled arc remains first-priority.", Evidence: fmt.Sprintf("arc_score=%.1f stalled=%d", report.CharacterArc.OverallScore, len(report.CharacterArc.StalledCharacterArcs)), EstimatedEffort: "medium"}}
			completeRevisionTasks(tasks)
		}
		if len(tasks) == 0 {
			if task, ok := fallbackPackageTask(report, category); ok {
				tasks = []RevisionTask{task}
				completeRevisionTasks(tasks)
			}
		}
		if len(tasks) == 0 {
			continue
		}
		pkg := RevisionRepairPackage{
			Version:        revisionPackageVersion,
			PackageID:      fmt.Sprintf("trp-%02d-%s", i+1, category),
			Category:       category,
			Priority:       packagePriority(tasks),
			TargetChapters: packageTargetChapters(report, category, tasks, weakChapters),
			ChapterSpan:    packageChapterSpan(report, category),
			WhyNow:         packageWhyNow(report, category),
			RequiredTasks:  tasks,
			RecheckHints:   packageRecheckHints(category),
		}
		pkg.AcceptanceCriteria = packageAcceptanceCriteria(report, category, tasks)
		pkg.PromptBundleText = buildRevisionPackagePrompt(pkg)
		packages = append(packages, pkg)
	}
	for i, category := range categories {
		if hasRevisionPackageCategory(packages, category) {
			continue
		}
		if task, ok := fallbackPackageTask(report, category); ok {
			tasks := []RevisionTask{task}
			completeRevisionTasks(tasks)
			pkg := RevisionRepairPackage{
				Version:        revisionPackageVersion,
				PackageID:      fmt.Sprintf("trp-%02d-%s", i+1, category),
				Category:       category,
				Priority:       packagePriority(tasks),
				TargetChapters: packageTargetChapters(report, category, tasks, weakChapters),
				ChapterSpan:    packageChapterSpan(report, category),
				WhyNow:         packageWhyNow(report, category),
				RequiredTasks:  tasks,
				RecheckHints:   packageRecheckHints(category),
			}
			pkg.AcceptanceCriteria = packageAcceptanceCriteria(report, category, tasks)
			pkg.PromptBundleText = buildRevisionPackagePrompt(pkg)
			packages = append(packages, pkg)
		}
	}
	return packages
}

// BuildTopRiskRevisionPackagesWithPlan creates revision packages with promise_plan
// hints. When promisePlan is nil, delegates to BuildTopRiskRevisionPackages.
func BuildTopRiskRevisionPackagesWithPlan(report NovelQualityReport, promisePlan *NovelPromisePlan) []RevisionRepairPackage {
	packages := BuildTopRiskRevisionPackages(report)
	if promisePlan == nil || len(packages) == 0 {
		return packages
	}
	// Enrich each package with promise plan hints aggregated across target chapters.
	for i, pkg := range packages {
		hintsSet := make(map[string]bool)
		for _, ch := range pkg.TargetChapters {
			for _, h := range BuildChapterPromiseHints(promisePlan, ch) {
				hintsSet[h] = true
			}
		}
		if len(hintsSet) > 0 {
			hints := make([]string, 0, len(hintsSet))
			for h := range hintsSet {
				hints = append(hints, h)
			}
			packages[i].PromisePlanHints = hints
			packages[i].PromptBundleText = buildRevisionPackagePrompt(packages[i])
		}
	}
	return packages
}

// PluginBuildTopRiskRevisionPackages is the Plugin method that builds packages
// using the plugin's own promisePlan if available.
func (p *Plugin) PluginBuildTopRiskRevisionPackages(report NovelQualityReport) []RevisionRepairPackage {
	return BuildTopRiskRevisionPackagesWithPlan(report, p.promisePlan)
}

func hasRevisionPackageCategory(packages []RevisionRepairPackage, category string) bool {
	for _, pkg := range packages {
		if pkg.Category == category {
			return true
		}
	}
	return false
}

func hasRevisionCategory(tasks []RevisionTask, category string) bool {
	for _, task := range tasks {
		if task.Category == category {
			return true
		}
	}
	return false
}

func tasksForPackageCategory(queue []RevisionTask, report NovelQualityReport, category string) []RevisionTask {
	tasks := make([]RevisionTask, 0)
	for _, task := range queue {
		if task.Category == category {
			tasks = append(tasks, task)
		}
	}
	if report.RevisionPlan != nil {
		for _, task := range report.RevisionPlan.Tasks {
			if task.Category == category && !hasRevisionTask(tasks, task) {
				tasks = append(tasks, task)
			}
		}
	}
	if len(tasks) == 0 {
		if task, ok := fallbackPackageTask(report, category); ok {
			tasks = append(tasks, task)
			completeRevisionTasks(tasks)
		}
	}
	if len(tasks) > 6 {
		return tasks[:6]
	}
	return tasks
}

func fallbackPackageTask(report NovelQualityReport, category string) (RevisionTask, bool) {
	switch category {
	case "closure":
		if report.ClosureScoreAvg >= 0.7 {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: "P0", Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Repair chapter closure below recommended line; current average %.1f%%.", report.ClosureScoreAvg*100), Acceptance: "Average closure score is >= 70% and no closure-critical chapter remains first in repair queue.", Evidence: fmt.Sprintf("closure_score_avg=%.4f", report.ClosureScoreAvg), EstimatedEffort: "large"}, true
	case "final_audit":
		if report.FinalAuditPassed && report.FinalAuditIssueCounts.total() == 0 {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: "P0", Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Resolve final audit open issues; current count %d.", report.FinalAuditIssueCounts.total()), Acceptance: "Final audit issue count reaches zero without changing FinalAuditReport.Passed semantics.", Evidence: fmt.Sprintf("final_audit_issues=%d", report.FinalAuditIssueCounts.total()), EstimatedEffort: "large"}, true
	case "length":
		if report.TargetWordRatio >= 0.7 {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: "P0", Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Expand draft from %.1f%% to at least 70%% of target length.", report.TargetWordRatio*100), Acceptance: "Total target word ratio is >= 70% before prose polish review.", Evidence: fmt.Sprintf("target_word_ratio=%.4f", report.TargetWordRatio), EstimatedEffort: "large"}, true
	case "character_arc":
		if report.CharacterArc == nil {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: riskToP(report.CharacterArc.CharacterArcRisk), Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Repair cross-chapter character arc risk; current score %.1f.", report.CharacterArc.OverallScore), Acceptance: "Character arc risk is low or no stalled arc remains first-priority.", Evidence: fmt.Sprintf("arc_score=%.1f stalled=%d", report.CharacterArc.OverallScore, len(report.CharacterArc.StalledCharacterArcs)), EstimatedEffort: "medium"}, true
	case "foreshadow_payoff":
		if report.ForeshadowPayoff == nil {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: riskToP(report.ForeshadowPayoff.PayoffRisk), Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Repair cross-chapter foreshadow payoff risk; current score %.1f.", report.ForeshadowPayoff.OverallScore), Acceptance: "Underpaid foreshadowing no longer appears as high risk.", Evidence: fmt.Sprintf("payoff_score=%.1f underpaid=%d", report.ForeshadowPayoff.OverallScore, len(report.ForeshadowPayoff.UnderpaidShadows)), EstimatedEffort: "medium"}, true
	case "pacing":
		if report.PacingReview == nil {
			return RevisionTask{}, false
		}
		return RevisionTask{Priority: riskToP(report.PacingReview.PacingRisk), Category: category, Source: "top_risk_package", Action: fmt.Sprintf("Repair cross-chapter pacing risk; current score %.1f.", report.PacingReview.OverallScore), Acceptance: "No low-momentum streak remains across the same chapter span.", Evidence: fmt.Sprintf("pacing_score=%.1f streaks=%d", report.PacingReview.OverallScore, len(report.PacingReview.LowMomentumStreaks)), EstimatedEffort: "medium"}, true
	}
	return RevisionTask{}, false
}

func packagePriority(tasks []RevisionTask) string {
	priority := "P3"
	for _, task := range tasks {
		if revisionPriorityRank(task.Priority) < revisionPriorityRank(priority) {
			priority = task.Priority
		}
	}
	return priority
}

func packageTargetChapters(report NovelQualityReport, category string, tasks []RevisionTask, weakChapters []int) []int {
	chapters := make([]int, 0)
	for _, task := range tasks {
		if task.Chapter > 0 {
			chapters = append(chapters, task.Chapter)
		}
	}
	switch category {
	case "closure", "final_audit", "length":
		chapters = append(chapters, weakChapters...)
	case "character_arc":
		if report.CharacterArc != nil {
			for _, beat := range report.CharacterArc.WeakestBeats {
				chapters = append(chapters, beat.Chapter)
			}
		}
	case "foreshadow_payoff":
		if report.ForeshadowPayoff != nil {
			for _, item := range report.ForeshadowPayoff.UnderpaidShadows {
				chapters = append(chapters, item.SetupChapter, item.PayoffChapter)
			}
		}
	case "pacing":
		if report.PacingReview != nil {
			for _, chapter := range report.PacingReview.WeakestChapters {
				chapters = append(chapters, chapter.Chapter)
			}
			for _, streak := range report.PacingReview.LowMomentumStreaks {
				for ch := streak.StartChapter; ch <= streak.EndChapter; ch++ {
					chapters = append(chapters, ch)
				}
			}
		}
	}
	chapters = append(chapters, weakChapters...)
	return firstNInts(uniqueSortedPositiveInts(chapters), 12)
}

func packageChapterSpan(report NovelQualityReport, category string) string {
	if category == "pacing" && report.PacingReview != nil && len(report.PacingReview.LowMomentumStreaks) > 0 {
		streak := report.PacingReview.LowMomentumStreaks[0]
		return fmt.Sprintf("ch%02d-ch%02d", streak.StartChapter, streak.EndChapter)
	}
	if category == "foreshadow_payoff" && report.ForeshadowPayoff != nil && len(report.ForeshadowPayoff.UnderpaidShadows) > 0 {
		item := report.ForeshadowPayoff.UnderpaidShadows[0]
		return fmt.Sprintf("ch%02d-ch%02d", item.SetupChapter, item.PayoffChapter)
	}
	if report.ChapterCount > 0 {
		return fmt.Sprintf("ch%02d-ch%02d", 1, report.ChapterCount)
	}
	if len(report.Chapters) > 0 {
		return fmt.Sprintf("ch%02d-ch%02d", report.Chapters[0].Chapter, report.Chapters[len(report.Chapters)-1].Chapter)
	}
	return "whole-book"
}

func packageWhyNow(report NovelQualityReport, category string) string {
	switch category {
	case "closure":
		return fmt.Sprintf("Closure is the current revision priority: average closure %.1f%% is below the 70%% repair line.", report.ClosureScoreAvg*100)
	case "final_audit":
		return fmt.Sprintf("Final audit has %d open issues and passed=%v, so audit cleanup must precede polish.", report.FinalAuditIssueCounts.total(), report.FinalAuditPassed)
	case "length":
		return fmt.Sprintf("Draft length is %.1f%% of target, below the 70%% minimum used by quality gates.", report.TargetWordRatio*100)
	case "character_arc":
		if report.CharacterArc != nil {
			return fmt.Sprintf("Character arc score %.1f/100 with %d stalled arcs creates cross-chapter agency risk.", report.CharacterArc.OverallScore, len(report.CharacterArc.StalledCharacterArcs))
		}
	case "foreshadow_payoff":
		if report.ForeshadowPayoff != nil {
			return fmt.Sprintf("Foreshadow payoff score %.1f/100 with %d underpaid shadows leaves reader-contract risk.", report.ForeshadowPayoff.OverallScore, len(report.ForeshadowPayoff.UnderpaidShadows))
		}
	case "pacing":
		if report.PacingReview != nil {
			return fmt.Sprintf("Pacing score %.1f/100 with %d low-momentum streaks blocks revision readiness.", report.PacingReview.OverallScore, len(report.PacingReview.LowMomentumStreaks))
		}
	}
	return fmt.Sprintf("%s remains in the top repair queue and should be handled in the first revision batch.", category)
}

func packageAcceptanceCriteria(report NovelQualityReport, category string, tasks []RevisionTask) []string {
	criteria := make([]string, 0, len(tasks)+4)
	switch category {
	case "closure":
		criteria = append(criteria, "average closure score reaches >= 70%", "no first-batch weak chapter remains closure-critical")
	case "final_audit":
		criteria = append(criteria, "final audit issue count reaches zero", "FinalAuditReport.Passed semantics are unchanged")
	case "length":
		criteria = append(criteria, "total target word ratio reaches >= 70%", "first-batch weak chapters reach >= 70% of their chapter targets")
	case "character_arc":
		criteria = append(criteria, "character arc risk is low or no stalled arc remains first-priority", "agency, choice and causal growth signals improve in target chapters")
	case "foreshadow_payoff":
		criteria = append(criteria, "underpaid foreshadowing no longer appears as high risk", "setup, reveal timing and emotional payoff all reach low-risk range")
	case "pacing":
		criteria = append(criteria, "no low-momentum streak remains across the same chapter span", "weakest pacing chapters reach momentum score >= 55")
	}
	for _, task := range tasks {
		criteria = append(criteria, task.Acceptance)
	}
	if report.BaselineDiff != nil && category == "final_audit" {
		criteria = append(criteria, fmt.Sprintf("baseline final-audit delta closes from %+d to 0", report.BaselineDiff.Deltas.FinalAuditIssues))
	}
	return dedupeStrings(criteria)
}

func packageRecheckHints(category string) []string {
	switch category {
	case "closure":
		return []string{"rerun novel quality summary", "check closure_score_avg and chapter closure timeline", "confirm weak chapters left the repair queue"}
	case "final_audit":
		return []string{"rerun final audit", "compare revision_baseline_diff.final_audit_issues", "confirm soft gate remains descriptive only"}
	case "length":
		return []string{"rerun word-count quality report", "check target_word_ratio at book and chapter level", "confirm added prose preserves key details"}
	case "character_arc":
		return []string{"rerun character arc review", "inspect stalled_character_arcs", "check agency/choice/growth notes on target chapters"}
	case "foreshadow_payoff":
		return []string{"rerun foreshadow payoff review", "inspect underpaid_shadows", "confirm setup and payoff chapters remain consistent"}
	case "pacing":
		return []string{"rerun pacing review", "inspect low_momentum_streaks", "check event/emotional/dialogue density on target span"}
	default:
		return []string{"rerun novel quality report", "compare top repair queue before and after revision"}
	}
}

func buildRevisionPackagePrompt(pkg RevisionRepairPackage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "你是跨章修订包执行编辑。请执行修订包 %s（%s/%s），保持 deterministic 修订说明，不调用真实LLM。\n", pkg.PackageID, pkg.Priority, pkg.Category)
	if len(pkg.TargetChapters) > 0 {
		fmt.Fprintf(&b, "目标章节：%s\n", formatChapterList(pkg.TargetChapters))
	}
	if pkg.ChapterSpan != "" {
		fmt.Fprintf(&b, "章节跨度：%s\n", pkg.ChapterSpan)
	}
	fmt.Fprintf(&b, "为什么现在修：%s\n", pkg.WhyNow)
	writeTasks(&b, pkg.RequiredTasks)
	writeBullets(&b, "验收标准", pkg.AcceptanceCriteria)
	writeBullets(&b, "复验提示", pkg.RecheckHints)
	if len(pkg.PromisePlanHints) > 0 {
		writeBullets(&b, "承诺/力场修订提示", pkg.PromisePlanHints)
	}
	b.WriteString("\n执行约束：只输出可交给外部写作工具的修订任务；不改变 FSM、retry、re-drive 或 FinalAuditReport.Passed 语义；保持 soft gate；保留中文正文、人物状态、物件归属、伏笔回收章节与已定义认知边界。\n")
	return b.String()
}

func firstNChapterNumbers(chapters []ChapterQualityReport, n int) []int {
	values := make([]int, 0, len(chapters))
	for _, chapter := range chapters {
		values = append(values, chapter.Chapter)
	}
	return firstNInts(values, n)
}

func uniqueSortedPositiveInts(values []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(values))
	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Ints(out)
	return out
}

func firstNInts(values []int, n int) []int {
	if len(values) < n {
		return values
	}
	return values[:n]
}

func formatChapterList(chapters []int) string {
	parts := make([]string, 0, len(chapters))
	for _, chapter := range chapters {
		parts = append(parts, fmt.Sprintf("ch%02d", chapter))
	}
	return strings.Join(parts, ", ")
}
