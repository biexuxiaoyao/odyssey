package noveldomain

import (
	"fmt"
	"strings"
)

const revisionPromptBundleVersion = "revision_prompt_bundle_v0"

type RevisionPromptBundle struct {
	Version             string         `json:"version"`
	Order               int            `json:"order"`
	Chapter             int            `json:"chapter"`
	Title               string         `json:"title"`
	CurrentScore        float64        `json:"current_score"`
	WeakReasons         []string       `json:"weak_reasons"`
	LinkedPackages      []string       `json:"linked_top_risk_packages"`
	RequiredRepairs     []RevisionTask `json:"required_repairs"`
	OriginalConstraints []string       `json:"original_constraints"`
	PreservedFacts      []string       `json:"preserved_facts"`
	KeyDetails          []string       `json:"key_details"`
	RewriteObjectives   []string       `json:"rewrite_objectives"`
	AcceptanceCriteria  []string       `json:"acceptance_criteria"`
	RecheckHints        []string       `json:"recheck_hints"`
	PromisePlanHints    []string       `json:"promise_plan_hints,omitempty"`
	PromptText          string         `json:"prompt_text"`
}

func BuildRevisionPromptBundles(report NovelQualityReport) []RevisionPromptBundle {
	if report.WeakChapterRepairOrder == nil {
		return nil
	}
	bundles := make([]RevisionPromptBundle, 0, len(report.WeakChapterRepairOrder.FirstBatch))
	for _, item := range report.WeakChapterRepairOrder.FirstBatch {
		chapter, _ := findChapterDef(item.Chapter, nil)
		bundle := RevisionPromptBundle{
			Version:             revisionPromptBundleVersion,
			Order:               item.Order,
			Chapter:             item.Chapter,
			Title:               item.Title,
			CurrentScore:        item.CurrentScore,
			WeakReasons:         append([]string(nil), item.WeakReasons...),
			LinkedPackages:      append([]string(nil), item.LinkedPackages...),
			RequiredRepairs:     append([]RevisionTask(nil), item.RequiredRepairs...),
			OriginalConstraints: append([]string(nil), chapter.Constraints...),
			PreservedFacts:      chapterPreservedFacts(chapter),
			KeyDetails:          append([]string(nil), chapter.KeyDetails...),
			RewriteObjectives:   revisionPromptObjectives(item),
			AcceptanceCriteria:  append([]string(nil), item.AcceptanceCriteria...),
			RecheckHints:        append([]string(nil), item.RecheckHints...),
		}
		bundle.PromptText = buildRevisionPromptText(bundle)
		bundles = append(bundles, bundle)
	}
	return bundles
}

// BuildRevisionPromptBundlesWithPlan creates RevisionPromptBundles with promise_plan
// hints attached. When promisePlan is nil, it delegates to BuildRevisionPromptBundles.
func BuildRevisionPromptBundlesWithPlan(report NovelQualityReport, promisePlan *NovelPromisePlan) []RevisionPromptBundle {
	if promisePlan == nil {
		return BuildRevisionPromptBundles(report)
	}
	if report.WeakChapterRepairOrder == nil {
		return nil
	}
	bundles := make([]RevisionPromptBundle, 0, len(report.WeakChapterRepairOrder.FirstBatch))
	for _, item := range report.WeakChapterRepairOrder.FirstBatch {
		chapter, _ := findChapterDef(item.Chapter, nil)
		hints := BuildChapterPromiseHints(promisePlan, item.Chapter)
		bundle := RevisionPromptBundle{
			Version:             revisionPromptBundleVersion,
			Order:               item.Order,
			Chapter:             item.Chapter,
			Title:               item.Title,
			CurrentScore:        item.CurrentScore,
			WeakReasons:         append([]string(nil), item.WeakReasons...),
			LinkedPackages:      append([]string(nil), item.LinkedPackages...),
			RequiredRepairs:     append([]RevisionTask(nil), item.RequiredRepairs...),
			OriginalConstraints: append([]string(nil), chapter.Constraints...),
			PreservedFacts:      chapterPreservedFacts(chapter),
			KeyDetails:          append([]string(nil), chapter.KeyDetails...),
			RewriteObjectives:   revisionPromptObjectives(item),
			AcceptanceCriteria:  append([]string(nil), item.AcceptanceCriteria...),
			RecheckHints:        append([]string(nil), item.RecheckHints...),
			PromisePlanHints:    hints,
		}
		bundle.PromptText = buildRevisionPromptText(bundle)
		bundles = append(bundles, bundle)
	}
	return bundles
}

