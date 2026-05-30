#!/usr/bin/env python3
"""
quality_evaluator.py — Odyssey 质量评估统一包装

运行一次 go run ./cmd/odyssey-novel-quality -format json，
从完整 NovelQualityReport JSON 中提取所有质量维度。

用法:
  python3 quality_evaluator.py --chapters-dir <dir>
  python3 quality_evaluator.py --chapters-dir <dir> --check <check_id>
  python3 quality_evaluator.py --chapters-dir <dir> --cache-report <path>
  python3 quality_evaluator.py --from-cache <path>              # 跳过 go run
"""

import json
import os
import subprocess
import sys
import argparse
import time
from pathlib import Path
from datetime import datetime, timezone, timedelta


# ============================================================
# 阈值配置（与 convergence.yaml 保持一致）
# ============================================================
THRESHOLDS = {
    "aesthetic_quality": 90,
    "prose_grounded": 85,
    "motif_continuity": 88,
    "closure": 70,
    "affective_quality": 40,
    "relationship_arc": 40,
    "pacing": 40,
    "residual_debt": 0,
    "release_readiness": 70,
}

# hard gate: 不通过则阶段一失败
HARD_GATES = {
    "aesthetic_quality",
    "prose_grounded",
    "motif_continuity",
    "closure",
    "residual_debt",
}

# soft gate: 自动评分但不阻塞阶段一（会进入阶段二/三关注）
SOFT_GATES = {
    "affective_quality",
    "relationship_arc",
    "pacing",
    "release_readiness",
}


# ============================================================
# 路径解析
# ============================================================

def find_project_root():
    script_dir = Path(__file__).resolve().parent
    for parent in [script_dir] + list(script_dir.parents):
        if (parent / "go.mod").exists():
            return parent
    convergence_dir = script_dir.parent if script_dir.name == "scripts" else script_dir
    project_root = convergence_dir.parent
    if (project_root / "go.mod").exists():
        return project_root
    return None


def find_chapters_dir(chapters_arg=None):
    if chapters_arg and os.path.isdir(chapters_arg):
        return os.path.abspath(chapters_arg)
    project_root = find_project_root()
    if project_root:
        default = project_root / ".odyssey-data" / "zhongyaowei" / "chapters"
        if default.is_dir():
            return str(default)
    return None


# ============================================================
# Go 工具调用
# ============================================================

def run_odyssey_quality(chapters_dir, project_root):
    go_bin = "/usr/local/go/bin/go"
    if not os.path.isfile(go_bin):
        go_bin = "go"

    cache_dir = str(project_root / ".cache")

    env = os.environ.copy()
    env["GOCACHE"] = os.path.join(cache_dir, "go-build")
    env["GOMODCACHE"] = os.path.join(cache_dir, "gomod")
    env["PATH"] = "/usr/local/go/bin:" + env.get("PATH", "")

    cmd = [
        go_bin, "run", "./cmd/odyssey-novel-quality",
        "-chapters", chapters_dir,
        "-format", "json",
    ]

    try:
        result = subprocess.run(
            cmd, capture_output=True, text=True, timeout=300,
            cwd=str(project_root), env=env,
        )
        if result.returncode != 0:
            return {
                "error": f"go run 退出码 {result.returncode}",
                "stderr": result.stderr[-1000:],
            }
        return json.loads(result.stdout)
    except FileNotFoundError:
        return {"error": "go 未找到"}
    except subprocess.TimeoutExpired:
        return {"error": "go run 超时（300秒）"}
    except json.JSONDecodeError as e:
        preview = result.stdout[:500] if 'result' in dir() else ""
        return {"error": f"JSON 解析失败: {e}", "stdout_preview": preview}
    except Exception as e:
        return {"error": f"异常: {str(e)}"}


# ============================================================
# 维度提取（字段名匹配 go JSON 输出的 snake_case）
# ============================================================

def extract_aesthetic_quality(report):
    aes = report.get("aesthetic_summary")
    if not aes or not aes.get("enabled"):
        return None
    score = aes.get("aesthetic_score", 0)
    t = THRESHOLDS["aesthetic_quality"]
    return {
        "check_id": "aesthetic_quality",
        "label": "审美质量",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "soft_risk_level": aes.get("soft_risk_level", "unknown"),
        "details": f"审美 {score} {'≥' if score >= t else '<'} {t}",
    }


def extract_prose_grounded(report):
    aes = report.get("aesthetic_summary")
    if not aes or not aes.get("enabled"):
        return None
    score = aes.get("prose_grounded_score", 0)
    t = THRESHOLDS["prose_grounded"]
    return {
        "check_id": "prose_grounded",
        "label": "散文质感",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "details": f"散文质感 {score} {'≥' if score >= t else '<'} {t}",
    }


