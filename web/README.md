# Odyssey 平台控制台

Odyssey 长程 AI 任务编排运行时的 Web 监控管理界面。

## 技术栈

| 层 | 技术 | 用途 |
|----|------|------|
| 框架 | React 18 | UI 组件 |
| 语言 | TypeScript 5 | 类型安全 |
| 构建 | Vite 5 | 开发服务器 + 生产构建 |
| 路由 | react-router-dom 6 | 页面路由 |
| 状态 | Zustand 4 | 全局状态管理 |
| 图表 | @xyflow/react 12 | 工作流 DAG 可视化 |
| 样式 | Handcrafted CSS | 暗色 DevOps 主题（无 UI 框架依赖） |

## 快速开始

```bash
# 1. 安装依赖
pnpm install

# 2. 开发模式（需后端在 :8080 运行）
pnpm dev
# → 浏览器打开 http://localhost:5173
# → API 请求自动代理到 localhost:8080

# 3. 生产构建
pnpm build
# → 产物输出到 dist/
# → 复制到 Go 服务器静态目录
cp -r dist/* ../cmd/odyssey-server/static/

# 4. 类型检查
pnpm typecheck
```

## 目录结构

```
web/
├── index.html                 # 入口 HTML
├── package.json               # 依赖与脚本
├── tsconfig.json              # TypeScript 配置
├── vite.config.ts             # Vite 构建配置 (含 API 代理)
├── .env.example               # 环境变量模板
├── .gitignore
├── README.md
└── src/
    ├── main.tsx               # React 入口
    ├── App.tsx                # 路由 + 全局初始化
    ├── vite-env.d.ts          # Vite 类型声明
    ├── api/
    │   └── client.ts          # API 客户端 (27 个端点)
    ├── components/
    │   ├── AuthDialog.tsx     # API Key 认证弹窗
    │   ├── Inspector.tsx      # 右侧检查器
    │   ├── Layout.tsx         # 三栏布局
    │   ├── Sidebar.tsx        # 侧边栏 (导航/调度/任务列表/API Key)
    │   ├── StatusBadge.tsx    # 状态徽标
    │   ├── Toast.tsx          # 通知提示
    │   ├── TopBar.tsx         # 顶栏 (标题/操作按钮/语言切换)
    │   └── WorkflowGraph.tsx  # 工作流 DAG 可视化
    ├── hooks/
    │   └── useSSE.ts          # SSE 实时事件流
    ├── pages/
    │   ├── Dashboard.tsx      # 总览面板
    │   ├── Reviews.tsx        # 审核管理
    │   ├── TaskDetail.tsx     # 任务详情 (核心页面)
    │   ├── Watchers.tsx       # 监控规则
    │   └── Workflows.tsx      # 工作流管理
    ├── stores/
    │   ├── appStore.ts        # Zustand 全局状态
    │   └── i18n.ts            # 国际化 (zh/en)
    ├── styles/
    │   └── globals.css        # 全局样式 (设计系统)
    └── types/
        └── odyssey.ts         # 完整 TypeScript 类型定义
```

## 页面路由

| 路径 | 页面 | 说明 |
|------|------|------|
| `/dashboard` | Dashboard | 任务总览 + 健康检查 |
| `/tasks/:id` | TaskDetail | 任务详情 (FSM 节点图/时间线/检查点/DLQ) |
| `/workflows` | Workflows | 工作流列表 + DAG 图 |
| `/reviews` | Reviews | 审核队列 |
| `/watchers` | Watchers | 监控规则 |

## API 认证

服务器启动时需要 API Key（除非使用 `-no-auth` 参数）：

```bash
# 禁用认证（仅限本地开发）
go run ./cmd/odyssey-server -no-auth

# 启用认证（默认）
go run ./cmd/odyssey-server
# 控制台会打印: auth: development API key: odk_xxxxxxxxxxxxxxxxxxxx
```

前端在以下场景自动弹出 API Key 输入框：
1. 服务器要求认证且本地无 Key 且未跳过
2. 也可以在侧边栏底部的 **API Key** 区域随时修改

## 设计系统

基于 **VoltAgent** 风格定制，暗色 DevOps 主题：

| 令牌 | 值 | 角色 |
|------|------|------|
| `--ink` | `#0d1114` | 页面背景 |
| `--green` | `#46d98a` | 信号绿 (活跃/成功) |
| `--amber` | `#f1b24b` | 琥珀 (暂停/警告) |
| `--red` | `#f06d5f` | 珊瑚红 (失败/错误) |
| `--paper` | `#efe7d4` | 暖白文本 |
| `--muted` | `#a9b2ae` | 弱化文本 |
| `--line` | `#344047` | 边框/分割线 |

完整设计规范见 `../../design-system/DESIGN.md`。

## 后端 API 文档

| 端点 | 方法 | 说明 | 查询参数 |
|------|------|------|---------|
| `/api/version` | GET | 版本信息 | — |
| `/health/detailed` | GET | 健康报告 | — |
| `/api/summary` | GET | 任务概要 | — |
| `/api/plugins` | GET | 插件列表 | — |
| `/api/tasks` | GET | 任务列表 | `status`, `plugin`, `q`, `limit`, `offset` |
| `/api/tasks` | POST | 创建任务 | — |
| `/api/tasks/:id` | GET | 任务详情 | — |
| `/api/tasks/:id/run` | POST | 运行任务 | — |
| `/api/tasks/:id/resume` | POST | 恢复暂停 | — |
| `/api/tasks/:id/restore` | POST | 恢复检查点 | — |
| `/api/tasks/:id/retry` | POST | 重试 | — |
| `/api/tasks/:id/cancel` | POST | 取消 | — |
| `/api/tasks/:id/recover` | POST | 自动恢复 | — |
| `/api/tasks/:id/invocations` | GET | 幂等调用 | — |
| `/api/tasks/:id/sideeffects` | GET | 副作用 | — |
| `/api/tasks/:id/artifacts` | GET/POST | 产物 | — |
| `/api/tasks/:id/dlq/:itemId` | GET/POST | DLQ 操作 | — |
| `/api/workflows` | GET/POST | 工作流 | — |
| `/api/workflows/:id/graph` | GET | DAG 图 | — |
| `/api/workflows/:id/progress` | GET | 进度 | — |
| `/api/reviews` | GET | 审核列表 | — |
| `/api/reviews/:id/approve` | POST | 批准审核 | — |
| `/api/reviews/:id/reject` | POST | 拒绝审核 | — |
| `/api/watchers/rules` | GET/POST | 监控规则 | — |
| `/api/watchers/triggers` | GET | 触发器记录 | `rule` |
| `/api/events/stream` | GET | SSE 实时事件 | — |
