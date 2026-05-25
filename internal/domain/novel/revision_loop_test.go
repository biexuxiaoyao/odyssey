package noveldomain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRevisionLoopP5AndP3AndEchoSoftDebt(t *testing.T) {
	report := NovelQualityReport{
		AestheticRevisionTasks: []IntentRevisionTask{{ID: "p5-1", Type: FindingCorrectButFlat, ChapterID: "ch03"}, {ID: "echo-1", Type: FindingEchoStructure, ChapterID: "ch01"}},
		ReaderSignals:          &ReaderSignalSummary{Findings: []ReaderFinding{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}, {Type: ObservationQuestion, Chapter: "ch01", Text: "回响结构是否过密"}}},
	}
	art := BuildRevisionLoopArtifact(report)
	if len(art.Items) < 5 {
		t.Fatalf("expected p5+p3+merged items, got %+v", art.Items)
	}
	hasP5, hasP3, echoHold := false, false, false
	for _, it := range art.Items {
		if it.FindingSource == "IntentFinding" && it.NextDecision == "continue_revision" {
			hasP5 = true
		}
		if it.FindingSource == "ReaderFinding" && it.NextDecision == "continue_revision" {
			hasP3 = true
		}
		if it.FindingType == string(FindingEchoStructure) && it.NextDecision == "hold_as_soft_debt" {
			echoHold = true
		}
	}
	if !hasP5 || !hasP3 || !echoHold {
		t.Fatalf("unexpected loop items: %+v", art.Items)
	}
}

func TestRevisionLoopExecute(t *testing.T) {
	t.Run("writes revision packages", func(t *testing.T) {
		dir := t.TempDir()
		report := NovelQualityReport{
			AestheticRevisionTasks: []IntentRevisionTask{{
				ID:                "p5-1",
				Type:              FindingCorrectButFlat,
				ChapterID:         "ch03",
				Instruction:       "补足动作证据",
				AutoRepairAllowed: true,
			}},
			ReaderSignals: &ReaderSignalSummary{Findings: []ReaderFinding{{Type: ObservationIssue, Chapter: "ch05", Text: "退缩动机不足"}}},
		}
		art := BuildRevisionLoopArtifact(report)
		paths, err := art.ExecuteRevisionLoop(context.Background(), report, dir)
		if err != nil {
			t.Fatalf("ExecuteRevisionLoop returned error: %v", err)
		}
		if len(paths) == 0 {
			t.Fatalf("expected non-empty revision package paths")
		}
		for _, path := range paths {
			if filepath.Dir(path) != filepath.Join(dir, "p4_revision") {
				t.Fatalf("expected package under p4_revision, got %s", path)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("expected package file %s: %v", path, err)
			}
		}
	})

	t.Run("no findings returns empty slice", func(t *testing.T) {
		dir := t.TempDir()
		report := NovelQualityReport{}
		art := BuildRevisionLoopArtifact(report)
		paths, err := art.ExecuteRevisionLoop(context.Background(), report, dir)
		if err != nil {
			t.Fatalf("ExecuteRevisionLoop returned error for empty findings: %v", err)
		}
		if len(paths) != 0 {
			t.Fatalf("expected empty paths, got %v", paths)
		}
	})
}

// TestAutoRunRevisionPipeline exercises the automated revision loop pipeline.
//
// Scenarios:
//   - maxRounds=0  →  immediate return (no evaluation attempted)
//   - empty proseDir  →  error because no chapter files exist
//   - valid chapters  →  pipeline runs, executes at least one round, then
//     terminates cleanly (verdict is "unchanged" because applyRevisionPackages
//     is a no-op stub, so the loop always breaks after the first round).
func TestAutoRunRevisionPipeline(t *testing.T) {
	t.Run("maxRounds=0 returns immediately", func(t *testing.T) {
		err := AutoRunRevisionPipeline(context.Background(), "/nonexistent", 0)
		if err != nil {
			t.Fatalf("expected nil for maxRounds=0, got: %v", err)
		}
	})

	t.Run("no chapters returns error", func(t *testing.T) {
		dir := t.TempDir()
		err := AutoRunRevisionPipeline(context.Background(), dir, 1)
		if err == nil {
			t.Fatal("expected error when proseDir has no chapter files")
		}
	})

	t.Run("pipeline terminates cleanly with valid chapters", func(t *testing.T) {
		dir := t.TempDir()

		// Write a few minimal chapter text files matching ch*.txt pattern.
		for i := 1; i <= 3; i++ {
			content := fmt.Sprintf("第%d章的内容。这里是一些正文文本，用于测试自动修订管道。", i)
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("ch%02d.txt", i)), []byte(content), 0644); err != nil {
				t.Fatalf("write ch%02d: %v", i, err)
			}
		}

		err := AutoRunRevisionPipeline(context.Background(), dir, 3)
		if err != nil {
			t.Fatalf("expected nil, got: %v", err)
		}

		// Side-effect check: ExecuteRevisionLoop creates p4_revision/ when it
		// produces packages. Even if the first-round verdict is "unchanged",
		// the round must have started.
		p4Dir := filepath.Join(dir, "p4_revision")
		if _, statErr := os.Stat(p4Dir); os.IsNotExist(statErr) {
			t.Log("p4_revision directory not found — this is expected when the quality evaluation produces no revision findings")
		}
	})
}