def extract_motif_continuity(report):
    motif = report.get("motif_continuity")
    if not motif:
        return _error("motif_continuity", "物象回声", THRESHOLDS["motif_continuity"])
    score = motif.get("overall_score", 0)
    t = THRESHOLDS["motif_continuity"]
    underpaid = [m.get("motif", "?") for m in motif.get("underpaid_motifs", [])]
    return {
        "check_id": "motif_continuity",
        "label": "物象回声",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "risk": motif.get("motif_risk", "unknown"),
        "underpaid_motifs": underpaid,
        "details": f"物象 {score} {'≥' if score >= t else '<'} {t}"
        + (f"，未充分回报: {', '.join(underpaid)}" if underpaid else ""),
    }


def extract_closure(report):
    score = report.get("closure_score_avg", 0) * 100  # JSON 是 0-1 比例
    t = THRESHOLDS["closure"]
    return {
        "check_id": "closure",
        "label": "章节闭环",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "details": f"平均闭环 {score:.1f}% {'≥' if score >= t else '<'} {t}%",
    }


def extract_affective_quality(report):
    aff = report.get("affective_quality")
    if not aff:
        return _error("affective_quality", "情感质量", THRESHOLDS["affective_quality"])
    score = aff.get("overall_score", 0)
    t = THRESHOLDS["affective_quality"]
    return {
        "check_id": "affective_quality",
        "label": "情感质量",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "reader_retention_risk": aff.get("reader_retention_risk", "unknown"),
        "emotional_payoff_risk": aff.get("emotional_payoff_risk", "unknown"),
        "details": f"情感 {score} (留存={aff.get('reader_retention_risk')}, 回报={aff.get('emotional_payoff_risk')})",
    }


def extract_relationship_arc(report):
    rel = report.get("relationship_arc")
    if not rel:
        return _error("relationship_arc", "关系弧线", THRESHOLDS["relationship_arc"])
    score = rel.get("overall_score", 0)
    t = THRESHOLDS["relationship_arc"]
    return {
        "check_id": "relationship_arc",
        "label": "关系弧线",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "arc_risk": rel.get("arc_risk", "unknown"),
        "primary_pair": rel.get("primary_pair", "?"),
        "details": f"关系 {score} ({rel.get('primary_pair','?')}, risk={rel.get('arc_risk')})",
    }


def extract_pacing(report):
    pacing = report.get("pacing_review")
    if not pacing:
        return _error("pacing", "节奏", THRESHOLDS["pacing"])
    score = pacing.get("overall_score", 0)
    t = THRESHOLDS["pacing"]
    streaks = len(pacing.get("low_momentum_streaks", []))
    return {
        "check_id": "pacing",
        "label": "节奏",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "pacing_risk": pacing.get("pacing_risk", "unknown"),
        "low_momentum_streaks": streaks,
        "details": f"节奏 {score} (risk={pacing.get('pacing_risk')}, 低动量段={streaks})",
    }


def extract_residual_debt(report):
    charts = report.get("charts", {})
    issue_bars = charts.get("final_audit_issue_bars", [])

    prose_unresolved_types = {
        "unresolved_foreshadowing", "unresolved_threads", "orphaned_objects",
        "cognitive_closure_gaps", "never_reveal_fact_leaks", "key_detail_coverage_gaps",
        "meta_belief_drift", "dramatic_irony_gaps", "blocking_closure_findings",
        "world_engine_critical", "world_engine_warning",
    }

    total_issues = 0
    prose_issues = 0
    for bar in issue_bars:
        count = bar.get("count", 0)
        if count > 0:
            total_issues += count
            if bar.get("issue_type", "") in prose_unresolved_types:
                prose_issues += count

    audit_passed = report.get("final_audit_passed", False)
    passed = (prose_issues == 0) and audit_passed

    return {
        "check_id": "residual_debt",
        "label": "残余债务",
        "status": "PASS" if passed else "FAIL",
        "score": prose_issues,
        "threshold": 0,
        "total_issues": total_issues,
        "final_audit_passed": audit_passed,
        "details": f"prose_unresolved={prose_issues}, total={total_issues}, audit_passed={audit_passed}",
    }


