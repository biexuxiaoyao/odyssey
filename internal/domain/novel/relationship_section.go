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
	states := RelationshipStateForChapter(pkg.Chapter.Number)
	if len(states) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 关系摘要（关键认知偏差）===\n")

	pairLabels := map[string]string{
		"song_wan-jiang_ci":   "宋晚↔江辞",
		"song_wan-su_nianbei": "宋晚↔苏念北",
		"jiang_ci-su_nianbei": "江辞↔苏念北",
	}

	for _, state := range states {
		label, _ := pairLabels[state.PairID]
		if label == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("%s：", label))
		for _, mis := range state.Misperceptions {
			b.WriteString(fmt.Sprintf("[%s] %s", mis.Type, mis.Description))
			break
		}
		b.WriteString("\n")
	}

	return b.String()
}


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
