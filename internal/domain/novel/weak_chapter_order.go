package noveldomain

import (
	"fmt"
	"strings"
)

const weakChapterRepairOrderVersion = "weak_chapter_repair_order_v0"

type WeakChapterRepairOrder struct {
	Version               string                  `json:"version"`
	Deterministic         bool                    `json:"deterministic"`
	FirstBatch            []WeakChapterRepairItem `json:"first_batch"`
	SecondBatchCandidates []WeakChapterRepairItem `json:"second_batch_candidates,omitempty"`
	PromptInputOrderText  string                  `json:"prompt_input_order_text"`
}

type WeakChapterRepairItem struct {
	Order               int            `json:"order"`
	Chapter             int            `json:"chapter"`
	Title               string         `json:"title"`
	CurrentScore        float64        `json:"current_score"`
	WeakReasons         []string       `json:"weak_reasons"`
	LinkedPackages      []string       `json:"linked_top_risk_packages"`
	RequiredRepairs     []RevisionTask `json:"required_repairs"`
	PromptInputPriority []string       `json:"prompt_input_priority"`
	AcceptanceCriteria  []string       `json:"acceptance_criteria"`
	RecheckHints        []string       `json:"recheck_hints"`
}

func BuildWeakChapterRepairOrder(report NovelQualityReport) *WeakChapterRepairOrder {
	if len(report.Chapters) == 0 {
		return nil
	}
	firstChapters := firstNChapterNumbers(weakestRevisionChapters(report.Chapters, 5), 5)
	secondChapters := preferredSecondBatchWeakChapters(report)
	order := &WeakChapterRepairOrder{
		Version:               weakChapterRepairOrderVersion,
		Deterministic:         true,
		FirstBatch:            buildWeakChapterRepairItems(report, firstChapters),
		SecondBatchCandidates: buildWeakChapterRepairItems(report, secondChapters),
	}
	order.PromptInputOrderText = buildWeakChapterPromptInputOrderText(order)
	return order
}

func buildWeakChapterRepairItems(report NovelQualityReport, chapters []int) []WeakChapterRepairItem {
	items := make([]WeakChapterRepairItem, 0, len(chapters))
	for i, chapter := range chapters {
		brief, ok := findChapterRepairBrief(report.ChapterRepairBriefs, chapter)
		if !ok {
			chapterReport, found := findChapterQualityReport(report.Chapters, chapter)
			if !found {
				continue
			}
			brief = ChapterRepairBrief{
				Chapter:            chapterReport.Chapter,
				Title:              chapterReport.Title,
				CurrentScore:       chapterReport.Score,
				RiskSnapshot:       chapterRiskSnapshot(report, chapterReport),
				TopProblems:        chapterTopProblems(report, chapterReport),
				RequiredRepairs:    chapterRepairTasks(report, chapterReport.Chapter),
				AcceptanceCriteria: chapterAcceptanceCriteria(chapterReport, chapterRepairTasks(report, chapterReport.Chapter)),
			}
		}
		item := WeakChapterRepairItem{
			Order:               i + 1,
			Chapter:             brief.Chapter,
			Title:               brief.Title,
			CurrentScore:        brief.CurrentScore,
			WeakReasons:         weakChapterReasons(brief, report),
			LinkedPackages:      linkedPackageIDs(report.TopRiskPackages, brief.Chapter),
			RequiredRepairs:     brief.RequiredRepairs,
			PromptInputPriority: weakChapterPromptInputPriority(brief),
			AcceptanceCriteria:  brief.AcceptanceCriteria,
			RecheckHints:        weakChapterRecheckHints(brief, report),
		}
		items = append(items, item)
	}
	return items
}

func findChapterRepairBrief(briefs []ChapterRepairBrief, chapter int) (ChapterRepairBrief, bool) {
	for _, brief := range briefs {
		if brief.Chapter == chapter {
			return brief, true
		}
	}
	return ChapterRepairBrief{}, false
}

func findChapterQualityReport(chapters []ChapterQualityReport, chapter int) (ChapterQualityReport, bool) {
	for _, item := range chapters {
		if item.Chapter == chapter {
			return item, true
		}
	}
	return ChapterQualityReport{}, false
}

