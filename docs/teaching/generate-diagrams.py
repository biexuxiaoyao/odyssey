"""Generate architecture diagrams for Odyssey teaching video."""

import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
import matplotlib.patches as mpatches
from matplotlib.patches import FancyBboxPatch, FancyArrowPatch
from matplotlib.font_manager import FontProperties
import numpy as np

OUT = "docs/teaching/"

# Use macOS CJK font
CJK_FONT = '/System/Library/Fonts/Supplemental/Songti.ttc'
plt.rcParams.update({
    'font.family': 'sans-serif',
    'font.sans-serif': ['Songti SC', 'PingFang SC', 'Heiti SC', 'STHeiti'],
    'font.size': 11,
    'axes.titlesize': 16,
    'axes.titleweight': 'bold',
    'axes.unicode_minus': False,
})
# Register CJK font
import matplotlib.font_manager as fm
try:
    fm.fontManager.addfont(CJK_FONT)
    fm.FontProperties(fname=CJK_FONT)
except Exception:
    pass

def fig1_four_layer_architecture():
    """Four-plane architecture diagram."""
    fig, ax = plt.subplots(figsize=(12, 7))
    ax.set_xlim(0, 12)
    ax.set_ylim(0, 7)
    ax.axis('off')
    ax.set_facecolor('#1a1a2e')

    planes = [
        ("API 平面", "#e94560", 5.7, ["REST/gRPC", "认证", "RBAC", "请求追踪"]),
        ("控制平面", "#f5a623", 4.2, ["任务管理", "插件注册", "操作者动作", "生命周期"]),
        ("运行时平面", "#4ecdc4", 2.7, ["FSM 引擎", "调度器", "租约管理", "幂等封装", "质量门禁", "检查点"]),
        ("数据平面", "#6c5ce7", 1.2, ["事件存储", "任务状态", "检查点", "知识版本", "死信队列"]),
    ]

    for name, color, y, comps in planes:
        rect = FancyBboxPatch((0.3, y), 11.4, 1.2, boxstyle="round,pad=0.1",
                              facecolor=color, edgecolor='white', linewidth=1.5, alpha=0.85)
        ax.add_patch(rect)
        ax.text(0.6, y + 0.75, name, fontsize=14, fontweight='bold', color='white', va='center')
        comps_str = "  •  ".join(comps)
        ax.text(3.5, y + 0.35, comps_str, fontsize=9, color='white', va='center', alpha=0.9)

    # Observability sidebar
    sidebar = FancyBboxPatch((10.2, 0.1), 1.5, 6.7, boxstyle="round,pad=0.08",
                             facecolor='#2d3436', edgecolor='white', linewidth=1, alpha=0.7)
    ax.add_patch(sidebar)
    ax.text(10.95, 6.1, "可观测\n与安全", fontsize=10, fontweight='bold', color='white',
            ha='center', va='top')
    obs_items = ["指标", "日志", "审计", "密钥"]
    for i, item in enumerate(obs_items):
        ax.text(10.95, 5.3 - i*0.8, item, fontsize=8, color='#dfe6e9', ha='center')

    ax.set_title("Odyssey 四层平面架构", color='white', fontsize=18, pad=15)
    fig.patch.set_facecolor('#1a1a2e')
    fig.savefig(f"{OUT}architecture.png", dpi=150, bbox_inches='tight', facecolor='#1a1a2e')
    plt.close()
    print("  ✓ architecture.png")

def fig2_execution_flow():
    """Core execution flow — one state transition."""
    fig, ax = plt.subplots(figsize=(14, 4))
    ax.set_xlim(0, 14)
    ax.set_ylim(0, 4)
    ax.axis('off')
    ax.set_facecolor('#1a1a2e')

    steps = [
        ("创建检查点\n(Before)", "#6c5ce7"),
        ("Guard\n条件评估", "#f5a623"),
        ("Hook 链\n(退出/转换/进入)", "#e94560"),
        ("插件执行\n(业务逻辑)", "#4ecdc4"),
        ("状态转换", "#00b894"),
        ("创建检查点\n(After)", "#6c5ce7"),
    ]

    x_positions = np.linspace(1.2, 12.8, len(steps))
    for i, ((label, color), x) in enumerate(zip(steps, x_positions)):
        # Box
        box = FancyBboxPatch((x-0.7, 1.3), 1.4, 1.4, boxstyle="round,pad=0.15",
                             facecolor=color, edgecolor='white', linewidth=1.5, alpha=0.9)
        ax.add_patch(box)
        ax.text(x, 2.0, label, fontsize=8, fontweight='bold', color='white', ha='center', va='center')

        # Arrow to next
        if i < len(steps) - 1:
            ax.annotate('', xy=(x_positions[i+1]-0.75, 2.0), xytext=(x+0.75, 2.0),
                        arrowprops=dict(arrowstyle='->', color='white', lw=2, connectionstyle='arc3,rad=0'))

    # Lease indicators
    ax.text(1.2, 3.3, "获取租约", fontsize=8, color='#4ecdc4', ha='center')
    ax.text(12.8, 3.3, "释放租约", fontsize=8, color='#4ecdc4', ha='center')

    ax.text(7, 3.7, "Odyssey 状态转换管道 (一次转换)", fontsize=14, fontweight='bold',
            color='white', ha='center')
    fig.patch.set_facecolor('#1a1a2e')
    fig.savefig(f"{OUT}execution-flow.png", dpi=150, bbox_inches='tight', facecolor='#1a1a2e')
    plt.close()
    print("  ✓ execution-flow.png")

