package noveldomain

import (
	"fmt"
	"sort"
)

const revisionPlanVersion = "revision_plan_v0"

type RevisionPlan struct {
	Version                 string                 `json:"version"`
	Deterministic           bool                   `json:"deterministic"`
	TopRisks                []RevisionTask         `json:"top_risks"`
	RevisionRoundsEstimate  int                    `json:"revision_rounds_estimate"`
	Tasks                   []RevisionTask         `json:"tasks"`
	ChapterRepairQueue      []RevisionTask         `json:"chapter_repair_queue"`
	CategoryPriorities      []RevisionCategoryRank `json:"category_priorities"`
	RecommendedEditingOrder []RevisionTask         `json:"recommended_editing_order"`
	Rounds                  []RevisionRound        `json:"rounds"`
	Summary                 string                 `json:"summary"`
}

type RevisionRound struct {
	Round      int            `json:"round"`
	Objective  string         `json:"objective"`
	Acceptance string         `json:"acceptance"`
	Categories []string       `json:"categories"`
	Tasks      []RevisionTask `json:"tasks"`
}

type RevisionTask struct {
	TaskID          string `json:"task_id"`
	Priority        string `json:"priority"`
	Category        string `json:"category"`
	Chapter         int    `json:"chapter,omitempty"`
	Title           string `json:"title,omitempty"`
	Source          string `json:"source"`
	Action          string `json:"action"`
	Acceptance      string `json:"acceptance"`
	Evidence        string `json:"evidence"`
	EstimatedEffort string `json:"estimated_effort"`
	SuggestedPrompt string `json:"suggested_prompt"`
}

type RevisionCategoryRank struct {
	Category string `json:"category"`
	Priority string `json:"priority"`
	Count    int    `json:"count"`
}

func BuildRevisionPlan(report NovelQualityReport) *RevisionPlan {
	tasks := buildRevisionTasks(report)
	sortRevisionTasks(tasks)
	completeRevisionTasks(tasks)
	plan := &RevisionPlan{
		Version:                revisionPlanVersion,
		Deterministic:          true,
		Tasks:                  tasks,
		RevisionRoundsEstimate: revisionPlanRoundsEstimate(report, tasks),
	}
	plan.TopRisks = firstNRevisionTasks(filterRevisionTasks(tasks, true, false), 8)
	plan.ChapterRepairQueue = firstNRevisionTasks(filterRevisionTasks(tasks, false, true), 12)
	plan.CategoryPriorities = revisionCategoryPriorities(tasks)
	plan.RecommendedEditingOrder = firstNRevisionTasks(tasks, 20)
	plan.Rounds = buildRevisionRounds(tasks, plan.RevisionRoundsEstimate)
	plan.Summary = fmt.Sprintf("Revision plan: %d tasks, %d top risks, estimated rounds %d", len(plan.Tasks), len(plan.TopRisks), plan.RevisionRoundsEstimate)
	return plan
}

