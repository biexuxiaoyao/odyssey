# Video Task Orchestration — Feature Request

## 背景

将长时视频生成任务纳入 Odyssey 编排体系。视频任务天然适合 Odyssey 的核心理念：**长时运行、多阶段状态机、检查点恢复、幂等保护、质量门禁**。

## 需求概述

Odyssey 需要支持与外部视频渲染引擎（video-forge, Remotion, ComfyUI 等）的交互，将视频生产的每个阶段建模为 FSM 状态，并提供进度追踪、断点续跑、并行渲染等能力。

## 交互架构

Odyssey 作为控制平面，视频引擎作为执行平面，二者通过以下机制通信：

```
Odyssey Go Plugin              视频引擎 (Python/Node.js)
  │                                    │
  │  ── 启动子进程 / HTTP 调用 ────→    │
  │  ←── JSON Lines 进度上报 ──────    │
  │  ←── 文件系统 checkpoint ──────    │
  │  ── 取消信号 (ctx.Done) ──────→    │
```

详见 `docs/design/video-interaction-modes.md`（待编写）

## Feature 清单

### P0 — 核心编排能力

#### FSM: 视频任务状态机
- [ ] 定义通用视频任务 FSM: `scripted → voiced → visual_rendered → assembled → published`
- [ ] 每个状态对应一个 Plugin Execute 调用
- [ ] 失败状态支持重试（有限次）或进入 DLQ
- [ ] 在 `TaskContext` 中存储渲染进度元数据

#### Plugin: video-tech-intro（技术项目宣导）
- [ ] 输入: `{repo_path, style, duration, language}`
- [ ] 读取项目 README/AGENTS.md → AI 生成 script.yaml
- [ ] 调用 video-forge pipeline 执行各阶段
- [ ] 输出: MP4 文件路径

#### Plugin: video-novel-manhua（小说→漫剧）
- [ ] 输入: `{novel_path, chapters, panel_style}`
- [ ] 分镜拆解 + ComfyUI 画面生成 + Ken Burns 运镜
- [ ] 角色一致性管理（需知识层支持）

#### Plugin: video-remix（二创）
- [ ] 输入: `{source_video, style_prompt, script}`
- [ ] 音频分离 → 语音替换 + 画面重绘 → 合成

### P1 — 进度与恢复

#### 进度追踪
- [ ] Plugin 在执行期间通过 `HookInput.TaskContext` 更新进度
- [ ] 支持粒度: `{phase: "visual", scene: 2, frame: 450, total_frames: 1100}`
- [ ] CLI/client 可查询任务进度

#### 断点恢复
- [ ] 视频引擎侧写 checkpoint（每 N 帧 / 每场景完成时）
- [ ] Odyssey 恢复时读取 checkpoint → 从断点继续
- [ ] 已完成的阶段不重复执行（幂等）

### P2 — HTTP Plugin 模式

- [ ] 实现 HTTP 调用的 Plugin 基类（替代 os/exec 子进程）
- [ ] video-forge 以 HTTP Server 模式运行
- [ ] 支持任务取消（cancel）、状态查询（status）、恢复（resume）

### P3 — 并行渲染

- [ ] 多场景并发渲染（消息队列驱动）
- [ ] 场景级依赖管理（Scene B 依赖 Scene A 的某帧输出？）
- [ ] 渲染集群弹性伸缩

## 设计约束

- Plugin Execute 必须可重入（幂等保证）
- 视频中间产物（音频 WAV、场景 MP4）视为 side effect，通过幂等性缓存管理
- 质量门禁: 每个阶段完成后检查分辨率、帧率、音画同步、时长合理性
- 失败场景: 自动重试 3 次 → 进入 DLQ → 人工审核 → 恢复或取消

## 参考

- `video-forge` pipeline: `~/Projects/active/python/video-forge/`
- Remotion 渲染器设计: `docs/design/remotion-renderer.md`
- 现有 Manim 灵动动画模式: `docs/design/manim-v2-patterns.md`
