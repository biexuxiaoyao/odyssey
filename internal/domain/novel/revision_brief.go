package noveldomain

import (
	"fmt"
	"sort"
	"strings"
)

const revisionBriefVersion = "revision_brief_v0"

type ChapterRepairBrief struct {
	Version            string              `json:"version"`
	Chapter            int                 `json:"chapter"`
	Title              string              `json:"title"`
	CurrentScore       float64             `json:"current_score"`
	RiskSnapshot       ChapterRiskSnapshot `json:"risk_snapshot"`
	TopProblems        []string            `json:"top_problems"`
	RequiredRepairs    []RevisionTask      `json:"required_repairs"`
	MustPreserveFacts  []string            `json:"must_preserve_facts"`
	MustPreserveMotifs []string            `json:"must_preserve_motifs"`
	AcceptanceCriteria []string            `json:"acceptance_criteria"`
	RewritePromptText  string              `json:"rewrite_prompt_text"`
}

type ChapterRiskSnapshot struct {
	Score                  float64 `json:"score"`
	TargetWordRatio        float64 `json:"target_word_ratio"`
	ValidatorPassRate      float64 `json:"validator_pass_rate"`
	WeightedValidatorScore float64 `json:"weighted_validator_score"`
	KeyDetailCoverage      float64 `json:"key_detail_coverage"`
	ClosureScore           float64 `json:"closure_score"`
	StructuralRisk         string  `json:"structural_risk,omitempty"`
	CharacterRisk          string  `json:"character_risk,omitempty"`
	ForeshadowRisk         string  `json:"foreshadow_risk,omitempty"`
	PacingRisk             string  `json:"pacing_risk,omitempty"`
}

type RevisionBaselineDiff struct {
	Version       string                   `json:"version"`
	Deterministic bool                     `json:"deterministic"`
	Before        RevisionBaselineSnapshot `json:"before"`
	TargetAfter   RevisionBaselineSnapshot `json:"target_after"`
	Deltas        RevisionBaselineSnapshot `json:"deltas"`
}

type RevisionBaselineSnapshot struct {
	OverallScore      float64 `json:"overall_score,omitempty"`
	TargetWordRatio   float64 `json:"target_word_ratio,omitempty"`
	ClosureScoreAvg   float64 `json:"closure_score_avg,omitempty"`
	ValidatorPassRate float64 `json:"validator_pass_rate,omitempty"`
	FinalAuditIssues  int     `json:"final_audit_issues,omitempty"`
	ReadinessScore    float64 `json:"readiness_score,omitempty"`
}

func BuildRevisionRepairQueue(report NovelQualityReport) []RevisionTask {
	if report.RevisionPlan == nil {
		return nil
	}
	queue := make([]RevisionTask, 0, len(report.RevisionPlan.TopRisks)+len(report.RevisionPlan.ChapterRepairQueue)+len(report.RevisionPlan.CategoryPriorities))
	seen := map[string]bool{}
	appendTask := func(task RevisionTask) {
		key := revisionTaskKey(task)
		if seen[key] {
			return
		}
		seen[key] = true
		queue = append(queue, task)
	}
	for _, task := range report.RevisionPlan.TopRisks {
		appendTask(task)
	}
	for _, category := range firstNRevisionCategories(report.RevisionPlan.CategoryPriorities, 6) {
		appendTask(RevisionTask{
			TaskID:          fmt.Sprintf("rev-category-%s", category.Category),
			Priority:        category.Priority,
			Category:        category.Category,
			Source:          "category_priorities",
			Action:          fmt.Sprintf("Clear %d queued %s revision signals in priority order.", category.Count, category.Category),
			Acceptance:      fmt.Sprintf("No %s task remains above P2 priority after re-evaluation.", category.Category),
			Evidence:        fmt.Sprintf("count=%d priority=%s", category.Count, category.Priority),
			EstimatedEffort: categoryEffort(category.Count),
		})
	}
	for _, task := range report.RevisionPlan.ChapterRepairQueue {
		appendTask(task)
	}
	sortRevisionTasks(queue)
	completeRevisionTasks(queue)
	return queue
}