def fig3_guard_hook_quality():
    """Guard → Hook → Quality pipeline detail."""
    fig, ax = plt.subplots(figsize=(12, 5.5))
    ax.set_xlim(0, 12)
    ax.set_ylim(0, 5.5)
    ax.axis('off')
    ax.set_facecolor('#1a1a2e')

    # Guard section
    guard_box = FancyBboxPatch((0.5, 2.5), 3.3, 2.5, boxstyle="round,pad=0.15",
                               facecolor='#f5a623', edgecolor='white', linewidth=1.5, alpha=0.85)
    ax.add_patch(guard_box)
    ax.text(2.15, 4.6, "Guard 关卡", fontsize=12, fontweight='bold', color='white', ha='center')
    guard_items = ["• 前置条件检查", "• 知识版本验证", "• 令牌余额检查", "• 不通过 → 拒绝转换"]
    for i, item in enumerate(guard_items):
        ax.text(0.8, 4.0 - i*0.4, item, fontsize=8, color='white', va='center')

    # Hook section
    hook_box = FancyBboxPatch((4.3, 2.5), 3.3, 2.5, boxstyle="round,pad=0.15",
                              facecolor='#e94560', edgecolor='white', linewidth=1.5, alpha=0.85)
    ax.add_patch(hook_box)
    ax.text(5.95, 4.6, "Hook 关卡", fontsize=12, fontweight='bold', color='white', ha='center')
    hook_items = ["• 退出原状态", "• 转换动作", "• 进入新状态", "• 失败 → 逆序回滚"]
    for i, item in enumerate(hook_items):
        ax.text(4.6, 4.0 - i*0.4, item, fontsize=8, color='white', va='center')

    # Quality section
    qual_box = FancyBboxPatch((8.1, 2.5), 3.3, 2.5, boxstyle="round,pad=0.15",
                              facecolor='#4ecdc4', edgecolor='white', linewidth=1.5, alpha=0.85)
    ax.add_patch(qual_box)
    ax.text(9.75, 4.6, "Quality 关卡", fontsize=12, fontweight='bold', color='white', ha='center')
    qual_items = ["• 多个校验器", "• 加权评分", "• 不通过 → 重试/降级/暂停"]
    for i, item in enumerate(qual_items):
        ax.text(8.4, 4.0 - i*0.4, item, fontsize=8, color='white', va='center')

    # Arrows between sections
    for x1, x2 in [(3.8, 4.3), (7.6, 8.1)]:
        ax.annotate('', xy=(x2, 3.75), xytext=(x1, 3.75),
                    arrowprops=dict(arrowstyle='->', color='white', lw=2.5))

    # Bottom: plugin execute
    plugin_box = FancyBboxPatch((3.5, 0.5), 5.0, 1.2, boxstyle="round,pad=0.1",
                                facecolor='#00b894', edgecolor='white', linewidth=1.5, alpha=0.9)
    ax.add_patch(plugin_box)
    ax.text(6.0, 1.1, "插件 Execute() → 状态转换 → 检查点", fontsize=11, fontweight='bold', color='white', ha='center')

    ax.annotate('', xy=(6.0, 2.5), xytext=(6.0, 1.7),
                arrowprops=dict(arrowstyle='->', color='white', lw=2))

    ax.text(6.0, 5.1, "Guard → Hook → Quality 管道", fontsize=14, fontweight='bold', color='white', ha='center')
    fig.patch.set_facecolor('#1a1a2e')
    fig.savefig(f"{OUT}guard-hook-quality.png", dpi=150, bbox_inches='tight', facecolor='#1a1a2e')
    plt.close()
    print("  ✓ guard-hook-quality.png")