def extract_release_readiness(report):
    rr = report.get("release_readiness")
    if not rr:
        return _error("release_readiness", "发布就绪", THRESHOLDS["release_readiness"])
    score = rr.get("readiness_score", 0)
    t = THRESHOLDS["release_readiness"]
    return {
        "check_id": "release_readiness",
        "label": "发布就绪",
        "status": "PASS" if score >= t else "FAIL",
        "score": round(score, 2),
        "threshold": t,
        "release_stage": rr.get("stage", "unknown"),
        "revision_rounds": rr.get("revision_rounds_estimate", 0),
        "details": f"就绪度 {score} (stage={rr.get('stage')}, 预计{rr.get('revision_rounds_estimate',0)}轮修订)",
    }


def _error(check_id, label, threshold):
    return {
        "check_id": check_id,
        "label": label,
        "status": "ERROR",
        "score": None,
        "threshold": threshold,
        "details": f"{label} 数据不可用",
    }


EXTRACTORS = {
    "aesthetic_quality": extract_aesthetic_quality,
    "prose_grounded": extract_prose_grounded,
    "motif_continuity": extract_motif_continuity,
    "closure": extract_closure,
    "affective_quality": extract_affective_quality,
    "relationship_arc": extract_relationship_arc,
    "pacing": extract_pacing,
    "residual_debt": extract_residual_debt,
    "release_readiness": extract_release_readiness,
}


def extract_all(report):
    results = []
    for check_id, extractor in EXTRACTORS.items():
        try:
            result = extractor(report)
            if result:
                result["date"] = now_iso()
                result["gate_type"] = "hard" if check_id in HARD_GATES else "soft"
                results.append(result)
        except Exception as e:
            results.append({
                "check_id": check_id,
                "status": "ERROR",
                "score": None,
                "details": f"提取异常: {str(e)}",
                "date": now_iso(),
                "gate_type": "hard" if check_id in HARD_GATES else "soft",
            })
    return results


def now_iso():
    tz = timezone(timedelta(hours=8))
    return datetime.now(tz).isoformat(timespec="seconds")


# ============================================================
# 主入口
# ============================================================

def main():
    parser = argparse.ArgumentParser(description="Odyssey 质量评估统一包装")
    parser.add_argument("--chapters-dir", default=None)
    parser.add_argument("--check", default=None, help="单个检查项 ID")
    parser.add_argument("--cache-report", default=None, help="缓存完整报告到此路径")
    parser.add_argument("--from-cache", default=None, help="从缓存报告读取")
    args = parser.parse_args()

    project_root = find_project_root()
    if not project_root:
        print(json.dumps({"error": "未找到 Odyssey 项目根目录"}, ensure_ascii=False))
        sys.exit(1)

    chapters_dir = find_chapters_dir(args.chapters_dir)
    if not chapters_dir and not args.from_cache:
        print(json.dumps({"error": "未找到章节目录"}, ensure_ascii=False))
        sys.exit(1)

    if args.from_cache and os.path.isfile(args.from_cache):
        with open(args.from_cache) as f:
            report = json.load(f)
    else:
        print(f"→ 运行 go run ./cmd/odyssey-novel-quality ...", file=sys.stderr)
        t0 = time.time()
        report = run_odyssey_quality(chapters_dir, project_root)
        elapsed = time.time() - t0
        print(f"← 完成 ({elapsed:.1f}s)", file=sys.stderr)

        if "error" in report:
            print(json.dumps(report, indent=2, ensure_ascii=False))
            sys.exit(1)

        if args.cache_report:
            cache_path = Path(args.cache_report)
            cache_path.parent.mkdir(parents=True, exist_ok=True)
            with open(cache_path, "w") as f:
                json.dump(report, f, indent=2, ensure_ascii=False)
            print(f"→ 报告已缓存: {cache_path}", file=sys.stderr)

    if args.check:
        extractor = EXTRACTORS.get(args.check)
        if not extractor:
            print(json.dumps({"error": f"未知检查项: {args.check}"}, ensure_ascii=False))
            sys.exit(1)
        result = extractor(report)
        if result:
            result["date"] = now_iso()
        print(json.dumps(result, indent=2, ensure_ascii=False))
    else:
        results = extract_all(report)
        output = {
            "project": "中药味",
            "overall_score": report.get("overall_score", 0),
            "release_stage": (report.get("release_readiness") or {}).get("stage", "unknown"),
            "checks": results,
            "summary": {
                "total": len(results),
                "passed": sum(1 for r in results if r["status"] == "PASS"),
                "failed": sum(1 for r in results if r["status"] == "FAIL"),
                "errors": sum(1 for r in results if r["status"] == "ERROR"),
                "hard_passed": sum(1 for r in results if r["status"] == "PASS" and r.get("gate_type") == "hard"),
                "hard_total": sum(1 for r in results if r.get("gate_type") == "hard"),
            },
        }
        print(json.dumps(output, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
