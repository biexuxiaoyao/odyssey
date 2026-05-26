package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/artifact"
)

// ChapterClosureReport 是单章闭环追踪报告，在 Enhanced 模式下每次 Execute 完成后生成。
// 用于追踪情节线推进状态、停滞检测和闭环分数。
type ChapterClosureReport struct {
	ChapterNumber       int      `json:"chapter_number"`
	Title               string   `json:"title"`
	Volume              string   `json:"volume"`
	PlotThreadsAdvanced []string `json:"plot_threads_advanced"`
	PlotThreadsStalled  []string `json:"plot_threads_stalled"`
	ClosureScore        float64  `json:"closure_score"`           // bookkeeping-based
	ProseClosureScore   float64  `json:"prose_closure_score"`     // reader-visible prose cue avg (v0.5.1-P1-2)
	QualityGatePassed   bool     `json:"quality_gate_passed"`
	Warnings            []string `json:"warnings,omitempty"` // P3: health check warnings

	// Prose-visible closure cues (v0.5.1-P1-2)
	// 正文层面的闭合信号提取，区分 declared progressed/resolved 与 reader-visible progressed/resolved。
	ProseClosureCues        map[string]float64 `json:"prose_closure_cues"`
	ReaderVisibleProgressed bool               `json:"reader_visible_progressed"`
	ClosureSource           string             `json:"closure_source"` // "bookkeeping" | "prose_visible" | "mixed"
}