func buildRevisionTasks(report NovelQualityReport) []RevisionTask {
	tasks := make([]RevisionTask, 0)
	if report.TargetWords > 0 && report.TargetWordRatio < 0.7 {
		tasks = append(tasks, RevisionTask{Priority: "P0", Category: "length", Source: "quality_gate", Action: fmt.Sprintf("Expand draft from %.1f%% to at least 70%% of target length.", report.TargetWordRatio*100), Acceptance: "Total target word ratio is >= 70% before prose polish review.", Evidence: fmt.Sprintf("target_word_ratio=%.4f", report.TargetWordRatio), EstimatedEffort: "large"})
	}
	if report.ClosureScoreAvg < 0.7 {
		tasks = append(tasks, RevisionTask{Priority: "P0", Category: "closure", Source: "quality_gate", Action: fmt.Sprintf("Repair chapter closure below recommended line; current average %.1f%%.", report.ClosureScoreAvg*100), Acceptance: "Average closure score is >= 70% and no closure-critical chapter remains first in repair queue.", Evidence: fmt.Sprintf("closure_score_avg=%.4f", report.ClosureScoreAvg), EstimatedEffort: "large"})
	}
	if !report.FinalAuditPassed || report.FinalAuditIssueCounts.total() > 0 {
		tasks = append(tasks, RevisionTask{Priority: "P0", Category: "final_audit", Source: "final_audit", Action: fmt.Sprintf("Resolve final audit open issues; current count %d.", report.FinalAuditIssueCounts.total()), Acceptance: "Final audit issue count reaches zero without changing FinalAuditReport.Passed semantics.", Evidence: fmt.Sprintf("final_audit_issues=%d", report.FinalAuditIssueCounts.total()), EstimatedEffort: "large"})
	}
	for _, chapter := range weakestRevisionChapters(report.Chapters, 5) {
		if chapter.Score >= 70 {
			continue
		}
		priority := "P2"
		if chapter.Score < 55 {
			priority = "P1"
		}
		tasks = append(tasks, RevisionTask{Priority: priority, Category: "chapter_quality", Chapter: chapter.Chapter, Title: chapter.Title, Source: "chapter_quality", Action: fmt.Sprintf("Revise ch%02d: improve words, key details and closure; current score %.1f.", chapter.Chapter, chapter.Score), Acceptance: "Chapter score is >= 70 or no longer appears in the lowest chapter set.", Evidence: fmt.Sprintf("score=%.1f word=%.1f%% closure=%.1f%%", chapter.Score, chapter.TargetWordRatio*100, chapter.ClosureScore*100), EstimatedEffort: "medium"})
	}
	if report.StructuralReview != nil {
		for _, chapter := range firstNStructuralChaptersForPlan(report.StructuralReview.WeakestChapters, 3) {
			if chapter.StructuralRisk == "low" {
				continue
			}
			tasks = append(tasks, RevisionTask{Priority: riskToP(chapter.StructuralRisk), Category: "structure", Chapter: chapter.Chapter, Title: chapter.Title, Source: "structural_review", Action: fmt.Sprintf("Rebuild structural function for ch%02d: %s.", chapter.Chapter, chapter.Function), Acceptance: "Beat coverage, goal alignment and section balance are all above medium risk thresholds.", Evidence: fmt.Sprintf("structure=%.1f risk=%s", chapter.StructureScore, chapter.StructuralRisk), EstimatedEffort: "medium"})
		}
	}
	if report.CharacterArc != nil {
		for _, arc := range report.CharacterArc.StalledCharacterArcs {
			tasks = append(tasks, RevisionTask{Priority: riskToP(arc.Risk), Category: "character_arc", Source: "character_arc", Action: fmt.Sprintf("Repair %s arc: strengthen agency, choice and causal growth.", arc.Character), Acceptance: "Character arc risk is low or choice/growth scores rise above stall thresholds.", Evidence: fmt.Sprintf("arc=%.1f agency=%.1f%% choice=%.1f%% growth=%.1f%%", arc.ArcScore, arc.AgencyScore*100, arc.ChoiceScore*100, arc.CausalGrowthScore*100), EstimatedEffort: "medium"})
		}
	}
	if report.ForeshadowPayoff != nil {
		for _, item := range firstNForeshadowItemsForPlan(report.ForeshadowPayoff.UnderpaidShadows, 5) {
			tasks = append(tasks, RevisionTask{Priority: riskToP(item.UnresolvedReaderRisk), Category: "foreshadow_payoff", Chapter: item.PayoffChapter, Source: "foreshadow_payoff", Action: fmt.Sprintf("Pay off foreshadowing %q at ch%02d.", item.Description, item.PayoffChapter), Acceptance: "Setup, reveal timing and emotional payoff all reach low-risk range.", Evidence: fmt.Sprintf("score=%.1f setup=%.1f%% payoff=%.1f%%", item.PayoffScore, item.SetupVisibility*100, item.EmotionalPayoff*100), EstimatedEffort: "medium"})
		}
	}
	if report.PacingReview != nil {
		for _, streak := range report.PacingReview.LowMomentumStreaks {
			tasks = append(tasks, RevisionTask{Priority: "P1", Category: "pacing", Chapter: streak.StartChapter, Source: "pacing_review", Action: fmt.Sprintf("Break low-momentum streak ch%02d-ch%02d.", streak.StartChapter, streak.EndChapter), Acceptance: "No low-momentum streak remains across the same chapter span.", Evidence: fmt.Sprintf("average_momentum=%.1f length=%d", streak.AverageScore, streak.Length), EstimatedEffort: "medium"})
		}
		for _, chapter := range firstNPacingChaptersForPlan(report.PacingReview.WeakestChapters, 3) {
			if chapter.PacingRisk == "low" {
				continue
			}
			tasks = append(tasks, RevisionTask{Priority: riskToP(chapter.PacingRisk), Category: "pacing", Chapter: chapter.Chapter, Title: chapter.Title, Source: "pacing_review", Action: fmt.Sprintf("Strengthen chapter momentum for ch%02d.", chapter.Chapter), Acceptance: "Momentum score is >= 55 and summary/repetition risks are below medium thresholds.", Evidence: fmt.Sprintf("momentum=%.1f event=%.1f%% emotion=%.1f%%", chapter.MomentumScore, chapter.EventDensity*100, chapter.EmotionalDensity*100), EstimatedEffort: "small"})
		}
	}
	if report.ReleaseReadiness != nil {
		for _, priority := range report.ReleaseReadiness.RevisionPriorities {
			tasks = append(tasks, RevisionTask{Priority: priority.Priority, Category: priority.Category, Chapter: priority.Chapter, Title: priority.Title, Source: "release_readiness", Action: priority.Action, Acceptance: "Release readiness risk no longer lists this priority category.", Evidence: fmt.Sprintf("stage=%s score=%.1f", report.ReleaseReadiness.Stage, report.ReleaseReadiness.ReadinessScore), EstimatedEffort: "medium"})
		}
	}
	return tasks
}

