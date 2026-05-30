#!/usr/bin/env python3
"""
motif_tracker.py — 物象关键词追踪 + 生命周期完整性验证

用法:
  python3 motif_tracker.py --check motif --novel-path manuscript.md
  python3 motif_tracker.py --novel-path manuscript.md --format json
  python3 motif_tracker.py --novel-path manuscript.md --format text
"""

import json
import os
import re
import sys
import argparse
from collections import defaultdict
from pathlib import Path


# ============================================================
# 物象定义
# ============================================================
MOTIFS = {
    "日记本": {
        "keywords": ["日记本", "日记", "本子", "笔记", "写日记"],
        "expected_first": 1,
        "expected_last": 24,
        "expected_transform": True,
    },
    "歪骨/雨伞": {
        "keywords": ["歪骨", "雨伞", "伞", "骨伞", "伞骨"],
        "expected_first": 3,
        "expected_last": 22,
        "expected_transform": True,
    },
    "胸口/锁骨": {
        "keywords": ["胸口", "锁骨", "胸前", "颈窝", "锁骨窝"],
        "expected_first": 1,
        "expected_last": 24,
        "expected_transform": True,
    },
    "药盒": {
        "keywords": ["药盒", "药瓶", "药", "未拆", "药片", "药丸"],
        "expected_first": 19,
        "expected_last": 24,
        "expected_transform": True,
    },
    "保温杯": {
        "keywords": ["保温杯", "水杯", "杯子", "保温"],
        "expected_first": 1,
        "expected_last": 20,
        "expected_transform": True,
    },
    "砂锅/锅": {
        "keywords": ["砂锅", "锅", "煲", "熬", "炖", "汤锅"],
        "expected_first": 4,
        "expected_last": 23,
        "expected_transform": True,
    },
}

# 阈值配置
MOTIF_THRESHOLD = 88  # 与 convergence.yaml 一致
MAX_GAP_CHAPTERS = 5  # 最大允许连续空缺章节数


# ============================================================
# 核心函数
# ============================================================

def split_into_chapters(text: str) -> list:
    """将全文按章节分割，返回章节列表"""
    # 支持多种章节标记格式
    chapter_patterns = [
        re.compile(r'^#\s*第[一二三四五六七八九十百千]+章', re.MULTILINE),   # # 第一章
        re.compile(r'^第[一二三四五六七八九十百千]+章', re.MULTILINE),        # 第一章
        re.compile(r'^Chapter\s+\d+', re.MULTILINE),                          # Chapter 1
        re.compile(r'^##\s*第[一二三四五六七八九十百千]+章', re.MULTILINE),   # ## 第一章
    ]

    for pattern in chapter_patterns:
        splits = pattern.split(text)
        if len(splits) > 1:
            # 第一个分割是前言/封面，后面是各章节
            chapters = [splits[0]]  # 前言
            for i, s in enumerate(splits[1:], 1):
                chapters.append(s)
            return chapters

    # 后备：按空行分割
    return [text]


def count_keywords_in_chapter(chapter_text: str, keywords: list) -> int:
    """统计一章中某个物象关键词的出现次数"""
    count = 0
    lower_text = chapter_text.lower()
    for kw in keywords:
        count += lower_text.count(kw.lower())
    return count


def track_motif(text: str, motif_name: str, motif_config: dict) -> dict:
    """追踪单个物象在全书的频率"""
    chapters = split_into_chapters(text)
    keywords = motif_config["keywords"]
    freq_per_chapter = []

    for i, chapter in enumerate(chapters):
        chapter_num = i + 1  # 1-indexed
        count = count_keywords_in_chapter(chapter, keywords)
        freq_per_chapter.append({
            "chapter": chapter_num,
            "count": count,
            "present": count > 0
        })

    # 找到首次和末次出现
    present_chapters = [c["chapter"] for c in freq_per_chapter if c["present"]]
    first_chapter = min(present_chapters) if present_chapters else None
    last_chapter = max(present_chapters) if present_chapters else None
    total_mentions = sum(c["count"] for c in freq_per_chapter)

    return {
        "motif": motif_name,
        "keywords": keywords,
        "total_mentions": total_mentions,
        "first_chapter": first_chapter,
        "last_chapter": last_chapter,
        "chapter_count": len(present_chapters),
        "freq_per_chapter": freq_per_chapter,
        "expected_first": motif_config["expected_first"],
        "expected_last": motif_config["expected_last"],
    }


