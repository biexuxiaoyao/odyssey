package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/odyssey-ai/odyssey/internal/quality"
)

// ReDriveFlaggedChapters 读取 final audit 生成的 audit_rewrite_plan.json，
// 跳过标记为"无违规"的章节，对存在违规的章节执行重生成工作流：
//   - 计算重写前的品质分数（before_score）
//   - 使用重写反馈重新生成正文
//   - 重跑品质门，计算重写后的品质分数（after_score）
//   - 输出对比报告
func (p *Plugin) ReDriveFlaggedChapters(ctx context.Context) error {
	if p.artifactStore == nil {
		return fmt.Errorf("artifact store is nil, cannot re-drive")
	}
	if p.lastTaskID == "" {
		return fmt.Errorf("no previous task ID recorded, cannot re-drive")
	}

	// ── 1. 读取 audit_rewrite_plan.json ──
	plan, err := p.loadAuditRewritePlan(ctx, p.lastTaskID)
	if err != nil {
		return fmt.Errorf("load audit rewrite plan: %w", err)
	}

	return p.executeReDrive(ctx, plan)
}

// executeReDrive regenerates chapters listed in an AuditRewritePlan.
// Unlike ReDriveFlaggedChapters, it accepts the plan directly instead of
// loading it from the artifact store — this avoids duplicate-name issues
// when multiple rounds of re-drive store successive plans under the same
// artifact path.
func (p *Plugin) executeReDrive(ctx context.Context, plan *AuditRewritePlan) error {
	if plan == nil || len(plan.ChaptersToRewrite) == 0 {
		fmt.Println("  ✅ 所有章节无违规，无需重生成")
		return nil
	}

	fmt.Printf("  🔄 ReDrive: %s\n", plan.Summary)
	fmt.Printf("  ───────────────────────────────────────\n")

	// ── 2. 逐章重生成 ──
	skippedCount := 0
	rewrittenCount := 0

	for i, chDef := range p.chaptersDef {
		chapterNum := chDef.Number
		if chapterNum == 0 {
			chapterNum = i + 1
		}

		// 跳过标记为"无违规"的章节（不在重写清单中）
		rewriteItem := plan.findChapter(chapterNum)
		if rewriteItem == nil {
			skippedCount++
			continue
		}

		// ── 2a. 计算重写前品质分数 ──
		beforeScore := p.computeQualityScore(ctx, chapterNum)
		fmt.Printf("  ch%02d %q: before_score=%.1f\n", chapterNum, chDef.Title, beforeScore)

		// ── 2b. 使用重写反馈重新生成正文 ──
		p.chapterNum = chapterNum
		rewritePrompt := p.buildRewritePrompt(chapterNum, rewriteItem.RewriteFeedback)
		newText, err := p.llm.Generate(ctx, rewritePrompt)
		if err != nil {
			fmt.Printf("    ⚠ 重生成失败: %v\n", err)
			continue
		}

		// 更新章节文本
		p.chapterText = newText
		if chapterNum-1 < len(p.chapters) {
			p.chapters[chapterNum-1] = newText
		}

		// ── 2c. 重跑品质门，计算重写后分数 ──
		afterScore := p.computeQualityScore(ctx, chapterNum)
		gatePassed := afterScore >= 80.0

		fmt.Printf("    after_score=%.1f → %s (Δ%+.1f)\n",
			afterScore, passLabel(gatePassed), afterScore-beforeScore)

		// ── 2d. 输出违规对比报告 ──
		if len(rewriteItem.IssuesFound) > 0 {
			fmt.Printf("    原违规项：\n")
			for _, issue := range rewriteItem.IssuesFound {
				fmt.Printf("      - %s\n", issue)
			}
		}

		rewrittenCount++
	}

	fmt.Printf("  ───────────────────────────────────────\n")
	fmt.Printf("  📊 ReDrive 完成: 跳过 %d 章（无违规），重写 %d 章\n", skippedCount, rewrittenCount)

	return nil
}