def fig4_recovery_timeline():
    """Checkpoint & recovery timeline."""
    fig, ax = plt.subplots(figsize=(12, 4.5))
    ax.set_xlim(0, 12)
    ax.set_ylim(0, 4.5)
    ax.axis('off')
    ax.set_facecolor('#1a1a2e')

    # Timeline
    ax.axhline(y=3.0, xmin=0.05, xmax=0.95, color='white', linewidth=2)
    ax.text(11.5, 3.15, "时间 →", fontsize=9, color='white', ha='right')

    # Events on timeline
    events = [
        (1.0, "任务\n创建", '#6c5ce7'),
        (2.5, "检查点\nbatch_0025", '#4ecdc4'),
        (4.0, "检查点\nbatch_0050", '#4ecdc4'),
        (5.5, "崩溃!\n服务器重启", '#e94560'),
        (7.0, "恢复\nbatch_0050", '#f5a623'),
        (8.5, "检查点\nbatch_0075", '#4ecdc4'),
        (10.0, "检查点\nbatch_0100", '#4ecdc4'),
        (11.5, "任务\n完成", '#00b894'),
    ]

    for x, label, color in events:
        ax.plot(x, 3.0, 'o', color=color, markersize=12, zorder=5)
        ax.text(x, 2.3, label, fontsize=8, color='white', ha='center', fontweight='bold')

    # Recovery zone highlight
    recovery_zone = FancyBboxPatch((5.0, 0.3), 3.0, 3.8, boxstyle="round,pad=0.1",
                                   facecolor='#e94560', edgecolor='white', linewidth=1.5, alpha=0.15)
    ax.add_patch(recovery_zone)
    ax.text(6.5, 1.0, "恢复窗口", fontsize=9, color='#e94560', ha='center', fontweight='bold')

    # Event chain below
    ax.text(6.0, 0.3, "事件链: evt_001 → evt_002 → ... → evt_N (不可篡改)",
            fontsize=9, color='#b2bec3', ha='center')

    ax.set_title("检查点与崩溃恢复时间线", color='white', fontsize=16, pad=10)
    fig.patch.set_facecolor('#1a1a2e')
    fig.savefig(f"{OUT}recovery-timeline.png", dpi=150, bbox_inches='tight', facecolor='#1a1a2e')
    plt.close()
    print("  ✓ recovery-timeline.png")

def fig5_idempotency():
    """Idempotency envelope diagram."""
    fig, ax = plt.subplots(figsize=(10, 5))
    ax.set_xlim(0, 10)
    ax.set_ylim(0, 5)
    ax.axis('off')
    ax.set_facecolor('#1a1a2e')

    # Input
    ax.text(1.0, 4.0, "插件调用请求", fontsize=10, color='white', ha='center', fontweight='bold')
    ax.annotate('', xy=(2.5, 3.5), xytext=(2.0, 3.8),
                arrowprops=dict(arrowstyle='->', color='white', lw=1.5))

    # Hash computation
    hash_box = FancyBboxPatch((2.5, 3.0), 2.0, 1.0, boxstyle="round,pad=0.1",
                              facecolor='#f5a623', edgecolor='white', linewidth=1.5, alpha=0.85)
    ax.add_patch(hash_box)
    ax.text(3.5, 3.5, "SHA-256\n计算输入哈希", fontsize=9, color='white', ha='center', fontweight='bold')

    ax.annotate('', xy=(5.5, 3.5), xytext=(4.5, 3.5),
                arrowprops=dict(arrowstyle='->', color='white', lw=1.5))

    # Decision diamond
    diamond = plt.Polygon([[5.5, 4.3], [7.0, 3.5], [5.5, 2.7], [4.0, 3.5]],
                          facecolor='#6c5ce7', edgecolor='white', linewidth=1.5, alpha=0.85)
    ax.add_patch(diamond)
    ax.text(5.5, 3.5, "已存在?", fontsize=9, color='white', ha='center', fontweight='bold')

    # Yes path → return cached
    ax.annotate('', xy=(5.5, 2.7), xytext=(5.5, 1.5),
                arrowprops=dict(arrowstyle='->', color='#00b894', lw=2))
    ax.text(5.5, 1.2, "✓ 返回缓存结果\n(幂等命中)", fontsize=9, color='#00b894', ha='center', fontweight='bold')

    # No path → execute
    ax.annotate('', xy=(7.0, 3.5), xytext=(8.0, 3.5),
                arrowprops=dict(arrowstyle='->', color='#e94560', lw=2))
    ax.text(9.0, 3.5, "执行\n保存结果", fontsize=9, color='#e94560', ha='center', fontweight='bold')

    # Side effects
    ax.text(5.5, 0.3, "外部副作用跟踪: pending → committed → compensated → failed",
            fontsize=8, color='#b2bec3', ha='center')

    ax.set_title("幂等性封装与副作用跟踪", color='white', fontsize=16, pad=10)
    fig.patch.set_facecolor('#1a1a2e')
    fig.savefig(f"{OUT}idempotency.png", dpi=150, bbox_inches='tight', facecolor='#1a1a2e')
    plt.close()
    print("  ✓ idempotency.png")

if __name__ == "__main__":
    import os
    os.makedirs(OUT, exist_ok=True)
    print("Generating diagrams...")
    fig1_four_layer_architecture()
    fig2_execution_flow()
    fig3_guard_hook_quality()
    fig4_recovery_timeline()
    fig5_idempotency()
    print(f"Done! Images saved to {OUT}")