// PluginBuildRevisionPromptBundles is the Plugin method that builds bundles
// using the plugin's own promisePlan if available.
func (p *Plugin) PluginBuildRevisionPromptBundles(report NovelQualityReport) []RevisionPromptBundle {
	return BuildRevisionPromptBundlesWithPlan(report, p.promisePlan)
}

func findChapterDef(chapter int, chapterDefs []ChapterDef) (ChapterDef, bool) {
	for _, def := range chapterDefsOrAllChapters(chapterDefs) {
		if def.Number == chapter {
			return def, true
		}
	}
	return ChapterDef{}, false
}

func chapterPreservedFacts(chapter ChapterDef) []string {
	facts := make([]string, 0)
	if chapter.TimeLabel != "" {
		facts = append(facts, "time: "+chapter.TimeLabel)
	}
	if chapter.POV != "" {
		facts = append(facts, "pov: "+chapter.POV)
	}
	if chapter.EmotionalTarget != "" {
		facts = append(facts, "emotional target: "+chapter.EmotionalTarget)
	}
	if chapter.BeatType != "" {
		facts = append(facts, "beat type: "+chapter.BeatType)
	}
	if chapter.MonoNoAware != "" {
		facts = append(facts, "mono no aware: "+chapter.MonoNoAware)
	}
	for _, character := range chapter.Characters {
		facts = append(facts, fmt.Sprintf("character: %s — %s", character.Name, character.State))
	}
	for _, object := range chapter.Objects {
		facts = append(facts, fmt.Sprintf("object: %s — %s", object.Name, object.Note))
	}
	for _, thread := range chapter.PlotThreads {
		facts = append(facts, fmt.Sprintf("thread: %s — %s", thread.Title, thread.Status))
	}
	for _, shadow := range chapter.Foreshadowing {
		facts = append(facts, fmt.Sprintf("foreshadowing: %s — ch%02d to ch%02d, %s", shadow.Description, shadow.PlantedChapter, shadow.PayoffChapter, shadow.Status))
	}
	return dedupeStrings(facts)
}

func revisionPromptObjectives(item WeakChapterRepairItem) []string {
	objectives := []string{
		fmt.Sprintf("revise ch%02d《%s》 without changing chapter identity or downstream facts", item.Chapter, item.Title),
		"raise chapter-level score out of the first-batch weak set",
		"prioritize closure, target length, validator pass rate and key detail coverage before prose polish",
	}
	for _, task := range firstNRevisionTasksLocal(item.RequiredRepairs, 5) {
		objectives = append(objectives, fmt.Sprintf("%s/%s: %s", task.Priority, task.Category, task.Action))
	}
	return dedupeStrings(objectives)
}

func buildRevisionPromptText(bundle RevisionPromptBundle) string {
	var b strings.Builder
	fmt.Fprintf(&b, "修订第%02d章《%s》\n", bundle.Chapter, bundle.Title)
	fmt.Fprintf(&b, "当前评分：%.1f\n", bundle.CurrentScore)
	writePromptSection(&b, "弱点原因", bundle.WeakReasons, 8)
	writePromptSection(&b, "关联高风险修订包", bundle.LinkedPackages, 8)
	writePromptSection(&b, "改写目标", bundle.RewriteObjectives, 10)
	writePromptSection(&b, "必须保留的事实", bundle.PreservedFacts, 14)
	writePromptSection(&b, "关键细节", bundle.KeyDetails, 14)
	writePromptSection(&b, "原始约束", bundle.OriginalConstraints, 8)
	writePromptTasks(&b, bundle.RequiredRepairs, 8)
	writePromptSection(&b, "验收标准", bundle.AcceptanceCriteria, 10)
	writePromptSection(&b, "复验提示", bundle.RecheckHints, 10)
	if len(bundle.PromisePlanHints) > 0 {
		writePromptSection(&b, "承诺/力场修订提示", bundle.PromisePlanHints, 10)
	}
	b.WriteString("\n输出要求：只输出修订后的章节正文；不解释修订过程；不得引入不在保留事实、关键细节或既有上下文中的新设定。\n")
	return b.String()
}

func writePromptSection(b *strings.Builder, title string, values []string, limit int) {
	fmt.Fprintf(b, "\n%s：\n", title)
	if len(values) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, value := range firstNStringsLocal(values, limit) {
		fmt.Fprintf(b, "- %s\n", value)
	}
}

func writePromptTasks(b *strings.Builder, tasks []RevisionTask, limit int) {
	fmt.Fprintf(b, "\n修订任务：\n")
	if len(tasks) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, task := range firstNRevisionTasksLocal(tasks, limit) {
		fmt.Fprintf(b, "- [%s/%s/%s] %s\n  acceptance: %s\n", task.TaskID, task.Priority, task.Category, task.Action, task.Acceptance)
	}
}
