# Odyssey Docs

## Start Here

- `materials/总领说明.md`
- `materials/00-governance/PROJECT_CHARTER.md`
- `materials/01-requirements/PRD_CORE_RUNTIME.md`
- `materials/01-requirements/LONG_RUNNING_STATE_POLLUTION_RISKS.md`
- `materials/02-design/SYSTEM_ARCHITECTURE.md`
- `materials/02-design/IDEMPOTENCY_AND_STATE_CONSISTENCY.md`

## Local Engineering Docs

- `novel-plugin-architecture.md`
- `chapter-intent-plan.md`
- `v054-to-v10-method-retrospective.md` — v0.5.4 → v1.0 方法演进总结：从 residual 收束到方法验证的阶段复盘
- `v101-hardening-checklist.md` — v1.0.1 工程加固清单：六大加固方向、一/二级优先级、三个短期拆分包
- `跨作品复用检查单.md` — 跨作品校准手册：CLI 驱动 4 步流程（提取→校验→试跑→锁定），marker 词表 + 阈值 + 综合报告
- `planning/version-prioritized-todo.md`
- `architecture/runtime-v0.1.md`
- `architecture/storage-evolution-plan.md` — 存储演进落地方案：明确“先稳单机，再迁移”，分阶段定义 file-backed 稳定化、PostgreSQL 元数据迁移、Redis 协调引入边界
- `architecture/ai-agent-design-review-workflow.md` — AI agent 设计审查工作流：把问题发现从“真实运行后被动暴露”前移到设计阶段，覆盖 pre-mortem、对抗审查、恢复完整性与长程状态检查
- `architecture/pre-deployment-falsification-paper-v1.1.md` — 论文草稿：将“设计前证伪”整理为方法论与案例研究论文，包含问题定义、框架、信任模型、案例证据骨架与参考文献占位
- `reviews/design/README.md` — 设计前证伪的最小工程协议：任务包目录、模板、L1 gate 校验与 Codex/Claude 共用流程
- `reviews/design/_template/handoff.md` — 短上下文交接模板：只传当前状态、阻塞项、证据锚点与下一步，避免回放整段对话
- `requirements/epics-v0.1.md`
- `operations/local-recovery-runbook.md`
- `operations/weixin-hermes-codex-routing.md` — 微信任务如何经由 Hermes 路由到 Codex / Claude：任务物化、短上下文交接、回微信摘要格式与阻塞提问策略
- `testing/local-validation.md`