def validate_lifecycle(track_result: dict) -> dict:
    """
    验证物象生命周期完整性。

    检查项：
    1. 是否出现（至少 1 次）
    2. 首次出现是否在预期范围内（不早于 expected_first - 2）
    3. 末次出现是否在预期范围内（不晚于 expected_last + 2）
    4. 连续性：是否有超过 MAX_GAP_CHAPTERS 的空缺
    5. 生命周期覆盖度：首次到末次的跨度
    """
    motif_name = track_result["motif"]
    first = track_result["first_chapter"]
    last = track_result["last_chapter"]
    exp_first = track_result["expected_first"]
    exp_last = track_result["expected_last"]
    freq = track_result["freq_per_chapter"]

    checks = {}
    all_pass = True

    # 1. 是否出现
    if first is None:
        checks["出现检查"] = {"status": "FAIL", "detail": f"物象 '{motif_name}' 在全书中未出现"}
        all_pass = False
    else:
        checks["出现检查"] = {"status": "PASS", "detail": f"首次出现于第{first}章"}

    if first is None:
        # 后续检查无意义
        return {"motif": motif_name, "all_pass": False, "checks": checks, "score": 0}

    # 2. 首次出现时机
    if first < exp_first - 2:
        checks["首次时机"] = {"status": "WARN", "detail": f"首次出现第{first}章，早于预期第{exp_first}章"}
    elif first > exp_first + 2:
        checks["首次时机"] = {"status": "WARN", "detail": f"首次出现第{first}章，晚于预期第{exp_first}章"}
    else:
        checks["首次时机"] = {"status": "PASS", "detail": f"首次第{first}章 (预期{exp_first})"}

    # 3. 末次出现时机
    if last < exp_last - 2:
        checks["末次时机"] = {"status": "WARN", "detail": f"末次出现第{last}章，早于预期第{exp_last}章"}
        all_pass = False
    elif last > exp_last + 2:
        checks["末次时机"] = {"status": "WARN", "detail": f"末次出现第{last}章，晚于预期第{exp_last}章"}
    else:
        checks["末次时机"] = {"status": "PASS", "detail": f"末次第{last}章 (预期{exp_last})"}

    # 4. 连续性检查
    max_gap = 0
    current_gap = 0
    for c in freq:
        if c["present"]:
            if current_gap > max_gap:
                max_gap = current_gap
            current_gap = 0
        else:
            current_gap += 1
    if current_gap > max_gap:
        max_gap = current_gap

    if max_gap > MAX_GAP_CHAPTERS:
        checks["连续性"] = {"status": "FAIL", "detail": f"最大空缺 {max_gap} 章（超过允许的 {MAX_GAP_CHAPTERS} 章）"}
        all_pass = False
    else:
        checks["连续性"] = {"status": "PASS", "detail": f"最大空缺 {max_gap} 章 (≤{MAX_GAP_CHAPTERS})"}

    # 5. 生命周期跨度
    span = last - first + 1
    expected_span = exp_last - exp_first + 1
    if span < expected_span * 0.5:
        checks["生命周期跨度"] = {"status": "FAIL", "detail": f"跨度仅 {span} 章（预期≥{expected_span} 章）"}
        all_pass = False
    else:
        checks["生命周期跨度"] = {"status": "PASS", "detail": f"跨度 {span} 章（第{first}-{last}章，预期{exp_first}-{exp_last}章）"}

    # 计算分数（0-100）
    passed = sum(1 for c in checks.values() if c["status"] == "PASS")
    total = len(checks)
    score = int(passed / total * 100) if total > 0 else 0

    return {"motif": motif_name, "all_pass": all_pass, "checks": checks, "score": score}


def find_novel_file(novel_path=None):
    """查找小说文件"""
    if novel_path and os.path.isfile(novel_path):
        return novel_path

    project_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    candidates = [
        os.path.join(project_root, "manuscript.md"),
        os.path.join(project_root, "manuscript", "manuscript.md"),
        os.path.join(project_root, "novel.md"),
        os.path.join(os.path.dirname(project_root), "manuscript.md"),
    ]
    for c in candidates:
        if os.path.isfile(c):
            return c
    return None


