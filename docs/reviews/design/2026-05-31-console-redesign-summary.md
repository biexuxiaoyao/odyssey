# 奥德赛监控控制台重构 · 设计回顾

> 日期: 2026-05-31
> 涉及: 前端 React SPA、后端 API 增强、国际化、认证体系、Open Design 设计系统

---

## 一、背景

奥德赛项目经历了多个大版本推进，原有的 Web 监控端（单文件 4500 行嵌入式 HTML/JS/CSS）已无法满足功能需求。需要重新设计 Web 监控端。

## 二、执行过程

### 步骤 1: 现状分析

- 检查了完整的后端 API 体系（28 个端点）
- 分析了核心数据模型（Task/Event/Checkpoint/DLQ/Workflow/Review 等）
- 评估了存储层（JSON FileStore，无数据库）
- 结论：**前端可以先做，数据库迁移后面单独处理**——前后端通过 HTTP API 完全解耦

### 步骤 2: Open Design 设计系统生成

- 调用本地 Open Design 工具 (`od daemon`) 生成设计
- 创建了奥德赛专属 `DESIGN.md`（基于 VoltAgent 暗色 DevOps 风格）
- 信号绿 `#46d98a` + 深碳黑 `#0d1114` + 暖灰 `#344047`
- 生成了 `skills/odyssey-console/example.html` 高保真交互原型

### 步骤 3: React 前端工程搭建

**技术栈：**
- Vite 5 + React 18 + TypeScript 5
- Zustand 状态管理 + react-router-dom 6
- @xyflow/react 工作流 DAG 可视化
- 纯 CSS 暗色主题（无 UI 框架依赖）

**页面路由：**
| 路径 | 功能 |
|------|------|
| `/dashboard` | 总览面板（统计卡片 + 任务表格 + 健康检查） |
| `/tasks/:id` | 任务详情（FSM 节点图 + 时间线 + 检查点 + DLQ） |
| `/workflows` | 工作流管理（列表 + DAG 图 + 进度） |
| `/reviews` | 审核队列 |
| `/watchers` | 监控规则 + 触发器记录 |

**组件结构：** 8 个组件 + 5 个页面 + 2 个 hooks + 2 个 stores

### 步骤 4: 后端 API 增强

- `GET /api/tasks` 增加 `?status=`、`?plugin=`、`?q=`、`?limit=`、`?offset=` 查询参数
- 响应增加 `total` / `limit` / `offset` 分页信息
- Go vet 编译验证通过

### 步骤 5: 认证体系

- 后端新增 `-no-auth` 启动参数（本地开发免认证）
- `authMiddleware` 在 noAuth 模式下跳过
- `/api/version` 增加 `authRequired` 字段
- 前端 `AuthDialog` 在服务器要求认证时自动弹出
- 侧边栏底部提供 API Key 管理（输入/修改/清除）

### 步骤 6: 前端整理与测试

- 移除未使用的 `immer` 依赖
- 新增 `.gitignore`、`.env.example`、`vite-env.d.ts`
- 完整 `README.md`（技术栈/目录结构/路由/API/设计系统/认证说明）
- Vitest + React Testing Library 测试环境
- 31 个测试用例覆盖 i18n/store/组件

### 步骤 7: 问题修复

- **空白页 Bug**：Go 服务器未托管 `/assets/*` 静态文件 + SPA 路由未回退
  - 新增 `http.FileServer` handler
  - `handleConsole` 改为无条件返回 `index.html`
- **main.go 损坏恢复**：通过 `git checkout` 恢复后重新精确编辑

### 步骤 8: Tooltip 引导系统

- 新增 `Tooltip` 组件（支持 top/bottom/left/right 定位）
- 覆盖：导航栏、统计卡片、表格列头、节点卡片、Timeline 标签、DLQ、Inspector 字段
- 中英文双语 tooltip 文本

### 步骤 9: 角色描述中文化

后端 `roleForState()` 中的英文角色描述全部改为中文：

| 之前 | 之后 |
|------|------|
| Plans arcs, constraints, and chapter terrain. | 规划故事结构、章节大纲和约束条件。State: 设定全局故事框架。 |
| Watches for drift, retries, and state consistency. | 检查前文一致性，确保情节、角色、设定不前后矛盾。State: 一致性校验。 |
| Keeps tone, rhythm, and output shape coherent. | 保持文风、语调和输出格式的连贯统一。State: 风格编译。 |

### 步骤 10: 全面国际化

- `i18n.ts` 扩展至 106 个 key × 双语言（zh/en 各 106 条）
- 移除所有组件中的 `lang === 'zh' ? ... : ...` 硬编码三目运算（约 56 处）
- 全部通过 `t('key', lang)` 调用

---

## 三、最终交付物

```
web/                          ← 前端独立工程 (29 个文件)
├── package.json / tsconfig.json / vite.config.ts
├── src/
│   ├── api/client.ts         ← 27 个 API 端点全覆盖
│   ├── components/ (9 个)    ← 布局/侧边栏/顶栏/节点图/DAG/Toast/Tooltip/Auth
│   ├── pages/ (5 个)         ← Dashboard/TaskDetail/Workflows/Reviews/Watchers
│   ├── stores/ (2 个)        ← appStore + i18n (106 key × 双语言)
│   ├── hooks/ (1 个)         ← SSE 实时事件流
│   ├── types/ (1 个)         ← 完整 TypeScript 类型定义
│   ├── styles/ (1 个)        ← 1267 行暗色设计系统 CSS
│   └── test/ (5 个)          ← 31 个测试用例

design-system/DESIGN.md       ← 奥德赛设计系统规范
cmd/odyssey-server/main.go    ← 后端增强 (-no-auth/静态文件/SPA路由/角色中文)
```

## 四、运行验证

```bash
# 启动服务
cd /Users/xuyao/Projects/active/ai/odyssey
go run ./cmd/odyssey-server -addr :8088 -store .odyssey-data -no-auth

# 打开控制台
open http://localhost:8088/dashboard
```

所有 31 个测试通过，TypeScript 零错误，Vite 构建成功。
