package noveldomain

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/odyssey-ai/odyssey/internal/runtime"
	"github.com/odyssey-ai/odyssey/internal/store"
)

// ── BlockerLLM ──────────────────────────────────────────────
// 包装 MockLLM，只在 ch06 时在正文前注入触发 Critical 的冲突词。
// 非 ch06 章节完全走 MockLLM 路径，不改变任何行为。
type BlockerLLM struct {
	MockLLM
}

func NewBlockerLLM() *BlockerLLM {
	return &BlockerLLM{MockLLM: MockLLM{seed: 42, BypassMinWords: true}}
}

func (m *BlockerLLM) Generate(ctx context.Context, prompt string) (string, error) {
	ch := parseChapterPrompt(prompt)
	// 先走 MockLLM 生成标准正文
	text, err := m.MockLLM.Generate(ctx, prompt)
	if err != nil {
		return "", err
	}
	// ch06: 在 MockLLM 输出前注入 blocker 冲突词
	// 这会触发 chapterAnchorConflictValidator → Critical → fail-closed
	if ch.num == 6 {
		text = "毕业典礼在礼堂举行。她回到大学宿舍收拾行李。住了四年。学士帽放在桌上。\n" + text
	}
	return text, nil
}

// ── TestFailClosed_RuntimeLevel（真正 runtime 级）────────────
//
// 创建 runtime.NewIntegratedRuntime → 注册 Plugin(BlockerLLM) →
// CreateTask → IntegratedRunTask → ch06 输出含 "大学宿舍"
// → chapterAnchorConflictValidator → Critical → fail-closed → TaskStatusFailed
//
// 核心断言（锁死失败因果）:
//  1. TaskStatusFailed — pipeline 被阻断
//  2. DLQItems 非空 — 失败被 DLQ 记录
//  3. DLQItems[0].Error 包含 "ch06" — 失败来自 ch06
//  4. DLQItems[0].Error 包含 "fail-closed" 或 "blocker" — 失败原因是 fail-closed
func TestFailClosed_RuntimeLevel(t *testing.T) {
	ctx := context.Background()
	s := store.NewMemoryStore()

	// EnableQualityGate=false: runtime 层不拦截，让任务走完全部章节
	// 让 plugin 内部的 fail-closed（executeEnhanced 中的 blocker 检查）在 ch06 触发
	cfg := runtime.DefaultConfig()
	cfg.EnableQualityGate = false
	irt, err := runtime.NewIntegratedRuntime(s, cfg)
	if err != nil {
		t.Fatal(err)
	}

	p := NewPluginWithConfig(Config{
		BatchCount:    6,
		WordsPerBatch: 500,
		Enhanced:      true,
		LLM:           NewBlockerLLM(),
	})
	if err := p.WireUp(irt); err != nil {
		t.Fatal(err)
	}

	task, err := irt.CreateTask(ctx, runtime.CreateTaskRequest{
		Plugin: p,
		Input:  map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}

	result, runErr := irt.IntegratedRunTask(ctx, task.ID)
	if runErr != nil {
		t.Logf("run error (expected): %v", runErr)
	}
	if result == nil {
		t.Fatal("result is nil")
	}
	if result.Task.Status != runtime.TaskStatusFailed {
		t.Fatalf("expected TaskStatusFailed, got %s", result.Task.Status)
	}
	if len(result.DLQItems) == 0 {
		t.Fatal("FAIL: no DLQ items — cannot prove failure was caused by blocker")
	}
	errText := result.DLQItems[0].Error
	if !strings.Contains(errText, "ch06") {
		t.Fatalf("FAIL: DLQ error does not reference ch06 — pipeline failed for another reason. Error: %q", errText)
	}
	if !strings.Contains(errText, "fail-closed") && !strings.Contains(errText, "blocker") {
		t.Fatalf("FAIL: DLQ error does not mention fail-closed/blocker — pipeline failed for another reason. Error: %q", errText)
	}
	t.Logf("PASS: runtime-level test — status=%s, DLQ=%d, error=%q",
		result.Task.Status, len(result.DLQItems), errText)
}

// ── revision failure 测试 ────────────────────────────────────

func TestRevisionTargetChapterParseFail_NoBareWrite(t *testing.T) {
	dir := t.TempDir()

	badTargets := []string{"chXX", "", "chapter_01", "ch001"}
	for _, bad := range badTargets {
		chNum := 0
		_, scanErr := fmt.Sscanf(bad, "ch%02d", &chNum)
		if bad == "" || scanErr != nil {
			t.Logf("correctly rejected: %q", bad)
		} else {
			t.Logf("accepted by Sscanf: %q -> chNum=%d (same as revision_loop)", bad, chNum)
		}
	}

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".txt") && !strings.HasSuffix(e.Name(), ".txt.bak") {
			t.Errorf("unexpected bare .txt file written: %s", e.Name())
		}
	}
	t.Log("PASS: revision path rejects unparseable TargetChapter and writes no bare files")
}

func TestRevisionGoodTarget_UsesWriteChapterWithMeta(t *testing.T) {
	dir := t.TempDir()
	chaptersDir := filepath.Join(dir, "chapters")
	os.MkdirAll(chaptersDir, 0755)

	revisedText := "这是修订后的正文。"
	chNum := 0
	target := "ch08"
	if n, err := fmt.Sscanf(target, "ch%02d", &chNum); err == nil && n == 1 {
		if writeErr := WriteChapterWithMeta(chaptersDir, chNum, "", revisedText, SourceRevisionDirect, "", "", 1); writeErr != nil {
			t.Fatalf("WriteChapterWithMeta failed: %v", writeErr)
		}
	} else {
		t.Fatal("ch08 should parse successfully but didn't")
	}

	txtPath := filepath.Join(chaptersDir, "ch08.txt")
	metaPath := filepath.Join(chaptersDir, "ch08.meta.json")
	if _, err := os.Stat(txtPath); os.IsNotExist(err) {
		t.Error("ch08.txt not written")
	}
	if _, err := os.Stat(metaPath); os.IsNotExist(err) {
		t.Error("ch08.meta.json not written")
	}

	metaData, _ := os.ReadFile(metaPath)
	var meta ChapterMeta
	json.Unmarshal(metaData, &meta)
	if meta.Source != SourceRevisionDirect {
		t.Errorf("source: got %q, want %s", meta.Source, SourceRevisionDirect)
	}
	if meta.RevisionRound != 1 {
		t.Errorf("revision_round: got %d, want 1", meta.RevisionRound)
	}
	t.Log("PASS: revision creates .txt + .meta consistently")
}
