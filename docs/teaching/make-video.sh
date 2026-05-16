#!/bin/bash
# End-to-end: generate Odyssey teaching video with TTS narration
# Each slide duration is determined by its narration segment length
# Prerequisites: macOS, ffmpeg, Python3/Pillow (slides already generated)
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"
VOICE="Tingting"
RATE=200
W=1920
H=1080

echo "═══════════════════════════════════════════════════"
echo "  Odyssey Teaching Video — Full Production"
echo "═══════════════════════════════════════════════════"
echo ""

# Clean previous runs
rm -rf build final
mkdir -p build final

# --- Define slides and their narration text ---
# Each entry: "slide_file|narration_text"
declare -a SEGMENTS
SEGMENTS[0]="slide-00-title.png|欢迎来到奥德赛技术架构教学视频。奥德赛是一个面向AI Agent和长程智能任务的可持久化编排运行时。"
SEGMENTS[1]="slide-01-problem.png|长程任务有三个致命挑战。第一，状态一致性，任务运行数小时后崩溃，恢复时必须精确回到中断点。第二，幂等安全，同一个操作不能因为重试而执行两次。第三，知识污染，知识更新必须原子化，要么全写入，要么全回滚。奥德赛专为解决这些问题而设计。"
SEGMENTS[2]="slide-02-architecture.png|奥德赛采用四层平面架构。API平面提供接口和认证。控制平面管理任务生命周期和插件注册。运行时平面是核心引擎所在，包含FSM状态机、调度器、租约管理和幂等封装。数据平面存储事件、状态、检查点和知识版本。还有横跨四层的可观测性与安全平面。"
SEGMENTS[3]="architecture.png|来看架构全景图。从顶层API到底层数据存储，每一层职责清晰、边界明确。运行时平面的质量门禁和检查点管理，是奥德赛区别于传统工作流引擎的关键特性。"
SEGMENTS[4]="slide-03-flow.png|这是一次状态转换的完整流程。获取租约确保只有一个Worker执行任务。创建检查点记录转换前状态。Guard评估前置条件。Hook链执行进入退出动作。插件执行业务逻辑。状态发生转换。最后创建检查点、释放租约。任何一步失败，任务进入死信队列。"
SEGMENTS[5]="slide-04-fsm.png|每个插件自带FSM定义。比如写小说插件定义了102个状态，从大纲到100个写作批次到完成。FSM引擎只做一件事，给定当前状态返回下一个合法转换。非法转换在编译时被拒绝，状态图必须完整可验证。任务永远不会进入未定义的状态。"
SEGMENTS[6]="guard-hook-quality.png|状态转换要通过三道关卡。Guard关卡做前置条件检查，不通过则拒绝转换。Hook关卡执行退出原状态、转换动作、进入新状态，失败则逆序回滚。Quality关卡用多个校验器做加权评分，不通过时可以选择重试、降级或人工审核。"
SEGMENTS[7]="slide-05-checkpoint.png|每次状态转换前后，奥德赛都会创建检查点。每个检查点引用最后一条事件ID，形成不可篡改的事件链。恢复时回放事件、验证一致性、定位安全检查点，然后从中断位置继续执行。这防止了检查点漂移问题。"
SEGMENTS[8]="slide-06-idempotency.png|外部调用通过幂等性封装处理。每次插件执行前计算输入哈希，检查是否已有完成记录。外部副作用有独立的跟踪机制，支持幂等重试、补偿操作和人工介入。即使任务重试一百次，外部服务也只会被调用一次。"
SEGMENTS[9]="slide-07-summary.png|奥德赛的核心优势：事件溯源持久化、完整审计记录、幂等安全保证、插件化可扩展、零外部依赖。当前版本v0.1已完成核心运行时。我们在百万字长篇小说模拟中验证了101次状态转换。以及崩溃恢复、并发执行、幂等去重等关键能力。感谢观看，项目地址见视频描述。"