func (p *Plugin) BuildChapterRepairBriefs(report NovelQualityReport, limit int) []ChapterRepairBrief {
	if limit <= 0 {
		return nil
	}
	chapters := append([]ChapterQualityReport(nil), report.Chapters...)
	sort.SliceStable(chapters, func(i, j int) bool {
		if chapters[i].Score == chapters[j].Score {
			return chapters[i].Chapter < chapters[j].Chapter
		}
		return chapters[i].Score < chapters[j].Score
	})
	if len(chapters) > limit {
		chapters = chapters[:limit]
	}
	briefs := make([]ChapterRepairBrief, 0, len(chapters))
	for _, chapter := range chapters {
		briefs = append(briefs, p.buildChapterRepairBrief(report, chapter))
	}
	return briefs
}

func (p *Plugin) buildChapterRepairBrief(report NovelQualityReport, chapter ChapterQualityReport) ChapterRepairBrief {
	def := p.chapterDef(chapter.Chapter)
	tasks := chapterRepairTasks(report, chapter.Chapter)
	criteria := chapterAcceptanceCriteria(chapter, tasks)
	facts, motifs := preserveLists(def)
	brief := ChapterRepairBrief{
		Version:            revisionBriefVersion,
		Chapter:            chapter.Chapter,
		Title:              chapter.Title,
		CurrentScore:       chapter.Score,
		RiskSnapshot:       chapterRiskSnapshot(report, chapter),
		TopProblems:        chapterTopProblems(report, chapter),
		RequiredRepairs:    tasks,
		MustPreserveFacts:  facts,
		MustPreserveMotifs: motifs,
		AcceptanceCriteria: criteria,
	}
	brief.RewritePromptText = buildChapterRewritePrompt(brief)
	return brief
}

func BuildRevisionBaselineDiff(report NovelQualityReport) *RevisionBaselineDiff {
	target := RevisionBaselineSnapshot{
		OverallScore:      78,
		TargetWordRatio:   0.7,
		ClosureScoreAvg:   0.7,
		ValidatorPassRate: 0.8,
		FinalAuditIssues:  0,
	}
	before := RevisionBaselineSnapshot{
		OverallScore:      report.OverallScore,
		TargetWordRatio:   report.TargetWordRatio,
		ClosureScoreAvg:   report.ClosureScoreAvg,
		ValidatorPassRate: report.ValidatorPassRate,
		FinalAuditIssues:  report.FinalAuditIssueCounts.total(),
	}
	if report.ReleaseReadiness != nil {
		before.ReadinessScore = report.ReleaseReadiness.ReadinessScore
		target.ReadinessScore = 70
	}
	return &RevisionBaselineDiff{
		Version:       revisionBriefVersion,
		Deterministic: true,
		Before:        before,
		TargetAfter:   target,
		Deltas: RevisionBaselineSnapshot{
			OverallScore:      round2(target.OverallScore - before.OverallScore),
			TargetWordRatio:   round4(target.TargetWordRatio - before.TargetWordRatio),
			ClosureScoreAvg:   round4(target.ClosureScoreAvg - before.ClosureScoreAvg),
			ValidatorPassRate: round4(target.ValidatorPassRate - before.ValidatorPassRate),
			FinalAuditIssues:  target.FinalAuditIssues - before.FinalAuditIssues,
			ReadinessScore:    round2(target.ReadinessScore - before.ReadinessScore),
		},
	}
}

func (p *Plugin) chapterDef(chapter int) ChapterDef {
	if chapter > 0 && chapter <= len(p.chaptersDef) {
		return p.chaptersDef[chapter-1]
	}
	if chapter > 0 && chapter <= len(AllChapters) {
		return AllChapters[chapter-1]
	}
	return ChapterDef{Number: chapter, Title: fmt.Sprintf("第%d章", chapter)}
}

func chapterRepairTasks(report NovelQualityReport, chapter int) []RevisionTask {
	if report.RevisionPlan == nil {
		return nil
	}
	tasks := make([]RevisionTask, 0)
	for _, task := range report.RevisionPlan.RecommendedEditingOrder {
		if task.Chapter == chapter {
			tasks = append(tasks, task)
		}
	}
	for _, task := range report.RevisionPlan.Tasks {
		if task.Chapter == chapter && !hasRevisionTask(tasks, task) {
			tasks = append(tasks, task)
		}
	}
	if len(tasks) > 6 {
		return tasks[:6]
	}
	return tasks
}

