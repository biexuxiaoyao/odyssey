#!/usr/bin/env python3
"""
aesthetic_wrapper.py — [DEPRECATED] 已由 quality_evaluator.py 替代

保留此文件仅用于向后兼容。所有新代码应使用 quality_evaluator.py。

用法（兼容旧接口）:
  python3 aesthetic_wrapper.py --check aesthetic
  python3 aesthetic_wrapper.py --check all

实际委托给 quality_evaluator.py。
"""

import json
import sys
import subprocess
from pathlib import Path


# 旧 check_id → 新 check_id 映射
CHECK_MAP = {
    "aesthetic": "aesthetic_quality",
    "prose": "prose_grounded",
    "motif": "motif_continuity",
    "foreshadow": "motif_continuity",   # foreshadow 现在合并到 motif_continuity
    "structure": "closure",              # structure 现在映射到 closure
    "residual": "residual_debt",
    "silence": "aesthetic_quality",      # silence 现在包含在 aesthetic 中
}


def main():
    import argparse
    parser = argparse.ArgumentParser(description="[DEPRECATED] 审美检查包装 → 委托 quality_evaluator")
    parser.add_argument("--check", default="aesthetic")
    parser.add_argument("--novel-path", default=None)
    parser.add_argument("--odyssey-path", default=None)
    args = parser.parse_args()

    scripts_dir = Path(__file__).resolve().parent
    evaluator = scripts_dir / "quality_evaluator.py"

    new_check = CHECK_MAP.get(args.check, args.check)

    if args.check == "all":
        cmd = [sys.executable, str(evaluator)]
        result = subprocess.run(cmd, capture_output=True, text=True, timeout=360)
        if result.returncode != 0:
            print(json.dumps({"error": result.stderr[-500:]}, ensure_ascii=False))
            sys.exit(1)
        output = json.loads(result.stdout)
        # 转换为旧格式
        checks = output.get("checks", [])
        print(json.dumps({
            "checks": checks,
            "summary": output.get("summary", {}),
        }, indent=2, ensure_ascii=False))
    else:
        cmd = [sys.executable, str(evaluator), "--check", new_check]
        result = subprocess.run(cmd, capture_output=True, text=True, timeout=360)
        if result.returncode != 0:
            print(json.dumps({"error": result.stderr[-500:]}, ensure_ascii=False))
            sys.exit(1)
        print(result.stdout)


if __name__ == "__main__":
    main()
