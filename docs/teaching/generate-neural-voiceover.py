"""Generate natural-sounding Chinese narration using Microsoft Edge TTS."""

import asyncio
import subprocess
import os
import re

OUT_DIR = "docs/teaching/build"
FINAL_OUT = "docs/teaching/voiceover.mp3"

# Voice setup:
#   zh-CN-XiaoxiaoNeural — warm female, good for general narration
#   zh-CN-YunjianNeural  — passionate male, good for tech highlights
#   zh-CN-YunyangNeural  — professional male, authoritative explanations

NARRATOR = "zh-CN-XiaoxiaoNeural"       # main narration (warm)
HIGHLIGHT = "zh-CN-YunjianNeural"       # key concepts (passionate)
EXPLAINER = "zh-CN-YunyangNeural"       # deep explanations (professional)

# Segments: (slide_file, narrator_type, text)
# narrator_type: "narration", "highlight", "explain"
SEGMENTS = [
    # Segment 0: Title — warm welcome
    ("title", "narration",
     "欢迎来到奥德赛技术架构教学视频。"
     "奥德赛是一个面向 AI Agent 和长程智能任务的可持久化编排运行时。"
     "在接下来的几分钟里，我们将深入了解它的核心架构和设计理念。"),

    # Segment 1: Problem — passionate about the challenge
    ("problem", "highlight",
     "首先，让我们直面一个真实的问题。"
     "当你构建的 AI Agent 需要运行数小时、甚至数天时，它会面临三个致命挑战。"
     "第一，状态一致性——任务崩溃后，恢复时必须精确回到中断点，不多一步，不少一步。"
     "第二，幂等安全——同一个操作不能因为重试而执行两次，比如给用户发两条相同的消息。"
     "第三，知识污染——知识更新必须原子化，要么全部写入，要么全部回滚，绝不能出现半写状态。"
     "这些不是理论问题，而是生产环境中每天都在发生的真实事故。"),

    # Segment 2: Architecture — professional breakdown
    ("architecture", "explain",
     "奥德赛的解决方案从架构开始。它采用四层平面设计。"
     "最上层是 API 平面，提供 REST 和 gRPC 接口，Handle 认证和权限控制。"
     "控制平面负责管理任务生命周期、插件注册和操作者动作。"
     "运行时平面是真正的核心——FSM 状态机驱动状态转换，调度器分配工作，"
     "租约管理确保同一时刻只有一个 Worker 执行任务，幂等性封装保护外部调用，质量门禁把关每一步。"
     "数据平面存储事件、任务状态、检查点、知识版本和死信队列。"
     "横跨这四层的是可观测性与安全平面，提供指标、日志、审计和密钥管理。"),

    # Segment 3: Architecture diagram — conversational
    ("arch-diagram", "narration",
     "现在看到的这张架构图，展示了各层之间的数据流和控制流。"
     "你可以把它想象成一个工厂流水线——从 API 接收请求，控制层调度分发，"
     "运行时执行任务，数据层持久化每一个步骤。"
     "这种分层设计让奥德赛既能处理百万字长篇小说这样的计算密集型任务，"
     "也能处理需要调用第三方 API 的集成型任务。"),

    # Segment 4: Execution flow — highlight with energy
    ("exec-flow", "highlight",
     "来看一次状态转换的完整流程，这是奥德赛最核心的循环。"
     "获取分布式租约，确保只有一个 Worker 执行这个任务。"
     "创建转换前检查点，记录当前状态和最后一条事件 ID。"
     "Guard 条件评估——检查前置条件是否满足。"
     "然后执行 Hook 链，退出原状态，触发转换动作，进入新状态。"
     "接着插件执行真正的业务逻辑。状态发生转换。创建转换后检查点。释放租约。"
     "任何一个环节失败，任务都会进入死信队列，等待操作者介入。"
     "这个流程确保了每一步都是可追溯、可恢复的。"),

    # Segment 5: FSM + Plugin — explainer
    ("fsm", "explain",
     "每个插件都自带一个 FSM 定义。这是奥德赛最独特的设计。"
     "比如我们的写小说插件，定义了整整 102 个状态——从大纲开始，"
     "经过 100 个写作批次，每个批次一万字，最终到达完成状态。"
     "FSM 引擎的职责非常简单，也非常严格：给定当前状态，返回下一个合法转换。"
     "非法转换在定义时就会被拒绝，状态图必须是完整的、可验证的。"
     "这个设计保证了一个基本的正确性：任务永远不会进入一个未定义的状态。"),

    # Segment 6: Guard-Hook-Quality — highlight
    ("pipeline", "highlight",
     "状态转换不是简单的 A 到 B，而是要经过三道关卡。"
     "第一关，Guard 前置条件。比如检查知识版本是否最新，或者令牌余额是否充足。"
     "条件不满足？转换直接拒绝。"
     "第二关，Hook 动作链。退出当前状态，执行转换逻辑，进入新状态。"
     "关键设计：如果 Hook 链的第三步失败了，前两步会按逆序回滚，保证原子性。"
     "第三关，Quality 质量门禁。多个校验器并行评分，不通过时可以选择重试、降级、暂停或人工审核。"),

    # Segment 7: Checkpoint & Recovery — explainer
    ("checkpoint", "explain",
     "检查点是奥德赛实现持久化的关键机制。每次都状态转换的前后，"
     "系统都会创建一个检查点，这个检查点引用最后一条事件记录的唯一 ID。"
     "这样就形成了一条不可篡改的事件链。恢复的时候，系统会回放事件历史，"
     "验证事件链的一致性，定位到最近的安全检查点，然后从那个位置继续执行。"
     "这个机制防止了一个很隐蔽的 Bug，叫做「检查点漂移」——"
     "就是检查点说任务在某状态，但实际事件记录根本不是那么回事。"
     "在奥德赛里，事件说了算，检查点只是事件的索引。"),

    # Segment 8: Idempotency — explainer
    ("idempotency", "explain",
     "幂等性是分布式系统中最难做对的事情之一。奥德赛的做法是这样的："
     "每次插件执行前，先用 SHA-256 计算输入参数的哈希值，"
     "然后去调用记录里查——同样的输入，是不是已经执行过了？"
     "如果已经执行成功，直接返回之前的结果，跳过执行。"
     "对于外部副作用，比如给用户发消息、创建 PR，每个副作用都有独立的状态跟踪——"
     "待执行、已确认、已补偿、失败。支持三种对账策略：幂等重试、补偿操作、人工介入。"
     "结果是：即使同一个任务被重试一百次，外部服务也只被调用一次。"),

    # Segment 9: Summary — warm, inspiring
    ("summary", "narration",
     "回顾一下奥德赛的核心优势。持久化——通过事件溯源和检查点，崩溃后可精确恢复。"
     "可审计——每一个状态转换、每一次外部调用，都有完整的事件记录。"
     "幂等安全——重复执行不会产生重复副作用。可扩展——插件化架构，行为由插件定义。"
     "零依赖——纯 Go 标准库实现，编译成一个二进制文件，部署极其简单。"
     "当前版本 v0.1 已经完成了核心运行时的全部功能。"
     "我们用一个百万字长篇小说的模拟，验证了 101 次状态转换、612 个事件、203 个检查点，"
     "以及崩溃恢复、并发执行、幂等去重等关键能力。"
     "感谢观看，项目地址在视频描述中。欢迎 Star 和贡献代码。"),
]