func hasRevisionTask(tasks []RevisionTask, target RevisionTask) bool {
	key := revisionTaskKey(target)
	for _, task := range tasks {
		if revisionTaskKey(task) == key {
			return true
		}
	}
	return false
}

func revisionTaskKey(task RevisionTask) string {
	if task.TaskID != "" {
		return task.TaskID
	}
	return fmt.Sprintf("%s|%d|%s|%s", task.Category, task.Chapter, task.Source, task.Action)
}

func chapterRiskSnapshot(report NovelQualityReport, chapter ChapterQualityReport) ChapterRiskSnapshot {
	snapshot := ChapterRiskSnapshot{
		Score:                  chapter.Score,
		TargetWordRatio:        chapter.TargetWordRatio,
		ValidatorPassRate:      chapter.ValidatorPassRate,
		WeightedValidatorScore: chapter.WeightedValidatorScore,
		KeyDetailCoverage:      chapter.KeyDetailCoverage,
		ClosureScore:           chapter.ClosureScore,
	}
	if report.StructuralReview != nil {
		for _, item := range report.StructuralReview.WeakestChapters {
			if item.Chapter == chapter.Chapter {
				snapshot.StructuralRisk = item.StructuralRisk
				break
			}
		}
	}
	if report.CharacterArc != nil {
		for _, item := range report.CharacterArc.WeakestBeats {
			if item.Chapter == chapter.Chapter {
				snapshot.CharacterRisk = item.BeatRisk
				break
			}
		}
	}
	if report.ForeshadowPayoff != nil {
		for _, item := range report.ForeshadowPayoff.UnderpaidShadows {
			if item.PayoffChapter == chapter.Chapter || item.SetupChapter == chapter.Chapter {
				snapshot.ForeshadowRisk = item.UnresolvedReaderRisk
				break
			}
		}
	}
	if report.PacingReview != nil {
		for _, item := range report.PacingReview.WeakestChapters {
			if item.Chapter == chapter.Chapter {
				snapshot.PacingRisk = item.PacingRisk
				break
			}
		}
	}
	return snapshot
}

func chapterTopProblems(report NovelQualityReport, chapter ChapterQualityReport) []string {
	problems := make([]string, 0)
	if chapter.TargetWordRatio < 0.7 {
		problems = append(problems, fmt.Sprintf("length %.1f%% below 70%% minimum", chapter.TargetWordRatio*100))
	}
	if chapter.ClosureScore < 0.7 {
		problems = append(problems, fmt.Sprintf("closure %.1f%% below 70%% target", chapter.ClosureScore*100))
	}
	if chapter.KeyDetailCoverage < 0.8 {
		problems = append(problems, fmt.Sprintf("key detail coverage %.1f%% below 80%%", chapter.KeyDetailCoverage*100))
	}
	if chapter.ValidatorPassRate < 0.8 {
		problems = append(problems, fmt.Sprintf("validator pass rate %.1f%% below 80%%", chapter.ValidatorPassRate*100))
	}
	snapshot := chapterRiskSnapshot(report, chapter)
	for _, risk := range []struct{ name, value string }{{"structure", snapshot.StructuralRisk}, {"character", snapshot.CharacterRisk}, {"foreshadow", snapshot.ForeshadowRisk}, {"pacing", snapshot.PacingRisk}} {
		if risk.value != "" && risk.value != "low" {
			problems = append(problems, fmt.Sprintf("%s risk is %s", risk.name, risk.value))
		}
	}
	if len(problems) == 0 {
		problems = append(problems, "chapter is in the lowest score set and needs prose-level strengthening")
	}
	return problems
}

