#!/usr/bin/env python3
"""
check_runner.py — 检查执行器

读取 convergence.yaml，调用 quality_evaluator.py 运行检查，
更新 state.json。

核心优化：go run ./cmd/odyssey-novel-quality 只运行一次，
完整 JSON 报告缓存到 .cache/quality_report.json，
后续所有 check_id 都从缓存读取。
"""

import json
import os
import subprocess
import sys
from pathlib import Path
from datetime import datetime, timezone, timedelta


def find_convergence_root():
    return Path(__file__).resolve().parent.parent


def now_iso():
    tz = timezone(timedelta(hours=8))
    return datetime.now(tz).isoformat(timespec="seconds")


def run_evaluator_all(chapters_dir=None, cache_report=None):
    """运行 quality_evaluator.py 获取所有检查结果"""
    convergence_root = find_convergence_root()
    evaluator = convergence_root / "scripts" / "quality_evaluator.py"

    cmd = [sys.executable, str(evaluator)]
    if chapters_dir:
        cmd.extend(["--chapters-dir", chapters_dir])
    if cache_report:
        cmd.extend(["--cache-report", cache_report])
    else:
        # 默认缓存到 .cache/quality_report.json
        default_cache = str(convergence_root / ".cache" / "quality_report.json")
        cmd.extend(["--cache-report", default_cache])

    result = subprocess.run(cmd, capture_output=True, text=True, timeout=360,
                            cwd=str(convergence_root.parent))
    if result.returncode != 0:
        print(f"错误: quality_evaluator 退出码 {result.returncode}", file=sys.stderr)
        print(result.stderr[-1000:], file=sys.stderr)
        return None
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError:
        print(f"错误: quality_evaluator 输出非 JSON", file=sys.stderr)
        print(result.stdout[:500], file=sys.stderr)
        return None


def run_evaluator_cached(check_id, cache_path=None):
    """从缓存报告提取单个检查结果"""
    convergence_root = find_convergence_root()
    evaluator = convergence_root / "scripts" / "quality_evaluator.py"

    if not cache_path:
        cache_path = str(convergence_root / ".cache" / "quality_report.json")

    if not os.path.isfile(cache_path):
        # 没有缓存，先运行一次
        return run_evaluator_single(check_id)

    cmd = [sys.executable, str(evaluator), "--from-cache", cache_path, "--check", check_id]
    result = subprocess.run(cmd, capture_output=True, text=True, timeout=60)
    if result.returncode != 0:
        return {"check_id": check_id, "status": "ERROR", "details": result.stderr[:500]}
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError:
        return {"check_id": check_id, "status": "ERROR", "details": "输出非 JSON"}


def run_evaluator_single(check_id, chapters_dir=None):
    """运行 quality_evaluator 单个检查"""
    convergence_root = find_convergence_root()
    evaluator = convergence_root / "scripts" / "quality_evaluator.py"

    cmd = [sys.executable, str(evaluator), "--check", check_id]
    if chapters_dir:
        cmd.extend(["--chapters-dir", chapters_dir])

    result = subprocess.run(cmd, capture_output=True, text=True, timeout=360,
                            cwd=str(convergence_root.parent))
    if result.returncode != 0:
        return {"check_id": check_id, "status": "ERROR", "details": result.stderr[:500]}
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError:
        return {"check_id": check_id, "status": "ERROR", "details": "输出非 JSON"}


def parse_checks_from_yaml(yaml_path):
    """从 convergence.yaml 提取所有检查项定义"""
    checks = []
    current_check = {}

    with open(yaml_path) as f:
        for line in f:
            stripped = line.rstrip()

            if stripped.strip().startswith('- ') and ':' in stripped:
                rest = stripped.strip()[2:]
                if ':' in rest:
                    key, val = rest.split(':', 1)
                    key = key.strip()
                    val = val.strip().strip('"').strip("'")
                    if key == 'id':
                        if current_check:
                            checks.append(current_check)
                        current_check = {'id': val, 'type': 'automated', 'stage': 'unknown'}
                    elif key == 'type':
                        current_check['type'] = val
                    elif key == 'label':
                        current_check['label'] = val
                    elif key == 'weight':
                        current_check['weight'] = val
                continue

            if current_check and ':' in stripped and not stripped.strip().startswith('-'):
                key, val = stripped.split(':', 1)
                key = key.strip()
                val = val.strip().strip('"').strip("'")
                if key == 'id':
                    current_check['id'] = val
                elif key == 'type':
                    current_check['type'] = val
                elif key == 'label':
                    current_check['label'] = val
                elif key == 'weight':
                    current_check['weight'] = val

    if current_check:
        checks.append(current_check)
    return checks


def determine_stage(check_id, yaml_path):
    """判断检查项属于哪个阶段"""
    with open(yaml_path) as f:
        content = f.read()

    if check_id == "final_debt_audit" or check_id == "final_read_ack":
        return "stage_3_release"

    # 搜索 check_id 在哪个 stage 下
    lines = content.split('\n')
    current_stage = None
    for line in lines:
        s = line.strip()
        if s.startswith('stage_1_technical:'):
            current_stage = 'stage_1_technical'
        elif s.startswith('stage_2_experience:'):
            current_stage = 'stage_2_experience'
        elif s.startswith('stage_3_release:'):
            current_stage = 'stage_3_release'
        if f"id: {check_id}" in s or s == f"- id: {check_id}":
            return current_stage
    return 'stage_1_technical'


