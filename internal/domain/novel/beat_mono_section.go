package noveldomain

import (
	"fmt"
	"strings"
)

// buildBeatTypeMonoNoAwareSection builds a prompt section describing the chapter's
// emotional beat type and the mono-no-aware (物哀) moment — the beauty of a thing
// that is already fading within the chapter.
//
// BeatType follows the youth literature (青春文学) emotional beat sequence:
//
//	meeting → resonance → undercurrent → first_retreat → warmth →
//	second_retreat → pretend_normal → decisive_miss → separate_lives →
//	look_back → release
func buildBeatTypeMonoNoAwareSection(pkg ChapterRenderPackage) string {
	ch := pkg.Chapter
	if ch.BeatType == "" && ch.MonoNoAware == "" {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n=== 情感节拍与物哀 ===\n")

	// Beat type: writing theory constraint
	if ch.BeatType != "" {
		b.WriteString(fmt.Sprintf("情感节拍类型：%s\n", ch.BeatType))
		b.WriteString(beatTypeDescription(ch.BeatType))
	}

	// Mono-no-aware: the beauty of fading captured in a single sentence
	if ch.MonoNoAware != "" {
		b.WriteString(fmt.Sprintf("\n物哀瞬间（本章应自然容纳的一个转瞬即逝的画面——不需要解释，只需要呈现）：\n"))
		b.WriteString(fmt.Sprintf("「%s」\n", ch.MonoNoAware))
		b.WriteString("写作提示：物哀时刻应以感官细节承载——气味、光线、距离、沉默——而非心理独白。\n")
	}

	return b.String()
}

// beatTypeDescription returns a concise writing instruction for each beat type.
func beatTypeDescription(beat string) string {
	switch beat {
	case "meeting":
		return "- 写作指令：初次相遇。建立感官印记——药味、保温杯、距离。人物不直接交流，但读者能感知到一种尚未命名的联结正在形成。\n"
	case "resonance":
		return "- 写作指令：共鸣。某个微小的共同点被放大——同款的保温杯碰到一起，绕路的距离被看见但不说破。肢体语言比对话传递更多。\n"
	case "undercurrent":
		return "- 写作指令：暗流。水面平静但水下有东西在移动。一个角色做了某件事或说了某句话，另一个角色不知道其真正含义——但读者知道。信息的落差制造张力。\n"
	case "first_retreat":
		return "- 写作指令：第一次退缩。不是激烈的冲突，而是'没有往前再走一步'。他选择了不挽留，她选择了不再问。距离是在沉默中拉开的。\n"
	case "warmth":
		return "- 写作指令：温暖。在漫长的等待或沉默之后，出现了一个小的、具体的温暖时刻——一句话、一个动作、一个物件——短暂但真实。\n"
	case "second_retreat":
		return "- 写作指令：第二次退缩（更深的）。这不是一个决定，而是一个承认——承认自己已经在退了。和第一次退缩不同的是，这次退缩之后可能不再回头。\n"
	case "pretend_normal":
		return "- 写作指令：假装正常。两个人都知道有什么不对劲，但都按照'正常'的方式行动。这种表演本身比任何异常都更令人不安——读者能闻到空气中'假装'的味道。\n"
	case "decisive_miss":
		return "- 写作指令：决定性错过。一个关键的窗口打开又关闭。她跑向他的教室，他关上了窗。或他在街对面淋雨，她走进了宴会厅。这个错过不可逆。\n"
	case "separate_lives":
		return "- 写作指令：各自生活。两个人在平行的轨道上移动，不再相交。各自有各自的日常、各自的悲喜。读者同时知道两个人的状态，但角色不知道彼此。\n"
	case "look_back":
		return "- 写作指令：回望。身体或记忆先于意识做出反应——站在中药房门口、闻到隔壁的药味、在米兰广场上转身。不是'突然想起'，而是'被身体提醒'。\n"
	case "release":
		return "- 写作指令：释放。全部已知、全部释出。不是'放下'，是'知道了以后继续活着'。没有激烈的情绪，只是陈述。空气里什么味道都没有。\n"
	default:
		return fmt.Sprintf("- 写作指令：%s 节拍——以符合本章情感弧线的方式推进。\n", beat)
	}
}
