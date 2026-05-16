#!/bin/bash
# Generate Chinese TTS narration for each video segment
# Uses macOS 'say' command with Tingting voice
# Output: individual .aiff files, then combined voiceover.wav

set -e
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"
VOICE="Tingting"
RATE=210  # words per minute (default ~180, faster for video pacing)

mkdir -p segments

echo "Generating narration segments..."

# Segment 1: Title (5s)
say -v "$VOICE" -r "$RATE" -o segments/s00.aiff \
  "欢迎来到奥德赛技术架构教学视频。奥德赛是一个面向AI Agent和长程智能任务的可持久化编排运行时。"

# Segment 2: Problem (10s)
say -v "$VOICE" -r "$RATE" -o segments/s01.aiff \
  "长程任务有三个致命挑战。第一，状态一致性，任务运行数小时后崩溃，恢复时必须精确回到中断点。第二，幂等安全，同一个操作不能因为重试而执行两次。第三，知识污染，知识更新必须原子化，要么全写入，要么全回滚。奥德赛专为解决这些问题而设计。"

# Segment 3: Architecture (15s)
say -v "$VOICE" -r "$RATE" -o segments/s02.aiff \
  "奥德赛采用四层平面架构。API平面提供接口和认证。控制平面管理任务生命周期和插件注册。运行时平面是核心引擎所在，包含FSM状态机、调度器、租约管理和幂等封装。数据平面存储事件、状态、检查点和知识版本。还有横跨四层的可观测性与安全平面。"

# Segment 4: Architecture diagram (12s)
say -v "$VOICE" -r "$RATE" -o segments/s03.aiff \
  "来看架构全景图。从顶层API到底层数据存储，每一层职责清晰、边界明确。运行时平面的质量门禁和检查点管理是奥德赛区别于传统工作流引擎的关键特性。"

# Segment 5: Execution flow (12s)
say -v "$VOICE" -r "$RATE" -o segments/s04.aiff \
  "这是一次状态转换的完整流程。获取租约确保只有一个Worker执行任务。创建检查点记录转换前状态。Guard评估前置条件。Hook链执行进入退出动作。插件执行业务逻辑。状态发生转换。最后创建检查点、释放租约。任何一步失败，任务进入死信队列。"

# Segment 6: FSM + Plugin (15s)
say -v "$VOICE" -r "$RATE" -o segments/s05.aiff \
  "每个插件自带FSM定义。比如写小说插件定义了102个状态：从大纲，到100个写作批次，到完成。FSM引擎只做一件事：给定当前状态，返回下一个合法转换。非法转换在编译时被拒绝，状态图必须完整可验证。这个设计保证了任务永远不会进入未定义的状态。"

# Segment 7: Guard-Hook-Quality (12s)
say -v "$VOICE" -r "$RATE" -o segments/s06.aiff \
  "状态转换要通过三道关卡。Guard关卡做前置条件检查，不通过则拒绝转换。Hook关卡执行退出原状态、转换动作、进入新状态，失败则逆序回滚。Quality关卡用多个校验器做加权评分，不通过时可以选择重试、降级或人工审核。"

# Segment 8: Checkpoint + Recovery (12s)
say -v "$VOICE" -r "$RATE" -o segments/s07.aiff \
  "每次状态转换前后，奥德赛都会创建检查点。每个检查点引用最后一条事件ID，形成不可篡改的事件链。恢复时，回放事件、验证一致性、定位安全检查点，然后从中断位置继续执行。这防止了检查点漂移问题。"

# Segment 9: Idempotency (10s)
say -v "$VOICE" -r "$RATE" -o segments/s08.aiff \
  "外部调用通过幂等性封装处理。每次插件执行前计算输入哈希，检查是否已有完成记录。外部副作用有独立的跟踪机制，支持幂等重试、补偿操作和人工介入。即使任务重试100次，外部服务也只会被调用一次。"

# Segment 10: Summary (8s)
say -v "$VOICE" -r "$RATE" -o segments/s09.aiff \
  "奥德赛的核心优势：事件溯源持久化、完整审计记录、幂等安全保证、插件化可扩展、零外部依赖。当前版本v0.1已完成核心运行时。感谢观看，项目地址见视频描述。"

echo "Converting to WAV and combining..."

# Convert each segment to WAV and pad to match slide duration
# Slide durations in seconds: 5, 10, 15, 12, 12, 15, 12, 12, 10, 8
durations=(5 10 15 12 12 15 12 12 10 8)

for i in $(seq 0 9); do
    s=$(printf "s%02d" $i)
    ffmpeg -y -i "segments/${s}.aiff" \
        -af "apad=whole_dur=${durations[$i]}" \
        -ar 48000 -ac 1 "segments/${s}.wav" 2>/dev/null
done

# Concatenate all segments
rm -f concat-segments.txt
for i in $(seq 0 9); do
    s=$(printf "s%02d" $i)
    echo "file 'segments/${s}.wav'" >> concat-segments.txt
done

ffmpeg -y -f concat -safe 0 -i concat-segments.txt -c:a pcm_s16le voiceover.wav 2>/dev/null

# Cleanup
rm -rf segments concat-segments.txt

echo ""
echo "Done! voiceover.wav generated"
echo "Duration:" $(ffprobe -v quiet -show_entries format=duration -of csv=p=0 voiceover.wav) "seconds"
echo ""
echo "Now combine with video:"
echo "  ffmpeg -i odyssey-teaching.mp4 -i voiceover.wav -c:v copy -c:a aac -shortest odyssey-final.mp4"