func sortRevisionTasks(tasks []RevisionTask) {
	sort.SliceStable(tasks, func(i, j int) bool {
		if revisionPriorityRank(tasks[i].Priority) == revisionPriorityRank(tasks[j].Priority) {
			if tasks[i].Chapter == tasks[j].Chapter {
				if tasks[i].Category == tasks[j].Category {
					if tasks[i].Source == tasks[j].Source {
						return tasks[i].Action < tasks[j].Action
					}
					return tasks[i].Source < tasks[j].Source
				}
				return tasks[i].Category < tasks[j].Category
			}
			return tasks[i].Chapter < tasks[j].Chapter
		}
		return revisionPriorityRank(tasks[i].Priority) < revisionPriorityRank(tasks[j].Priority)
	})
}

func completeRevisionTasks(tasks []RevisionTask) {
	for i := range tasks {
		if tasks[i].TaskID == "" {
			tasks[i].TaskID = revisionTaskID(tasks[i], i+1)
		}
		if tasks[i].SuggestedPrompt == "" {
			tasks[i].SuggestedPrompt = buildRevisionTaskPrompt(tasks[i])
		}
	}
}

func revisionTaskID(task RevisionTask, index int) string {
	if task.Chapter > 0 {
		return fmt.Sprintf("rev-%02d-ch%02d-%s", index, task.Chapter, task.Category)
	}
	return fmt.Sprintf("rev-%02d-global-%s", index, task.Category)
}

func buildRevisionTaskPrompt(task RevisionTask) string {
	if task.Chapter > 0 {
		return fmt.Sprintf("修订第%02d章《%s》：%s\n验收标准：%s\n证据：%s", task.Chapter, task.Title, task.Action, task.Acceptance, task.Evidence)
	}
	return fmt.Sprintf("执行跨章修订【%s】：%s\n验收标准：%s\n证据：%s", task.Category, task.Action, task.Acceptance, task.Evidence)
}

func revisionPriorityRank(priority string) int {
	switch priority {
	case "P0":
		return 0
	case "P1":
		return 1
	case "P2":
		return 2
	default:
		return 3
	}
}

func riskToP(risk string) string {
	switch risk {
	case "high", "critical":
		return "P1"
	case "medium":
		return "P2"
	default:
		return "P3"
	}
}

func filterRevisionTasks(tasks []RevisionTask, topRisk, chapterOnly bool) []RevisionTask {
	filtered := make([]RevisionTask, 0)
	for _, task := range tasks {
		if topRisk && revisionPriorityRank(task.Priority) > 1 {
			continue
		}
		if chapterOnly && task.Chapter == 0 {
			continue
		}
		filtered = append(filtered, task)
	}
	return filtered
}

func revisionCategoryPriorities(tasks []RevisionTask) []RevisionCategoryRank {
	counts := make(map[string]RevisionCategoryRank)
	for _, task := range tasks {
		rank := counts[task.Category]
		rank.Category = task.Category
		rank.Count++
		if rank.Priority == "" || revisionPriorityRank(task.Priority) < revisionPriorityRank(rank.Priority) {
			rank.Priority = task.Priority
		}
		counts[task.Category] = rank
	}
	ranks := make([]RevisionCategoryRank, 0, len(counts))
	for _, rank := range counts {
		ranks = append(ranks, rank)
	}
	sort.Slice(ranks, func(i, j int) bool {
		if revisionPriorityRank(ranks[i].Priority) == revisionPriorityRank(ranks[j].Priority) {
			if ranks[i].Count == ranks[j].Count {
				return ranks[i].Category < ranks[j].Category
			}
			return ranks[i].Count > ranks[j].Count
		}
		return revisionPriorityRank(ranks[i].Priority) < revisionPriorityRank(ranks[j].Priority)
	})
	return ranks
}