// generateChapterClosure 基于当前章节和前序所有章节的情节线状态，
// 生成一份章节闭环报告。报告追踪：
//   - 哪些情节线在本章被推进（status = "progressed" 或 "resolved"）
//   - 哪些情节线已停滞超过 3 章（最近 3 章无进展）
//   - 闭环分数 = 已推进线数 / 总活跃线数
//   - 品质门是否通过
func (p *Plugin) generateChapterClosure(ctx context.Context, chapterNum int, qualityGatePassed bool) ChapterClosureReport {
	chapters := AllChapters
	if len(p.chaptersDef) > 0 {
		chapters = p.chaptersDef
	}

	// 获取当前章节定义
	var ch ChapterDef
	if chapterNum > 0 && chapterNum <= len(chapters) {
		ch = chapters[chapterNum-1]
	} else {
		return ChapterClosureReport{
			ChapterNumber:     chapterNum,
			Title:             fmt.Sprintf("第%d章", chapterNum),
			QualityGatePassed: qualityGatePassed,
		}
	}

	report := ChapterClosureReport{
		ChapterNumber:     chapterNum,
		Title:             ch.Title,
		Volume:            ch.Volume,
		QualityGatePassed: qualityGatePassed,
	}

	// ── 汇总前 N 章所有情节线的最终状态 ──
	// threadLatestStatus 记录每条情节线在 ≤ currentChapter 范围内最后出现时的 status
	type threadRecord struct {
		title          string
		status         string // 最新 status
		everProgressed bool   // 是否曾达到 progressed/resolved（不降级）
		lastChapter    int    // 最后出现的章节号
	}
	threadMap := make(map[string]*threadRecord)

	for i := 0; i < chapterNum && i < len(chapters); i++ {
		c := chapters[i]
		for _, pt := range c.PlotThreads {
			rec, exists := threadMap[pt.Title]
			if !exists {
				rec = &threadRecord{title: pt.Title}
				threadMap[pt.Title] = rec
			}
			// 覆盖最新 status，但同时累计记录是否曾达到 progressed/resolved
			if pt.Status == "progressed" || pt.Status == "resolved" {
				rec.everProgressed = true
			}
			rec.status = pt.Status
			rec.lastChapter = c.Number
		}
	}

	// ── 计算推进线和停滞线 ──
	totalActive := len(threadMap)
	advancedCount := 0

	for _, rec := range threadMap {
		isAdvanced := rec.everProgressed
		if isAdvanced {
			advancedCount++
			report.PlotThreadsAdvanced = append(report.PlotThreadsAdvanced, rec.title)
		}

		// 停滞检测：超过 3 章未推进（最近 3 章内无 "progressed" 或 "resolved" 状态）
		if chapterNum-rec.lastChapter >= 3 {
			// 确认最近 3 章确实无推进
			if !p.isThreadAdvancedInWindow(rec.title, chapterNum-2, chapterNum, chapters) {
				report.PlotThreadsStalled = append(report.PlotThreadsStalled, rec.title)
			}
		}
	}

	// ── 计算闭环分数 ──
	if totalActive > 0 {
		report.ClosureScore = float64(advancedCount) / float64(totalActive)
	} else {
		report.ClosureScore = 1.0 // 无线索即视为已闭环
	}

	// ── Prose-visible closure cues (v0.5.1-P1-2) ──
	// 从正文中提取读者可感知的闭合信号。
	report.ProseClosureCues = make(map[string]float64)

	proseText := ""
	if chapterNum > 0 && chapterNum <= len(p.chapters) {
		proseText = p.chapters[chapterNum-1]
	}

	if proseText != "" {
		// 1. 线索词出现密度：plot thread 关键词在正文中出现比例
		threadKeywordHit := 0
		threadKeywordTotal := 0
		for _, rec := range threadMap {
			keywords := splitPlotThreadKeywords(rec.title)
			threadKeywordTotal += len(keywords)
			for _, kw := range keywords {
				if strings.Contains(proseText, kw) {
					threadKeywordHit++
				}
			}
		}
		if threadKeywordTotal > 0 {
			report.ProseClosureCues["keyword_density"] = round4(float64(threadKeywordHit) / float64(threadKeywordTotal))
		}

		// 2. 关系推进信号：角色名字 + 动作词组合
		relationshipCueCount := countRelationshipCuesInProse(proseText, chapters[:chapterNum])
		if totalActive > 0 {
			report.ProseClosureCues["relationship_progression"] = round4(float64(relationshipCueCount) / float64(totalActive))
		}

		// 3. 情感收束信号：closure 标记词
		emotionalCues := countEmotionalClosureMarkers(proseText)
		if totalActive > 0 {
			report.ProseClosureCues["emotional_closure"] = round4(float64(emotionalCues) / float64(totalActive))
		}

		// 4. 物件收束信号：LastApp=true 的物件在正文中出现
		objectCues := 0
		objectTotal := 0
		for i := 0; i < chapterNum && i < len(chapters); i++ {
			for _, obj := range chapters[i].Objects {
				if obj.LastApp {
					objectTotal++
					if i == chapterNum-1 && strings.Contains(proseText, obj.Name) {
						objectCues++
					}
				}
			}
		}
		if objectTotal > 0 {
			report.ProseClosureCues["object_closure"] = round4(float64(objectCues) / float64(objectTotal))
		}

		// 计算可感知的推进线索数
		proseCueCount := 0
		if report.ProseClosureCues["keyword_density"] >= 0.3 {
			proseCueCount++
		}
		if report.ProseClosureCues["relationship_progression"] >= 0.3 {
			proseCueCount++
		}
		if report.ProseClosureCues["emotional_closure"] >= 0.3 {
			proseCueCount++
		}
		if report.ProseClosureCues["object_closure"] >= 0.3 {
			proseCueCount++
		}

		if totalActive > 0 && float64(proseCueCount)/float64(totalActive) >= 0.3 {
			report.ReaderVisibleProgressed = true
		}
	}

	// ── Compute ProseClosureScore from prose cues (v0.5.1-P1-2) ──
	if len(report.ProseClosureCues) > 0 {
		var cueSum float64
		for _, conf := range report.ProseClosureCues {
			cueSum += conf
		}
		report.ProseClosureScore = round4(cueSum / float64(len(report.ProseClosureCues)))
	} else {
		report.ProseClosureScore = report.ClosureScore
	}

	// ── 判断 ClosureSource ──
	hasBookkeeping := advancedCount > 0
	hasProseVisible := report.ReaderVisibleProgressed
	switch {
	case hasBookkeeping && hasProseVisible:
		report.ClosureSource = "mixed"
	case hasBookkeeping:
		report.ClosureSource = "bookkeeping"
	case hasProseVisible:
		report.ClosureSource = "prose_visible"
	default:
		report.ClosureSource = "bookkeeping"
	}

	return report
}

// ── Canonical closure accessors (v0.5.3 alignment) ─────────────────
//
// These accessors are THE source of truth for "is X declared resolved?" —
// the question asked by both the final audit's prose-visibility check and
// its bookkeeping collectors. Previously each collector / visibility check
// re-read raw state with subtle differences in how "latest status" was
// derived; routing every check through these methods removes that drift.
//
// Source of truth: the chapter definitions (p.chaptersDef when set, else
// AllChapters fallback). For an item declared in multiple chapters, the
// latest chapter's status wins.

// closureChapters returns the chapter definition slice that backs the
// closure source of truth.
func (p *Plugin) closureChapters() []ChapterDef {
	if len(p.chaptersDef) > 0 {
		return p.chaptersDef
	}
	return AllChapters
}