func preferredSecondBatchWeakChapters(report NovelQualityReport) []int {
	preferred := []int{21, 18, 10, 16, 22}
	values := make([]int, 0, len(preferred))
	for _, chapter := range preferred {
		if _, ok := findChapterQualityReport(report.Chapters, chapter); ok {
			values = append(values, chapter)
		}
	}
	if len(values) > 0 {
		return values
	}
	return firstNChapterNumbers(skipNChapterReports(weakestRevisionChapters(report.Chapters, 10), 5), 5)
}

func skipNChapterReports(chapters []ChapterQualityReport, n int) []ChapterQualityReport {
	if len(chapters) <= n {
		return nil
	}
	return chapters[n:]
}

func weakChapterReasons(brief ChapterRepairBrief, report NovelQualityReport) []string {
	reasons := append([]string(nil), brief.TopProblems...)
	if len(reasons) == 0 {
		reasons = append(reasons, "chapter appears in the weak-chapter repair batch")
	}
	for _, pkg := range report.TopRiskPackages {
		if packageTargetsChapter(pkg, brief.Chapter) {
			reasons = append(reasons, fmt.Sprintf("linked top risk package %s/%s", pkg.PackageID, pkg.Category))
		}
	}
	return dedupeStrings(reasons)
}

func linkedPackageIDs(packages []RevisionRepairPackage, chapter int) []string {
	ids := make([]string, 0)
	for _, pkg := range packages {
		if packageTargetsChapter(pkg, chapter) {
			ids = append(ids, fmt.Sprintf("%s:%s", pkg.PackageID, pkg.Category))
		}
	}
	return ids
}

func packageTargetsChapter(pkg RevisionRepairPackage, chapter int) bool {
	for _, target := range pkg.TargetChapters {
		if target == chapter {
			return true
		}
	}
	return false
}

func weakChapterPromptInputPriority(brief ChapterRepairBrief) []string {
	values := []string{
		fmt.Sprintf("ch%02d %s", brief.Chapter, brief.Title),
		fmt.Sprintf("score %.1f; words %.1f%%; closure %.1f%%; validators %.1f%%; key details %.1f%%", brief.CurrentScore, brief.RiskSnapshot.TargetWordRatio*100, brief.RiskSnapshot.ClosureScore*100, brief.RiskSnapshot.ValidatorPassRate*100, brief.RiskSnapshot.KeyDetailCoverage*100),
	}
	for _, problem := range firstNStringsLocal(brief.TopProblems, 4) {
		values = append(values, "problem: "+problem)
	}
	for _, task := range firstNRevisionTasksLocal(brief.RequiredRepairs, 4) {
		values = append(values, fmt.Sprintf("task: [%s/%s/%s] %s", task.TaskID, task.Priority, task.Category, task.Action))
	}
	return values
}

func weakChapterRecheckHints(brief ChapterRepairBrief, report NovelQualityReport) []string {
	hints := []string{
		fmt.Sprintf("rerun quality report and inspect ch%02d score, word ratio, closure and validators", brief.Chapter),
		"confirm chapter leaves the first-batch weak chapter set",
		"confirm preserved facts and motifs remain present",
	}
	for _, pkg := range report.TopRiskPackages {
		if packageTargetsChapter(pkg, brief.Chapter) {
			hints = append(hints, pkg.RecheckHints...)
		}
	}
	return dedupeStrings(hints)
}

func buildWeakChapterPromptInputOrderText(order *WeakChapterRepairOrder) string {
	var b strings.Builder
	b.WriteString("弱章修订输入顺序：先处理第一批弱章，完成复验后再进入第二批候选。\n")
	writeWeakChapterPromptBatch(&b, "第一批", order.FirstBatch)
	writeWeakChapterPromptBatch(&b, "第二批候选", order.SecondBatchCandidates)
	return b.String()
}

func writeWeakChapterPromptBatch(b *strings.Builder, title string, items []WeakChapterRepairItem) {
	fmt.Fprintf(b, "\n%s：\n", title)
	if len(items) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, item := range items {
		fmt.Fprintf(b, "%d. ch%02d《%s》 score %.1f\n", item.Order, item.Chapter, item.Title, item.CurrentScore)
		for _, priority := range firstNStringsLocal(item.PromptInputPriority, 6) {
			fmt.Fprintf(b, "   - %s\n", priority)
		}
	}
}

func firstNRevisionTasksLocal(tasks []RevisionTask, n int) []RevisionTask {
	if len(tasks) < n {
		return tasks
	}
	return tasks[:n]
}
