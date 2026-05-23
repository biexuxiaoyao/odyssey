package noveldomain

import (
	"fmt"
	"strings"
)

// buildReaderKnowledgeSection formats the reader-vs-POV knowledge curve as a
// prompt section. It surfaces dramatic irony gaps so the LLM can consciously
// manage tension: the reader knows something the character doesn't, and the
// narrative should exploit that gap for suspense.
//
// Section: "ReaderKnowledgeCurve", priority: High.
// Inserted at SLOT E (after ForbiddenFacts, before UnderwaterEvents).
func buildReaderKnowledgeSection(pkg ChapterRenderPackage) string {
	snap := pkg.Snapshot.ReaderKnowledge
	if snap == nil || snap.isEmpty() {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 读者知识曲线（戏剧性反讽） ===\n")

	povName := snap.POVCharacter
	idToName := map[string]string{
		"song_wan": "宋晚", "jiang_ci": "江辞", "su_nianbei": "苏念北",
	}
	if name, ok := idToName[povName]; ok {
		povName = name
	} else if povName == "" {
		povName = "POV角色"
	}

	// ── Irony score header ──
	b.WriteString(fmt.Sprintf("讽刺指数：%.2f / 1.00\n", snap.IronyScore))
	b.WriteString(fmt.Sprintf("POV角色 %s 已知事实：%d条\n", povName, len(snap.POVKnownFacts)))
	b.WriteString(fmt.Sprintf("读者累计已知事实：%d条\n", len(snap.ReaderKnownFacts)))
	b.WriteString(fmt.Sprintf("读者知道但 %s 不知道：%d条\n", povName, len(snap.ReaderOnlyFacts)))
	b.WriteString(fmt.Sprintf("%s 知道但读者尚未看到：%d条\n\n", povName, len(snap.POVOnlyFacts)))

	// ── Dramatic irony gaps ──
	if len(snap.Gaps) > 0 {
		b.WriteString("=== 戏剧性反讽差距（读者知道，角色不知道） ===\n")
		b.WriteString("以下事实读者已知，但POV角色尚未知晓。叙事中应利用这一信息差创造悬念——")
		b.WriteString("让角色的言行在读者眼中充满反讽意味，但角色自身浑然不觉。\n\n")
		for i, gap := range snap.Gaps {
			if i >= 5 {
				b.WriteString(fmt.Sprintf("...还有%d条反讽差距\n", len(snap.Gaps)-5))
				break
			}
			revealInfo := "尚未揭示"
			if gap.RevealChapter > 0 {
				revealInfo = fmt.Sprintf("预计第%d章揭示", gap.RevealChapter)
			}
			b.WriteString(fmt.Sprintf("- [差距%.2f] %s（%s）\n", gap.GapMagnitude, gap.FactStatement, revealInfo))
		}
		b.WriteString("\n")
	}

	// ── Reader-only facts (dramatic irony) ──
	if len(snap.ReaderOnlyFacts) > 0 {
		b.WriteString("读者独知事实（可在叙事中利用但角色不应察觉）：\n")
		for i, fact := range snap.ReaderOnlyFacts {
			if i >= 5 {
				b.WriteString(fmt.Sprintf("...还有%d条读者独知事实\n", len(snap.ReaderOnlyFacts)-5))
				break
			}
			b.WriteString(fmt.Sprintf("- %s\n", fact))
		}
		b.WriteString("\n")
	}

	// ── POV-only facts (hidden from reader) ──
	if len(snap.POVOnlyFacts) > 0 {
		b.WriteString("POV独知事实（角色知道但尚未向读者展示，可作为后文揭示的伏笔）：\n")
		for i, fact := range snap.POVOnlyFacts {
			if i >= 3 {
				b.WriteString(fmt.Sprintf("...还有%d条POV独知事实\n", len(snap.POVOnlyFacts)-3))
				break
			}
			b.WriteString(fmt.Sprintf("- %s\n", fact))
		}
		b.WriteString("\n")
	}

	// ── Narrative guidance ──
	if snap.IronyScore > 0.3 {
		b.WriteString("叙事提示：当前存在显著戏剧性反讽。建议在正文中让POV角色的言行与读者已知信息")
		b.WriteString("产生张力——角色因信息缺失而做出的决定，在读者眼中应具有反讽意味。")
		b.WriteString("不要通过旁白直接点破反讽，而是通过角色行为与读者认知的对比来呈现。\n")
	} else if snap.IronyScore > 0 {
		b.WriteString("叙事提示：当前存在轻微信息差，可在对话或场景细节中微妙体现。\n")
	}

	return b.String()
}