// IsForeshadowingDeclaredResolved reports whether the foreshadowing item
// identified by description has its latest declared status == "resolved".
func (p *Plugin) IsForeshadowingDeclaredResolved(description string) bool {
	latestStatus := ""
	latestChapter := -1
	for _, ch := range p.closureChapters() {
		for _, fs := range ch.Foreshadowing {
			if fs.Description == description && ch.Number > latestChapter {
				latestStatus = fs.Status
				latestChapter = ch.Number
			}
		}
	}
	return latestStatus == "resolved"
}

// IsPlotThreadDeclaredResolved reports whether the plot thread identified
// by title has its latest declared status == "resolved".
func (p *Plugin) IsPlotThreadDeclaredResolved(title string) bool {
	latestStatus := ""
	latestChapter := -1
	for _, ch := range p.closureChapters() {
		for _, pt := range ch.PlotThreads {
			if pt.Title == title && ch.Number > latestChapter {
				latestStatus = pt.Status
				latestChapter = ch.Number
			}
		}
	}
	return latestStatus == "resolved"
}

// IsObjectDeclaredResolved reports whether the object identified by name
// is declared resolved in the seeder (knowledge layer). Objects do not
// carry a per-chapter status field — the seeder Status is canonical.
func (p *Plugin) IsObjectDeclaredResolved(name string) bool {
	for _, w := range seedObjects() {
		var o Object
		if err := json.Unmarshal(w.Payload, &o); err != nil {
			continue
		}
		if o.Name == name {
			return o.Status == "resolved"
		}
	}
	return false
}

// splitPlotThreadKeywords splits a plot thread title into individual search keywords.
// Handles Chinese compound terms by extracting meaningful substrings.
func splitPlotThreadKeywords(title string) []string {
	keywords := []string{title}
	// Split on common delimiters and extract meaningful substrings
	if strings.Contains(title, "的") {
		parts := strings.Split(title, "的")
		for _, p := range parts {
			if p != "" && len([]rune(p)) >= 2 {
				keywords = append(keywords, p)
			}
		}
	}
	// For compound titles, extract individual meaningful characters/words
	runes := []rune(title)
	if len(runes) >= 2 {
		for i := 0; i <= len(runes)-2; i++ {
			pair := string(runes[i : i+2])
			if !strings.Contains(pair, "的") && pair != title {
				keywords = append(keywords, pair)
			}
		}
	}
	return keywords
}

// countRelationshipCuesInProse counts relationship progression cues in prose text.
// Checks for character names appearing together with action words.
func countRelationshipCuesInProse(prose string, chapters []ChapterDef) int {
	// Collect character names from chapters up to the current one
	names := make(map[string]bool)
	for _, ch := range chapters {
		for _, char := range ch.Characters {
			names[char.Name] = true
		}
	}

	actionWords := []string{"看", "说", "等", "走", "来", "去", "笑", "哭", "抱", "递", "给", "碰", "站", "坐"}
	count := 0
	for name := range names {
		if strings.Contains(prose, name) {
			for _, action := range actionWords {
				if strings.Contains(prose, action) {
					count++
					break // count once per character found
				}
			}
		}
	}
	return count
}

// closureMarkerWords 是用于检测情感收束的闭合标记词列表。
var closureMarkerWords = []string{
	"最后", "结束了", "走了", "再也没有", "都过去了",
	"不再", "终于", "到头了", "散", "消失",
	"放手", "放下了", "算了", "明白了",
}

// countEmotionalClosureMarkers counts how many closure marker words appear in prose.
func countEmotionalClosureMarkers(prose string) int {
	count := 0
	for _, marker := range closureMarkerWords {
		if strings.Contains(prose, marker) {
			count++
		}
	}
	return count
}

// isThreadAdvancedInWindow 检查指定情节线在 [startChapter, endChapter] 区间内
// 是否出现过 "progressed" 或 "resolved" 状态。
func (p *Plugin) isThreadAdvancedInWindow(title string, startChapter, endChapter int, chapters []ChapterDef) bool {
	for i := startChapter - 1; i < endChapter && i < len(chapters); i++ {
		if i < 0 {
			continue
		}
		for _, pt := range chapters[i].PlotThreads {
			if pt.Title == title && (pt.Status == "progressed" || pt.Status == "resolved") {
				return true
			}
		}
	}
	return false
}