func buildRevisionRounds(tasks []RevisionTask, estimate int) []RevisionRound {
	if estimate < 1 {
		estimate = 1
	}
	rounds := make([]RevisionRound, 0, estimate)
	objectives := []RevisionRound{
		{Round: 1, Objective: "Repair blocking completeness and audit risks", Acceptance: "P0 tasks are resolved or explicitly re-scored below blocking severity.", Categories: []string{"length", "closure", "final_audit"}},
		{Round: 2, Objective: "Repair structure, character arcs and payoff", Acceptance: "Structural, character and foreshadow/payoff risks are not high.", Categories: []string{"structure", "character_arc", "foreshadow_payoff"}},
		{Round: 3, Objective: "Polish pacing and chapter-level reading experience", Acceptance: "No low-momentum streak remains and weakest chapters reach revision-ready score.", Categories: []string{"pacing", "chapter_quality", "affective_quality"}},
	}
	for i := 0; i < estimate && i < len(objectives); i++ {
		round := objectives[i]
		round.Tasks = tasksForRound(tasks, round.Categories, 8)
		rounds = append(rounds, round)
	}
	return rounds
}

func tasksForRound(tasks []RevisionTask, categories []string, limit int) []RevisionTask {
	set := make(map[string]bool, len(categories))
	for _, category := range categories {
		set[category] = true
	}
	selected := make([]RevisionTask, 0, limit)
	for _, task := range tasks {
		if set[task.Category] {
			selected = append(selected, task)
			if len(selected) == limit {
				break
			}
		}
	}
	return selected
}

func revisionPlanRoundsEstimate(report NovelQualityReport, tasks []RevisionTask) int {
	if report.ReleaseReadiness != nil && report.ReleaseReadiness.RevisionRoundsEstimate > 0 {
		return report.ReleaseReadiness.RevisionRoundsEstimate
	}
	rounds := 1
	for _, task := range tasks {
		if task.Priority == "P0" {
			rounds = 3
			break
		}
		if task.Priority == "P1" && rounds < 2 {
			rounds = 2
		}
	}
	return rounds
}

func weakestRevisionChapters(chapters []ChapterQualityReport, n int) []ChapterQualityReport {
	weak := append([]ChapterQualityReport(nil), chapters...)
	sort.Slice(weak, func(i, j int) bool { return weak[i].Score < weak[j].Score })
	if len(weak) < n {
		return weak
	}
	return weak[:n]
}

func firstNRevisionTasks(tasks []RevisionTask, n int) []RevisionTask {
	if len(tasks) < n {
		return tasks
	}
	return tasks[:n]
}

func firstNStructuralChaptersForPlan(chapters []ChapterStructureReport, n int) []ChapterStructureReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func firstNForeshadowItemsForPlan(items []ForeshadowPayoffItem, n int) []ForeshadowPayoffItem {
	if len(items) < n {
		return items
	}
	return items[:n]
}

func firstNPacingChaptersForPlan(chapters []ChapterPacingReport, n int) []ChapterPacingReport {
	if len(chapters) < n {
		return chapters
	}
	return chapters[:n]
}

func revisionPlanClearanceScore(plan *RevisionPlan) float64 {
	if plan == nil || len(plan.Tasks) == 0 {
		return 100
	}
	penalty := 0.0
	for _, task := range plan.Tasks {
		switch task.Priority {
		case "P0":
			penalty += 12
		case "P1":
			penalty += 6
		case "P2":
			penalty += 2
		}
	}
	return round2(clamp01((100-penalty)/100) * 100)
}

func buildRevisionPlanRecommendations(plan *RevisionPlan) []QualityRecommendation {
	if plan == nil {
		return nil
	}
	recommendations := make([]QualityRecommendation, 0)
	for _, task := range plan.TopRisks {
		if task.Priority != "P0" && task.Priority != "P1" {
			continue
		}
		priority := "medium"
		if task.Priority == "P0" || task.Priority == "P1" {
			priority = "high"
		}
		recommendations = append(recommendations, QualityRecommendation{Priority: priority, Category: "revision_plan", Chapter: task.Chapter, Title: task.Title, Message: task.Action})
	}
	return recommendations
}