TOTAL_SEGMENTS=${#SEGMENTS[@]}
echo "Total segments: $TOTAL_SEGMENTS"
echo ""

# --- Phase 1: Generate narration and measure durations ---
echo "=== Phase 1: Narration ==="
declare -a DURATIONS
TOTAL_DUR=0

for i in $(seq 0 $((TOTAL_SEGMENTS - 1))); do
    entry="${SEGMENTS[$i]}"
    text="${entry#*|}"
    s=$(printf "s%02d" $i)

    printf "  [%d/%d] Generating %s..." "$((i+1))" "$TOTAL_SEGMENTS" "$s"

    say -v "$VOICE" -r "$RATE" -o "build/${s}.aiff" "$text" 2>/dev/null

    # Measure exact duration
    dur=$(ffprobe -v quiet -show_entries format=duration -of csv=p=0 "build/${s}.aiff")
    # Add 1s padding for breathing room
    dur_padded=$(echo "$dur + 1.0" | bc)
    DURATIONS[$i]=$dur_padded
    TOTAL_DUR=$(echo "$TOTAL_DUR + $dur_padded" | bc)

    echo " ${dur}s (+1s pad = ${dur_padded}s)"
done

TOTAL_DUR_INT=${TOTAL_DUR%.*}
echo ""
echo "  Total narration duration: ${TOTAL_DUR_INT}s (~$(( TOTAL_DUR_INT / 60 ))m $(( TOTAL_DUR_INT % 60 ))s)"
echo ""

# --- Phase 2: Create slide videos matching narration durations ---
echo "=== Phase 2: Slide Videos ==="

for i in $(seq 0 $((TOTAL_SEGMENTS - 1))); do
    entry="${SEGMENTS[$i]}"
    slide="${entry%%|*}"
    dur="${DURATIONS[$i]}"
    s=$(printf "s%02d" $i)

    printf "  [%d/%d] %s → %s (%ss)..." "$((i+1))" "$TOTAL_SEGMENTS" "$slide" "$s.mp4" "$dur"

    ffmpeg -y -loop 1 -i "$slide" \
        -f lavfi -i "color=c=#1a1a2e:s=${W}x${H}:d=${dur}" \
        -filter_complex "[0]scale=iw*min(${W}/iw\,${H}/ih):ih*min(${W}/iw\,${H}/ih)[scaled];[1][scaled]overlay=(W-w)/2:(H-h)/2" \
        -c:v libx264 -t "$dur" -pix_fmt yuv420p -r 30 "build/${s}.mp4" 2>/dev/null

    echo " done"
done

# --- Phase 3: Convert narration to WAV ---
echo ""
echo "=== Phase 3: Audio Processing ==="

for i in $(seq 0 $((TOTAL_SEGMENTS - 1))); do
    s=$(printf "s%02d" $i)
    dur="${DURATIONS[$i]}"
    ffmpeg -y -i "build/${s}.aiff" \
        -af "apad=whole_dur=${dur}" \
        -ar 48000 -ac 1 "build/${s}.wav" 2>/dev/null
done

echo "  All segments converted to WAV"
echo ""

# --- Phase 4: Concatenate everything ---
echo "=== Phase 4: Final Assembly ==="

# Create concat list for video
rm -f build/video-list.txt
for i in $(seq 0 $((TOTAL_SEGMENTS - 1))); do
    s=$(printf "s%02d" $i)
    echo "file '${s}.mp4'" >> build/video-list.txt
done

# Create concat list for audio
rm -f build/audio-list.txt
for i in $(seq 0 $((TOTAL_SEGMENTS - 1))); do
    s=$(printf "s%02d" $i)
    echo "file '${s}.wav'" >> build/audio-list.txt
done

# Concat video
ffmpeg -y -f concat -safe 0 -i build/video-list.txt -c copy build/video-only.mp4 2>/dev/null

# Concat audio
ffmpeg -y -f concat -safe 0 -i build/audio-list.txt -c:a pcm_s16le build/audio-only.wav 2>/dev/null

# Mux video + audio
ffmpeg -y -i build/video-only.mp4 -i build/audio-only.wav \
    -c:v copy -c:a aac -b:a 192k -shortest "final/odyssey-teaching.mp4" 2>/dev/null

# Copy clean output
cp "final/odyssey-teaching.mp4" odyssey-teaching.mp4

echo "Done! Output: odyssey-teaching.mp4"
echo "Duration: $(ffprobe -v quiet -show_entries format=duration -of csv=p=0 odyssey-teaching.mp4) seconds"
echo "Size:    $(ls -lh odyssey-teaching.mp4 | awk '{print $5}')"
echo ""
echo "Open with: open odyssey-teaching.mp4"