def load_state(state_path):
    if not os.path.exists(state_path):
        return None
    with open(state_path) as f:
        return json.load(f)


def save_state(state, state_path):
    with open(state_path, "w") as f:
        json.dump(state, f, indent=2, ensure_ascii=False)
        f.write("\n")


def update_stage_status(state, stage_id):
    """根据子检查状态更新阶段整体状态"""
    stage = state["stages"].get(stage_id)
    if not stage:
        return

    checks = stage.get("checks", {})
    if not checks:
        return

    statuses = []
    for c in checks.values():
        s = c.get("status", "NOT_STARTED")
        # manual checks 默认 PENDING，不算入自动化进度
        if s == "PENDING":
            statuses.append("PENDING")
        else:
            statuses.append(s)

    # 区分 automated vs manual
    automated_statuses = []
    for cid, c in checks.items():
        s = c.get("status", "NOT_STARTED")
        if s != "PENDING":  # PENDING = manual, skip for auto progress
            automated_statuses.append(s)

    if all(s == "PASS" for s in statuses if s != "PENDING"):
        stage["status"] = "PASS"
    elif any(s == "FAIL" for s in statuses):
        stage["status"] = "FAIL"
    elif any(s == "IN_PROGRESS" for s in statuses):
        stage["status"] = "IN_PROGRESS"
    else:
        stage["status"] = "IN_PROGRESS"  # at least something ran

    # 进度基于自动化检查
    if automated_statuses:
        passed = sum(1 for s in automated_statuses if s == "PASS")
        stage["progress_pct"] = int(passed / len(automated_statuses) * 100)
    else:
        stage["progress_pct"] = 0


def run_check(config_path, state_path, check_id):
    """运行单个检查（从缓存，或先构建缓存）"""
    convergence_root = find_convergence_root()
    cache_path = str(convergence_root / ".cache" / "quality_report.json")

    # 确定章节目录
    project_root = convergence_root.parent
    chapters_dir = str(project_root / ".odyssey-data" / "zhongyaowei" / "chapters")

    # 如果是 manual 检查，跳过
    yaml_checks = parse_checks_from_yaml(config_path)
    for yc in yaml_checks:
        if yc.get("id") == check_id and yc.get("type") in ("manual", "manual_signoff"):
            return {
                "check_id": check_id,
                "status": "PENDING",
                "details": "人工检查，需手动更新",
            }

    # yaml check_id → evaluator check_id 映射
    ID_MAP = {
        "final_debt_audit": "residual_debt",
    }
    eid = ID_MAP.get(check_id, check_id)

    # 如果有缓存直接用，否则先构建
    if os.path.isfile(cache_path):
        result = run_evaluator_cached(eid, cache_path)
    else:
        result = run_evaluator_single(eid, chapters_dir)

    # 保持 yaml 中的 check_id
    if result and result.get("check_id") == eid:
        result["check_id"] = check_id

    return result


def run_all_checks(config_path, state_path):
    """运行所有自动化检查"""
    convergence_root = find_convergence_root()
    cache_path = str(convergence_root / ".cache" / "quality_report.json")
    project_root = convergence_root.parent
    chapters_dir = str(project_root / ".odyssey-data" / "zhongyaowei" / "chapters")

    # 先运行完整评估（构建缓存）
    print("→ 运行完整质量评估 ...", file=sys.stderr)
    output = run_evaluator_all(chapters_dir, cache_path)
    if not output:
        return []

    # 从 yaml 获取所有 automated checks
    yaml_checks = parse_checks_from_yaml(config_path)
    automated_ids = [c["id"] for c in yaml_checks if c.get("type") == "automated"]

    # yaml check_id → evaluator check_id 映射
    ID_MAP = {
        "final_debt_audit": "residual_debt",
    }

    # 从输出中筛选对应结果
    results = []
    all_checks = output.get("checks", [])
    evaluator_by_id = {c["check_id"]: c for c in all_checks}

    for aid in automated_ids:
        eid = ID_MAP.get(aid, aid)
        if eid in evaluator_by_id:
            c = dict(evaluator_by_id[eid])
            c["check_id"] = aid  # 保持 yaml 中的 check_id
            results.append(c)
        else:
            results.append({
                "check_id": aid,
                "status": "ERROR",
                "details": f"quality_evaluator 未返回检查项 '{eid}'",
            })

    return results


if __name__ == "__main__":
    convergence_root = find_convergence_root()
    config_path = convergence_root / "convergence.yaml"
    state_path = convergence_root / "state.json"

    check_id = sys.argv[1] if len(sys.argv) > 1 else "__all__"

    if check_id == "__all__":
        results = run_all_checks(config_path, state_path)
    else:
        results = [run_check(config_path, state_path, check_id)]

    print(json.dumps(results, indent=2, ensure_ascii=False))