// loadAuditRewritePlan 从 artifact store 读取 audit_rewrite_plan.json 并解析。
func (p *Plugin) loadAuditRewritePlan(ctx context.Context, taskID string) (*AuditRewritePlan, error) {
	artifacts, err := p.artifactStore.ListByTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list artifacts: %w", err)
	}

	for _, art := range artifacts {
		if art.Name == "audit_rewrite_plan.json" || strings.HasSuffix(art.Path, "audit_rewrite_plan.json") {
			// 从存储中读取 artifact payload
			full, err := p.artifactStore.GetByID(ctx, art.ID)
			if err != nil {
				return nil, fmt.Errorf("get artifact %s: %w", art.ID, err)
			}

			// Artifact 的 payload 存在 Metadata 中（因为 artifact store 是 metadata-only）
			if payload, ok := full.Metadata["payload"]; ok {
				switch payload := payload.(type) {
				case []byte:
					var plan AuditRewritePlan
					if err := json.Unmarshal(payload, &plan); err != nil {
						return nil, fmt.Errorf("unmarshal rewrite plan: %w", err)
					}
					return &plan, nil
				case string:
					var plan AuditRewritePlan
					if err := json.Unmarshal([]byte(payload), &plan); err != nil {
						return nil, fmt.Errorf("unmarshal rewrite plan: %w", err)
					}
					return &plan, nil
				}
			}

			// 备选：直接通过 metadata 中的 chapters_to_rewrite 重建
			return p.rebuildPlanFromMetadata(full.Metadata)
		}
	}

	return nil, nil // 无重写计划，视为全部通过
}

// rebuildPlanFromMetadata 从 artifact metadata 重建 AuditRewritePlan。
// artifact store 可能不存储完整 payload，metadata 提取章节数后回退到重新执行审计。
func (p *Plugin) rebuildPlanFromMetadata(metadata map[string]interface{}) (*AuditRewritePlan, error) {
	if metadata == nil {
		return nil, nil
	}

	// 从 metadata 读取 chapters_to_rewrite 数量
	if count, ok := metadata["chapters_to_rewrite"]; ok {
		if c, ok := count.(float64); ok && c > 0 {
			// 重新运行 final audit 以获得完整计划
			report, _ := p.runFinalAudit()
			if report != nil {
				return p.buildAuditRewritePlan(report), nil
			}
		}
	}

	return nil, nil
}

// computeQualityScore 对指定章节的当前文本运行所有品质门校验器，
// 返回加权平均分（0-100）。
func (p *Plugin) computeQualityScore(ctx context.Context, chapterNum int) float64 {
	// 临时设置 chapterNum，供 validator 使用
	prevNum := p.chapterNum
	prevText := p.chapterText
	p.chapterNum = chapterNum
	if chapterNum-1 >= 0 && chapterNum-1 < len(p.chapters) {
		p.chapterText = p.chapters[chapterNum-1]
	}
	defer func() {
		p.chapterNum = prevNum
		p.chapterText = prevText
	}()

	validators := p.buildValidators()
	if len(validators) == 0 {
		return 100.0
	}

	var totalScore float64
	var totalWeight float64

	for _, v := range validators {
		result, err := v.Validate(ctx, quality.ValidationInput{})
		if err != nil {
			continue
		}
		weight := result.Weight
		if weight <= 0 {
			weight = 1.0
		}
		totalScore += result.Score * weight
		totalWeight += weight
	}

	if totalWeight == 0 {
		return 100.0
	}
	return totalScore / totalWeight
}

// buildRewritePrompt 使用重写反馈构造重新生成的 prompt。
func (p *Plugin) buildRewritePrompt(chapterNum int, rewriteFeedback string) string {
	var b strings.Builder

	// 恢复原始 StoryContract 上下文
	summaries := p.buildSummariesString()
	pkg := p.buildChapterRenderPackage(chapterNum, summaries)
	basePrompt := pkg.Prompt()

	b.WriteString(basePrompt)

	// 追加重写指令
	b.WriteString("\n\n=== 重写指令（基于最终审计发现的问题） ===\n\n")
	b.WriteString(rewriteFeedback)
	b.WriteString("\n\n请根据以上指令重新撰写本章正文，确保所有违规项已修正。\n")

	// 附加关键细节清单
	if chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		details := p.chaptersDef[chapterNum-1].KeyDetails
		if len(details) > 0 {
			b.WriteString("\n注意：以下关键内容必须全部在正文中呈现：\n")
			for _, d := range details {
				b.WriteString(fmt.Sprintf("- %s\n", d))
			}
		}
	}

	return b.String()
}

// findChapter 在 AuditRewritePlan 中查找指定章节的重写项。
func (plan *AuditRewritePlan) findChapter(chapterNum int) *ChapterRewriteItem {
	for i := range plan.ChaptersToRewrite {
		if plan.ChaptersToRewrite[i].ChapterNum == chapterNum {
			return &plan.ChaptersToRewrite[i]
		}
	}
	return nil
}

// passLabel 根据通过状态返回中文标签。
func passLabel(passed bool) string {
	if passed {
		return "✅ 通过"
	}
	return "❌ 未通过"
}
