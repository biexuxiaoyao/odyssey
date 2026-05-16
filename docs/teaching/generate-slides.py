"""Generate title/transition slides for the teaching video."""

from PIL import Image, ImageDraw, ImageFont
import os

W, H = 1920, 1080
BG = (26, 26, 46)
WHITE = (255, 255, 255)
CYAN = (78, 205, 196)
GRAY = (178, 190, 195)
RED = (233, 69, 96)
YELLOW = (245, 166, 35)
GREEN = (0, 184, 148)

OUT = "docs/teaching/"

font_path = "/System/Library/Fonts/Supplemental/Songti.ttc"
font_title = ImageFont.truetype(font_path, 60)
font_subtitle = ImageFont.truetype(font_path, 30)
font_body = ImageFont.truetype(font_path, 24)
font_small = ImageFont.truetype(font_path, 18)
font_bold = ImageFont.truetype(font_path, 36)


def text_size(draw, text, font):
    bbox = draw.textbbox((0, 0), text, font=font)
    return bbox[2] - bbox[0], bbox[3] - bbox[1]


def draw_centered(draw, text, font, color, y):
    tw, th = text_size(draw, text, font)
    draw.text(((W - tw) / 2, y), text, font=font, fill=color)


def draw_centered_multiline(draw, lines, font, color, start_y, spacing=50):
    for i, line in enumerate(lines):
        tw, _ = text_size(draw, line, font)
        draw.text(((W - tw) / 2, start_y + i * spacing), line, font=font, fill=color)


def slide_title():
    """Title slide."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "Odyssey 奥德赛", font_title, WHITE, H // 3)
    draw_centered(draw, "可持久化的 AI Agent 编排运行时", font_subtitle, CYAN, H // 3 + 80)
    draw_centered(draw, "技术架构教学视频", font_body, GRAY, H - 80)
    img.save(f"{OUT}slide-00-title.png")
    print("  ✓ slide-00-title.png")

def slide_problem():
    """Problem statement."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "长程智能任务的核心挑战", font_title, WHITE, 120)
    items = [
        ("挑战 1: 状态一致性", "任务运行数小时后崩溃，恢复时必须精确回到中断点"),
        ("挑战 2: 幂等安全", "同一个操作不能因为重试而执行两次"),
        ("挑战 3: 知识污染", "知识更新必须原子化，要么全写入，要么全回滚"),
    ]
    for i, (title, desc) in enumerate(items):
        y = 280 + i * 150
        draw_centered(draw, title, font_bold, YELLOW, y)
        draw_centered(draw, desc, font_body, GRAY, y + 45)
    draw_centered(draw, "Odyssey: 专为解决这些问题设计的可持久化编排运行时", font_subtitle, CYAN, H - 120)
    img.save(f"{OUT}slide-01-problem.png")
    print("  ✓ slide-01-problem.png")

def slide_architecture():
    """Architecture overview (text-only to complement the diagram)."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "四层平面架构", font_title, WHITE, 80)

    planes = [
        ("API 平面", RED, "REST/gRPC · 认证 · RBAC · 请求追踪"),
        ("控制平面", YELLOW, "任务管理 · 插件注册 · 操作者动作 · 生命周期"),
        ("运行时平面", CYAN, "FSM 引擎 · 调度器 · 租约管理 · 幂等封装 · 质量门禁 · 检查点"),
        ("数据平面", (108, 92, 231), "事件存储 · 任务状态 · 检查点 · 知识版本 · 死信队列"),
    ]
    for i, (name, color, desc) in enumerate(planes):
        y = 220 + i * 160
        # Color bar
        draw.rectangle([(200, y), (240, y + 50)], fill=color)
        draw.text((270, y), name, font=font_bold, fill=color)
        draw.text((270, y + 55), desc, font=font_body, fill=GRAY)

    draw_centered(draw, "+ 可观测性与安全平面（横跨四层）：指标 · 日志 · 审计 · 密钥", font_small, GRAY, H - 100)
    img.save(f"{OUT}slide-02-architecture.png")
    print("  ✓ slide-02-architecture.png")

def slide_flow():
    """Core execution flow."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "核心执行流程", font_title, WHITE, 80)

    steps = [
        ("1. 获取租约", CYAN, "确保同一任务只有一个 Worker 执行"),
        ("2. 创建检查点 (Before)", (108, 92, 231), "记录转换前状态和最后事件 ID"),
        ("3. Guard 条件评估", YELLOW, "检查前置条件是否满足"),
        ("4. Hook 链执行", RED, "退出原状态 → 转换动作 → 进入新状态"),
        ("5. 插件 Execute()", CYAN, "执行业务逻辑（如：写一章小说）"),
        ("6. 状态转换", GREEN, "FSM 驱动状态切换，事件溯源记录"),
        ("7. 创建检查点 (After)", (108, 92, 231), "记录转换后状态"),
        ("8. 释放租约", CYAN, "允许其他 Worker 接管"),
    ]
    for i, (name, color, desc) in enumerate(steps):
        y = 180 + i * 90
        draw.text((200, y), name, font=font_body, fill=color)
        draw.text((600, y), desc, font=font_small, fill=GRAY)
        if i < len(steps) - 1:
            draw.line([(220, y + 38), (220, y + 82)], fill=color, width=1)

    img.save(f"{OUT}slide-03-flow.png")
    print("  ✓ slide-03-flow.png")