def build_ssml(text, voice, style="general", rate="0%", pitch="0%"):
    """Build SSML markup for better emotional expression."""
    # Add natural pauses with break tags
    text = re.sub(r'。', '。<break strength="medium" />', text)
    text = re.sub(r'？', '？<break strength="medium" />', text)
    text = re.sub(r'——', '<break strength="weak" />', text)

    ssml = f'''<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="zh-CN">
    <voice name="{voice}">
        <prosody rate="{rate}" pitch="{pitch}">
            {text}
        </prosody>
    </voice>
</speak>'''
    return ssml


def voice_for_type(narrator_type):
    if narrator_type == "highlight":
        return HIGHLIGHT, "general", "+5%", "+3%"
    elif narrator_type == "explain":
        return EXPLAINER, "general", "-5%", "0%"
    else:
        return NARRATOR, "gentle", "-8%", "-2%"


async def generate_segment(i, slide, ntype, text):
    voice, style, rate, pitch = voice_for_type(ntype)
    ssml = build_ssml(text, voice, style, rate, pitch)

    # Write SSML to temp file
    ssml_file = f"{OUT_DIR}/s{i:02d}.ssml"
    mp3_file = f"{OUT_DIR}/s{i:02d}.mp3"
    wav_file = f"{OUT_DIR}/s{i:02d}.wav"

    with open(ssml_file, "w") as f:
        f.write(ssml)

    # Generate with edge-tts
    cmd = ["edge-tts", "--voice", voice, "-f", ssml_file, "--write-media", mp3_file]
    proc = await asyncio.create_subprocess_exec(*cmd, stdout=asyncio.subprocess.PIPE, stderr=asyncio.subprocess.PIPE)
    await proc.communicate()

    # Convert to WAV for ffmpeg
    subprocess.run(
        ["ffmpeg", "-y", "-i", mp3_file, "-ar", "48000", "-ac", "1", wav_file],
        capture_output=True
    )

    # Get duration
    result = subprocess.run(
        ["ffprobe", "-v", "quiet", "-show_entries", "format=duration",
         "-of", "csv=p=0", wav_file],
        capture_output=True, text=True
    )
    duration = float(result.stdout.strip())

    return duration, wav_file


async def main():
    os.makedirs(OUT_DIR, exist_ok=True)

    print("Generating natural neural voiceover...")
    print(f"  Narrator: {NARRATOR}")
    print(f"  Highlight: {HIGHLIGHT}")
    print(f"  Explainer: {EXPLAINER}")
    print()

    durations = []
    for i, (slide, ntype, text) in enumerate(SEGMENTS):
        voice, _, _, _ = voice_for_type(ntype)
        voice_name = voice.split("-")[-1].replace("Neural", "")
        nlabel = {"narration": "叙事", "highlight": "高亮", "explain": "讲解"}[ntype]

        print(f"  [{i+1}/{len(SEGMENTS)}] {nlabel} ({voice_name}): {slide}", end=" ", flush=True)
        dur, wav = await generate_segment(i, slide, ntype, text)
        durations.append(dur)
        print(f"({dur:.1f}s)")

    total = sum(durations)
    print(f"\n  Total: {total:.0f}s ({total/60:.1f} min)")

    # Write durations file for the video assembler
    with open(f"{OUT_DIR}/durations.txt", "w") as f:
        for d in durations:
            f.write(f"{d}\n")

    print(f"  Durations saved to {OUT_DIR}/durations.txt")
    print("  Done!")


if __name__ == "__main__":
    asyncio.run(main())