// storeClosureReport 将章节闭环报告写入 artifact store。
func (p *Plugin) storeClosureReport(ctx context.Context, taskID string, report ChapterClosureReport) error {
	if p.artifactStore == nil {
		return nil
	}

	reportJSON, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal closure report: %w", err)
	}

	art := artifact.Artifact{
		ID:        p.artifactStore.NewID(),
		TaskID:    taskID,
		Type:      artifact.TypeDocument,
		Name:      fmt.Sprintf("ch%02d_closure_report.json", report.ChapterNumber),
		Path:      fmt.Sprintf("closure/ch%02d_closure_report.json", report.ChapterNumber),
		SizeBytes: int64(len(reportJSON)),
		Metadata: map[string]interface{}{
			"chapter":             report.ChapterNumber,
			"title":               report.Title,
			"closure_score":       report.ClosureScore,
			"quality_gate_passed": report.QualityGatePassed,
			"advanced_count":      len(report.PlotThreadsAdvanced),
			"stalled_count":       len(report.PlotThreadsStalled),
		},
	}
	return p.artifactStore.Create(ctx, art)
}

func (p *Plugin) storeChapterQualityReport(ctx context.Context, taskID string, report ChapterQualityReport) error {
	if p.artifactStore == nil {
		return nil
	}
	reportJSON, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal chapter quality report: %w", err)
	}
	art := artifact.Artifact{
		ID:        p.artifactStore.NewID(),
		TaskID:    taskID,
		Type:      artifact.TypeJSON,
		Name:      fmt.Sprintf("ch%02d_quality_report.json", report.Chapter),
		Path:      fmt.Sprintf("quality/ch%02d_quality_report.json", report.Chapter),
		SizeBytes: int64(len(reportJSON)),
		Metadata: map[string]interface{}{
			"chapter":                  report.Chapter,
			"score":                    report.Score,
			"validator_pass_rate":      report.ValidatorPassRate,
			"weighted_validator_score": report.WeightedValidatorScore,
			"word_count":               report.WordCount,
			"target_words":             report.TargetWords,
			"key_detail_coverage":      report.KeyDetailCoverage,
			"quality_gate_passed":      report.QualityGatePassed,
			"payload":                  string(reportJSON),
		},
	}
	return p.artifactStore.Create(ctx, art)
}

func (p *Plugin) storeNovelQualityReport(ctx context.Context, taskID string, report NovelQualityReport) error {
	if p.artifactStore == nil {
		return nil
	}
	reportJSON := report.JSON()
	art := artifact.Artifact{
		ID:        p.artifactStore.NewID(),
		TaskID:    taskID,
		Type:      artifact.TypeJSON,
		Name:      "novel_quality_report.json",
		Path:      "quality/novel_quality_report.json",
		SizeBytes: int64(len(reportJSON)),
		Metadata: map[string]interface{}{
			"overall_score":            report.OverallScore,
			"chapter_count":            report.ChapterCount,
			"total_words":              report.TotalWords,
			"target_words":             report.TargetWords,
			"validator_pass_rate":      report.ValidatorPassRate,
			"weighted_validator_score": report.WeightedValidatorScore,
			"final_audit_passed":       report.FinalAuditPassed,
			"quality_gate_status":      report.QualityGateStatus,
			"top_risk_package_count":   len(report.TopRiskPackages),
			"blocking_reasons":         report.BlockingReasons,
			"warning_reasons":          report.WarningReasons,
			"input_hash":               report.InputHash,
			"payload":                  string(reportJSON),
		},
	}
	return p.artifactStore.Create(ctx, art)
}

// storeAestheticArtifacts writes P5 aesthetic review artifacts to the artifact store.
// These contain full evidence, unlike the lightweight summary in NovelQualityReport.
func (p *Plugin) storeAestheticArtifacts(ctx context.Context, taskID string, bundle *AestheticArtifactBundle) error {
	if p.artifactStore == nil || bundle == nil {
		return nil
	}

	artifacts := []struct {
		name string
		path string
		data interface{}
	}{
		{"aesthetic_contract.json", "quality/aesthetic_contract.json", bundle.Contract},
		{"aesthetic_reviews.json", "quality/aesthetic_reviews.json", bundle.Reviews},
		{"aesthetic_revision_tasks.json", "quality/aesthetic_revision_tasks.json", bundle.RevisionTasks},
		{"aesthetic_evidence_refs.json", "quality/aesthetic_evidence_refs.json", bundle.EvidenceRefs},
	}

	for _, item := range artifacts {
		data, err := json.MarshalIndent(item.data, "", "  ")
		if err != nil {
			continue
		}
		art := artifact.Artifact{
			ID:        p.artifactStore.NewID(),
			TaskID:    taskID,
			Type:      artifact.TypeJSON,
			Name:      item.name,
			Path:      item.path,
			SizeBytes: int64(len(data)),
			Metadata: map[string]interface{}{
				"payload": string(data),
			},
		}
		if err := p.artifactStore.Create(ctx, art); err != nil {
			return err
		}
	}
	return nil
}
