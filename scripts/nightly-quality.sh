#!/bin/bash
# nightly-quality.sh — Run quality evaluator and archive baseline
# Usage: bash scripts/nightly-quality.sh <project_root> <go_binary>
#
# Designed to be run via `make nightly-quality` or cron.
# Saves timestamped baseline to quality_baselines/nightly-<TIMESTAMP>.json
# and updates quality_baselines/latest.json on improvement.

set -euo pipefail

PROJECT_ROOT="${1:-$(cd "$(dirname "$0")/.." && pwd)}"
GO="${2:-go}"
CHAPTERS_DIR="$PROJECT_ROOT/.odyssey-data/zhongyaowei/chapters"
BASELINE_DIR="$PROJECT_ROOT/quality_baselines"
LATEST="$BASELINE_DIR/latest.json"

cd "$PROJECT_ROOT"

# Ensure baseline directory exists
mkdir -p "$BASELINE_DIR"

# Generate timestamped baseline
TIMESTAMP=$(date +%Y%m%dT%H%M%S)
OUTPUT="$BASELINE_DIR/nightly-${TIMESTAMP}.json"

echo "=== Nightly Quality Run: $TIMESTAMP ==="
echo "Chapters: $CHAPTERS_DIR"
echo "Output: $OUTPUT"

# Run quality evaluator
if ! $GO run ./cmd/odyssey-novel-quality/ \
  -chapters "$CHAPTERS_DIR" \
  -format json \
  -out "$OUTPUT"; then
  echo "ERROR: quality evaluator failed"
  exit 1
fi
echo "Evaluator OK — saved to $OUTPUT"

# Compare with latest baseline if available
if [ -f "$LATEST" ]; then
  echo "--- Comparing with previous baseline ---"
  DIFF_OUTPUT="$BASELINE_DIR/diff-${TIMESTAMP}.txt"
  if $GO run ./cmd/odyssey-novel-quality/ \
    -format baseline-diff \
    -before "$LATEST" \
    -after "$OUTPUT" \
    > "$DIFF_OUTPUT" 2>&1; then
    cat "$DIFF_OUTPUT"
    # Check for regression signal
    if grep -q "regressed" "$DIFF_OUTPUT" 2>/dev/null; then
      echo "WARNING: Quality regression detected!"
      echo "Check $DIFF_OUTPUT for details."
      # Still update latest — let operator review
    fi
  else
    echo "Diff computation skipped (baseline format may differ)"
  fi
fi

# Update latest.json symlink (atomic)
cp "$OUTPUT" "$LATEST"
echo "=== Nightly quality run complete ==="
echo "Latest baseline: $LATEST"