def slide_fsm_plugin():
    """FSM + Plugin model."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "插件化 FSM 引擎", font_title, WHITE, 80)

    code_lines = [
        "type Plugin interface {",
        "    Manifest() Manifest",
        "    Definition() fsm.Definition",
        "    Execute(ctx context.Context, ec ExecutionContext) error",
        "}",
        "",
        "type Definition struct {",
        "    InitialState string",
        "    States       []string",
        "    Transitions  []Transition",
        "    Version      string",
        "}",
        "",
        "// 写小说插件的 FSM:",
        "// outline → batch_0001 → batch_0002 → ... → batch_0100 → completed",
    ]
    for i, line in enumerate(code_lines):
        color = CYAN if line.startswith("type") or line.startswith("//") else WHITE
        draw.text((150, 200 + i * 32), line, font=ImageFont.truetype("/System/Library/Fonts/Supplemental/Songti.ttc", 20), fill=color)

    points = [
        "每个插件自带 FSM 定义，不可变状态图",
        "FSM 引擎只做一件事：当前状态 → 下一个合法转换",
        "非法转换在编译时被拒绝，状态图必须完整可验证",
    ]
    for i, p in enumerate(points):
        draw_centered(draw, f"✦ {p}", font_body, CYAN, 700 + i * 40)

    img.save(f"{OUT}slide-04-fsm.png")
    print("  ✓ slide-04-fsm.png")

def slide_checkpoint():
    """Checkpoint and recovery."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "检查点与事件溯源", font_title, WHITE, 80)
    draw_centered(draw, "每个状态转换前后各创建一个检查点，引用最后一条事件 ID", font_body, GRAY, 160)

    timeline = [
        ("Event", "evt_001 → evt_002 → ... → evt_050 → evt_051 → ..."),
        ("Checkpoint", "chk_01(before)       chk_02(after)       chk_03(before)"),
        ("State", "batch_0049    →    batch_0050    →    batch_0051    →"),
    ]
    colors_tl = [YELLOW, CYAN, GREEN]
    for i, (label, content) in enumerate(timeline):
        draw.text((200, 280 + i * 80), label, font=font_bold, fill=colors_tl[i])
        draw.text((500, 280 + i * 80), content, font=font_body, fill=WHITE)

    rules = [
        "检查点必须引用事件历史 —— 没有事件的检查点无效",
        "恢复时回放事件 → 验证一致性 → 定位安全检查点 → 继续执行",
        "这防止了「检查点漂移」——状态与事件历史不一致",
    ]
    for i, r in enumerate(rules):
        draw_centered(draw, f"✦ {r}", font_body, CYAN, 580 + i * 45)

    img.save(f"{OUT}slide-05-checkpoint.png")
    print("  ✓ slide-05-checkpoint.png")

def slide_idempotency():
    """Idempotency slide."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "幂等性封装", font_title, WHITE, 80)

    flow = [
        "请求 → SHA-256(输入哈希) → 检查缓存",
        "  ├─ 已存在 → 返回缓存结果（幂等命中）",
        "  └─ 不存在 → 执行 → 保存结果 → 返回",
    ]
    for i, line in enumerate(flow):
        color = YELLOW if "├" in line or "└" in line else WHITE
        draw.text((200, 200 + i * 50), line, font=font_body, fill=color)

    draw_centered(draw, "外部副作用跟踪", font_bold, CYAN, 420)
    states = "pending → committed → compensated → failed"
    draw_centered(draw, states, font_body, WHITE, 480)
    draw_centered(draw, "对账策略: 幂等重试 / 补偿操作 / 人工介入", font_small, GRAY, 530)

    draw_centered(draw, "即使任务重试 100 次，外部服务也只会被调用 1 次", font_subtitle, GREEN, 650)
    img.save(f"{OUT}slide-06-idempotency.png")
    print("  ✓ slide-06-idempotency.png")

def slide_summary():
    """Summary slide."""
    img = Image.new("RGB", (W, H), BG)
    draw = ImageDraw.Draw(img)
    draw_centered(draw, "Odyssey 核心优势", font_title, WHITE, 120)
    advantages = [
        ("持久化", "事件溯源 + 检查点，崩溃可恢复"),
        ("可审计", "每个状态转换、每个外部调用都有完整事件记录"),
        ("幂等安全", "重复执行不产生重复副作用"),
        ("可扩展", "插件化架构，FSM 由插件定义"),
        ("零依赖", "纯 Go 标准库，部署简单"),
    ]
    for i, (title, desc) in enumerate(advantages):
        y = 250 + i * 110
        draw.text((300, y), f"{i+1}. {title}", font=font_bold, fill=YELLOW)
        draw.text((550, y + 8), desc, font=font_body, fill=WHITE)

    draw_centered(draw, "当前版本 v0.1 已完成 Core Runtime · 后续: 分布式/L3 插件市场/L4 生产级", font_small, GRAY, H - 80)
    img.save(f"{OUT}slide-07-summary.png")
    print("  ✓ slide-07-summary.png")


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    print("Generating slides...")
    slide_title()
    slide_problem()
    slide_architecture()
    slide_flow()
    slide_fsm_plugin()
    slide_checkpoint()
    slide_idempotency()
    slide_summary()
    print(f"Done! Slides saved to {OUT}")
