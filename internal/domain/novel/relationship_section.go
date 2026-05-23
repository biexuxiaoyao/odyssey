package noveldomain

import (
	"fmt"
	"strings"
)

// buildRelationshipBidirectionalSection builds a prompt section that describes
// the bidirectional perception state of key relationships — how each character
// perceives the relationship compared to what is actually true.
//
// This helps the LLM write chapters where characters' internal worlds are
// consistent with their known (and unknown) relationship states.
func buildRelationshipBidirectionalSection(pkg ChapterRenderPackage) string {
	n := pkg.Chapter.Number
	states := RelationshipStateForChapter(n)
	if len(states) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 关系图双向感知 ===\n")
	b.WriteString("（以下描述各核心关系对的实际状态与角色各自的主观感知。")
	b.WriteString("写作时，角色只能基于自己的感知行事——不能跨越认知边界。）\n\n")

	// Name mapping for readability
	pairLabels := map[string]string{
		"song_wan-jiang_ci":     "宋晚 ↔ 江辞",
		"song_wan-su_nianbei":   "宋晚 ↔ 苏念北",
		"jiang_ci-su_nianbei":   "江辞 ↔ 苏念北",
	}

	idToName := map[string]string{
		"song_wan": "宋晚", "jiang_ci": "江辞", "su_nianbei": "苏念北",
	}

	for _, state := range states {
		label, ok := pairLabels[state.PairID]
		if !ok {
			label = state.PairID
		}
		b.WriteString(fmt.Sprintf("【%s】\n", label))

		// Extract individual character names from PairID
		parts := strings.Split(state.PairID, "-")
		charA := idToName[parts[0]]
		charB := ""
		if len(parts) > 1 {
			charB = idToName[parts[1]]
		}

		// Dimensions
		if len(state.Dimensions) > 0 {
			b.WriteString("  感知维度：\n")
			for _, dim := range state.Dimensions {
				b.WriteString(fmt.Sprintf("    · %s：实际=%.2f | %s感知=%.2f | %s感知=%.2f\n",
					dimensionLabel(dim.Name), dim.Actual,
					charA, dim.PerceivedA, charB, dim.PerceivedB))
			}
		}

		// Misperceptions
		if len(state.Misperceptions) > 0 {
			b.WriteString("  认知偏差：\n")
			for _, mis := range state.Misperceptions {
				b.WriteString(fmt.Sprintf("    · [%s] %s\n", mis.Type, mis.Description))
				if mis.A_Believes != "" {
					b.WriteString(fmt.Sprintf("      %s认为：%s\n", charA, mis.A_Believes))
				}
				if mis.B_Believes != "" {
					b.WriteString(fmt.Sprintf("      %s认为：%s\n", charB, mis.B_Believes))
				}
				b.WriteString(fmt.Sprintf("      实际：%s\n", mis.ActualTruth))
			}
		}

		b.WriteString("\n")
	}

	b.WriteString("写作约束：角色只能基于自己的感知值行事。当一个角色的感知与实际偏差超过0.30时，")
	b.WriteString("其行为应显示出认知缺口——不解释、不点破、以沉默或侧面行为呈现。\n")

	// Meta-belief section (水下动机)
	metaContent := buildMetaBeliefSection(pkg)
	if metaContent != "" {
		b.WriteString(metaContent)
	}

	return b.String()
}

// dimensionLabel returns a human-readable Chinese label for a relationship dimension.
func dimensionLabel(name string) string {
	labels := map[string]string{
		"emotional_distance":         "情感距离",
		"trust":                      "信任度",
		"knowledge_asymmetry":        "信息不对称",
		"mutual_concern":             "相互关心",
		"unresolved_tension":         "未解张力",
		"information_broker":         "信息枢纽",
		"shared_history":             "共同经历",
		"unspoken_contract":          "默契约",
	}
	if l, ok := labels[name]; ok {
		return l
	}
	return name
}

// buildMetaBeliefSection builds a prompt section describing meta-beliefs —
// what each character believes the other character thinks about them.
// These are underwater motivations that should NOT be written into prose.
func buildMetaBeliefSection(pkg ChapterRenderPackage) string {
	pairs := DefaultCharacterPairs()
	if len(pairs) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 角色双向感知（水下动机 — 不写入正文） ===\n")

	for _, pair := range pairs {
		for _, mb := range pair.MetaBeliefs {
			b.WriteString(fmt.Sprintf("- %s认为%s觉得%q（准确度: %.0f%%，%s）\n",
				mb.BelieverID, mb.TargetID, mb.Content,
				mb.Accuracy*100, accuracyLabel(mb.Accuracy)))
		}
	}

	b.WriteString("写作约束：以上 meta-belief 是角色的水下动机，不可直接写入正文。")
	b.WriteString("只能通过角色的行为、沉默、侧面细节间接呈现。\n")

	return b.String()
}

// accuracyLabel returns a human-readable Chinese label for a meta-belief accuracy.
func accuracyLabel(acc float64) string {
	switch {
	case acc >= 0.8:
		return "高度准确"
	case acc >= 0.6:
		return "基本准确"
	case acc >= 0.4:
		return "部分准确"
	case acc >= 0.2:
		return "明显偏差"
	default:
		return "严重误判"
	}
}
