package noveldomain

import (
	"fmt"
	"strings"
)

// buildWorldRulesConstraintSection generates pre-generation constraint injections
// derived from the 5 world rules (mirrors world_rules.py::generate_prompt_constraints).
//
// Unlike the WorldRulesReminder section (which lists rules as static reminders),
// this section generates active, context-aware constraints that tell the LLM
// what to AVOID and what to ENSURE based on the current chapter state.
//
// Section: "WorldRulesConstraint", priority: Critical.
// Inserted at SLOT G (after WorldRulesReminder, before section list end).
func buildWorldRulesConstraintSection(pkg ChapterRenderPackage) string {
	constraints := pkg.Snapshot.WorldRulesConstraints
	if len(constraints) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 世界规则约束注入（预生成指导） ===\n")
	b.WriteString("以下约束由世界规则引擎根据当前章节状态自动生成，必须在正文生成中严格遵守：\n\n")

	for _, c := range constraints {
		b.WriteString(c)
		b.WriteString("\n")
	}

	return b.String()
}

// computeWorldRulesConstraints generates natural-language constraints from the
// 5 world rules for pre-generation injection into the LLM prompt.
//
// This mirrors the logic in world_engine/world_rules.py::generate_prompt_constraints.
// When World Engine is available, richer constraint data flows through the snapshot.
// Otherwise, constraints are derived from seeder data with graceful degradation.
func (p *Plugin) computeWorldRulesConstraints(chapterNum int, povIDs []string, snapshot *WorldStateSnapshot) {
	constraints := make([]string, 0, 12)

	povName := "POV角色"
	idToName := map[string]string{
		"song_wan": "宋晚", "jiang_ci": "江辞", "su_nianbei": "苏念北",
	}
	if len(povIDs) > 0 {
		if name, ok := idToName[povIDs[0]]; ok {
			povName = name
		}
	}

	// Active rules for this chapter: early chapters focus on world-building
	// constraints; later chapters activate all consistency rules.
	activeRules := activeRulesForChapter(chapterNum)

	// ═══════════════════════════════════════════════════
	// Rule 1: 水面规则 — prevent underwater leakage
	// ═══════════════════════════════════════════════════
	if containsStr(activeRules, "水面规则") {
		constraints = append(constraints, fmt.Sprintf(
			"【水面规则 - 关键】你正在以%s的POV写作第%d章。"+
				"读者只能看到水面之上的可观察行为（脸色、眼神、动作、语气、沉默、物件），"+
				"不能直接看到任何角色的内心独白、深层动机或全知视角下的隐藏信息。"+
				"所有水下内容必须通过水面痕迹间接暗示——让读者自己去感受，而不是直接告诉读者。",
			povName, chapterNum,
		))

		constraints = append(constraints,
			"【水面规则 - 关键】禁止使用全知叙述标记：避免'其实'、'实际上'、'真相是'、"+
				"'殊不知'、'他不知道的是'等揭示隐藏信息的句式。"+
				"禁止直接描写非POV角色的心理活动（心想、心里想、思忖、寻思等）。"+
				fmt.Sprintf("如需表达角色内心，应通过%s的观察和感受来传递。", povName),
		)

		if len(snapshot.RecentUnderwater) > 0 {
			constraints = append(constraints, fmt.Sprintf(
				"【水面规则 - 高】本章水面之下有%d个水下事件正在发生。"+
					"这些事件的信息只能通过角色的水面行为（动作、表情变化、语气转变、"+
					"对物件的处理方式、空间距离的变化）间接呈现。"+
					"不要将水下事件摘要直接改写为旁白或解释性文字。",
				len(snapshot.RecentUnderwater),
			))
		}
	}

	// ═══════════════════════════════════════════════════
	// Rule 2: 认知边界规则 — cognitive boundary
	// ═══════════════════════════════════════════════════
	if containsStr(activeRules, "认知边界规则") {
		constraints = append(constraints, fmt.Sprintf(
			"【认知边界规则 - 关键】POV角色%s只能知道自己有认知渠道的事实："+
				"亲眼所见、亲耳所闻、亲身经历、或由他人当面告知。"+
				"不能共享作者或读者的上帝视角。如果%s不知道某个事实，"+
				"就不能在叙事中流露出对该事实的认知。",
			povName, povName,
		))

		if len(snapshot.ForbiddenFacts) > 0 {
			var factList strings.Builder
			for i, fb := range snapshot.ForbiddenFacts {
				if i >= 5 {
					factList.WriteString(fmt.Sprintf("  ...还有%d条禁止事实\n", len(snapshot.ForbiddenFacts)-5))
					break
				}
				statement := fb.Statement
				runes := []rune(statement)
				if len(runes) > 60 {
					statement = string(runes[:60]) + "…"
				}
				factList.WriteString(fmt.Sprintf("  - 「%s」\n", statement))
			}
			constraints = append(constraints, fmt.Sprintf(
				"【认知边界规则 - 关键】以下事实对%s不可知，正文中不得出现相关内容：\n%s",
				povName, factList.String(),
			))
		}
	}

	// ═══════════════════════════════════════════════════
	// Rule 3: 水下支撑水面规则 — causal grounding
	// ═══════════════════════════════════════════════════
	if containsStr(activeRules, "水下支撑水面规则") {
		constraints = append(constraints,
			"【水下支撑水面规则 - 关键】每一个显著的水面行为（重要对话、关键动作、情绪爆发、"+
				"决定）都必须在水下有对应的因果根因。如果正文中需要出现一个角色做出重大决定或"+
				"强烈反应，请确保该行为能够在StoryContract的世界规则或WorldStateSnapshot中"+
				"找到前序事件支撑。不要凭空创造无根因的戏剧性行为。",
		)

		if len(snapshot.OpenConsequences) > 0 {
			var consList strings.Builder
			for i, c := range snapshot.OpenConsequences {
				if i >= 3 {
					consList.WriteString(fmt.Sprintf("  ...还有%d条未闭合后果\n", len(snapshot.OpenConsequences)-3))
					break
				}
				consList.WriteString(fmt.Sprintf("  - %s\n", c))
			}
			constraints = append(constraints, fmt.Sprintf(
				"【水下支撑水面规则 - 高】以下未闭合的因果后果需要在叙事中被感知（但不必直接解释）：\n%s"+
					"这些后果应在角色行为和环境中留下可观察的痕迹。",
				consList.String(),
			))
		} else if len(snapshot.OpenPlotThreads) > 0 {
			constraints = append(constraints, fmt.Sprintf(
				"【水下支撑水面规则 - 中】本章有%d条因果链处于活跃状态。"+
					"水面叙事应体现这些因果关系的推进——因果链中的事件后果应在角色行为、"+
					"情绪状态或环境变化中被读者感知到。",
				len(snapshot.OpenPlotThreads),
			))
		}
	}

	// ═══════════════════════════════════════════════════
	// Rule 4: 行为可追溯规则 — behavior traceability
	// ═══════════════════════════════════════════════════
	if containsStr(activeRules, "行为可追溯规则") {
		constraints = append(constraints,
			"【行为可追溯规则 - 关键】角色的每一个显著行为都必须能够追溯到其既有的信念系统、"+
				"记忆、人际关系动态或前序事件。写任何角色做出行动前，先在心中确认："+
				"这个行为是否与该角色已知的性格、信念和历史一致？"+
				"如果行为发生了转变，转变本身也需要一个可追溯的原因（一次冲击性事件、"+
				"一次渐进的认知变化、或一次人际关系的关键转折）。",
		)

		// Character-specific constraints from character states
		for _, cs := range snapshot.CharacterStates {
			if len(cs.Beliefs) > 0 {
				var beliefTexts []string
				for _, b := range cs.Beliefs {
					beliefTexts = append(beliefTexts, b.Statement)
				}
				if len(beliefTexts) > 0 {
					constraints = append(constraints, fmt.Sprintf(
						"【行为可追溯规则 - 高】角色%s的核心信念：%s。"+
							"该角色的行为应与这些信念保持一致。如果行为与信念冲突，"+
							"需要有明确的内心挣扎描写作为过渡。",
						cs.Name, strings.Join(beliefTexts, "；"),
					))
					break // only one character with beliefs to avoid token bloat
				}
			}
		}
	}

	// ═══════════════════════════════════════════════════
	// Rule 5: 药味代理变量规则 — scent proxy
	// ═══════════════════════════════════════════════════
	if containsStr(activeRules, "药味代理变量规则") {
		constraints = append(constraints,
			"【药味代理变量规则 - 关键】药味是本世界的核心感官代理变量。"+
				"药味浓度是角色间情感距离和亲密度的直接映射："+
				"情感距离越近→药味越淡（极淡、淡、微苦），情感距离越远→药味越浓（浓、刺鼻、呛人）。"+
				"每当两个角色的互动发生实质性变化时，药味应相应地发生变化。"+
				"药味方向必须与情感距离变化方向一致：距离增大时药味变浓，距离缩小时药味变淡。",
		)

		// Scent level constraint if available
		ch := pkgChapterDef(p, chapterNum)
		if ch.ScentLevel >= 0.5 {
			scentDesc := describeScentLevel(ch.ScentLevel)
			constraints = append(constraints, fmt.Sprintf(
				"【药味代理变量规则 - 高】本章目标药味水平：%.2f（%s）。"+
					"药味描写应嵌入场景的感官细节中，通过POV角色的嗅觉感知自然呈现，"+
					"而不是作为独立的信息块直接陈述。",
				ch.ScentLevel, scentDesc,
			))
		}
	}

	snapshot.WorldRulesConstraints = constraints

	// ═══════════════════════════════════════════════════
	// P6: 物理世界规则（来自 World Engine physics_rules.py）
	// ═══════════════════════════════════════════════════
	for _, pc := range snapshot.PhysicsConstraints {
		constraints = append(constraints, pc)
	}

	// ═══════════════════════════════════════════════════
	// H1-H4: 健康约束（来自 World Engine health_tracker.py）
	// ═══════════════════════════════════════════════════
	for _, hc := range snapshot.HealthConstraints {
		constraints = append(constraints, hc)
	}

	// ═══════════════════════════════════════════════════
	// S1-S4: 气味事件约束（来自 World Engine scent_log.py）
	// ═══════════════════════════════════════════════════
	for _, sc := range snapshot.ScentConstraints {
		constraints = append(constraints, sc)
	}

	// ═══════════════════════════════════════════════════
	// ST1-ST4: 空间状态约束（来自 World Engine spatial_state.py）
	// ═══════════════════════════════════════════════════
	for _, sc := range snapshot.SpatialConstraints {
		constraints = append(constraints, sc)
	}

	// ═══════════════════════════════════════════════════
	// EC1-EC4: 经济状态约束（来自 World Engine economic_state.py）
	// ═══════════════════════════════════════════════════
	for _, ec := range snapshot.EconomyConstraints {
		constraints = append(constraints, ec)
	}

	snapshot.WorldRulesConstraints = constraints
}

