package noveldomain

import (
	"fmt"
	"strings"
)

// BuildChapterPrompt creates a detailed writing prompt for a specific chapter.
func BuildChapterPrompt(ch ChapterDef) string {
	var b strings.Builder

	b.WriteString(fmt.Sprintf("你正在写《病怏怏的中药味》「%s」\n\n", ch.Title))
	b.WriteString(fmt.Sprintf("卷：%s（第%d卷）\n", ch.Volume, ch.VolumeNum))
	b.WriteString(fmt.Sprintf("时间：%s\n", ch.TimeLabel))
	b.WriteString(fmt.Sprintf("视角：%s\n", ch.POV))
	b.WriteString(fmt.Sprintf("目标字数：约%d字\n", ch.WordTarget))
	b.WriteString(fmt.Sprintf("气味浓度：%.2f（0=没有，1=强烈）\n", ch.ScentLevel))
	b.WriteString(fmt.Sprintf("情感目标：%s\n\n", ch.EmotionalTarget))

	if strings.Contains(ch.POV, "+") {
		b.WriteString("=== 双视角段落标记 ===\n")
		for _, pov := range strings.Split(ch.POV, "+") {
			pov = strings.TrimSpace(pov)
			if pov != "" {
				b.WriteString(fmt.Sprintf("- 切换到%s时，必须用【%s视角】单独起行标记。\n", pov, pov))
			}
		}
		b.WriteString("- 每个视角段落只能写该角色有渠道知道的事实；其他角色的秘密只能以动作、沉默、距离呈现。\n\n")
	}

	// Characters
	b.WriteString("=== 出场人物 ===\n")
	for _, cc := range ch.Characters {
		povTag := ""
		if cc.POV {
			povTag = " 【POV视角】"
		}
		b.WriteString(fmt.Sprintf("- %s：%s%s\n", cc.Name, cc.State, povTag))
	}

	// Objects
	if len(ch.Objects) > 0 {
		b.WriteString("\n=== 出场物件 ===\n")
		for _, obj := range ch.Objects {
			tag := ""
			if obj.FirstApp {
				tag = " 【首次出场】"
			} else if obj.LastApp {
				tag = " 【最后出场】"
			}
			if obj.Note != "" {
				b.WriteString(fmt.Sprintf("- %s：%s%s\n", obj.Name, obj.Note, tag))
			} else {
				b.WriteString(fmt.Sprintf("- %s%s\n", obj.Name, tag))
			}
		}
	}

	// Plot threads
	if len(ch.PlotThreads) > 0 {
		b.WriteString("\n=== 情节线索 ===\n")
		for _, pt := range ch.PlotThreads {
			b.WriteString(fmt.Sprintf("- %s（%s）\n", pt.Title, statusLabel(pt.Status)))
		}
	}

	// Key details
	b.WriteString("\n=== 关键内容 ===\n")
	for _, d := range ch.KeyDetails {
		b.WriteString(fmt.Sprintf("- %s\n", d))
	}

	// Foreshadowing
	if len(ch.Foreshadowing) > 0 {
		b.WriteString("\n=== 伏笔设置 ===\n")
		for _, fs := range ch.Foreshadowing {
			b.WriteString(fmt.Sprintf("- %s（第%d章埋设 → 第%d章回收）\n", fs.Description, fs.PlantedChapter, fs.PayoffChapter))
		}
	}

	// Jay Chou song
	if ch.JayChouSong != "" {
		b.WriteString("\n=== 周杰伦歌曲 ===\n")
		b.WriteString(fmt.Sprintf("歌曲：《%s》\n用法：%s\n", ch.JayChouSong, ch.JayChouUsage))
	}

	// Scene density directive (from WRITING_BRIEF.md)
	if len(ch.SceneDensity) > 0 {
		b.WriteString("\n=== 每场景字数分配 ===\n")
		b.WriteString("以下每个场景按其重要程度分配字数。请严格遵循：\n")
		b.WriteString("  amplify       = 核心场景，充分展开（用足字数）\n")
		b.WriteString("  compress      = 过渡场景，一笔带过\n")
		b.WriteString("  omit / deny   = 不要写具体内容，只写一句话结果或不写\n\n")
		for _, sd := range ch.SceneDensity {
			labelCN := map[string]string{
				"amplify":         "🔴 放大",
				"compress":        "🟢 压缩",
				"omit":            "⚪ 省略",
				"deny":            "⚫ 不写",
				"amplify_if_used": "🔴 如果使用则放大",
			}
			lc := labelCN[sd.Label]
			if lc == "" {
				lc = sd.Label
			}
			b.WriteString(fmt.Sprintf("- 【%s】%s：≤%d字（理由：%s）\n", lc, sd.Scene, sd.TargetWords, sd.Reason))
		}
	}

	// Writing constraints from chapters.yaml (per-chapter specific).
	// Global compiled constraints (102 items) are injected separately via
	// buildConstraintsSection in render_package.go.
	if len(ch.Constraints) > 0 {
		b.WriteString("\n=== 本章写作约束 ===\n")
		b.WriteString("（全局分层约束见下方「写作约束（分层）」section）\n")
		for _, c := range ch.Constraints {
			priority := classifyConstraintPriority(c)
			b.WriteString(fmt.Sprintf("- [%s] %s\n", priority, c))
		}
	}

	b.WriteString("\n---\n")
	b.WriteString(fmt.Sprintf("请用中文写出「%s」的正文。", ch.Title))
	if ch.POV != "" {
		b.WriteString(fmt.Sprintf("本章视角：%s。", ch.POV))
	}
	b.WriteString("\n直接以正文开头，不要写任何标题行。\n")

	return b.String()
}

func statusLabel(s string) string {
	switch s {
	case "introduced":
		return "引入"
	case "active":
		return "进行中"
	case "progressed":
		return "推进"
	case "resolved":
		return "闭合"
	default:
		return s
	}
}

// classifyConstraintPriority returns a priority tag for a constraint string.
//   - 关键 (critical): contains hard inviolable keywords
//   - 重要 (important): contains strong recommendation keywords
//   - 参考 (reference): writing suggestion, stylistic guidance
func classifyConstraintPriority(c string) string {
	// Hard inviolable constraints
	hardKeywords := []string{
		"禁止", "不得", "必须", "唯一", "永不", "不能写", "只能写",
		"不可", "绝不", "绝不要", "必须不",
	}
	for _, kw := range hardKeywords {
		if strings.Contains(c, kw) {
			return "关键"
		}
	}
	// Strong recommendation
	importantKeywords := []string{
		"避免", "不要写", "不要", "拒绝", "不让", "不用",
		"不使用", "不解释", "不说破", "不揭示",
	}
	for _, kw := range importantKeywords {
		if strings.Contains(c, kw) {
			return "重要"
		}
	}
	// Stylistic guidance
	suggestionKeywords := []string{
		"聚焦", "保持", "限制", "建议", "考虑", "尽量",
		"通过", "以", "用", "保留",
	}
	for _, kw := range suggestionKeywords {
		if strings.Contains(c, kw) {
			return "参考"
		}
	}
	return "关键" // Default to critical for safety
}

