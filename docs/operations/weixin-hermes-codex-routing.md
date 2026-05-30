# Weixin -> Hermes -> Codex Routing Protocol

Status: draft

Last updated: 2026-05-29

## Purpose

This document defines the practical routing protocol for handling Odyssey
engineering tasks that enter from Weixin through Hermes and are then delegated
to Codex and/or Claude Code.

The goal is not to maintain a long-lived shared conversation. The goal is to
keep context cost bounded while preserving enough durable state for long-running
engineering work.

## Core Rule

Use Weixin as the **intent entrypoint**, Hermes as the **routing and summary
layer**, and Codex or Claude Code as the **execution layer**.

Do not use Weixin chat history as the primary execution context.

Durable task state must live in repository files.

## Role Split

### Weixin

Use for:

- user intent
- quick approvals or redirections
- high-level progress updates
- final summaries

Do not use for:

- full execution history
- detailed design debate
- large code diffs
- replaying long diagnostics

### Hermes

Use as:

- task classifier
- workflow router
- session boundary manager
- summary compressor
- delivery channel back to Weixin

Hermes should decide:

- whether a task is trivial or non-trivial
- whether it needs Codex, Claude, or both
- whether design review is mandatory before implementation
- whether the reply to Weixin should be a summary only or a blocking question

### Codex

Prefer Codex for:

- design review
- boundary analysis
- recovery and durability review
- cross-file architecture inspection
- critic and operator roles

### Claude Code

Prefer Claude Code for:

- focused implementation
- code patching
- quick local test iteration
- builder role after design review is ready

## Routing Decision

### Route A: Direct Hermes Reply

Use when the Weixin message is:

- a short question
- a status check
- a request for an already-known summary
- a low-risk clarification

Examples:

- "现在进展到哪了"
- "刚才那个任务是不是完成了"
- "下一步做什么"

### Route B: Hermes -> Codex

Use when the task requires:

- design review
- architectural tradeoff analysis
- cross-repo inspection
- long-horizon risk analysis
- source-of-truth or recovery reasoning

Examples:

- "这个恢复链路设计是否可靠"
- "帮我检查 World Engine 和 Odyssey 的边界"
- "这个改动需要先做设计审查吗"

### Route C: Hermes -> Claude Code

Use when the task is mostly:

- targeted implementation
- local bug fix
- bounded code change
- short verification cycle

Examples:

- "修这个测试"
- "补一个 CLI 参数"
- "改这个提示词构造"

### Route D: Hermes -> Codex -> Claude Code

Use when the task is both:

- non-trivial in design risk
- and likely to end in code changes

Recommended flow:

1. Hermes creates a task id.
2. Codex produces or updates the review packet.
3. Claude Code implements after the packet is ready.
4. Hermes returns summary updates to Weixin.

This is the default route for high-risk engineering work.

## Task Materialization

For any non-trivial task, Hermes should materialize the task into a durable
directory:

```text
docs/reviews/design/<task-id>/
```

Minimum files:

- `design-contract.md`
- `critic-report.md`
- `validation-plan.md`
- `gate-result.json`
- `handoff.md`

Hermes should pass the **task directory path**, not a long chat replay, to the
next executor.

## Recommended Task ID

Use:

```text
YYYY-MM-DD-short-slug
```

Examples:

- `2026-05-29-world-state-boundary-review`
- `2026-05-29-checkpoint-replay-hardening`

## Weixin Trigger Phrases

These phrases should usually trigger materialization plus routing rather than a
plain chat answer:

- "开始执行"
- "继续执行"
- "按你的建议执行"
- "先做设计审查"
- "帮我评估这个方案"
- "优先修复"
- "检查这个边界"
- "看看恢复有没有风险"

These phrases can usually stay in Hermes-only summary mode:

- "现在怎么样了"
- "给我一句话总结"
- "还需要做什么"
- "完成了告诉我"

## Short-Context Execution Rule

When Hermes dispatches work to Codex or Claude Code:

1. Send the task id.
2. Send the packet directory path.
3. Send at most a short summary.
4. Do not forward the full Weixin conversation unless the task cannot be
   reconstructed from files.

Preferred dispatch payload:

- task id
- task goal
- current phase
- blocking findings
- next required action
- evidence anchors

This payload should usually fit in a short handoff note.

## Handoff Rule

Codex and Claude Code should exchange state primarily through:

- packet files
- `handoff.md`

Read order:

1. packet files
2. `handoff.md`
3. only then additional terminal output or chat history if needed

This keeps context bounded and reduces drift caused by long conversational
chains.

## Weixin Reply Policy

Replies sent back through Hermes to Weixin should be compressed.

Default format:

1. current status
2. key blocker or result
3. next step

Good example:

```text
状态：设计审查已完成，当前进入实现阶段。
阻塞：无硬阻塞；有 2 个建议项已记入 critic report。
下一步：Claude Code 执行改动并回跑验证，完成后我再给你摘要。
```

Avoid sending:

- long code excerpts
- full review packets
- raw test logs unless the user explicitly asks

## Blocking Questions Back To Weixin

Hermes should interrupt with a Weixin question only when the decision has
non-obvious consequences, for example:

- destructive operation risk
- data migration choice
- incompatible design branch choice
- unclear production vs test intent

If the next step is obvious and low-risk, Hermes should route work directly
instead of asking for more confirmation.

## Suggested Operational Flow

### Pattern 1: High-risk design + implementation

1. Weixin user sends request.
2. Hermes assigns task id.
3. Hermes routes to Codex for packet creation/review.
4. Codex updates `handoff.md`.
5. Hermes routes to Claude Code for implementation.
6. Claude Code updates packet and handoff.
7. Hermes sends compressed progress or completion summary to Weixin.

### Pattern 2: Status-only follow-up

1. Weixin user asks for progress.
2. Hermes reads `gate-result.json` and `handoff.md`.
3. Hermes replies with a short summary.

### Pattern 3: Resume after interruption

1. Hermes receives "继续执行".
2. Hermes locates the latest task packet.
3. Hermes dispatches only the packet path and short handoff.
4. Executor resumes without replaying the full conversation.

## Practical Guardrail

If Hermes finds itself about to send a long conversational transcript to Codex
or Claude Code, stop and write or refresh `handoff.md` instead.

The repository is the durable memory.
Weixin is the human-facing channel.
Hermes is the router.
Codex and Claude Code are short-context executors.
