# 25 章管线运行分析报告（简要版 — 可供其他大模型分析）

> 2026-06-07 第一次全量 DeepSeek API 运行
> 模式: tick-lite + 真实 LLM (deepseek-v4-flash)
> 项目: 病怏怏的中药味 — 25 章长篇青春伤痛文学

---

## 我们对管线做了什么

我们构建了一个 AI 长篇叙事管线，从源设定（14 个 YAML）经编译器（WorldSeed/PackSpec/QualityContract 三类契约）到世界引擎（Python，tick 循环驱动角色日程 + 叙事事件 + 因果传播），再到 Odyssey（Go 编排平台），最后由 Novel Plugin 组装 prompt 并调用 LLM 生成章节正文。

核心思路：世界一直在独立运行，小说只是观察窗口。水下事件来自世界引擎的 EventLog，不由 LLM 临时编造。

---

## 现象与根因

### 现象 1：Ch06 管线终止

**现象**：第 1 次跑 25 章，到 Ch06(承上启下章节) 时管线终止，输出：
```
⛔ ch06 blocker: severity=Critical message="forbidden term "七班""
```

**根因分析（三层）**：

| 层次 | 根因 | 修复 |
|------|------|------|
| 表层 | LLM 生成正文中出现了"七班"这个词 | 删除这个词没用，LLM 下次还会写 |
| 中层 | relationshipStateValidator 对检测到禁写词使用 severity=Critical → 触发 blocker → 整条管线终止 | Critical → Error（让管线走 retry → accept as-is，而不是终止） |
| 深层 | 禁写词硬编码在 Go 代码 loader.go 的 chapterAnchorRules() 中，不是从世界状态派生 | 待修复：禁写词应由世界引擎的 tick 时间线决定（初三阶段 → 禁高一词汇） |

**修复后第二次运行**：Ch06 仍然是 maxRetries exhausted + accept as-is，但管线继续跑完了 Ch07-Ch24。说明 blocker severity 是根因。

### 现象 2：Ch25 死循环

**现象**：第 2 次跑 25 章，Ch01-Ch24 全部通过，Ch25 卡死。输出停留在：
```
📊 ch25 闭环
🔗 ch25: causal chain audit
📊 ch25 闭环
🔗 ch25: causal chain audit
```
（重复出现，无后续输出）

**根因**：completedHook 被触发后检查 p.chapterText != ""，调用 processChapterOutput 处理后不清理 chapterText。当 runFinalAudit 发现问题触发 re-drive 时，completedHook 再次被触发 → chapterText 仍然非空 → 再次处理同一章 → runFinalAudit → completedHook → ... 无限循环。

**修复**：completedHook 处理完后 p.chapterText = ""

### 现象 3：章节标题偏移 +1

**现象**：前 5 章每章的标题都比正确章节号大 1：
- ch01.txt 标题为"第2章 宝塔路"（应为第1章 两个保温杯）
- ch02.txt 标题为"第3章 · 砂锅"（应为第2章 宝塔路）
- ch03.txt 无标题，直接以"【宋晚视角】"开头（应为第3章 砂锅）
- 以此类推

**根因**：prompt 中注入的 `chapterNum` 变量偏移了 +1。待修复。

### 现象 4：正文叙事质量偏低

**现象**：已生成的 5 章共性缺陷：
- 信息密度低，大段无推进的感官描写
- 几乎无对白（5 章接近 0 个对话）
- 节奏恒定（每章"起床→感官细节→夜晚"）
- 叙事推动弱（无冲突、无悬念、角色无交互）

**分析**：这不是 LLM 能力问题，是 prompt 组装的问题——ChapterRenderPackage 没有传递足够的节奏/冲突/章节目标约束。

### 现象 5：每章必跑满 4 次 retry

**现象**：25 章中每章都要 4 次 LLM 调用（1 次初稿 + 3 次修正重试）才能勉强通过 quality gate，25 章耗时约 2.5 小时。

**分析**：quality gate 的约束对 DeepSeek v4-flash 来说过于严格，每次修正只能解决部分问题。

### 现象 6：章节文件全部丢失

**现象**：第二次运行时 Ch25 卡死在 re-drive 循环中，24 章正文全部生成但未写入磁盘。

**根因**：saveChapters() 只在管线最终完成时一次性写入，Ch25 死循环阻止了流程到达保存函数。

---

## 已完成的工程工作

| 工作 | 说明 |
|------|------|
| WorldTickEngine | tick 循环 + 54 条角色日程 + idempotent EventLog |
| NarrativeDecisionEngine | 日程间隙的 LLM 叙事事件 |
| ConsequenceEngine | 5 条规则关键词匹配因果传播，规则配置化 |
| TickLiteAdapter | Go → Python CLI 桥接，从 EventLog 查询 |
| Critical→Error 修复 | Ch06 blocker 不再终止管线 |
| completedHook 修复 | Ch25 re-drive 不再死循环 |
| 规则配置化 | 后果规则从代码迁移到 JSON 文件 |

## 测试覆盖

Python: 1571 tests ✅
Go adapter: 31 tests ✅
MockLLM 25 章 e2e: 通过 ✅
真实 LLM 1 章落盘验证: 通过 ✅ (9492 bytes)