func preserveLists(def ChapterDef) ([]string, []string) {
	facts := make([]string, 0, len(def.KeyDetails)+len(def.Characters)+len(def.Objects)+len(def.PlotThreads))
	facts = append(facts, def.KeyDetails...)
	for _, ch := range def.Characters {
		facts = append(facts, fmt.Sprintf("%s：%s", ch.Name, ch.State))
	}
	for _, obj := range def.Objects {
		facts = append(facts, fmt.Sprintf("%s：%s", obj.Name, obj.Note))
	}
	motifs := make([]string, 0, len(def.PlotThreads)+len(def.Foreshadowing)+2)
	for _, thread := range def.PlotThreads {
		motifs = append(motifs, fmt.Sprintf("%s（%s）", thread.Title, thread.Status))
	}
	for _, shadow := range def.Foreshadowing {
		motifs = append(motifs, fmt.Sprintf("%s（ch%02d→ch%02d）", shadow.Description, shadow.PlantedChapter, shadow.PayoffChapter))
	}
	if def.BeatType != "" {
		motifs = append(motifs, "beat_type: "+def.BeatType)
	}
	if def.MonoNoAware != "" {
		motifs = append(motifs, "mono_no_aware: "+def.MonoNoAware)
	}
	return firstNStringsLocal(facts, 12), firstNStringsLocal(motifs, 8)
}

func chapterAcceptanceCriteria(chapter ChapterQualityReport, tasks []RevisionTask) []string {
	criteria := []string{
		"chapter score reaches >= 70 or exits the lowest five chapter set",
		"target word ratio reaches >= 70% for the chapter target",
		"closure score reaches >= 70%",
		"all preserved facts and motifs remain present after revision",
	}
	for _, task := range tasks {
		criteria = append(criteria, task.Acceptance)
	}
	return dedupeStrings(criteria)
}

func buildChapterRewritePrompt(brief ChapterRepairBrief) string {
	var b strings.Builder
	fmt.Fprintf(&b, "你是章节修订编辑。请只输出第%02d章《%s》的修订执行方案与可交给写作工具的改写提示，不调用真实LLM。\n", brief.Chapter, brief.Title)
	fmt.Fprintf(&b, "\n当前分数：%.1f/100\n", brief.CurrentScore)
	fmt.Fprintf(&b, "风险快照：字数%.1f%%，闭合%.1f%%，验证%.1f%%，关键细节%.1f%%。\n", brief.RiskSnapshot.TargetWordRatio*100, brief.RiskSnapshot.ClosureScore*100, brief.RiskSnapshot.ValidatorPassRate*100, brief.RiskSnapshot.KeyDetailCoverage*100)
	writeBullets(&b, "主要问题", brief.TopProblems)
	writeTasks(&b, brief.RequiredRepairs)
	writeBullets(&b, "必须保留事实", brief.MustPreserveFacts)
	writeBullets(&b, "必须保留母题/伏笔", brief.MustPreserveMotifs)
	writeBullets(&b, "验收标准", brief.AcceptanceCriteria)
	b.WriteString("\n改写约束：保持中文正文语境，不新增全知剧透，不改变已定义人物状态、物件归属和伏笔回收章节；优先补足场景动作、感官细节、因果连接和章末闭合。\n")
	return b.String()
}

func writeBullets(b *strings.Builder, title string, values []string) {
	fmt.Fprintf(b, "\n%s：\n", title)
	if len(values) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, value := range values {
		fmt.Fprintf(b, "- %s\n", value)
	}
}

func writeTasks(b *strings.Builder, tasks []RevisionTask) {
	b.WriteString("\n必做修订：\n")
	if len(tasks) == 0 {
		b.WriteString("- none\n")
		return
	}
	for _, task := range tasks {
		fmt.Fprintf(b, "- [%s/%s/%s] %s；验收：%s\n", task.TaskID, task.Priority, task.Category, task.Action, task.Acceptance)
	}
}

func firstNRevisionCategories(categories []RevisionCategoryRank, n int) []RevisionCategoryRank {
	if len(categories) < n {
		return categories
	}
	return categories[:n]
}

func firstNStringsLocal(values []string, n int) []string {
	if len(values) < n {
		return values
	}
	return values[:n]
}

func categoryEffort(count int) string {
	if count >= 5 {
		return "large"
	}
	if count >= 2 {
		return "medium"
	}
	return "small"
}

func dedupeStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