// activeRulesForChapter returns the world rule names active for a given chapter.
// Mirrors CHAPTER_RULE_MAP in world_rules.py.
func activeRulesForChapter(chapterNum int) []string {
	switch {
	case chapterNum == 1:
		return []string{"水面规则", "认知边界规则", "行为可追溯规则"}
	case chapterNum == 2:
		return []string{"水面规则", "认知边界规则", "行为可追溯规则", "水下支撑水面规则"}
	default: // chapter 3+
		return []string{"水面规则", "认知边界规则", "水下支撑水面规则", "行为可追溯规则", "药味代理变量规则"}
	}
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}

func describeScentLevel(level float64) string {
	switch {
	case level <= 0.15:
		return "极淡，亲密无间"
	case level <= 0.30:
		return "淡，关系亲近"
	case level <= 0.45:
		return "微苦，友好距离"
	case level <= 0.55:
		return "适中，中性距离"
	case level <= 0.70:
		return "浓，疏远感"
	case level <= 0.85:
		return "刺鼻，隔阂明显"
	default:
		return "呛人，敌对状态"
	}
}

// pkgChapterDef returns the ChapterDef for a given chapter number from the plugin.
func pkgChapterDef(p *Plugin, chapterNum int) ChapterDef {
	if chapterNum > 0 && chapterNum <= len(p.chaptersDef) {
		return p.chaptersDef[chapterNum-1]
	}
	return ChapterDef{Number: chapterNum}
}
