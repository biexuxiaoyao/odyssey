# 奥德赛教学视频 — 制作指南

## 你需要的工具

| 工具 | 用途 | 安装 |
|------|------|------|
| **ffmpeg** | 视频合成/编码 | `brew install ffmpeg` (已安装) |
| **Keynote** (macOS) | 幻灯片制作和导出 | 系统自带 |
| **OBS Studio** | 终端录屏 | `brew install obs` |
| **Audacity** | 录音/音频编辑 | `brew install audacity` |
| **Python/matplotlib** | 架构图生成 | `pip3 install matplotlib Pillow` (已安装) |

## 视频素材清单

```
docs/teaching/
├── video-script.md          # 教学脚本
├── generate-diagrams.py     # 图表生成脚本
├── architecture.png          # 四层架构图
├── execution-flow.png        # 执行流程图
├── guard-hook-quality.png    # Guard/Hook/Quality 管道
├── recovery-timeline.png     # 检查点与恢复时间线
├── idempotency.png           # 幂等性封装图
├── terminal-demo.txt         # 终端演示输出
├── assemble.sh               # ffmpeg 合成脚本
└── README.md                 # 本文件
```

## 制作步骤

### 第 1 步：录制幻灯片讲解 (10 分钟)

用 Keynote 制作幻灯片，按 `video-script.md` 的五幕结构：

1. 创建 Keynote 演示文稿，每页对应脚本中的一个场景
2. 使用暗色背景 (#1a1a2e)，白色文字
3. 将 `*.png` 架构图插入对应页面
4. 用 Keynote 的「播放 → 录制幻灯片」录制讲解
5. 导出为视频：文件 → 导出 → QuickTime → 1080p

```bash
# 或者用 ffmpeg 录制 Keynote 窗口
ffmpeg -f avfoundation -i "1:0" -r 30 -vf "crop=1920:1080:0:0" slides.mp4
```

### 第 2 步：录制终端演示 (3 分钟)

```bash
# 方法 1：用 OBS 录制终端窗口
# 打开 OBS → 添加「窗口采集」→ 选择终端 → 开始录制

# 方法 2：直接用 ttyd (实时终端转网页)
brew install ttyd
ttyd -p 8080 bash -c 'go run ./cmd/odyssey-novel-sim/'

# 方法 3：将 script 录制转为视频
# 已录制: docs/teaching/terminal-demo.txt
# 转为视频:
ffmpeg -f lavfi -i color=c=black:s=1280x720:d=180 \
  -vf "drawtext=fontfile=/System/Library/Fonts/Supplemental/Songti.ttc:\
  textfile=docs/teaching/terminal-demo.txt:fontcolor=green:fontsize=16:\
  x=20:y=20:line_spacing=4" terminal.mp4
```

### 第 3 步：录制配音 (15 分钟)

用 Audacity 录制旁白：

1. 打开 Audacity，创建单声道 48kHz 音轨
2. 对着 `video-script.md` 逐段录制
3. 保存为 `voiceover.wav`

或者用 macOS TTS 生成初稿：

```bash
# 将中文文本转为语音文件
say -v Tingting -o voiceover.aiff -f <(cat <<'SCRIPT'
奥德赛是一个可持久化的编排运行时，面向AI Agent和长程智能任务。
SCRIPT
)

# 批量生成各段配音
python3 docs/teaching/tts-generate.py  # 需要创建此脚本
```

### 第 4 步：合成最终视频

```bash
bash docs/teaching/assemble.sh
```

合成的视频结构：
```
[标题页 5s] → [架构图 60s] → [执行流程 45s] → [管道详解 60s]
→ [恢复时间线 30s] → [幂等性 30s] → [终端Demo 180s] → [结尾页 15s]
```

## 快速替代方案（30 分钟出片）

如果不想录制，可以直接：

1. **用 Keynote 快速方案**：把脚本每一段作为备注，架构图作为幻灯片，用 Keynote 的「导出为影片」功能（包含录音）

2. **用 Loom / OBS 快速方案**：
   - 打开终端，运行 `go run ./cmd/odyssey-novel-sim/`
   - 用 OBS 录制屏幕 + 麦克风
   - 对着脚本即兴讲解
   - 导出为 MP4

3. **用 manim 动画方案**（如果想做高质量编程教学动画）：
```bash
pip3 install manim
# 创建 manim 场景脚本
python3 docs/teaching/manim-scenes.py
manim -pql docs/teaching/manim-scenes.py OdysseyIntro
```
