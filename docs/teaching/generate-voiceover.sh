#!/bin/bash
# Generate Chinese TTS narration and combine with slideshow video
# Prerequisites: macOS, ffmpeg
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"
VOICE="Tingting"
RATE=200

echo "=== Generate Odyssey Teaching Video with Narration ==="
echo ""

# Step 1: Generate full narration from the condensed script
echo "[1/3] Generating TTS narration..."
say -v "$VOICE" -r "$RATE" -o narration.aiff \
  "欢迎来到奥德赛技术架构教学视频。奥德赛是一个面向AI Agent和长程智能任务的可持久化编排运行时。"\
  "长程任务有三个致命挑战。第一，状态一致性，任务运行数小时后崩溃，恢复时必须精确回到中断点。"\
  "第二，幂等安全，同一个操作不能因为重试而执行两次。"\
  "第三，知识污染，知识更新必须原子化，要么全写入，要么全回滚。"\
  "奥德赛采用四层平面架构。API平面提供接口和认证。控制平面管理任务生命周期和插件注册。"\
  "运行时平面是核心引擎，包含FSM状态机、调度器、租约管理、幂等封装和质量门禁。"\
  "数据平面存储事件、状态、检查点和知识版本。还有横跨四层的可观测性与安全平面。"\
  "来看一次状态转换的完整流程。获取租约、创建检查点、Guard评估前置条件、"\
  "Hook链执行进入退出动作、插件执行业务逻辑、状态发生转换、最后创建检查点并释放租约。"\
  "任何一步失败，任务进入死信队列等待操作者介入。"\
  "每个插件自带FSM定义。比如写小说插件定义了102个状态，"\
  "从大纲到100个写作批次到完成。FSM引擎只做一件事，给定当前状态返回下一个合法转换。"\
  "非法转换在编译时被拒绝，保证任务永远不会进入未定义状态。"\
  "状态转换要通过三道关卡。Guard做前置条件检查。Hook执行状态转换动作，失败则逆序回滚。"\
  "Quality用多个校验器做加权评分，不通过时可以重试、降级或人工审核。"\
  "每次状态转换前后创建检查点，引用最后一条事件ID，形成不可篡改的事件链。"\
  "恢复时回放事件、验证一致性、定位安全检查点，从中断位置继续执行。"\
  "外部调用通过幂等性封装处理。每次执行前计算输入哈希，检查是否已有完成记录。"\
  "即使任务重试一百次，外部服务也只会被调用一次。"\
  "奥德赛的核心优势：事件溯源持久化、完整审计记录、幂等安全保证、插件化可扩展、零外部依赖。"\
  "当前版本已实现核心运行时，包含知识层、Guard、Hook、质量门禁等完整特性。"\
  "我们在百万字长篇小说模拟中验证了101次状态转换、612个事件、203个检查点。"\
  "以及崩溃恢复、并发执行、幂等去重等关键能力。感谢观看。"

# Step 2: Convert to WAV
echo "[2/3] Converting to WAV..."
ffmpeg -y -i narration.aiff -ar 48000 -ac 1 voiceover.wav 2>/dev/null

NARRATION_DUR=$(ffprobe -v quiet -show_entries format=duration -of csv=p=0 voiceover.wav)
NARRATION_SEC=${NARRATION_DUR%.*}
echo "  Narration duration: ${NARRATION_SEC}s"

# Step 3: Extend the slideshow to match narration
echo "[3/3] Combining video + narration..."
# Loop the slideshow video to match narration duration
ffmpeg -y -stream_loop -1 -i odyssey-teaching.mp4 -i voiceover.wav \
    -c:v libx264 -c:a aac -shortest -pix_fmt yuv420p \
    -t "$NARRATION_DUR" odyssey-final.mp4 2>/dev/null

# Cleanup
rm -f narration.aiff voiceover.wav

echo ""
echo "Done! Output: odyssey-final.mp4"
echo "Duration: $(ffprobe -v quiet -show_entries format=duration -of csv=p=0 odyssey-final.mp4) seconds"
ls -lh odyssey-final.mp4
echo ""
echo "Open with: open odyssey-final.mp4"