def format_text_report(track_results: list, validation_results: list) -> str:
    """生成文本格式报告"""
    lines = []
    lines.append("=" * 60)
    lines.append("物象关键词频率追踪报告")
    lines.append("=" * 60)
    lines.append("")

    total_motifs = len(track_results)
    passed_motifs = sum(1 for v in validation_results if v["all_pass"])
    avg_score = sum(v["score"] for v in validation_results) / total_motifs if total_motifs > 0 else 0

    for tr, vr in zip(track_results, validation_results):
        lines.append(f"── {tr['motif']} ──")
        lines.append(f"  关键词: {', '.join(tr['keywords'])}")
        lines.append(f"  总出现: {tr['total_mentions']} 次  |  涉及 {tr['chapter_count']} 章")
        lines.append(f"  首次: 第{tr['first_chapter']}章  |  末次: 第{tr['last_chapter']}章  |  预期: {tr['expected_first']}→{tr['expected_last']}")
        lines.append(f"  频率曲线: [{','.join(str(c['count']) for c in tr['freq_per_chapter'])}]")

        for check_name, check_data in vr["checks"].items():
            sym = "✓" if check_data["status"] == "PASS" else ("⚠" if check_data["status"] == "WARN" else "✗")
            lines.append(f"  {sym} {check_name}: {check_data['detail']}")

        status_sym = "✅" if vr["all_pass"] else "❌"
        lines.append(f"  → 生命周期: {status_sym}  分数: {vr['score']}/100")
        lines.append("")

    lines.append("=" * 60)
    lines.append(f"总评：{passed_motifs}/{total_motifs} 个物象通过生命周期验证")
    lines.append(f"平均分数：{avg_score:.1f}/100")
    lines.append(f"阈值：{MOTIF_THRESHOLD}")
    overall_pass = avg_score >= MOTIF_THRESHOLD
    lines.append(f"状态：{'✅ PASS' if overall_pass else '❌ FAIL'} ({avg_score:.1f} ≥ {MOTIF_THRESHOLD})")
    lines.append("=" * 60)

    return "\n".join(lines)


def format_json_report(track_results: list, validation_results: list) -> dict:
    """生成 JSON 格式报告"""
    avg_score = sum(v["score"] for v in validation_results) / len(validation_results) if validation_results else 0
    passed = sum(1 for v in validation_results if v["all_pass"])
    overall_pass = avg_score >= MOTIF_THRESHOLD

    motifs = []
    for tr, vr in zip(track_results, validation_results):
        motifs.append({
            "motif": tr["motif"],
            "keywords": tr["keywords"],
            "total_mentions": tr["total_mentions"],
            "first_chapter": tr["first_chapter"],
            "last_chapter": tr["last_chapter"],
            "expected_first": tr["expected_first"],
            "expected_last": tr["expected_last"],
            "chapter_count": tr["chapter_count"],
            "lifecycle_pass": vr["all_pass"],
            "score": vr["score"],
            "checks": vr["checks"],
            "freq_curve": [c["count"] for c in tr["freq_per_chapter"]],
        })

    return {
        "check_id": "motif_completeness",
        "status": "PASS" if overall_pass else "FAIL",
        "score": round(avg_score, 2),
        "threshold": MOTIF_THRESHOLD,
        "details": f"{passed}/{len(motifs)} motifs passed",
        "motifs": motifs,
        "summary": {
            "total": len(motifs),
            "passed": passed,
            "failed": len(motifs) - passed,
            "avg_score": round(avg_score, 2),
        }
    }


def main():
    parser = argparse.ArgumentParser(description="物象关键词追踪 + 生命周期验证")
    parser.add_argument("--novel-path", help="小说文件路径")
    parser.add_argument("--format", choices=["text", "json"], default="text", help="输出格式")
    parser.add_argument("--check", default=None, help="操作模式: motif 运行完整检查")
    parser.add_argument("--odyssey-path", help="odyssey-novel-quality 路径（本脚本不用，但保持接口一致）")
    args = parser.parse_args()

    novel_file = find_novel_file(args.novel_path)
    if not novel_file:
        print(json.dumps({
            "check_id": "motif_completeness",
            "status": "ERROR",
            "details": "小说文件未找到"
        }))
        sys.exit(1)

    with open(novel_file, encoding="utf-8") as f:
        text = f.read()

    # 运行追踪
    track_results = []
    validation_results = []
    for motif_name, motif_config in MOTIFS.items():
        tr = track_motif(text, motif_name, motif_config)
        vr = validate_lifecycle(tr)
        track_results.append(tr)
        validation_results.append(vr)

    if args.format == "json":
        report = format_json_report(track_results, validation_results)
        print(json.dumps(report, indent=2, ensure_ascii=False))
    else:
        print(format_text_report(track_results, validation_results))

    # 退出码
    avg_score = sum(v["score"] for v in validation_results) / len(validation_results) if validation_results else 0
    if avg_score >= MOTIF_THRESHOLD:
        sys.exit(0)
    else:
        sys.exit(1)


if __name__ == "__main__":
    main()
