package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"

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
	ClosureScore        float64  `json:"closure_score"`
	QualityGatePassed   bool     `json:"quality_gate_passed"`
	Warnings            []string `json:"warnings,omitempty"` // P3: health check warnings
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

	return report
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