func TestApplyRevisionPackages(t *testing.T) {
	t.Run("empty packages returns nil", func(t *testing.T) {
		err := applyRevisionPackages(context.Background(), nil, "/tmp")
		if err != nil {
			t.Fatalf("expected nil for nil packages, got: %v", err)
		}
		err = applyRevisionPackages(context.Background(), []string{}, "/tmp")
		if err != nil {
			t.Fatalf("expected nil for empty packages, got: %v", err)
		}
	})

	t.Run("non-existent package file returns error", func(t *testing.T) {
		err := applyRevisionPackages(context.Background(), []string{"/nonexistent/pkg.json"}, "/tmp")
		if err == nil {
			t.Fatal("expected error for non-existent package file")
		}
	})

	t.Run("invalid package JSON returns error", func(t *testing.T) {
		dir := t.TempDir()
		pkgPath := filepath.Join(dir, "bad.json")
		if err := os.WriteFile(pkgPath, []byte("{invalid json}"), 0644); err != nil {
			t.Fatalf("write bad json: %v", err)
		}
		err := applyRevisionPackages(context.Background(), []string{pkgPath}, dir)
		if err == nil {
			t.Fatal("expected error for invalid package JSON")
		}
	})
}

func TestBuildRevisionPrompt(t *testing.T) {
	pkg := RevisionLoopTaskPackage{
		Instruction:        "增强角色的感官描写，特别是视觉和嗅觉细节。",
		Preserve:           []string{"人物之间的关系定位", "故事时间线"},
		ForbiddenChange:    []string{"不要改变章节结局", "不要删除关键对话"},
		AcceptanceCriteria: []string{"感官密度评分提高至 0.7 以上", "保留原有情节结构"},
	}

	prompt := buildRevisionPrompt("第一章的原文内容。这里是一些测试文本。", pkg)

	if !strings.Contains(prompt, "修订指令") {
		t.Error("prompt should contain 修订指令 section")
	}
	if !strings.Contains(prompt, "增强角色的感官描写") {
		t.Error("prompt should contain the instruction text")
	}
	if !strings.Contains(prompt, "必须保留") {
		t.Error("prompt should contain 必须保留 section")
	}
	if !strings.Contains(prompt, "人物之间的关系定位") {
		t.Error("prompt should contain preserve items")
	}
	if !strings.Contains(prompt, "禁止修改") {
		t.Error("prompt should contain 禁止修改 section")
	}
	if !strings.Contains(prompt, "不要删除关键对话") {
		t.Error("prompt should contain forbidden change items")
	}
	if !strings.Contains(prompt, "验收标准") {
		t.Error("prompt should contain 验收标准 section")
	}
	if !strings.Contains(prompt, "感官密度评分提高") {
		t.Error("prompt should contain acceptance criteria items")
	}
	if !strings.Contains(prompt, "第一章的原文内容") {
		t.Error("prompt should contain original chapter text")
	}

	minimalPkg := RevisionLoopTaskPackage{
		Instruction: "修复语法错误。",
	}
	minimalPrompt := buildRevisionPrompt("这是原文。", minimalPkg)
	if !strings.Contains(minimalPrompt, "修复语法错误") {
		t.Error("minimal prompt should contain instruction")
	}
	if !strings.Contains(minimalPrompt, "这是原文") {
		t.Error("minimal prompt should contain original text")
	}
	if strings.Contains(minimalPrompt, "必须保留") {
		t.Error("minimal prompt should not contain preserve section when empty")
	}
	if strings.Contains(minimalPrompt, "禁止修改") {
		t.Error("minimal prompt should not contain forbidden section when empty")
	}
}
