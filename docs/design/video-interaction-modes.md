# Odyssey 与视频引擎的交互模式

## 问题

Odyssey（Go）是控制平面，video-forge（Python）是执行平面，二者语言不同、进程不同。需要一种通信机制让 Odyssey 编排视频任务的执行。

## 4 种交互模式

### 模式 A：子进程（推荐 Phase 1）

```
Odyssey Go Plugin
  │
  ├── os/exec: python3 -m video_forge run <task-dir>
  │
  ├── stdout: JSON Lines 进度上报
  │   {"type":"progress","phase":"visual","scene":"02-arch","frame":450}
  │
  ├── 文件系统: checkpoint.json
  │   {"phase":"visual","scene_index":2,"frame":450}
  │
  └── 退出码: 0=成功, 非0=失败
```

**适用：** 单机开发、快速验证
**优点：** 零基础设施，不加新依赖
**缺点：** 阻塞式，不适合超长渲染；并行度有限

### 模式 B：HTTP Worker（推荐 Phase 2）

video-forge 以 FastAPI HTTP Server 模式运行，Odyssey Plugin 通过 HTTP 调用。

```
video-forge Server (port 9800)
  POST   /task           创建渲染任务
  GET    /status/{id}    查询进度
  POST   /cancel/{id}    取消
  POST   /resume/{id}    从 checkpoint 恢复
  DELETE /task/{id}      清理中间文件

Odyssey Plugin (HTTP 模式)
  ┌─────────────────────────────────────┐
  │ 1. POST /task → 获得 task_id       │
  │ 2. 循环: GET /status → 直到完成    │
  │ 3. 检测 ctx.Done → POST /cancel    │
  │ 4. 读取 checkpoint → POST /resume  │
  └─────────────────────────────────────┘
```

**适用：** 开发环境、多任务并发
**优点：** 解耦彻底，支持取消，可独立扩展 Worker 进程
**缺点：** 需要启动 HTTP 服务

### 模式 C：消息队列（推荐 Phase 3）

引入消息队列（Redis Streams / NATS），实现解耦和场景级并行。

```
Odyssey Publisher          Queue          video-forge Workers
  ┌─────────┐          ┌──────────┐      ┌──────────────┐
  │ 创建任务  │────────→│ scene:1  │─────→│ Worker A      │
  │         │          │ scene:2  │      │ (Manim)       │
  │ 调度场景  │────────→│ scene:3  │─────→│ Worker B      │
  │         │          │ assembly │      │ (Remotion)    │
  │ 触发合成  │────────→│          │─────→│ Worker C      │
  └─────────┘          └──────────┘      │ (ffmpeg)      │
                                         └──────────────┘
```

**适用：** 生产环境、大规模渲染集群
**优点：** 最高并行度，弹性伸缩
**缺点：** 引入消息队列运维成本

---

## 数据流协议

### 任务创建请求（Odyssey → video-forge）

```json
{
  "task_id": "vid-abc123",
  "action": "tech_intro",
  "params": {
    "repo": "ai-gateway",
    "style": "modern_dark",
    "duration": 60,
    "language": "zh"
  },
  "checkpoint": null
}
```

### 恢复请求

```json
{
  "task_id": "vid-abc123",
  "action": "tech_intro",
  "params": { "repo": "ai-gateway", ... },
  "checkpoint": {
    "phase": "visual",
    "scene_index": 2,
    "frame": 450,
    "completed": ["voice", "visual_scene_0", "visual_scene_1"]
  }
}
```

### 进度响应（video-forge → Odyssey）

```json
{
  "task_id": "vid-abc123",
  "status": "running",
  "phase": "visual",
  "scene": "02-architecture",
  "progress": 0.45,
  "frame": 450,
  "total_frames": 1100,
  "checkpoint": {
    "phase": "visual",
    "scene_index": 2,
    "frame": 450,
    "completed": ["voice", "visual_scene_0", "visual_scene_1"]
  }
}
```

### 完成响应

```json
{
  "task_id": "vid-abc123",
  "status": "done",
  "output": "/path/to/final.mp4",
  "duration": 62.5,
  "size_mb": 45.2,
  "quality_check": {
    "resolution_ok": true,
    "framerate_ok": true,
    "audio_sync_ok": true,
    "duration_match": true
  }
}
```

---

## 恢复流程

```
Odyssey 创建/恢复 Task
  │
  ├─ checkpoint 为空 ─→ 从头开始（script → voice → visual → assembly）
  │
  └─ checkpoint 存在 ─→ 读 checkpoint → 跳过已完成阶段
       │
       ├─ "voice" 已完成 → 跳过 Stage 2
       ├─ "visual_scene_0" 已完成 → 跳过 Scene 0 渲染
       ├─ "visual_scene_1" 已完成 → 跳过 Scene 1 渲染
       └─ 部分帧已渲染 → 从 last_frame + 1 继续
```

## 技术决策

| 决策 | 选项 | 选择 |
|------|------|------|
| Phase 1 通信 | os/exec | ✅ 子进程 (stdout + 文件系统) |
| Phase 2 通信 | HTTP REST | ✅ FastAPI |
| Phase 3 通信 | 消息队列 | ✅ NATS (轻量) |
| 进度序列化 | JSON | ✅ 所有接口统一 JSON |
| Checkpoint 格式 | JSON 文件 | ✅ 原子写 (write+rename) |
| 幂等 Key | task_id + phase | ✅ SHA-256 |
